package ui

import (
	"fmt"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestTabs(t *testing.T) {
	selected, count, labels := 0, 3, 0
	var closed []int
	var after gpui.FocusHandle
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if after == (gpui.FocusHandle{}) {
			after = cx.FocusHandle()
		}
		var tabs []Tab
		for i := range count {
			tabs = append(tabs, Tab{Label: fmt.Sprint("Tab number ", i+labels), Dot: i == 1, Closable: true})
		}
		return Page(cx).Child(Tabs("tabs", selected, tabs...).
			OnSelect(func(i int, w *gpui.Window, _ *gpui.App) { selected = i; w.Refresh() }).
			OnClose(func(i int, _ *gpui.Window, _ *gpui.App) { closed = append(closed, i) })).
			Child(gpui.Div().ID("after").H(gpui.Px(10)).TrackFocus(after.TabStop(true)))
	})
	expect := func(what string, want int) {
		t.Helper()
		if x.Step(); selected != want {
			t.Errorf("%s selects %d, want %d", what, selected, want)
		}
	}
	x.Click("tab/2")
	expect("a click", 2)
	x.Click("tab/2", "close")
	if len(closed) != 1 || closed[0] != 2 {
		t.Errorf("%v were closed", closed)
	}
	x.Click("tab/1", "close")
	expect("closing another tab", 2)
	x.Window().Blur()
	x.Key("tab")
	x.Key("left")
	expect("Left", 1)
	x.Key("home")
	expect("Home", 0)
	x.Key("left")
	expect("Left at the start", 0)
	x.Key("end")
	expect("End", 2)
	x.Key("tab")
	if !after.IsFocused(x.Window()) {
		t.Error("Tab does not leave the tabs")
	}

	count = 20
	selected = 17
	redrawStage(x)
	inView := func() {
		t.Helper()
		if b := x.Bounds(fmt.Sprint("tab/", selected)); b.X < -0.1 || b.X+b.W > 400 {
			t.Errorf("the selected tab %d is at %v", selected, b)
		}
	}
	inView()
	selected = 0
	redrawStage(x)
	inView()
	x.Scroll(scene.Point{X: 100, Y: 10}, scene.Point{X: -300})
	x.Step()
	if b := x.Bounds("tab/0"); b.X > -200 {
		t.Errorf("scrolling leaves the first tab at %v", b)
	}

	selected = 4
	redrawStage(x)
	x.Scroll(scene.Point{X: 100, Y: 10}, scene.Point{X: -900})
	x.Step()
	before := x.Bounds("tab/2")
	count, selected = 19, 3 // a tab before the selected one closes
	labels = 1
	redrawStage(x)
	if b := x.Bounds("tab/2"); abs(b.X-before.X) > 5 {
		t.Errorf("a tab closes, and the others move from %v to %v", before, b)
	}
	selected = 2
	redrawStage(x)
	x.Resize(scene.Size{W: 700, H: 300}, 2)
	selected = 5
	redrawStage(x)
	x.Resize(scene.Size{W: 200, H: 300}, 2)
	x.Step()
	if b := x.Bounds("tab/5"); b.X < 0 || b.X+b.W > 200 {
		t.Errorf("in a smaller window, the selected tab is at %v", b)
	}
}

func TestSplitPane(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		var told float32
		x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
			s := SplitPane("split", gpui.Div().ID("first").SizeFull(), gpui.Div().ID("second").SizeFull()).
				Start(0.25).Min(80, 100).OnResize(func(f float32, _ *gpui.Window, _ *gpui.App) { told = f })
			if vertical {
				s.Vertical()
			}
			return Page(cx).Child(s)
		})
		size := func(b scene.Bounds) float32 {
			if vertical {
				return b.H
			}
			return b.W
		}
		total := size(x.Bounds("split"))
		expect := func(what string, first float32) {
			t.Helper()
			x.Step()
			a, b := size(x.Bounds("first")), size(x.Bounds("second"))
			if abs(a-first) > 1 || abs(a+b-total) > 1 {
				t.Errorf("vertical %v, %s: the sizes are %v and %v of %v, want %v", vertical, what, a, b, total, first)
			}
		}
		at := func(v float32) scene.Point {
			if vertical {
				return scene.Point{X: 50, Y: v}
			}
			return scene.Point{X: v, Y: 50}
		}
		expect("at the start", max(total/4, 80))
		grip := at(max(total/4, 80))
		x.Move(grip)
		want := platform.CursorResizeColumn
		if vertical {
			want = platform.CursorResizeRow
		}
		if c := x.Platform().Cursor(); c != want {
			t.Errorf("the cursor over the divider is %v", c)
		}
		x.Down(grip)
		x.Drag(at(150))
		x.Drag(at(160))
		expect("dragged", 160)
		if abs(told-160/total) > 0.01 {
			t.Errorf("OnResize gets %v", told)
		}
		x.Drag(at(5))
		expect("dragged too far back", 80)
		x.Drag(at(total + 50))
		expect("dragged too far", total-100)
		x.Up(at(total + 50))
		x.Move(at(120))
		expect("released", total-100)
		x.Down(at(total - 97))
		x.Drag(at(total - 110))
		x.Drag(at(total - 117))
		expect("taken beside the divider", total-120)
		x.Drag(at(total))
		x.Up(at(total))
		total = 200
		x.Resize(scene.Size{W: 200, H: 200}, 2)
		expect("in a smaller window", min(100, 200*(told)))
		total = 90
		x.Resize(scene.Size{W: 90, H: 90}, 2)
		expect("with no room for both", 40)
	}
}
