package main

// The session window as a card (card.go): the answer card, or the recording
// bar with its live text in lines.

import (
	"github.com/egoist/mygo"
	"github.com/sgl-project/sglang-omni/Voxt/internal/overlay/layout"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

// recordingSizeKey is the one voice-card width in Features.CardFrames and
// Features.CardSizes. All three features and the recording/working states use it.
const recordingSizeKey = settings.CardWidthKey

// isVoiceCardSizeKey limits the shared voice width to the recording and the
// three features. Meeting and task cards keep their own saved frames.
func isVoiceCardSizeKey(key string) bool {
	switch key {
	case recordingSizeKey, string(store.KindTranscribe), string(store.KindTranslate), string(store.KindRewrite):
		return true
	}
	return false
}

type answerCardWindow struct{ *app }

func (c answerCardWindow) resizing() *cardResize { return &c.ov.resize }
func (c answerCardWindow) face() (mygo.Rectangle, int, int) {
	return c.ov.frame, c.ov.w, c.ov.h
}
func (c answerCardWindow) minFace() (int, int) {
	if c.sizeKey() == recordingSizeKey {
		return layout.LinesMinW, linesMinH
	}
	return layout.AnswerW, layout.CardChrome + cardResizeBodyMin
}
func (c answerCardWindow) sizeKey() string {
	if mode := c.ov.projection.view.Mode; mode == ovRecording || mode == ovWorking {
		return recordingSizeKey
	}
	if card := c.ov.projection.view.Card; card != nil {
		return card.Kind
	}
	return ""
}
func (c answerCardWindow) placed(window mygo.Rectangle) {
	c.keepVoicePlace(window, c.ov.area, !c.voiceOpensDown(c.ov.area), false)
}
func (c answerCardWindow) sync() { c.overlaySync() }

// cardFrame is the size the user gave kind's card: the shared width, and
// kind's own height. The width being dragged wins while its edge is held.
func (a *app) cardFrame(kind string) settings.CardFrame {
	mode := a.overlayModeNow()
	voiceResizing := a.ov.resize.key == recordingSizeKey && (mode == ovRecording || mode == ovWorking)
	if a.ov.resize.edges != 0 && (a.ov.resize.key == kind || voiceResizing) {
		return a.ov.resize.frame
	}
	frame := a.prefs.Features.CardFrames[kind]
	frame.W = a.prefs.Features.CardFrames[recordingSizeKey].W
	return frame
}

func (a *app) resizeCard(edges uint8, dx, dy float32) {
	a.resizeCardBy(answerCardWindow{a}, edges, dx, dy)
}

func (a *app) endCardResize() { a.endCardResizeOf(answerCardWindow{a}) }

// Keep the controls at the same screen coordinates when the session row
// switches between Rewrite and Tasks. A lone voice draft stays compact.
func (a *app) sharedSessionFace() bool {
	return a.prefs.Features.SessionsOn && a.prefs.Features.TasksOn && (a.box.open || a.answer.open || len(a.panel.ids) > 0 || len(a.slots) > 1)
}

func (a *app) sessionHeight(area mygo.Rectangle) int {
	h := a.prefs.Features.CardFrames["task"].H
	if h == 0 {
		h = boxFaceH
	}
	_, least := (taskCardWindow{a}).minFace()
	least = max(least, 360)
	for _, item := range a.panelTasks() {
		if len(item.snap.Asks) > 0 {
			ask := item.snap.Asks[0]
			if ask.Mail != nil || ask.Step.Tool == "send_mail" || ask.Step.Tool == "send_email" {
				least = max(least, 540)
			}
		}
	}
	_, h = layout.FitFace(0, h, 0, least, area, a.prefs.Overlay.Margin)
	return h
}

// Keep one width for the cards joined by the session row.
func (a *app) sessionWidth(area mygo.Rectangle) int {
	f := a.prefs.Features
	w := f.CardFrames[recordingSizeKey].W
	if w == 0 {
		w = layout.CardSizes[f.CardSize(recordingSizeKey)].Width(area, a.prefs.Overlay.Margin)
	}
	// Older task widths can be narrower than the answer card.
	return min(max(w, layout.AnswerW), layout.CardFillW(area, a.prefs.Overlay.Margin))
}

// A saved minimum is a resize limit, not permission to clip the face
// when moving to a smaller display. Shadows may extend past the edge.
func fitSessionFace(w, h int, area mygo.Rectangle) (int, int) {
	if area.Width > 0 && area.Height > 0 {
		return min(w, area.Width), min(h, area.Height)
	}
	return w, h
}

// New result cards inherit the session width. The shared size belongs to
// every feature, so no feature keeps a different session width.
func (a *app) inheritSessionWidth(input *sessionCardProjectionInput, _ string) {
	if len(input.Sessions) > 0 && input.Frame.W == 0 {
		input.Frame.W = a.sessionWidth(a.ov.area)
	}
}
