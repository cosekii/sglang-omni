package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/deliver"
	"github.com/sgl-project/sglang-omni/Voxt/internal/session"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

// TestVoiceCardsShareOneWidthAcrossTabSwitches drives one real session
// through every feature in turn. A Tab switch changes the mode, never the
// card's width or left edge; heights remain free to follow the content.
func TestVoiceCardsShareOneWidthAcrossTabSwitches(t *testing.T) {
	for _, tc := range []struct {
		name      string
		configure func(*settings.Settings)
		want      int
	}{
		{name: "recording-width", want: 620, configure: func(s *settings.Settings) {
			s.Features.CardFrames = map[string]settings.CardFrame{recordingSizeKey: {W: 620}}
		}},
		{name: "size-step", want: 600, configure: func(s *settings.Settings) {
			s.Features.CardSizes = map[string]int{string(store.KindTranslate): 1}
		}},
		{name: "legacy-per-kind-widths", want: 500, configure: func(s *settings.Settings) {
			s.Features.CardFrames = map[string]settings.CardFrame{
				string(store.KindTranscribe): {W: 500, H: 100},
				string(store.KindTranslate):  {W: 600, H: 110},
				string(store.KindRewrite):    {W: 700, H: 120},
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, _ := newTestApp(t)
			a.updateSettings(tc.configure)
			var first struct {
				x, width int
			}
			for _, kind := range store.Kinds {
				s := session.Snapshot{ID: "shared-width", Kind: kind, Switchable: true, State: session.Recording, Partial: "A short preview"}
				snap(a, s)
				if first.width == 0 {
					first.x, first.width = a.ov.frame.X, a.ov.frame.Width
				}
				if a.ov.w != tc.want {
					t.Errorf("%s preview is %d wide, want the shared %d", kind, a.ov.w, tc.want)
				}
				for _, state := range []session.State{session.Recognizing, session.Composing, session.Done} {
					s.State = state
					s.Card = true
					s.Draft = "A result with more text than the recording preview"
					s.Result = s.Draft
					s.Delivery = deliver.ReasonCard
					snap(a, s)
					if a.ov.w != tc.want || a.ov.frame.X != first.x || a.ov.frame.Width != first.width {
						t.Errorf("%s %s: x=%d width=%d content=%d, want x=%d window width=%d content=%d",
							kind, state, a.ov.frame.X, a.ov.frame.Width, a.ov.w, first.x, first.width, tc.want)
					}
				}
			}
		})
	}
}

// TestVoiceCardOneDragPersistsForEveryKind proves the width is shared
// storage, not three views that happen to look alike: a drag made on the
// recording bar is what Translate's result and a restart read back.
func TestVoiceCardOneDragPersistsForEveryKind(t *testing.T) {
	dir := testDir(t)
	a, _, _ := newTestAppIn(t, dir)
	a.updateSettings(func(s *settings.Settings) {
		s.Features.CardFrames = map[string]settings.CardFrame{recordingSizeKey: {W: 600}}
	})
	snap(a, session.Snapshot{ID: "drag-shared", Kind: store.KindTranscribe, State: session.Recording})
	a.resizeCard(cardEdgeRight, 45, 0)
	a.endCardResize()
	if got := a.prefs.Features.CardFrames[recordingSizeKey].W; got != 645 {
		t.Fatalf("saved recording width = %d, want 645", got)
	}

	for _, kind := range store.Kinds {
		s := session.Snapshot{ID: "drag-" + string(kind), Kind: kind, State: session.Done,
			Result: strings.Repeat("A long result that must not resize the card. ", 8), Delivery: deliver.ReasonCard}
		snap(a, s)
		if a.ov.w != 645 {
			t.Errorf("%s after the drag is %d wide, want 645", kind, a.ov.w)
		}
	}

	restarted, _, _ := newTestAppIn(t, dir)
	snap(restarted, session.Snapshot{ID: "after-restart", Kind: store.KindTranslate, State: session.Recording})
	if restarted.ov.w != 645 {
		t.Errorf("Translate after restart is %d wide, want the persisted 645", restarted.ov.w)
	}
}

// TestVoiceCardSizeSettingChangesEveryKind covers the file-only size
// control as well as the old per-kind documents it migrates.
func TestVoiceCardSizeSettingChangesEveryKind(t *testing.T) {
	for step := range 4 {
		t.Run(fmt.Sprintf("size-%d", step), func(t *testing.T) {
			a, _, _ := newTestApp(t)
			a.setCardSize(string(store.KindTranscribe), step)
			for _, kind := range store.Kinds {
				if got := a.prefs.Features.CardSize(string(kind)); got != step {
					t.Errorf("%s size = %d, want the shared %d", kind, got, step)
				}
				snap(a, session.Snapshot{ID: "size-shared", Kind: kind, State: session.Recording})
				if step < 3 {
					want := []int{440, 600, 760}[step]
					if a.ov.w != want {
						t.Errorf("%s preview is %d wide, want %d", kind, a.ov.w, want)
					}
				}
			}
		})
	}
}
