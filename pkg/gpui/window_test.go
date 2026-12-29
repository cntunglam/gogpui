package gpui_test

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"weak"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// probe is a custom element that calls functions in its phases.
type probe struct {
	style                    layout.Style
	request, prepaint, paint func(w *gpui.Window, cx *gpui.App, b scene.Bounds)
}

func (p *probe) RequestLayout(w *gpui.Window, cx *gpui.App) layout.LayoutID {
	if p.request != nil {
		p.request(w, cx, scene.Bounds{})
	}
	return w.Layout(&p.style, nil)
}

func (p *probe) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	if p.prepaint != nil {
		p.prepaint(w, cx, b)
	}
}

func (p *probe) Paint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	if p.paint != nil {
		p.paint(w, cx, b)
	}
}

func newProbe() *probe {
	p := gpui.NewElement[probe]()
	p.style = layout.DefaultStyle()
	return p
}

// screen is a view whose content is a function.
type screen struct {
	build func(w *gpui.Window, cx *gpui.Context[screen]) gpui.Element
}

func (s *screen) Render(w *gpui.Window, cx *gpui.Context[screen]) gpui.Element {
	return s.build(w, cx)
}

func open(t testing.TB, build func(w *gpui.Window, cx *gpui.Context[screen]) gpui.Element) *gpuitest.Test[screen] {
	return gpuitest.New(t, size, func(*gpui.Window, *gpui.Context[screen]) screen { return screen{build} })
}

func redraw[T any](x *gpuitest.Test[T]) { x.Window().Refresh(); x.Step() }

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		if r := recover(); r == nil {
			t.Errorf("no panic, want one about %q", want)
		} else if s, ok := r.(string); !ok || !strings.Contains(s, want) {
			t.Errorf("panic %v, want one about %q", r, want)
		}
	}()
	f()
}

func TestPhases(t *testing.T) {
	var calls []string
	var bounds scene.Bounds
	note := func(s string) func(*gpui.Window, *gpui.App, scene.Bounds) {
		return func(_ *gpui.Window, _ *gpui.App, b scene.Bounds) { calls, bounds = append(calls, s), b }
	}
	x := open(t, func(*gpui.Window, *gpui.Context[screen]) gpui.Element {
		p := newProbe()
		p.style.Size[1] = layout.Rel(0.5)
		p.request, p.prepaint, p.paint = note("request"), note("prepaint"), note("paint")
		return p
	})
	if want := []string{"request", "prepaint", "paint"}; !slices.Equal(calls, want) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
	if want := (scene.Bounds{W: 400, H: 150}); bounds != want {
		t.Errorf("bounds = %v, want %v", bounds, want)
	}
	x.Resize(scene.Size{W: 200, H: 100}, 1)
	if want := (scene.Bounds{W: 200, H: 50}); bounds != want || len(calls) != 6 {
		t.Errorf("after a resize: bounds = %v, want %v; %d calls", bounds, want, len(calls))
	}
}

func TestNothingToDraw(t *testing.T) {
	x := open(t, func(*gpui.Window, *gpui.Context[screen]) gpui.Element { return nil })
	if n := len(x.Scene().Quads); n != 0 {
		t.Errorf("%d quads for an empty tree", n)
	}
	renders := 0
	x = open(t, func(*gpui.Window, *gpui.Context[screen]) gpui.Element { renders++; return newProbe() })
	for _, s := range []scene.Size{{}, {W: 100}, {H: -1, W: 5}} {
		x.Resize(s, 2)
	}
	if renders != 1 {
		t.Errorf("%d renders, want none for a window without area", renders-1)
	}
	x.Resize(size, 2)
	if renders != 2 {
		t.Error("the window did not draw once it had a size again")
	}
}

func TestElementState(t *testing.T) {
	order, inits := []int{1, 2, 3}, 0
	seen := map[int]*int{}
	content := func(w *gpui.Window, cx *gpui.Context[screen]) gpui.Element {
		p := newProbe()
		p.request = func(w *gpui.Window, _ *gpui.App, _ scene.Bounds) {
			for _, i := range order {
				w.WithID(gpui.ElementID{Name: "row", Index: i}, func() {
					seen[i] = gpui.ElementState(w, gpui.ElementID{Name: "n"}, func() int { inits++; return i * 10 })
				})
			}
		}
		return p
	}
	x := open(t, content)
	first := *seen[2]
	*seen[2] = 99
	order = []int{3, 2, 1}
	redraw(x)
	if first != 20 || *seen[2] != 99 || inits != 3 {
		t.Errorf("state = %d, then %d; %d inits", first, *seen[2], inits)
	}
	order = []int{1}
	redraw(x)
	order = []int{1, 2}
	redraw(x)
	if *seen[2] != 20 || inits != 4 {
		t.Errorf("state %d returned after a frame without the element; %d inits", *seen[2], inits)
	}
	one := seen[1]
	open(t, content)
	if seen[1] == one {
		t.Error("two windows share state")
	}
}

func TestDuplicateIDs(t *testing.T) {
	if !gpui.Debug {
		t.Skip("needs the gogpui_debug tag")
	}
	mustPanic(t, "list/row 4", func() {
		open(t, func(*gpui.Window, *gpui.Context[screen]) gpui.Element {
			p := newProbe()
			p.request = func(w *gpui.Window, _ *gpui.App, _ scene.Bounds) {
				w.WithID(gpui.ElementID{Name: "list"}, func() {
					w.WithID(gpui.ElementID{Name: "row", Index: 4}, func() {})
					w.WithID(gpui.ElementID{Name: "row", Index: 4}, func() {})
				})
			}
			return p
		})
	})
}

func TestElementsOutsideAFrame(t *testing.T) {
	mustPanic(t, "while a window is drawn", func() { newProbe() })
}

func TestArenasReleaseElements(t *testing.T) {
	var kept weak.Pointer[[1000]int]
	first := true
	x := open(t, func(*gpui.Window, *gpui.Context[screen]) gpui.Element {
		p := newProbe()
		if first {
			first = false
			big := new([1000]int)
			kept = weak.Make(big)
			p.paint = func(*gpui.Window, *gpui.App, scene.Bounds) { big[0]++ }
		}
		return p
	})
	runtime.GC()
	if kept.Value() == nil {
		t.Error("the frame on screen lost its elements")
	}
	redraw(x)
	runtime.GC()
	if kept.Value() != nil {
		t.Error("an old frame keeps its elements alive")
	}
}

func TestPanicInRender(t *testing.T) {
	fail, renders := false, 0
	x := open(t, func(w *gpui.Window, _ *gpui.Context[screen]) gpui.Element {
		renders++
		if fail {
			w.WithMask(scene.Bounds{}, func() { panic("broken view") })
		}
		p := newProbe()
		p.style.Size[1] = layout.Px(10)
		p.paint = func(w *gpui.Window, _ *gpui.App, b scene.Bounds) {
			w.PaintQuad(gpui.Quad{Bounds: b, Fill: gpui.Solid(gpui.Red)})
		}
		return p
	})
	fail = true
	x.Window().Refresh()
	mustPanic(t, "broken view", x.Step)
	mustPanic(t, "while a window is drawn", func() { newProbe() })
	fail = false
	redraw(x)
	if n := len(x.Scene().Quads); renders != 3 || n != 1 {
		t.Errorf("%d renders and %d quads after recovering", renders, n)
	}
}

func TestCloseWhileDrawing(t *testing.T) {
	stop := false
	x := open(t, func(w *gpui.Window, _ *gpui.Context[screen]) gpui.Element {
		if stop {
			w.Close()
		}
		return newProbe()
	})
	stop = true
	redraw(x)
	if n := len(x.App().Windows()); n != 0 {
		t.Errorf("%d windows left", n)
	}
}

func TestSubtree(t *testing.T) {
	var got scene.Size
	var at scene.Bounds
	open(t, func(*gpui.Window, *gpui.Context[screen]) gpui.Element {
		p := newProbe()
		p.prepaint = func(w *gpui.Window, cx *gpui.App, _ scene.Bounds) {
			child := newProbe()
			child.style.Size = [2]layout.Length{layout.Rel(0.5), layout.Px(20.2)}
			got = w.LayoutSubtree(child, scene.Size{W: 100, H: 50})
			at = w.PrepaintAt(child, scene.Point{X: 7.3, Y: 11})
		}
		return p
	})
	if got != (scene.Size{W: 50, H: 20.2}) {
		t.Errorf("size = %v", got)
	}
	if want := (scene.Bounds{X: 7.5, Y: 11, W: 50, H: 20}); at != want {
		t.Errorf("bounds = %v, want %v on whole pixels", at, want)
	}
}

func TestOpacityAndMask(t *testing.T) {
	x := open(t, func(*gpui.Window, *gpui.Context[screen]) gpui.Element {
		p := newProbe()
		p.paint = func(w *gpui.Window, _ *gpui.App, _ scene.Bounds) {
			w.WithOpacity(0.5, func() {
				w.WithOpacity(0.5, func() {
					w.WithMask(scene.Bounds{X: 5, Y: 5, W: 50, H: 50}, func() {
						w.WithMask(scene.Bounds{X: 40, Y: 0, W: 50, H: 50}, func() {
							w.PaintQuad(gpui.Quad{Bounds: scene.Bounds{W: 100, H: 100}, Fill: gpui.Solid(gpui.RGB(0xff0000))})
						})
					})
				})
			})
		}
		return p
	})
	q := x.Scene().Quads
	if len(q) != 1 || q[0].Background.Color0 != [4]float32{0.25, 0, 0, 0.25} || q[0].ContentMask != [4]float32{80, 10, 30, 90} {
		t.Errorf("quads = %+v", q)
	}
}
