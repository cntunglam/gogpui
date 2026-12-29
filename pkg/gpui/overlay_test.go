package gpui_test

import (
	"slices"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestPopover(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().SizeFull().Children(
			Div().Size(100).OverflowYScroll().TextColor(Red).Children(
				Div().ID("button").ShrinkNone().H(20).Child(
					Deferred(Anchored().Child(Div().ID("menu").W(150).H(180).Bg(White).Occlude().OnClick(got.click("menu")).Child(Text("x"))))),
				Div().ShrinkNone().H(500)),
			Div().ID("later").Absolute().Left(0).Top(100).Size(200).Bg(Blue).OnClick(got.click("later")),
		)
	})
	menu, later := x.Scene().Quads[1], x.Scene().Quads[0]
	if menu.Background.Color0 != White || menu.Order <= later.Order {
		t.Errorf("the menu is not above later siblings: %+v", menu)
	}
	if menu.ContentMask != [4]float32{0, 0, 800, 600} || x.Bounds("menu") != bounds(0, 0, 150, 180) {
		t.Errorf("the menu is cut to %v at %v", menu.ContentMask, x.Bounds("menu"))
	}
	if c := x.Scene().MonochromeSprites[0].Color; c != Red {
		t.Errorf("the menu's text has color %v", c)
	}
	x.Down(pt(20, 120))
	x.Up(pt(20, 120))
	got.expect(t, "click", "menu")
	x.Scroll(pt(120, 50), pt(0, -5)) // over the menu, outside the list
	x.Scroll(pt(50, 50), pt(0, -15)) // the menu hides the list from the mouse
	if y := x.Bounds("menu").Y; y != 0 {
		t.Errorf("the menu moved to %v", y)
	}
}

func TestPopoverMovesWithItsAnchor(t *testing.T) {
	h := NewScrollHandle()
	x := show(t, func() Element {
		return Div().Mt(50).Size(100).OverflowYScroll().TrackScroll(h).Child(
			Div().H(500).Child(Deferred(Anchored().Child(Div().ID("menu").Size(30)))))
	})
	h.SetOffset(pt(0, -25))
	x.Step()
	if got := x.Bounds("menu"); got != bounds(0, 25, 30, 30) {
		t.Errorf("menu at %v", got)
	}
}

func TestAnchored(t *testing.T) {
	button := bounds(300, 250, 60, 20)
	for name, c := range map[string]struct {
		w, h float32
		set  func(a *AnchoredElement)
		want scene.Point
	}{
		"in place":             {50, 40, func(*AnchoredElement) {}, pt(10, 20)},
		"position":             {50, 40, func(a *AnchoredElement) { a.Position(pt(100, 90)) }, pt(100, 90)},
		"bottom right corner":  {50, 40, func(a *AnchoredElement) { a.Position(pt(100, 90)).Anchor(BottomRight) }, pt(50, 50)},
		"center":               {50, 40, func(a *AnchoredElement) { a.Position(pt(100, 90)).Anchor(TopCenter) }, pt(75, 90)},
		"offset":               {50, 40, func(a *AnchoredElement) { a.Position(pt(100, 90)).Offset(pt(3, 4)) }, pt(103, 94)},
		"switches sides":       {50, 40, func(a *AnchoredElement) { a.Position(pt(390, 290)) }, pt(340, 250)},
		"no side fits":         {250, 40, func(a *AnchoredElement) { a.Position(pt(200, 90)) }, pt(150, 90)},
		"snaps":                {50, 40, func(a *AnchoredElement) { a.Position(pt(390, 290)).SnapToWindow(0) }, pt(350, 260)},
		"snaps with a margin":  {50, 40, func(a *AnchoredElement) { a.Position(pt(390, 290)).SnapToWindow(8) }, pt(342, 252)},
		"larger than a window": {900, 700, func(a *AnchoredElement) { a.Position(pt(100, 90)).SnapToWindow(8) }, pt(8, 8)},
		"below a button":       {50, 10, func(a *AnchoredElement) { a.Attach(button, BottomLeft) }, pt(300, 270)},
		"above a button":       {50, 60, func(a *AnchoredElement) { a.Attach(button, BottomLeft).Offset(pt(0, 5)) }, pt(300, 185)},
		"beside a row":         {80, 20, func(a *AnchoredElement) { a.Attach(button, TopRight) }, pt(220, 250)},
	} {
		x := show(t, func() Element {
			a := Anchored().Child(Div().ID("a").W(Px(c.w)).H(Px(c.h)))
			c.set(a)
			return Div().Pl(10).Pt(20).Child(a)
		})
		if got := x.Bounds("a"); got != bounds(c.want.X, c.want.Y, c.w, c.h) {
			t.Errorf("%s: %v, want it at %v", name, got, c.want)
		}
	}
}

func TestDeferredPriority(t *testing.T) {
	var got log
	box := func(name string, c Color, children ...Element) *DivElement {
		return Div().ID(name).Absolute().Top(0).Left(0).Size(50).Bg(c).Occlude().OnClick(got.click(name)).Children(children...)
	}
	order := func(root func() Element, wantTop string, want ...Color) {
		t.Helper()
		x := show(t, root)
		qs := slices.Clone(x.Scene().Quads)
		slices.SortFunc(qs, func(a, b scene.Quad) int { return int(a.Order) - int(b.Order) })
		var colors []Color
		for _, q := range qs {
			colors = append(colors, q.Background.Color0)
		}
		if !slices.Equal(colors, want) {
			t.Errorf("painted %v, want %v", colors, want)
		}
		x.Down(pt(5, 5))
		x.Up(pt(5, 5))
		got.expect(t, "click", wantTop)
	}
	order(func() Element {
		return Div().Children(Deferred(box("two", Red)).Priority(2), Deferred(box("one", Green)).Priority(1), box("zero", Blue))
	}, "two", Blue, Green, Red)
	order(func() Element { // what is inside stays above, and below a higher priority
		return Div().Children(Deferred(box("outer", Red, Deferred(box("inner", Green)))).Priority(1), Deferred(box("top", Blue)).Priority(2))
	}, "top", Red, Green, Blue)
}

func TestTooltip(t *testing.T) {
	const delay = 500 * time.Millisecond
	left := Px(0)
	var got log
	x := show(t, func() Element {
		return Div().SizeFull().Child(
			Div().ID("button").Absolute().Left(left).Top(0).Size(50).OnClick(got.click("button")).
				Tooltip(func(*Window, *App) Element { return Div().ID("tip").P(4).Child(Div().W(60).H(10).Bg(Red)) }))
	})
	visible := func() bool { return slices.Contains(fills(x), Red) }
	expect := func(name string, want bool) {
		t.Helper()
		if visible() != want {
			t.Errorf("%s: visible = %v", name, !want)
		}
	}
	shown := func() {
		t.Helper()
		x.Move(pt(200, 200))
		x.Move(pt(10, 10))
		x.Move(pt(20, 10))
		x.Advance(delay)
		expect("after the delay", true)
	}

	x.Move(pt(10, 10))
	x.Advance(delay - time.Millisecond)
	expect("too early", false)
	x.Move(pt(12, 10))
	x.Advance(time.Millisecond)
	expect("after the delay", true)
	if b := x.Bounds("tip"); b != bounds(13, 11, 68, 18) {
		t.Errorf("tooltip at %v", b)
	}
	x.Move(pt(200, 200))
	expect("after leaving", false)

	shown()
	x.Down(pt(20, 10))
	expect("after a press", false)
	x.Up(pt(20, 10))
	got.expect(t, "a press under the tooltip", "button")
	x.Advance(time.Hour)
	expect("while the mouse stays after a press", false)

	shown()
	x.Scroll(pt(20, 10), pt(0, 5))
	expect("after scrolling", false)

	shown()
	left = 100
	redraw(x)
	redraw(x)
	expect("the element moved away", false)

	left = 360
	redraw(x)
	x.Move(pt(390, 10))
	x.Advance(delay)
	if b := x.Bounds("tip"); b != bounds(321, 11, 68, 18) {
		t.Errorf("at the edge of the window: %v", b)
	}
	x.Move(pt(200, 200))
	x.Move(pt(390, 10))
	x.Window().Close()
	if n := x.Platform().Timers(); n != 0 {
		t.Errorf("%d timers after the window closed", n)
	}
}
