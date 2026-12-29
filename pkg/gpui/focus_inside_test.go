package gpui_test

import (
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestFocusInside(t *testing.T) {
	var box FocusHandle
	var stops [4]FocusHandle
	shown := true
	x := show(t, func() Element {
		d := Div().SizeFull().Child(Div().TrackFocus(stops[0]).Size(10))
		if shown {
			d.Child(Div().TrackFocus(box).Child(Div().TrackFocus(stops[1]).Size(10)).Child(Div().TrackFocus(stops[2]).Size(10)))
		}
		return d.Child(Div().TrackFocus(stops[3]).Size(10))
	})
	w := x.Window()
	box = x.App().FocusHandle()
	for i := range stops {
		stops[i] = x.App().FocusHandle().TabStop(true)
	}
	redraw(x)
	box.Focus(w)
	at := func() int { return slices.IndexFunc(stops[:], func(h FocusHandle) bool { return h.IsFocused(w) }) }
	var got []int
	for range 3 {
		box.FocusNext(w)
		got = append(got, at())
	}
	box.FocusPrev(w)
	got = append(got, at())
	if !slices.Equal(got, []int{1, 2, 1, 2}) {
		t.Errorf("Tab inside the box stops at %v", got)
	}
	box.FocusInput(w)
	if at() != 2 {
		t.Error("the focus moves in a box without a text field")
	}
	if w.FocusMissing() || w.FocusRestored() {
		t.Error("the focus is missing or restored")
	}
	shown = false
	redraw(x)
	if !w.FocusMissing() {
		t.Error("the focus is not missing after its element is gone")
	}
	stops[0].Restore(w)
	if !w.FocusRestored() || at() != 0 || w.FocusMissing() {
		t.Error("the focus is not restored")
	}
	if stops[3].Focus(w); w.FocusRestored() {
		t.Error("another focus counts as restored")
	}
}

type dropped struct{ f func() }

func (d *dropped) Dropped(*Window, *App) { d.f() }

type dropper struct {
	*DivElement
	f func()
}

func (d dropper) RequestLayout(w *Window, cx *App) layout.LayoutID {
	ElementState(w, ElementID{Name: "state"}, func() dropped { return dropped{d.f} })
	return d.DivElement.RequestLayout(w, cx)
}

func TestStateIsDropped(t *testing.T) {
	shown, count := true, 0
	x := show(t, func() Element {
		if shown {
			return Div().Child(dropper{Div(), func() { count++ }})
		}
		return Div()
	})
	redraw(x)
	redraw(x)
	if count != 0 {
		t.Error("state in use is dropped")
	}
	shown = false
	redraw(x)
	if redraw(x); count != 1 {
		t.Errorf("Dropped is called %d times", count)
	}
}

func TestMouseListenersHearExit(t *testing.T) {
	var kinds []platform.MouseKind
	x := show(t, func() Element {
		return Canvas(nil, func(_ scene.Bounds, _ any, w *Window, _ *App) {
			w.OnMouse(func(m MouseEvent, phase Phase, _ *Window, _ *App) {
				if phase == Bubble {
					kinds = append(kinds, m.Kind)
				}
			})
		}).SizeFull()
	})
	x.Move(pt(5, 5))
	x.Send(MouseEvent{Kind: platform.MouseExit, Position: pt(-1, 5)})
	if !slices.Equal(kinds, []platform.MouseKind{platform.MouseMove, platform.MouseExit}) {
		t.Errorf("a listener hears %v", kinds)
	}
}

func TestAppearanceWithoutWindows(t *testing.T) {
	x := show(t, func() Element { return Div() })
	x.App().Appearance()
	x.Window().Close()
	x.Platform().SetAppearance(platform.PlatformAppearance{Dark: true})
	if !x.App().Appearance().Dark {
		t.Error("after the last window closed, the appearance is that of before")
	}
}
