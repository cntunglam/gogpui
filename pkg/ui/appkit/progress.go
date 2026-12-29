//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// ProgressIndicator shows that something is going on, or how much of it is done. It
// takes no input.
type ProgressIndicator struct {
	*control
	value float32 // from 0 to 1, or one of these
}

const (
	running float32 = -1 - iota
	stopped
)

// ProgressStyle is the shape of a ProgressIndicator.
type ProgressStyle uint8

const (
	Bar     ProgressStyle = iota // fills the width of its parent
	Spinner                      // a small wheel
)

// NewProgressIndicator returns an indicator that moves without a value.
func NewProgressIndicator(style ProgressStyle, w *gpui.Window, cx *gpui.App) gpui.Entity[ProgressIndicator] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[ProgressIndicator]) ProgressIndicator {
		view := initFrame("NSProgressIndicator")
		view.Send(objcrt.Sel("setMaxValue:"), float64(1))
		if style == Spinner {
			const small = 1
			view.Send(objcrt.Sel("setControlSize:"), uint(small))
			view.Send(objcrt.Sel("setStyle:"), uint(1))
			view.Send(objcrt.Sel("setDisplayedWhenStopped:"), false)
		}
		view.Send(objcrt.Sel("startAnimation:"), objc.ID(0))
		return ProgressIndicator{attach(&control{part{display: true}}, view, w, cx), running}
	})
}

// Value shows how much is done, from 0 to 1.
func (p *ProgressIndicator) Value(done float32) *ProgressIndicator {
	done = min(max(done, 0), 1)
	if done != done || p.value == done {
		return p
	}
	p.value = done
	p.change(func(v objc.ID) {
		v.Send(objcrt.Sel("setIndeterminate:"), false)
		v.Send(objcrt.Sel("setDoubleValue:"), float64(done))
	})
	return p
}

// Running starts or stops the movement of an indicator without a value. A spinner
// that is stopped is not visible.
func (p *ProgressIndicator) Running(on bool) *ProgressIndicator {
	state := stopped
	if on {
		state = running
	}
	if p.value == state {
		return p
	}
	p.value = state
	p.change(func(v objc.ID) {
		v.Send(objcrt.Sel("setIndeterminate:"), true)
		if on {
			v.Send(objcrt.Sel("startAnimation:"), objc.ID(0))
		} else {
			v.Send(objcrt.Sel("stopAnimation:"), objc.ID(0))
		}
	})
	return p
}

// On sets the color of the surface that the indicator stands on.
func (p *ProgressIndicator) On(c gpui.Color) *ProgressIndicator { p.on(c); return p }

// Render implements gpui.View.
func (p *ProgressIndicator) Render(*gpui.Window, *gpui.Context[ProgressIndicator]) gpui.Element {
	return p.element()
}
