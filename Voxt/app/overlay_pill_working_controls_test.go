package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/overlay/layout"
	"github.com/sgl-project/sglang-omni/Voxt/internal/session"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

// TestPillWorkingControlsFitFromThePreview keeps the centered working word,
// Use transcript and Cancel from covering one another. With controls present,
// the word is centered in the room left of them. Polishing and slow work do
// not change the recording preview's width, in either language.
func TestPillWorkingControlsFitFromThePreview(t *testing.T) {
	for _, language := range []string{"en", "zh-Hans"} {
		for _, slow := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/slow-%t", language, slow), func(t *testing.T) {
				a := previewSizeApp(t, store.KindTranscribe, previewSizes(store.KindTranscribe)[0], false)
				setGeometryLanguage(language)(t, a)
				now := time.Now()
				s := session.Snapshot{ID: "working", Kind: store.KindTranscribe, State: session.Recording, StartedAt: now, Partial: "Meet at three"}
				snap(a, s)
				drawPreview(a)
				preview := a.ov.frame

				s.State, s.CanSkip, s.StoppedAt = session.Composing, true, now
				if slow {
					s.StoppedAt = now.Add(-pillSlowAfter - time.Second)
				}
				snap(a, s)
				tt := drawPreview(a)
				if a.ov.frame.X != preview.X || a.ov.frame.Width != preview.Width {
					t.Errorf("working changed the preview from %+v to %+v", preview, a.ov.frame)
				}

				label := a.ov.projection.view.Pill.WorkingLabel
				word, wordOK := tt.Find(label)
				button, buttonOK := tt.Find(i18n.T("Use transcript"))
				if !wordOK || !buttonOK {
					t.Fatalf("word=%+v (%t), button=%+v (%t)", word, wordOK, button, buttonOK)
				}
				wordMiddle, buttonMiddle := word.Y+word.H/2, button.Y+button.H/2
				t.Logf("settled centerlines: word=%v button=%v", wordMiddle, buttonMiddle)
				if wordMiddle < buttonMiddle-1 || wordMiddle > buttonMiddle+1 {
					t.Errorf("word centerline = %v, Use transcript centerline = %v; they must align after the working state settles", wordMiddle, buttonMiddle)
				}
				availableLeft := float32(layout.Pad + layout.WorkPadX)
				availableRight := button.X - layout.WorkGap
				wantCenter := (availableLeft + availableRight) / 2
				if center := word.X + word.W/2; center < wantCenter-1 || center > wantCenter+1 {
					t.Errorf("word center = %.1f, want %.1f (center of the room left of the controls)", center, wantCenter)
				}
				if button.X < word.X+word.W {
					t.Errorf("button starts at %.1f but word ends at %.1f", button.X, word.X+word.W)
				}
				if slow {
					cancel, ok := tt.Find(i18n.T("Cancel"))
					if !ok {
						t.Fatal("slow working capsule has no Cancel")
					} else if cancel.X < button.X+button.W {
						t.Errorf("Cancel starts at %.1f but Use transcript ends at %.1f", cancel.X, button.X+button.W)
					}
				}
			})
		}
	}
}

// TestPillWorkingWordCentersWithoutButtons: with no Use transcript button,
// the word is centered in the whole capsule even when it is taller than
// WorkH. With the original preview, it stays in that preview's top row.
func TestPillWorkingWordCentersWithoutButtons(t *testing.T) {
	t.Run("whole tall capsule", func(t *testing.T) {
		a, _, _ := newTestApp(t)
		state := sessionOverlayViewState{Mode: ovWorking, Pill: sessionPillViewState{
			Kind: "translate", Title: "Translating", WorkingLabel: "Translating",
		}}
		tt := hudTester(func(c *ui.Context) {
			overlayPill(c, &state, pillLook{w: 400, h: 120}, a)
		}, 400, 120)
		frames(tt)
		r, ok := tt.Find("Translating")
		if !ok {
			t.Fatal("no working word")
		}
		if middle := r.Y + r.H/2; middle < 59 || middle > 61 {
			t.Errorf("word centerline = %v, want the 120-point capsule center 60", middle)
		}
	})
	t.Run("original preview top row", func(t *testing.T) {
		a, _, _ := newTestApp(t)
		state := sessionOverlayViewState{SessionID: "preview", Pill: sessionPillViewState{
			Kind: "translate", Title: "Translating", WorkingLabel: "Translating",
		}}
		var scroll linesScroll
		tt := hudTester(func(c *ui.Context) {
			pillWorkingLines(c, &state, "original preview", pillLook{lines: true, w: 400, scroll: &scroll}, a)
		}, 400, 140)
		frames(tt)
		r, ok := tt.Find("Translating")
		if !ok {
			t.Fatal("no working word")
		}
		if r.Y > 30 {
			t.Errorf("word at y=%v, want the preview's top row", r.Y)
		}
	})
}

// TestPillWorkingStaysWhenCancelShows: once the work is slow × appears in room that
// was kept for it, so the word and Use transcript stay where they were.
func TestPillWorkingStaysWhenCancelShows(t *testing.T) {
	for _, kind := range []store.Kind{store.KindTranscribe, store.KindTranslate} {
		for _, size := range previewSizes(kind) {
			t.Run(fmt.Sprintf("%s/%s", kind, size.name), func(t *testing.T) {
				a := previewSizeApp(t, kind, size, false)
				now := time.Now()
				s := session.Snapshot{ID: "working", Kind: kind, State: session.Recording, StartedAt: now, Partial: "Meet at three"}
				snap(a, s)
				drawPreview(a)
				at := func(stopped time.Time) (word, button float32, cancel bool) {
					s.State, s.CanSkip, s.StoppedAt = session.Composing, kind == store.KindTranscribe, stopped
					snap(a, s)
					tt := drawPreview(a)
					w, ok := tt.Find(a.ov.projection.view.Pill.WorkingLabel)
					if !ok {
						t.Fatal("no working word")
					}
					b, ok := tt.Find(i18n.T("Use transcript"))
					if ok != s.CanSkip {
						t.Fatalf("Use transcript shows: %t", ok)
					}
					_, cancel = tt.Find(i18n.T("Cancel"))
					return w.X, b.X, cancel
				}
				word, button, cancel := at(now)
				slowWord, slowButton, slowCancel := at(now.Add(-pillSlowAfter - time.Second))
				if cancel || !slowCancel {
					t.Fatalf("Cancel shows: %t, then %t", cancel, slowCancel)
				}
				if word != slowWord || button != slowButton {
					t.Errorf("the word moves from %.1f to %.1f, Use transcript from %.1f to %.1f", word, slowWord, button, slowButton)
				}
			})
		}
	}
}
