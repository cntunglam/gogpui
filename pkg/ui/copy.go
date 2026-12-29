package ui

import (
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
)

const (
	copyIcon  = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><g fill="none" stroke="black" stroke-width="1.3" stroke-linejoin="round"><rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V4A1.5 1.5 0 0 0 9 2.5H4A1.5 1.5 0 0 0 2.5 4V9A1.5 1.5 0 0 0 4 10.5H5.5"/></g></svg>`
	checkMark = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><path d="M3.5 8.5L6.5 11.5L12.5 4.5" fill="none" stroke="black" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`

	copiedTime = 1500 * time.Millisecond // for which the check mark shows
)

var (
	copySVG, checkSVG = []byte(copyIcon), []byte(checkMark)

	appear = gpui.Animation{Duration: 200 * time.Millisecond, Easing: gpui.EaseOutQuint}
)

func appearing(progress float32) gpui.Transformation {
	size := 0.5 + progress/2
	return gpui.Transform().Scale(size, size).Opacity(progress)
}

// CopyButton returns an icon button that copies what text returns when it is clicked,
// and shows a check mark for a moment. It does nothing when there is no text.
//
//	ui.CopyButton("copy", "Copy the message", func() string { return message })
func CopyButton(id, label string, text func() string) *ButtonElement {
	b := IconButton(id, copySVG, label)
	b.copies = text
	return b
}

// copyState belongs to the ID of a button that copies.
type copyState struct {
	text   func() string
	then   func(*gpui.Window, *gpui.App)
	times  int    // of copying, which makes every check mark a new one
	cancel func() // hides the check mark; nil if it does not show
	click  func(*gpui.Window, *gpui.App)
}

func (s *copyState) copy(w *gpui.Window, cx *gpui.App) {
	text := s.text()
	if text == "" {
		return
	}
	cx.WriteClipboard(text)
	s.Dropped(w, cx)
	s.times++
	s.cancel = w.After(copiedTime, func(w *gpui.Window, _ *gpui.App) {
		s.cancel = nil
		w.Refresh()
	})
	w.Refresh()
	if s.then != nil {
		s.then(w, cx)
	}
}

// Dropped stops the timer of a button that is gone.
func (s *copyState) Dropped(*gpui.Window, *gpui.App) {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

// prepareCopy gives a button that copies its function and its look, and returns the
// number of the check mark, or 0 if none shows.
func (b *ButtonElement) prepareCopy(w *gpui.Window) int {
	s := gpui.ElementState(w, gpui.ElementID{Name: b.id}, func() copyState { return copyState{} })
	if s.click == nil {
		s.click = s.copy
	}
	s.text, s.then = b.copies, b.onClick
	b.onClick = s.click
	if s.cancel == nil {
		return 0
	}
	b.icon, b.label = checkSVG, "Copied"
	if b.tip != "" {
		b.tip = b.label
	}
	return s.times
}
