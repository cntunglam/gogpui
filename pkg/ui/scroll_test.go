package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// thumbOf returns the handle of the only scroll bar, in points, and its opacity.
func thumbOf(x *gpuitest.Test[stage]) (b scene.Bounds, opacity float32) {
	k := x.Window().ScaleFactor()
	for _, q := range x.Scene().Quads {
		if w := q.Bounds[2] / k; w >= thumbWidth && w <= thumbWidth+3 && q.CornerRadii[0] > 0 {
			return scene.Bounds{X: q.Bounds[0] / k, Y: q.Bounds[1] / k, W: w, H: q.Bounds[3] / k}, q.Background.Color0[3]
		}
	}
	return b, 0
}

func openScrollView(t *testing.T) (*gpuitest.Test[stage], gpui.ScrollHandle) {
	h := gpui.NewScrollHandle()
	return openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		return Page(cx).Child(ScrollView("view", gpui.Div().H(gpui.Px(1500))).TrackScroll(h))
	}), h
}

func TestScrollbarShowsWhileScrolling(t *testing.T) {
	x, h := openScrollView(t)
	if h.MaxOffset().Y != 1200 {
		t.Fatalf("the view scrolls by %v", h.MaxOffset())
	}
	if _, o := thumbOf(x); o != 0 {
		t.Error("the bar shows before anything scrolls")
	}
	x.Scroll(scene.Point{X: 50, Y: 50}, scene.Point{Y: -600})
	x.Step()
	b, full := thumbOf(x)
	if full == 0 || b.Y < 100 || b.Y > 150 {
		t.Errorf("halfway, the handle is at %v with the opacity %v", b, full)
	}
	x.Advance(barStays - time.Millisecond)
	if _, o := thumbOf(x); o != full {
		t.Errorf("the bar fades too early, to %v", o)
	}
	x.Advance(time.Millisecond)
	x.Advance(barFades / 2)
	x.Step()
	if _, o := thumbOf(x); o <= 0 || o >= full {
		t.Errorf("the bar has the opacity %v while it fades", o)
	}
	x.Advance(barFades)
	x.Step()
	x.Step()
	if _, o := thumbOf(x); o != 0 {
		t.Errorf("the bar stays with the opacity %v", o)
	}
	if x.Platform().Pending() {
		t.Error("the hidden bar draws frames")
	}

	x.Platform().SetAppearance(platform.PlatformAppearance{ScrollbarsAlwaysVisible: true})
	x.Advance(time.Minute)
	x.Step()
	if _, o := thumbOf(x); o == 0 {
		t.Error("the bar that always shows is hidden")
	}
}

func TestScrollbarWithTheMouse(t *testing.T) {
	x, h := openScrollView(t)
	x.Scroll(scene.Point{X: 50, Y: 50}, scene.Point{Y: -1})
	x.Step()
	b, _ := thumbOf(x)
	x.Down(middle(b))
	x.Drag(scene.Point{X: 200, Y: 1000}) // outside of the bar
	x.Step()
	if y := h.Offset().Y; y != -1200 {
		t.Errorf("dragged to the end, the view is at %v", y)
	}
	x.Drag(scene.Point{X: 200, Y: -1000})
	x.Step()
	x.Up(scene.Point{X: 200, Y: -1000})
	if y := h.Offset().Y; y != 0 {
		t.Errorf("dragged to the start, the view is at %v", y)
	}
	b, _ = thumbOf(x)
	below := scene.Point{X: b.X + 2, Y: 280}
	x.Down(below)
	x.Up(below)
	x.Step()
	if y := h.Offset().Y; y != -300 {
		t.Errorf("a click below the handle leads to %v, want one page", y)
	}
	x.Down(scene.Point{X: b.X + 2, Y: 4})
	x.Up(scene.Point{X: b.X + 2, Y: 4})
	x.Step()
	if y := h.Offset().Y; y != 0 {
		t.Errorf("a click above the handle leads to %v", y)
	}
}

func TestScrollbarOfLongLists(t *testing.T) {
	const rows = 100_000
	equal, different := gpui.NewUniformListHandle(), gpui.NewListState(rows, gpui.AlignTop, 0)
	for name, c := range map[string]struct {
		of   Scrollable
		list func() gpui.Element
	}{
		"equal rows": {equal, func() gpui.Element {
			return gpui.UniformList("rows", rows, func(from, to int, _ *gpui.Window, _ *gpui.App) (all []gpui.Element) {
				for i := from; i < to; i++ {
					all = append(all, gpui.Div().ID("row", i).H(gpui.Px(20)))
				}
				return all
			}).SizeFull().TrackScroll(equal)
		}},
		"different rows": {ListScroll(different), func() gpui.Element {
			return gpui.List("rows", different, func(i int, _ *gpui.Window, _ *gpui.App) gpui.Element {
				return gpui.Div().ID("row", i).H(gpui.Px(float32(10 + i*37%90)))
			}).SizeFull()
		}},
	} {
		x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
			return Page(cx).Child(fill(gpui.Div()).Child(c.list()).Child(Scrollbar("bar", c.of)))
		})
		x.Scroll(scene.Point{X: 50, Y: 50}, scene.Point{Y: -30})
		x.Step()
		b, _ := thumbOf(x)
		x.Down(middle(b))
		start := middle(b).Y
		for y := start; y < 330; y += 3 {
			x.Drag(scene.Point{X: b.X, Y: y})
			x.Step()
			now, _ := thumbOf(x)
			if want := min(max(b.Y+y-start, 2), 300-2-now.H); now.Y < want-1 || now.Y > want+1 {
				t.Fatalf("%s: with the mouse at %v, the handle is at %v, want %v", name, y, now.Y, want)
			}
		}
		if at, end := c.of.Offset(), c.of.MaxOffset(); at < end-0.5 {
			t.Errorf("%s: the end of the bar leads to %v of %v", name, at, end)
		}
		x.Bounds("rows", "row/99999")
		x.Drag(scene.Point{X: b.X, Y: -50})
		x.Up(scene.Point{X: b.X, Y: -50})
		x.Step()
		if at := c.of.Offset(); at != 0 {
			t.Errorf("%s: the start of the bar leads to %v", name, at)
		}
	}
}

// Text that arrives below does not show the bar of a list that follows its end.
func TestScrollbarWhileTextArrives(t *testing.T) {
	state, words := gpui.NewListState(30, gpui.AlignBottom, 0), 1
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		return Page(cx).Child(fill(gpui.Div()).Child(gpui.List("rows", state, func(i int, _ *gpui.Window, _ *gpui.App) gpui.Element {
			return gpui.Div().ID("row", i).Child(gpui.Text(strings.Repeat("word ", 20+i/29*words)))
		}).SizeFull()).Child(Scrollbar("bar", ListScroll(state))))
	})
	for range 40 {
		words += 7
		redrawStage(x)
		if _, o := thumbOf(x); o != 0 {
			t.Fatalf("after %d words, the bar shows", words)
		}
	}
	x.Scroll(scene.Point{X: 50, Y: 50}, scene.Point{Y: 30})
	x.Step()
	for range 40 { // while the user reads a little above the end
		words += 7
		x.Advance(time.Second)
		redrawStage(x)
	}
	if _, o := thumbOf(x); o != 0 || state.Following() {
		t.Error("the bar shows while text arrives below")
	}
}

func TestScrollbarWhenTheMouseLeaves(t *testing.T) {
	high, h := float32(1500), gpui.NewScrollHandle()
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		return Page(cx).Child(ScrollView("view", gpui.Div().H(gpui.Px(high)).ShrinkNone()).TrackScroll(h))
	})
	hover := func() {
		x.Scroll(scene.Point{X: 395, Y: 200}, scene.Point{Y: -10})
		x.Step()
		x.Move(scene.Point{X: 395, Y: 201})
		x.Advance(time.Minute)
		x.Step()
		if b, _ := thumbOf(x); b.W != thumbWidth+3 {
			t.Fatalf("under the mouse, the handle is %v", b)
		}
	}
	hidden := func(what string) {
		t.Helper()
		for range 3 {
			x.Advance(time.Second)
			x.Step()
		}
		if _, o := thumbOf(x); o != 0 {
			t.Errorf("%s: the bar stays", what)
		}
	}
	hover()
	x.Send(platform.MouseEvent{Kind: platform.MouseExit, Position: scene.Point{X: 402, Y: 200}})
	hidden("the mouse leaves the window")
	hover()
	high = 100
	redrawStage(x)
	x.Move(scene.Point{X: 50, Y: 60})
	high = 1500
	redrawStage(x)
	hidden("the content was short for a while")
}

// Content that grows during a drag stays where it is, and the handle under the mouse.
func TestScrollbarWhileContentGrows(t *testing.T) {
	high, h := float32(1500), gpui.NewScrollHandle()
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		return Page(cx).Child(ScrollView("view", gpui.Div().H(gpui.Px(high)).ShrinkNone()).TrackScroll(h))
	})
	x.Scroll(scene.Point{X: 50, Y: 50}, scene.Point{Y: -600})
	x.Step()
	b, _ := thumbOf(x)
	at := middle(b)
	x.Down(at)
	high = 15000
	redrawStage(x)
	if y := h.Offset().Y; y != -600 {
		t.Fatalf("the content moves to %v", y)
	}
	x.Drag(scene.Point{X: at.X, Y: at.Y + 1})
	x.Step()
	if y := h.Offset().Y; y < -800 || y >= -600 {
		t.Errorf("one point further, the view is at %v", y)
	}
	x.Drag(scene.Point{X: at.X, Y: at.Y - 1})
	x.Step()
	if y := h.Offset().Y; y > -550 || y <= -600 {
		t.Errorf("one point back, the view is at %v", y)
	}
	x.Drag(scene.Point{X: at.X, Y: 299})
	x.Step()
	if y := h.Offset().Y; y != -14700 {
		t.Errorf("at the end, the view is at %v", y)
	}
	x.Drag(scene.Point{X: at.X, Y: 0})
	x.Step()
	if y := h.Offset().Y; y != 0 {
		t.Errorf("at the start, the view is at %v", y)
	}
}
