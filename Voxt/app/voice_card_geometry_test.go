package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sgl-project/sglang-omni/Voxt/internal/deliver"
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/overlay/layout"
	"github.com/sgl-project/sglang-omni/Voxt/internal/session"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

// TestNarrowResultFooterIsInsideOnTheFirstFrame covers the rendered footer at
// the natural compact width in both locales. More is the last footer button
// and must never cross the card's content edge.
func TestNarrowResultFooterIsInsideOnTheFirstFrame(t *testing.T) {
	for _, kind := range store.Kinds {
		for _, lang := range []string{"en", "zh-Hans"} {
			t.Run(fmt.Sprintf("%s/%s", kind, lang), func(t *testing.T) {
				a := previewSizeApp(t, kind, previewSize{name: "no-size"}, false)
				setGeometryLanguage(lang)(t, a)
				s := session.Snapshot{ID: "narrow-first", Kind: kind, State: session.Recording,
					Partial: "A short transcript."}
				if kind == store.KindTranslate {
					s.TargetLanguage = "zh-Hant"
				}
				snap(a, s)
				s.State = session.Done
				s.Card = true
				s.Result = "A result."
				s.Delivery = deliver.ReasonCard
				snap(a, s)
				if a.ov.mode != ovAnswer {
					t.Fatalf("result mode = %v", a.ov.mode)
				}
				tt := hudTester(a.overlayView, a.ov.w+2*layout.Pad, a.ov.h+2*layout.Pad)
				frames(tt)
				r, ok := tt.Find(i18n.T("More"))
				if !ok {
					t.Fatalf("no More control in %q", firstTexts(tt))
				}
				right := float32(layout.Pad + a.ov.w - layout.CardPadX)
				t.Logf("card width %d, More %+v, content right %v", a.ov.w, r, right)
				if r.X+r.W > right+0.5 {
					t.Errorf("More crosses the content edge on the first result frame")
				}
			})
		}
	}
}

// TestReplaceResultReservesReturnKeyFromPreview covers the other source of a
// late width change: the Replace footer's visible Return key. The preview and
// the finished result must reserve exactly the same footer width.
func TestReplaceResultReservesReturnKeyFromPreview(t *testing.T) {
	for _, lang := range []string{"en", "zh-Hans"} {
		t.Run(lang, func(t *testing.T) {
			a := previewSizeApp(t, store.KindTranslate, previewSize{name: "dragged", drag: 330}, false)
			setGeometryLanguage(lang)(t, a)
			s := session.Snapshot{ID: "replace-key-width", Kind: store.KindTranslate, State: session.Recording,
				Partial: "A short transcript.", Replace: true, TargetLanguage: "zh-Hant"}
			snap(a, s)
			preview := a.ov.w
			s.State = session.Done
			s.Card = true
			s.Result = "A result."
			s.Delivery = deliver.ReasonReplace
			snap(a, s)
			if a.ov.w != preview {
				t.Errorf("result width = %d, preview = %d; the Return key must be reserved from the first frame", a.ov.w, preview)
			}
		})
	}
}

// TestSelectedTranslatePreviewReservesReplace covers a selection that becomes
// a Replace result only when the recording finishes. The recording preview
// must reserve the Replace label and its Return key from the first frame.
func TestSelectedTranslatePreviewReservesReplace(t *testing.T) {
	for _, lang := range []string{"en", "zh-Hans"} {
		t.Run(lang, func(t *testing.T) {
			a := previewSizeApp(t, store.KindTranslate, previewSize{name: "no-size"}, false)
			setGeometryLanguage(lang)(t, a)
			s := session.Snapshot{ID: "selected-replace", Kind: store.KindTranslate, State: session.Recording,
				Partial: "A short transcript.", TargetLanguage: "zh-Hant"}
			snap(a, s)
			preview := a.ov.w
			// The selection is read while the same recording is still live.
			s.Selected = true
			snap(a, s)
			if a.ov.w != preview {
				t.Errorf("selection arrival changed preview width from %d to %d", preview, a.ov.w)
			}
			s.State = session.Done
			s.Card = true
			s.Result = "A result."
			s.Delivery = deliver.ReasonReplace
			s.Replace = true
			snap(a, s)
			if a.ov.w != preview {
				t.Errorf("result width = %d, preview = %d; the selected Translate preview must reserve Replace", a.ov.w, preview)
			}
		})
	}
}

// TestOverlayDoesNotRevealOnTheFirstDraw reproduces A1 and A3 at the seam the
// real failures crossed. Native opacity is the only honest off-screen signal:
// revealing from the draw callback shows a window before its text measurements
// have settled, so its first visible width or height can change. The bounded
// reveal timer remains the only reveal path; this test fails when that early
// callback is restored. The real-App evidence checks visible frames and alpha.
func TestOverlayDoesNotRevealOnTheFirstDraw(t *testing.T) {
	for _, kind := range store.Kinds {
		for _, result := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/result-%t", kind, result), func(t *testing.T) {
				a := previewSizeApp(t, kind, previewSize{name: "no-size"}, false)
				s := session.Snapshot{ID: "settled-reveal", Kind: kind, State: session.Recording}
				if result {
					s.State = session.Done
					s.Card = true
					s.Result = "A result with enough text to wrap over several lines."
					s.Delivery = deliver.ReasonCard
				}
				snap(a, s)
				a.ov.reveal = true
				revealed := false
				tt := hudTester(func(c *ui.Context) {
					sessionOverlayView(c, &a.ov.projection.view, a.currentSessionOverlayLayout(), a,
						sessionOverlayLocal{Overlay: &a.ov.ui, Card: &a.answer.ui}, sessionOverlayAnimation{},
						a.postSessionOverlayMeasurements, func() { revealed = true })
				}, a.ov.frame.Width, a.ov.frame.Height)
				frames(tt)
				if revealed {
					t.Fatal("the first draw revealed the overlay before the bounded settling delay")
				}
			})
		}
	}
}
