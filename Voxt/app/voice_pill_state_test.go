package main

import (
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/overlay/layout"
	"github.com/sgl-project/sglang-omni/Voxt/internal/session"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

// TestTabHintShowsWheneverSwitchingIsAvailable: the Tab hint is a lasting
// affordance, not a lesson that ends. It shows for every switchable
// recording, however many recordings and switches came before, and goes
// only while switching is unavailable.
func TestTabHintShowsWheneverSwitchingIsAvailable(t *testing.T) {
	dir := testDir(t)
	a, _, _ := newTestAppIn(t, dir)
	rec := func(id string, kind store.Kind) session.Snapshot {
		return session.Snapshot{ID: id, Kind: kind, State: session.Recording, Switchable: true}
	}
	for i := range 8 {
		for _, kind := range store.Kinds {
			input := sessionOverlayProjectionInput{Snapshot: rec("r"+strconv.Itoa(i), kind)}
			a.pillExtras(&input)
			if !input.TabHint {
				t.Fatalf("recording %d, %s: no hint", i+1, kind)
			}
		}
	}

	// A fresh app over the same data directory is a restart: nothing about
	// the hint depends on a run's memory.
	restarted, _, _ := newTestAppIn(t, dir)
	input := sessionOverlayProjectionInput{Snapshot: rec("after-restart", store.KindTranslate)}
	restarted.pillExtras(&input)
	if !input.TabHint {
		t.Fatal("the hint did not survive a restart")
	}

	unavailable := rec("off", store.KindTranscribe)
	unavailable.Switchable = false
	input = sessionOverlayProjectionInput{Snapshot: unavailable}
	restarted.pillExtras(&input)
	if input.TabHint {
		t.Fatal("a recording that cannot switch still shows the hint")
	}
	unavailable = rec("working", store.KindTranscribe)
	unavailable.State = session.Recognizing
	input = sessionOverlayProjectionInput{Snapshot: unavailable}
	restarted.pillExtras(&input)
	if input.TabHint {
		t.Fatal("a recording that is no longer recording shows the hint")
	}
}

// TestTabHintFitsTheNarrowPill: the hint is always shown when switching is
// available, so the row makes room for it instead of dropping it. The hint
// itself stays whole and inside the narrowest recording bar.
func TestTabHintFitsTheNarrowPill(t *testing.T) {
	a, _, _ := newTestApp(t)
	state := sessionOverlayViewState{Mode: ovRecording, Pill: sessionPillViewState{
		Title:    i18n.T("Translate"),
		Quote:    "A selection whose text is long enough to squeeze the recording row",
		LangText: "→ English",
		TabHint:  i18n.T("Tab to switch mode"),
	}}
	width := pillRowMax + 2*layout.PillPadX
	tt := hudTester(func(c *ui.Context) {
		overlayPill(c, &state, pillLook{w: width}, a)
	}, width, layout.LiveH)
	tt.Frame()
	r, ok := tt.Find(i18n.T("Tab to switch mode"))
	if !ok {
		t.Fatal("the narrow pill dropped the Tab hint")
	}
	if r.X < 0 || r.X+r.W > float32(width) {
		t.Fatalf("the Tab hint is clipped: %+v in a %d-wide pill", r, width)
	}
	row, parts, _ := pillRowFit(&state.Pill, 0, func(key ovSized) (float32, bool) {
		return guessWidth(key), true
	})
	if !parts.hint {
		t.Fatal("pillRowFit does not reserve room for the hint")
	}
	if row > pillRowMax {
		t.Fatalf("row = %d, want at most %d", row, pillRowMax)
	}
}
