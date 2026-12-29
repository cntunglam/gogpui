//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// Switch is on or off.
type Switch struct{ *control }

// NewSwitch returns a switch that is off.
func NewSwitch(w *gpui.Window, cx *gpui.App) gpui.Entity[Switch] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[Switch]) Switch {
		view := initFrame("NSSwitch")
		view.Send(objcrt.Sel("setClipsToBounds:"), true) // its shadow reaches farther than the margin
		return Switch{attach(&control{part{margin: ring}}, view, w, cx)}
	})
}

// Value reports whether the switch is on.
func (s *Switch) Value() bool { return s.number("state") != 0 }

// SetValue turns the switch on or off. It does not call the OnChange handler.
func (s *Switch) SetValue(on bool) *Switch {
	if s.Value() == on {
		return s
	}
	state := 0
	if on {
		state = 1
	}
	s.change(func(v objc.ID) { v.Send(objcrt.Sel("setState:"), state) })
	return s
}

// OnChange sets a function that is called after the user turned the switch.
func (s *Switch) OnChange(f func(on bool, w *gpui.Window, cx *gpui.App)) *Switch {
	c := s.control
	c.act = nil
	if f != nil {
		c.act = func() { f(c.number("state") != 0, c.window, c.cx) }
	}
	return s
}

// Disabled makes the switch pale and ignores the user.
func (s *Switch) Disabled(on bool) *Switch { s.enable(!on); return s }

// On sets the color of the surface that the switch stands on.
func (s *Switch) On(c gpui.Color) *Switch { s.on(c); return s }

// Render implements gpui.View.
func (s *Switch) Render(*gpui.Window, *gpui.Context[Switch]) gpui.Element { return s.element() }
