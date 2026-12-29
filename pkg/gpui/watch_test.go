package gpui_test

import (
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// painter is an element that only calls a function in Paint.
type painter func(w *Window)

func (painter) RequestLayout(w *Window, _ *App) layout.LayoutID {
	return w.Layout(new(layout.Style), nil)
}
func (painter) Prepaint(*Window, *App, scene.Bounds)      {}
func (p painter) Paint(w *Window, _ *App, _ scene.Bounds) { p(w) }

type watched struct {
	handles [3]FocusHandle
	hidden  int // or -1
	log     []string
	told    func(name string)
}

func (v *watched) Render(*Window, *Context[watched]) Element {
	d := Div()
	for i, h := range v.handles {
		if i == v.hidden {
			continue
		}
		name := string(rune('a' + i))
		d.Child(Div().TrackFocus(h).Child(painter(func(w *Window) {
			w.WatchFocus(h, func(on bool, _ *Window, _ *App) {
				if !on {
					v.log = append(v.log, "-"+name)
					return
				}
				v.log = append(v.log, "+"+name)
				if v.told != nil {
					v.told(name)
				}
			})
		})))
	}
	return d
}

func openWatched(t *testing.T) *gpuitest.Test[watched] {
	return gpuitest.New(t, scene.Size{W: 100, H: 100}, func(_ *Window, cx *Context[watched]) watched {
		return watched{handles: [3]FocusHandle{cx.FocusHandle(), cx.FocusHandle(), cx.FocusHandle()}, hidden: -1}
	})
}

func TestWatchFocus(t *testing.T) {
	x := openWatched(t)
	v, w := x.Root(), x.Window()
	expect := func(what string, want ...string) {
		t.Helper()
		if !slices.Equal(v.log, want) {
			t.Errorf("%s: %q, want %q", what, v.log, want)
		}
		v.log = nil
	}
	redraw := func() { w.Refresh(); x.Step() }
	v.handles[0].Focus(w)
	expect("at once", "+a")
	v.handles[1].Focus(w)
	expect("to another", "-a", "+b")
	redraw()
	expect("another frame")
	v.hidden = 1
	redraw()
	expect("gone", "-b")
	v.hidden = -1
	redraw()
	expect("back", "+b")
	v.told = func(name string) {
		if name == "a" {
			v.handles[2].Focus(w)
		}
	}
	v.handles[0].Focus(w)
	expect("a watcher moves the focus", "-b", "+a", "-a", "+c")
	w.Close()
	expect("closed", "-c")
}

type focusBox struct{ focus FocusHandle }

func (b *focusBox) Render(*Window, *Context[focusBox]) Element {
	return Div().Size(50).TrackFocus(b.focus)
}

func TestRightClickMovesTheFocus(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 100, H: 100}, func(_ *Window, cx *Context[focusBox]) focusBox {
		return focusBox{cx.FocusHandle()}
	})
	for button, want := range []bool{true, true, false} {
		x.Window().Blur()
		x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: button, Position: scene.Point{X: 5, Y: 5}, ClickCount: 1})
		if got := x.Root().focus.IsFocused(x.Window()); got != want {
			t.Errorf("button %d: focused %v", button, got)
		}
	}
}
