package meeting

// A meeting is a long dictation (behavior.md 5.31c): while it records,
// each track is recognised piece by piece as dictation recognises a long
// recording (nextPiece, the rule omni's findCut follows), with the final
// pass's own request, so the final pass is left only the audio after the
// last piece. Each piece's lines go to the correction as they land.

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
	"github.com/sgl-project/sglang-omni/Voxt/internal/vad"
)

// livePiecesEvery is how often a track's new audio is looked at.
var livePiecesEvery = 2 * time.Second

// livePieces is a recording meeting's tracks recognised so far.
type livePieces struct {
	meeting string
	cancel  context.CancelFunc
	once    sync.Once
	stop    chan struct{}
	wg      sync.WaitGroup
	mu      sync.Mutex
	tracks  map[Source]*pieceTrack
	all     bool // every track is recognised in pieces: the meeting can be summarised while it records

	sumMu       sync.Mutex
	windows     []summaryWindow
	summarising bool
}

// pieceTrack is one track's lines recognised so far and the sample its
// next piece starts at.
type pieceTrack struct {
	segs []Segment
	done int
}

// startLivePieces starts recognising the tracks of the meeting id while
// it records, the ones whose model cuts pieces (TrackASR.Pieces); the
// system track of a diarised meeting waits for MTD at the end, and nil
// means no track qualifies or the meeting works only after it stops.
func (m *Manager) startLivePieces(id string, mode Mode, archive *Archive) *livePieces {
	if !m.cfg.whileRecording() || m.cfg.ASR == nil || archive == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	l := &livePieces{meeting: id, cancel: cancel, stop: make(chan struct{}), tracks: map[Source]*pieceTrack{}}
	var starts []func()
	for _, src := range mode.Sources() {
		if src == SourceSystem && mode.Diarize() && m.cfg.Diarizer != nil {
			continue
		}
		ta, err := m.cfg.ASR(ctx, src)
		if err != nil || ta.File == nil || ta.Pieces.Max <= 0 {
			continue
		}
		p := DefaultChunkParams()
		if ta.Caps.MaxDuration > 0 {
			p.CapMaxDur = ta.Caps.MaxDuration
		}
		pc, ok := pieceRule(ta.Pieces, p)
		if !ok {
			continue
		}
		vadModel := ta.VADModel
		if vadModel == nil {
			vadModel = m.cfg.VAD
		}
		file, req := finalRequest(ta, asr.SampleRate)
		tr := &pieceTrack{}
		l.tracks[src] = tr
		starts = append(starts, func() { m.recognisePieces(ctx, l, tr, src, archive, vadModel, file, req, pc, p) })
	}
	if len(l.tracks) == 0 {
		cancel()
		return nil
	}
	l.all = len(l.tracks) == len(mode.Sources())
	for _, start := range starts {
		l.wg.Go(start)
	}
	return l
}

// armWhileRecording starts the work a dictation does while it records:
// the pieces, and their correction when the summary follows the meeting
// on its own; nothing once the meeting has ended meanwhile.
func (m *Manager) armWhileRecording(id string, mode Mode, archive *Archive) {
	l := m.startLivePieces(id, mode, archive)
	if l == nil {
		return
	}
	var o *correctionOverlap
	if !m.cfg.Settings().NoAutoSummary {
		o = m.startCorrectOverlap(id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.id != id || (m.state != StateRecording && m.state != StatePaused) {
		l.discard()
		if o != nil {
			o.cancel()
		}
		return
	}
	m.cfg.livePieces, m.cfg.correctOverlap = l, o
}

// dropWhileRecordingLocked stops the pieces and their correction of a
// meeting thrown away. m.mu is held.
func (m *Manager) dropWhileRecordingLocked() {
	m.cfg.livePieces.discard()
	m.cfg.livePieces = nil
	if o := m.cfg.correctOverlap; o != nil && o.cancel != nil {
		o.cancel()
	}
	m.cfg.correctOverlap = nil
}

// dropLivePieces stops and clears the pieces once the final pass has
// taken what they recognised (or failed).
func (m *Manager) dropLivePieces() {
	m.mu.Lock()
	l := m.cfg.livePieces
	m.cfg.livePieces = nil
	m.mu.Unlock()
	l.discard()
}

// recognisePieces recognises src's pieces as its audio arrives, until
// the meeting stops (take) or is discarded.
func (m *Manager) recognisePieces(ctx context.Context, l *livePieces, tr *pieceTrack, src Source, archive *Archive, vadModel vad.Model, file asr.FileTranscriber, req asr.FileRequest, pc asr.Pieces, p ChunkParams) {
	tick := time.NewTicker(livePiecesEvery)
	defer tick.Stop()
	var speech []vad.Segment
	var pend []byte // the track from sample base on
	base, read, cur := 0, 0, 0
	prevText := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-l.stop:
			return
		case <-tick.C:
		}
		pcm, end, err := archive.Read(src, int64(read))
		if err != nil || len(pcm) == 0 {
			continue
		}
		found, err := speechRegions(ctx, pcm, asr.SampleRate, vadModel)
		if err != nil {
			continue
		}
		for _, s := range found {
			s.Start, s.End = s.Start+read, s.End+read
			if n := len(speech); n > 0 && s.Start <= speech[n-1].End {
				speech[n-1].End = max(speech[n-1].End, s.End)
				continue
			}
			speech = append(speech, s)
		}
		pend, read = append(pend, pcm...), int(end)
		for {
			i := 0
			for i < len(speech) && speech[i].End <= cur {
				i++
			}
			if i == len(speech) {
				break
			}
			cur = max(cur, speech[i].Start)
			cut, hard, ok := nextPiece(speech[i:], cur, read, pc, p, false)
			if !ok {
				break
			}
			ch := clampChunk(cur, cut, read, p)
			ch.Start, ch.End = max(ch.Start, base)-base, ch.End-base
			segs, err := transcribeChunks(ctx, src, file, req, asr.SampleRate, pend, []Chunk{ch}, nil)
			if err != nil {
				if m.cfg.Log != nil && ctx.Err() == nil {
					m.cfg.Log(fmt.Sprintf("meeting piece of %s: %v; left to the final pass", src, err))
				}
				break // asked again at the next look, or by the final pass
			}
			offset := time.Duration(base) * time.Second / asr.SampleRate
			for k := range segs {
				segs[k].Start += offset
				segs[k].End += offset
				if k == 0 && prevText != "" {
					segs[k].Text = DedupeOverlapText(prevText, segs[k].Text)
				}
			}
			if cur = cut; hard {
				cur -= p.overlapSamples()
				if len(segs) > 0 {
					prevText = segs[len(segs)-1].Text
				}
			} else {
				prevText = ""
			}
			l.mu.Lock()
			tr.segs = append(tr.segs, segs...)
			tr.done = cur
			l.mu.Unlock()
			if m.cfg.Log != nil {
				m.cfg.Log(fmt.Sprintf("meeting piece of %s: %v to %v, %d lines", src, offset+time.Duration(ch.Start)*time.Second/asr.SampleRate,
					offset+time.Duration(ch.End)*time.Second/asr.SampleRate, len(segs)))
			}
			m.feedCorrection(l.meeting, segs)
			if keep := max(cur-p.padSamples(), base); keep > base {
				pend, base = pend[2*(keep-base):], keep
			}
		}
		m.summariseSettled(ctx, l)
	}
}

// take stops recognising (the piece in hand still lands) and returns
// src's lines so far and the sample the final pass starts at; nil for a
// track recognised only at the end.
func (l *livePieces) take(src Source) ([]Segment, int) {
	if l == nil {
		return nil, 0
	}
	l.once.Do(func() { close(l.stop) })
	l.wg.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	tr := l.tracks[src]
	if tr == nil {
		return nil, 0
	}
	return append([]Segment(nil), tr.segs...), tr.done
}

// discard stops recognising at once: the meeting was thrown away.
func (l *livePieces) discard() {
	if l != nil {
		l.cancel()
		l.once.Do(func() { close(l.stop) })
	}
}

// finalRequest is the file request a track's final pass sends, and the
// transcriber that writes Chinese in the track's script.
func finalRequest(ta TrackASR, rate int) (asr.FileTranscriber, asr.FileRequest) {
	return scriptedFile{ta.File, ta.Script}, asr.FileRequest{SampleRate: rate, Lang: ta.Lang, Prompt: ta.Prompt, Hints: ta.Hints, Format: "pcm"}
}
