package meeting

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

func TestAutomaticFinalPassWithLiveLabels(t *testing.T) {
	for _, mtd := range []bool{false, true} {
		t.Run(map[bool]string{false: "live", true: "live and MOSS"}[mtd], func(t *testing.T) {
			ctx := context.Background()
			m, file, _ := liveFixture(t, settings.MeetingTuning{})
			cfg := m.cfg
			cfg.Dir = t.TempDir()
			cfg.Settings = func() settings.Meeting { return settings.Meeting{LiveSpeakers: true, Speakers: mtd} }
			cfg.preserveLiveSpeakers = true
			cfg.VAD = wholeSpeech{}
			file.texts = []string{"local words"}
			d := &seqDiarizer{results: []asr.Result{{Segments: []asr.SpeakerSegment{
				{End: 5 * time.Second, Speaker: "S01", Text: "different words"},
			}}}}
			cfg.DiarizerReady = func() bool { return mtd }
			cfg.Diarizer = func(context.Context) (asr.Diarizer, error) { return d, nil }
			a := newArchive(filepath.Join(cfg.Dir, "live"))
			for _, src := range ModeMeeting.Sources() {
				if err := a.Write(src, tonePCMSamples(rateSamples(5*time.Second))); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
			mt, err := cfg.Store.CreateMeeting(ctx, store.Meeting{
				ID: "live", Audio: "live", CreatedAt: time.Now(), DurationMS: 5000,
				Status: store.MeetingFinishing, Mode: store.MeetingModeMeeting,
			})
			if err != nil {
				t.Fatal(err)
			}
			original := []store.MeetingSegment{
				{MeetingSeq: mt.Seq, Source: store.SegmentSystem, Speaker: "s7", EndMS: 4000, Text: "remote", Translation: "远端", Final: true},
				{MeetingSeq: mt.Seq, Idx: 1, Source: store.SegmentSystem, StartMS: 4000, EndMS: 5000, Text: "reply", Final: true},
			}
			if err := cfg.Store.AppendSegments(ctx, mt.Seq, original); err != nil {
				t.Fatal(err)
			}
			if err := FinalizePass(ctx, cfg, mt, nil); err != nil {
				t.Fatal(err)
			}
			_, rows, err := cfg.Store.Meeting(ctx, mt.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 3 || calls(file) != 1 || rows[2].Text != "local words" || rows[2].Speaker != "me" {
				t.Fatalf("microphone final pass: calls=%d rows=%+v", calls(file), rows)
			}
			if mtd {
				original[1].Speaker = "s7"
			}
			if (len(d.requests) == 1) != mtd || rows[0] != original[0] || rows[1] != original[1] {
				t.Fatalf("MOSS calls=%d, remote rows=%+v", len(d.requests), rows[:2])
			}
		})
	}
}

func TestReprocessDoesNotReuseAnOrphanedName(t *testing.T) {
	ctx := context.Background()
	m, _, _ := liveFixture(t, settings.MeetingTuning{})
	cfg := m.cfg
	cfg.Dir, cfg.VAD = t.TempDir(), wholeSpeech{}
	cfg.Settings = func() settings.Meeting { return settings.Meeting{Speakers: true} }
	d := &seqDiarizer{results: []asr.Result{{Segments: []asr.SpeakerSegment{
		{End: 5 * time.Second, Speaker: "S01", Text: "new voice"},
	}}}}
	cfg.Diarizer = func(context.Context) (asr.Diarizer, error) { return d, nil }
	a := newArchive(filepath.Join(cfg.Dir, "old"))
	if err := a.Write(SourceSystem, tonePCMSamples(rateSamples(5*time.Second))); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	mt, err := cfg.Store.CreateMeeting(ctx, store.Meeting{
		ID: "old", Audio: "old", Status: store.MeetingFinishing, Mode: store.MeetingModeMeeting,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.RenameSpeakers(ctx, mt.ID, map[string]string{"s1": "Pat"}); err != nil {
		t.Fatal(err)
	}
	if err := FinalizePass(ctx, cfg, mt, nil); err != nil {
		t.Fatal(err)
	}
	saved, rows, err := cfg.Store.Meeting(ctx, mt.ID)
	if err != nil || len(rows) != 1 || rows[0].Speaker == "" || speakerNames(saved.Speakers)[rows[0].Speaker] != "" {
		t.Fatalf("new voice inherited an old name: rows=%+v names=%s err=%v", rows, saved.Speakers, err)
	}
}

func TestConflictingFinalSpeakersCannotInheritOneName(t *testing.T) {
	old := []store.MeetingSegment{{Source: store.SegmentSystem, Speaker: "s1", EndMS: 2000}}
	final := []Segment{{Speaker: "s2", End: time.Second}, {Speaker: "s3", Start: time.Second, End: 2 * time.Second}}
	keepLiveSpeakers(final, SourceSystem, old, nil)
	if final[0].Speaker != "s2" || final[1].Speaker != "s3" {
		t.Fatalf("competing speakers inherited a live identity: %+v", final)
	}
}

func TestReusedNumberNeedsEvidenceInEachChunk(t *testing.T) {
	names := map[string]string{"s7": "Pat", "s8": "Reserved"}
	for _, tc := range []struct {
		knownMS int64
		want    string
	}{
		{0, "s9"},    // the first chunk accounts for 90% of the labeled duration
		{499, "s9"},  // too short to confirm
		{500, "s9"},  // half the new chunk is unknown
		{501, "s7"},  // the local evidence covers a majority
		{750, "s7"},  // sparse locally, corroborated across both chunks
		{1000, "s7"}, // unchanged numbering
	} {
		old := []store.MeetingSegment{{Source: store.SegmentSystem, Speaker: "s7", EndMS: 9000, Final: true}}
		if tc.knownMS > 0 {
			old = append(old, store.MeetingSegment{
				Source: store.SegmentSystem, Speaker: "s7", StartMS: 120000, EndMS: 120000 + tc.knownMS, Final: true,
			})
		}
		final := []Segment{
			{Speaker: "s1", End: 9 * time.Second},
			{Speaker: "s1", mtdChunk: 1, Start: 120 * time.Second, End: 121 * time.Second},
			{Text: "unlabeled fallback", Start: 238 * time.Second, End: 245 * time.Second},
		}
		keepLiveSpeakers(final, SourceSystem, old, names)
		if final[0].Speaker != "s7" || final[1].Speaker != tc.want || final[2].Speaker != "" {
			t.Errorf("%d ms local evidence: %+v", tc.knownMS, final)
		}
	}
}

func TestMissingSpeakerLabelsRequireOneCoveringTurn(t *testing.T) {
	live := []store.MeetingSegment{
		{Idx: 0, Source: store.SegmentMic, EndMS: 1000},
		{Idx: 1, Source: store.SegmentSystem, EndMS: 1000, Speaker: "s7"},
		{Idx: 2, Source: store.SegmentSystem, EndMS: 400},
		{Idx: 3, Source: store.SegmentSystem, EndMS: 1000},
		{Idx: 4, Source: store.SegmentSystem, StartMS: 500, EndMS: 1500},
		{Idx: 5, Source: store.SegmentSystem, StartMS: 1000, EndMS: 2000},
	}
	turns := []Segment{
		{End: time.Second, Speaker: "s1"},
		{Start: time.Second, End: 2 * time.Second, Speaker: "s2"},
		{Start: 1500 * time.Millisecond, End: 2 * time.Second, Speaker: "s3"},
	}
	if got := missingSpeakerLabels(live, turns); len(got) != 1 || got[3] != "s1" {
		t.Fatalf("unexpected repairs: %v", got)
	}
}
