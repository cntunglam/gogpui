//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// Button is a push button.
type Button struct {
	*control
	icon string
}

// NewButton returns a button with a label.
func NewButton(label string, w *gpui.Window, cx *gpui.App) gpui.Entity[Button] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[Button]) Button {
		view := initFrame("NSButton")
		const rounded = 1
		view.Send(objcrt.Sel("setBezelStyle:"), uint(rounded))
		b := Button{control: attach(&control{part{margin: ring, radius: corner}}, view, w, cx)}
		b.Label(label)
		return b
	})
}

// OnClick sets a function that is called when the user presses the button.
func (b *Button) OnClick(f func(w *gpui.Window, cx *gpui.App)) *Button {
	c := b.control
	c.act = nil
	if f != nil {
		c.act = func() { f(c.window, c.cx) }
	}
	return b
}

// Label changes the text of the button.
func (b *Button) Label(s string) *Button {
	if b.string("title") == s {
		return b
	}
	b.change(func(v objc.ID) { v.Send(objcrt.Sel("setTitle:"), objcrt.NSString(s)) })
	return b
}

// Icon shows a picture from Apple's SF Symbols, by its name, beside the label. An
// empty or unknown name shows none.
func (b *Button) Icon(symbol string) *Button {
	if b.icon == symbol {
		return b
	}
	b.icon = symbol
	b.change(func(v objc.ID) {
		const leading = 7
		v.Send(objcrt.Sel("setImage:"), image(symbol))
		v.Send(objcrt.Sel("setImagePosition:"), uint(leading))
	})
	return b
}

// Default makes Return press the button, which gets the accent color. An element, a
// text field, or a key binding that uses Return takes precedence, and nothing happens
// while another element covers the button.
func (b *Button) Default(on bool) *Button {
	key := ""
	if on {
		key = "\r"
	}
	if b.string("keyEquivalent") == key {
		return b
	}
	b.change(func(v objc.ID) { v.Send(objcrt.Sel("setKeyEquivalent:"), objcrt.NSString(key)) })
	return b
}

// Disabled makes the button gray and ignores the user.
func (b *Button) Disabled(on bool) *Button { b.enable(!on); return b }

// On sets the color of the surface that the button stands on.
func (b *Button) On(c gpui.Color) *Button { b.on(c); return b }

// Render implements gpui.View.
func (b *Button) Render(*gpui.Window, *gpui.Context[Button]) gpui.Element { return b.element() }
