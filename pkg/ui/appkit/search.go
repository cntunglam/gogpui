//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// SearchField is a field for a search text. It fills the width of its parent.
type SearchField struct {
	*control
	text *string // that the OnChange handler or the application knows
}

// NewSearchField returns an empty search field.
func NewSearchField(w *gpui.Window, cx *gpui.App) gpui.Entity[SearchField] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[SearchField]) SearchField {
		view := searchField(initFrame("NSSearchField"))
		radius := float32(0)
		if objc.GetClass(glassClass) == 0 { // before macOS 26
			radius = corner
		}
		return SearchField{attach(&control{part{margin: ring, typing: true, radius: radius}}, view, w, cx), new(string)}
	})
}

// searchField makes a field report what the user types.
func searchField(view objc.ID) objc.ID {
	view.Send(objcrt.Sel("setSendsSearchStringImmediately:"), true)
	view.Send(objcrt.Sel("setDelegate:"), target())
	return view
}

// Value returns the text, including unfinished text of an input method.
func (s *SearchField) Value() string { return s.string("stringValue") }

// SetValue replaces the text. It does not call the OnChange handler.
func (s *SearchField) SetValue(text string) *SearchField {
	if s.Value() == text {
		return s
	}
	*s.text = text
	s.change(func(v objc.ID) { v.Send(objcrt.Sel("setStringValue:"), objcrt.NSString(text)) })
	return s
}

// Placeholder sets a text that is shown while the field is empty.
func (s *SearchField) Placeholder(text string) *SearchField {
	if s.string("placeholderString") == text {
		return s
	}
	s.change(func(v objc.ID) { v.Send(objcrt.Sel("setPlaceholderString:"), objcrt.NSString(text)) })
	return s
}

// OnChange sets a function that is called with the text after the user changed it.
func (s *SearchField) OnChange(f func(text string, w *gpui.Window, cx *gpui.App)) *SearchField {
	s.act = s.control.changes(s.text, f)
	return s
}

// changes returns a function that calls f when the text is another one. AppKit
// reports some changes twice.
func (c *part) changes(last *string, f func(text string, w *gpui.Window, cx *gpui.App)) func() {
	if f == nil {
		return nil
	}
	return func() {
		if s := c.string("stringValue"); s != *last {
			*last = s
			f(s, c.window, c.cx)
		}
	}
}

// OnSubmit sets a function that is called with the text when the user presses Enter.
func (s *SearchField) OnSubmit(f func(text string, w *gpui.Window, cx *gpui.App)) *SearchField {
	c := s.control
	c.submit = nil
	if f != nil {
		c.submit = func() { f(c.string("stringValue"), c.window, c.cx) }
	}
	return s
}

// Disabled makes the field pale and ignores the user.
func (s *SearchField) Disabled(on bool) *SearchField { s.enable(!on); return s }

// On sets the color of the surface that the field stands on.
func (s *SearchField) On(c gpui.Color) *SearchField { s.on(c); return s }

// Render implements gpui.View.
func (s *SearchField) Render(*gpui.Window, *gpui.Context[SearchField]) gpui.Element {
	return s.element()
}
