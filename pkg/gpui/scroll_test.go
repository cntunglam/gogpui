package gpui_test

import (
	"math"
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestScroll(t *testing.T) {
	var got log
	rows, height := 10, Px(100)
	x := show(t, func() Element {
		d := Div().ID("list").W(100).H(height).M(10).Border(2).P(3).OverflowYScroll()
		for i := range rows {
			d.Child(Div().ID("row", i).H(50).Bg(Red).OnClick(got.click("row")))
		}
		return d
	})
	at := func(name string, want float32) {
		t.Helper()
		if y := x.Bounds("row/0").Y; y != want {
			t.Errorf("%s: the first row is at %v, want %v", name, y, want)
		}
	}
	over := pt(50, 50)
	at("start", 15)
	x.Scroll(over, pt(0, -30))
	at("scrolled", -15)
	if b := x.Bounds("row/1"); b != bounds(15, 35, 90, 50) {
		t.Errorf("row 1 is at %v", b)
	}
	if m := x.Scene().Quads[0].ContentMask; m != [4]float32{0, 24, 800, 192} {
		t.Errorf("mask = %v", m)
	}
	x.Down(pt(50, 5)) // where row 0 is, above the list
	x.Up(pt(50, 5))
	got.expect(t, "a click outside the list")
	x.Scroll(over, pt(0, 500))
	at("the start is the limit", 15)
	x.Scroll(over, pt(0, -5000))
	at("the end is the limit", 15-(500+6-96))
	rows = 3
	redraw(x)
	at("the content got shorter", 15-(150+6-96))
	height = 130
	redraw(x)
	at("the list got taller", 15-(150+6-126))
	height = 500
	redraw(x)
	at("everything fits", 15)
	x.Scroll(pt(300, 50), pt(0, -5))
	at("scrolling elsewhere", 15)
}

func TestScrollRequestsOneFrame(t *testing.T) {
	renders := 0
	x := show(t, func() Element {
		renders++
		return Div().Size(100).OverflowScroll().Child(Div().ShrinkNone().H(1e6))
	})
	before := renders
	for range 1000 {
		x.Platform().Send(ScrollEvent{Position: pt(5, 5), Delta: pt(0, -1), Precise: true})
	}
	x.RunUntilParked()
	if renders != before+1 {
		t.Errorf("%d frames for 1000 events", renders-before)
	}
}

func TestScrollAxes(t *testing.T) {
	for name, c := range map[string]struct {
		set    func(*DivElement)
		event  ScrollEvent
		wanted scene.Point
	}{
		"horizontal only, vertical wheel": {func(d *DivElement) { d.OverflowXScroll().TextSize(10).LineHeight(14) }, ScrollEvent{Delta: pt(0, -3)}, pt(-42, 0)},
		"horizontal only, vertical swipe": {func(d *DivElement) { d.OverflowXScroll() }, ScrollEvent{Delta: pt(0, -20), Precise: true}, pt(0, 0)},
		"vertical only, horizontal swipe": {func(d *DivElement) { d.OverflowYScroll() }, ScrollEvent{Delta: pt(-20, 0), Precise: true}, pt(0, 0)},
		"both, mostly down":               {func(d *DivElement) { d.OverflowScroll() }, ScrollEvent{Delta: pt(-5, -20), Precise: true}, pt(0, -20)},
		"both, mostly right":              {func(d *DivElement) { d.OverflowScroll() }, ScrollEvent{Delta: pt(-20, -5), Precise: true}, pt(-20, 0)},
		"lines":                           {func(d *DivElement) { d.OverflowScroll().TextSize(10).LineHeight(14) }, ScrollEvent{Delta: pt(0, -3)}, pt(0, -42)},
	} {
		h := NewScrollHandle()
		x := show(t, func() Element {
			return Div().Size(100).TrackScroll(h).When(true, c.set).Child(Div().ShrinkNone().Size(500))
		})
		c.event.Position = pt(5, 5)
		x.Send(c.event)
		if got := h.Offset(); got != c.wanted {
			t.Errorf("%s: offset %v, want %v", name, got, c.wanted)
		}
	}
}

func TestNestedScroll(t *testing.T) {
	inner, outer := NewScrollHandle(), NewScrollHandle()
	x := show(t, func() Element {
		return Div().Size(200).OverflowYScroll().TrackScroll(outer).Children(
			Div().Size(100).OverflowYScroll().TrackScroll(inner).Child(Div().H(130)),
			Div().H(1000))
	})
	for _, want := range [][2]float32{{-20, 0}, {-30, 0}, {-30, -20}} {
		x.Scroll(pt(5, 5), pt(0, -20))
		if got := [2]float32{inner.Offset().Y, outer.Offset().Y}; got != want {
			t.Errorf("offsets %v, want %v", got, want)
		}
	}
}

func TestScrollHandle(t *testing.T) {
	h := NewScrollHandle()
	x := show(t, func() Element {
		d := Div().ID("list").Mt(20).Size(100).OverflowScroll().TrackScroll(h)
		for range 10 {
			d.Child(Div().Size(40))
		}
		return d.Child(Div().Size(300))
	})
	if h.Bounds() != x.Bounds("list") || h.MaxOffset() != pt(200, 600) {
		t.Errorf("bounds %v, max %v", h.Bounds(), h.MaxOffset())
	}
	for _, c := range []struct {
		item int
		want float32
	}{{1, 0}, {5, -140}, {4, -140}, {2, -80}, {10, -400}, {99, -400}} {
		h.ScrollToItem(c.item)
		x.Step()
		if got := h.Offset().Y; got != c.want {
			t.Errorf("item %d: offset %v, want %v", c.item, got, c.want)
		}
	}
	h.SetOffset(pt(0, float32(math.Inf(-1))))
	x.Step()
	if got := h.Offset(); got != pt(0, -600) {
		t.Errorf("at the end: %v", got)
	}
	h.SetOffset(pt(float32(math.NaN()), 5))
	x.Step()
	if got := h.Offset(); got != pt(0, 0) {
		t.Errorf("after an offset that is not a number: %v", got)
	}
}

func TestScrollKeepsWidths(t *testing.T) {
	x := show(t, func() Element {
		return Div().Size(100).OverflowScroll().Children(Div().ID("a").Mt(0.3).H(10.3), Div().H(500))
	})
	w := x.Bounds("a").H
	for range 20 {
		x.Scroll(pt(5, 5), pt(0, -0.35))
		if got := x.Bounds("a").H; got != w {
			t.Fatalf("the height changed from %v to %v", w, got)
		}
	}
}

func TestScrollStateFollowsTheID(t *testing.T) {
	order := []int{1, 2}
	x := show(t, func() Element {
		d := Div()
		for _, i := range order {
			d.Child(Div().ID("list", i).Size(50).OverflowYScroll().Child(Div().ID("content").H(200)))
		}
		return d
	})
	x.Scroll(pt(5, 5), pt(0, -30))
	order = slices.Clone(order)
	slices.Reverse(order)
	redraw(x)
	if one, two := x.Bounds("list/1", "content").Y, x.Bounds("list/2", "content").Y; one != 50-30 || two != 0 {
		t.Errorf("contents at %v and %v", one, two)
	}
}
