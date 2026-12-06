package meeting

import (
	"context"
	"testing"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

var livePieceRule = asr.Pieces{Min: 10 * time.Second, Max: 25 * time.Second, PauseMin: 300 * time.Millisecond}

func liveFixture(t *testing.T, tuning settings.MeetingTuning) (*Manager, *overlapFileASR) {
	t.Helper()
	old := livePiecesEvery
	livePiecesEvery = 5 * time.Millisecond
	t.Cleanup(func() { livePiecesEvery = old })
	file := &overlapFileASR{}
	m := NewManager(Config{
		Settings: func() settings.Meeting { return settings.Meeting{} },
		Tuning:   func() settings.MeetingTuning { return tuning },
		ASR: func(context.Context, Source) (TrackASR, error) {
			return TrackASR{Caps: asr.Caps{File: true}, File: file, Pieces: livePieceRule}, nil
		},
	})
	return m, file
}

func calls(f *overlapFileASR) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

// TestLivePiecesLeaveTheRestToTheFinalPass: 70 s recorded without a pause
// are recognised in two 25 s pieces while the meeting records, and the
// final pass asks only for the 22 s after them, not three pieces from the
// start (TestFinalizeCutsAsDictation).
func TestLivePiecesLeaveTheRestToTheFinalPass(t *testing.T) {
	m, file := liveFixture(t, settings.MeetingTuning{})
	dir := t.TempDir()
	a := newArchive(dir)
	if err := a.Write(SourceMic, tonePCMSamples(rateSamples(70*time.Second))); err != nil {
		t.Fatal(err)
	}
	asked := make(chan int, 8)
	file.onCall = func(n int) { asked <- n }
	l := m.startLivePieces("m1", ModeRecording, a)
	if l == nil {
		t.Fatal("no pieces while recording")
	}
	for range 2 { // a third piece would need 73 s
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatalf("%d pieces while recording, want 2", calls(file))
		}
	}
	head, after := l.take(SourceMic)
	file.onCall = nil
	if len(head) != 2 || after < rateSamples(45*time.Second) {
		t.Fatalf("%d lines up to sample %d, want 2 up to 45 s or more", len(head), after)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ts, err := findTrackSpeech(ctx, m.cfg, dir, SourceMic)
	if err != nil {
		t.Fatal(err)
	}
	segs, err := finalizeTrack(ctx, m.cfg, dir, SourceMic, ts, false, head, after, nil)
	if err != nil {
		t.Fatal(err)
	}
	if final := calls(file) - 2; final != 1 || len(segs) != 3 || segs[0].Text != head[0].Text {
		t.Errorf("the final pass asked %d times for %d lines (first %q), want once, 3 lines after the pieces'", final, len(segs), segs[0].Text)
	}
}

// TestLivePiecesOff: with Work only after stop on, or without the
// Experimental rows, nothing is recognised while the meeting records.
func TestLivePiecesOff(t *testing.T) {
	m, _ := liveFixture(t, settings.MeetingTuning{AfterStop: true})
	a := newArchive(t.TempDir())
	if l := m.startLivePieces("m1", ModeRecording, a); l != nil {
		t.Error("pieces while recording with Work only after stop on")
	}
	m.cfg.Tuning = nil
	if l := m.startLivePieces("m1", ModeRecording, a); l != nil {
		t.Error("pieces while recording without the tuning rows")
	}
}

// TestFeedCorrection: the lines of pieces recognised while recording are
// corrected batch by batch as they fill one; the last batch waits for
// more lines, and the final pass's speculation skips the lines asked.
func TestFeedCorrection(t *testing.T) {
	m, _, chat := correctFixture(t)
	m.cfg.Tuning = func() settings.MeetingTuning { return settings.MeetingTuning{CorrectBatchLines: 2} }
	o := m.startCorrectOverlap("m")
	m.cfg.correctOverlap = o
	m.feedCorrection("m", []Segment{{Text: "Box one"}, {Text: "Box two"}, {Text: "Box three"}})
	m.feedCorrection("other", []Segment{{Text: "Box four"}, {Text: "Box five"}, {Text: "Box six"}})
	fixed := o.take()
	if len(fixed) != 2 || fixed["Box one"] != "Voxt one" || fixed["Box two"] != "Voxt two" {
		t.Fatalf("corrected while recording: %v, want the first full batch", fixed)
	}
	o.speculate(m.cfg, []Segment{{Text: "Box one"}, {Text: "Box two"}, {Text: "Box three"}})
	o.take()
	if n := len(chat.reqs); n != 2 {
		t.Fatalf("%d requests, want 2: the lines asked while recording are not asked again", n)
	}
	if got := o.take()["Box three"]; got != "Voxt three" {
		t.Errorf("the last line: %q", got)
	}
}
