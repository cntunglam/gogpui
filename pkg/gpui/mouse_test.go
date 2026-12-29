package gpui_test

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func pt(x, y float32) scene.Point { return scene.Point{X: x, Y: y} }

// log collects what handlers report.
type log []string

func (l *log) add(s string) { *l = append(*l, s) }
func (l *log) click(s string) func(ClickEvent, *Window, *App) {
	return func(ClickEvent, *Window, *App) { l.add(s) }
}
func (l *log) mouse(s string) func(MouseEvent, *Window, *App) {
	return func(MouseEvent, *Window, *App) { l.add(s) }
}

func (l *log) expect(t *testing.T, name string, want ...string) {
	t.Helper()
	if !slices.Equal(*l, want) {
		t.Errorf("%s: got %v, want %v", name, *l, want)
	}
	*l = nil
}

// fills returns the colors of the quads drawn last.
func fills(x *gpuitest.Test[screen]) (out []Color) {
	for _, q := range x.Scene().Quads {
		out = append(out, q.Background.Color0)
	}
	return out
}

func TestOverlappingElements(t *testing.T) {
	var got log
	top := func(*DivElement) {}
	x := show(t, func() Element {
		return Div().SizeFull().Children(
			Div().ID("below").Size(100).OnClick(got.click("below")).OnScroll(func(ScrollEvent, *Window, *App) { got.add("scroll below") }),
			Div().ID("above").Absolute().Top(0).Left(50).Size(100).OnClick(got.click("above")).When(true, top),
		)
	})
	for name, c := range map[string]struct {
		f             func(*DivElement)
		click, scroll []string
	}{
		"normal":                {func(*DivElement) {}, []string{"above", "below"}, []string{"scroll below"}},
		"occlude":               {func(d *DivElement) { d.Occlude() }, []string{"above"}, nil},
		"block except scroll":   {func(d *DivElement) { d.BlockMouseExceptScroll() }, []string{"above"}, []string{"scroll below"}},
		"stops the propagation": {func(d *DivElement) { d.OnClick(func(_ ClickEvent, _ *Window, cx *App) { cx.StopPropagation() }) }, []string{"above"}, []string{"scroll below"}},
	} {
		top = c.f
		redraw(x)
		x.Move(pt(75, 50))
		x.Down(pt(75, 50))
		x.Up(pt(75, 50))
		got.expect(t, name+" click", c.click...)
		x.Scroll(pt(75, 50), pt(0, -5))
		got.expect(t, name+" scroll", c.scroll...)
	}
}

func TestMaskHidesElementsFromTheMouse(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Size(50).OverflowHidden().Child(Div().ShrinkNone().Size(200).OnClick(got.click("child")))
	})
	for _, p := range []scene.Point{pt(60, 10), pt(10, 60), pt(49.9, 49.9)} {
		x.Move(p)
		x.Down(p)
		x.Up(p)
	}
	got.expect(t, "clicks", "child")
}

func TestCaptureAndBubble(t *testing.T) {
	var got log
	element := func(name string) Element {
		p := newProbe()
		p.paint = func(w *Window, _ *App, _ scene.Bounds) {
			w.OnMouse(func(e MouseEvent, phase Phase, _ *Window, _ *App) {
				if e.Kind == platform.MouseDown {
					got.add(fmt.Sprint(name, phase == Capture))
				}
			})
		}
		return p
	}
	x := show(t, func() Element { return Div().Children(element("a"), element("b")) })
	x.Down(pt(1, 1))
	got.expect(t, "phases", "atrue", "btrue", "bfalse", "afalse")
}

func TestReleaseElsewhere(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Flex().Children(
			Div().ID("a").Size(50).Bg(White).Active(func(s *StyleBuilder) { s.Bg(Red) }).OnClick(got.click("a")),
			Div().ID("b").Size(50).OnClick(got.click("b")),
		)
	})
	for name, release := range map[string]scene.Point{"another element": pt(75, 10), "outside the window": pt(-300, 5000)} {
		x.Down(pt(10, 10))
		if !slices.Contains(fills(x), Red) {
			t.Errorf("%s: the pressed element does not look active", name)
		}
		x.Send(MouseEvent{Kind: platform.MouseDrag, Position: release})
		x.Up(release)
		if slices.Contains(fills(x), Red) {
			t.Errorf("%s: the element still looks active", name)
		}
		x.Down(release)
		x.Up(pt(10, 10))
	}
	got.expect(t, "clicks")
	x.Click("a")
	got.expect(t, "click", "a")
}

func TestClickEvent(t *testing.T) {
	var got ClickEvent
	n := 0
	x := show(t, func() Element { return Div().Size(50).OnClick(func(e ClickEvent, _ *Window, _ *App) { got = e; n++ }) })
	x.Send(MouseEvent{Kind: platform.MouseDown, Position: pt(5, 6), ClickCount: 2, Modifiers: platform.ModShift})
	x.Send(MouseEvent{Kind: platform.MouseUp, Position: pt(7, 8), ClickCount: 2, Modifiers: platform.ModShift})
	if want := (ClickEvent{Position: pt(7, 8), Count: 2, Modifiers: platform.ModShift}); got != want {
		t.Errorf("event = %+v, want %+v", got, want)
	}
	x.Send(MouseEvent{Kind: platform.MouseDown, Button: 1, Position: pt(5, 6)})
	x.Send(MouseEvent{Kind: platform.MouseUp, Button: 1, Position: pt(5, 6)})
	if n != 1 {
		t.Error("the right button clicked")
	}
	x.Down(pt(5, 5))
	x.Send(MouseEvent{Kind: platform.MouseUp, Button: 1, Position: pt(5, 5)})
	x.Up(pt(5, 5))
	if n != 2 {
		t.Error("releasing the right button canceled a click")
	}
	x.Down(pt(5, 5)) // and its release is never reported
	x.Move(pt(6, 5))
	x.Up(pt(6, 5))
	if n != 2 {
		t.Error("a press without a release was kept")
	}
}

func TestMouseHandlers(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Size(50).
			OnMouseDown(1, got.mouse("right down")).OnMouseUp(0, got.mouse("left up")).
			OnMouseMove(got.mouse("move")).OnMouseDownOut(got.mouse("out"))
	})
	x.Down(pt(5, 5))
	got.expect(t, "left down")
	x.Send(MouseEvent{Kind: platform.MouseDown, Button: 1, Position: pt(5, 5)})
	got.expect(t, "right down", "right down")
	x.Up(pt(5, 5))
	got.expect(t, "up", "left up")
	x.Move(pt(6, 5))
	x.Send(MouseEvent{Kind: platform.MouseExit, Position: pt(6, 5)})
	x.Move(pt(60, 5))
	got.expect(t, "move", "move")
	x.Down(pt(60, 5))
	got.expect(t, "outside", "out")
}

func TestHover(t *testing.T) {
	var got log
	renders := 0
	x := show(t, func() Element {
		renders++
		return Div().Flex().Children(
			Div().ID("a").Size(50).Bg(White).Hover(func(s *StyleBuilder) { s.Bg(Red).W(400) }).
				OnHover(func(on bool, _ *Window, _ *App) { got.add(fmt.Sprint(on)) }),
			Div().ID("b").Group("g").Size(50).Child(Div().Size(10).Bg(White).GroupHover("g", func(s *StyleBuilder) { s.Bg(Blue) })),
		)
	})
	step := func(name string, p scene.Point, frames int, color Color) {
		t.Helper()
		before := renders
		x.Move(p)
		if renders-before != frames {
			t.Errorf("%s: %d frames, want %d", name, renders-before, frames)
		}
		if color != Transparent && !slices.Contains(fills(x), color) || color == Transparent && (slices.Contains(fills(x), Red) || slices.Contains(fills(x), Blue)) {
			t.Errorf("%s: colors %v", name, fills(x))
		}
	}
	step("enter", pt(10, 10), 1, Red)
	got.expect(t, "enter", "true")
	step("move within", pt(20, 10), 0, Red)
	if x.Bounds("a").W != 50 {
		t.Error("a hover style changed the layout")
	}
	step("enter the group beside its child", pt(80, 40), 1, Blue)
	got.expect(t, "leave", "false")
	step("leave", pt(200, 200), 1, Transparent)

	step("enter again", pt(10, 10), 1, Red)
	x.Key("x")
	if slices.Contains(fills(x), Red) {
		t.Error("the hover style stays while the user types")
	}
	step("move after typing", pt(11, 10), 1, Red)
	got = nil
	x.Send(MouseEvent{Kind: platform.MouseExit, Position: pt(11, 10)})
	got.expect(t, "exit", "false")
	if slices.Contains(fills(x), Red) {
		t.Error("the hover style stays after the mouse left the window")
	}
}

func TestHoverFollowsLayout(t *testing.T) {
	var got log
	left := Px(0)
	x := show(t, func() Element {
		return Div().Child(Div().Absolute().Left(left).Top(0).Size(50).Bg(White).Hover(func(s *StyleBuilder) { s.Bg(Red) }).
			OnHover(func(on bool, _ *Window, _ *App) { got.add(fmt.Sprint(on)) }))
	})
	x.Move(pt(10, 10))
	left = 100
	redraw(x)
	if slices.Contains(fills(x), Red) {
		t.Error("the element moved away but still looks hovered")
	}
	got.expect(t, "notifications", "true", "false")
}

func TestCursor(t *testing.T) {
	x := show(t, func() Element {
		return Div().Size(100).Cursor(platform.CursorText).Child(Div().Size(50).CursorPointer().Child(Div().Size(20).Bg(Red)))
	})
	for _, c := range []struct {
		p    scene.Point
		want platform.Cursor
	}{{pt(10, 10), platform.CursorPointingHand}, {pt(70, 10), platform.CursorText}, {pt(200, 10), platform.CursorArrow}} {
		if x.Move(c.p); x.Platform().Cursor() != c.want {
			t.Errorf("at %v: cursor %v, want %v", c.p, x.Platform().Cursor(), c.want)
		}
	}
}

func TestHandlersMayChangeEverything(t *testing.T) {
	var got log
	gone := false
	var act func(w *Window)
	x := show(t, func() Element {
		if gone {
			return Div().Size(100).OnClick(got.click("successor"))
		}
		return Div().Size(100).OnClick(got.click("parent")).Child(
			Div().Size(100).OnClick(func(_ ClickEvent, w *Window, _ *App) { got.add("child"); act(w) }).OnClick(got.click("second")))
	})
	act = func(*Window) { gone = true; redraw(x); redraw(x) } // as in a modal dialog
	x.Move(pt(5, 5))
	x.Down(pt(5, 5))
	x.Up(pt(5, 5))
	got.expect(t, "the tree was replaced", "child")

	gone = false
	redraw(x)
	act = func(w *Window) { w.Close() }
	x.Down(pt(5, 5))
	x.Up(pt(5, 5))
	got.expect(t, "the window was closed", "child")
	x.Move(pt(6, 6))
}

func TestStateStaysWithTheID(t *testing.T) {
	var got log
	order := []int{1, 2}
	x := show(t, func() Element {
		d := Div()
		for _, i := range order {
			d.Child(Div().ID("row", i).Size(50).OnClick(got.click(fmt.Sprint(i))))
		}
		return d
	})
	x.Down(pt(5, 5)) // on row 1
	order = []int{2, 1}
	redraw(x)
	x.Up(pt(5, 5)) // row 2 is there now
	got.expect(t, "the rows changed places")
	x.Down(pt(5, 5))
	x.Up(pt(5, 5))
	got.expect(t, "afterwards", "2")
}
