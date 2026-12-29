package gpui_test

import (
	"math"
	"strconv"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// equalRows shows a list of 300 × 400 points whose rows have the ID "row".
type equalRows struct {
	count, most int // most is the largest number of rows asked for at once
	height      float32
	handle      UniformListHandle
	style       func(*UniformListElement)
	clicks      log
}

func (v *equalRows) Render(*Window, *Context[equalRows]) Element {
	l := UniformList("list", v.count, func(from, to int, w *Window, cx *App) []Element {
		v.most = max(v.most, to-from)
		var rows []Element
		for i := from; i < to; i++ {
			rows = append(rows, Div().ID("row", i).H(Px(v.height)).OnClick(v.clicks.click(ElementID{Name: "row", Index: i}.String())))
		}
		return rows
	}).W(300).H(400).TrackScroll(v.handle)
	if v.style != nil {
		v.style(l)
	}
	return l
}

func showEqualRows(t testing.TB, count int, style func(*UniformListElement)) *gpuitest.Test[equalRows] {
	return gpuitest.New(t, scene.Size{W: 800, H: 600}, func(*Window, *Context[equalRows]) equalRows {
		return equalRows{count: count, height: 20, handle: NewUniformListHandle(), style: style}
	})
}

func hasRow(x interface{ Window() *Window }, i int) bool {
	_, err := x.Window().FindElement(ElementID{Name: "row", Index: i})
	return err == nil
}

func TestUniformListBuildsVisibleRows(t *testing.T) {
	x := showEqualRows(t, 100_000, nil)
	h := x.Root().handle
	for _, offset := range []float64{0, 7, 1_000_003.5, math.Inf(1)} {
		h.SetOffset(offset)
		x.Step()
		first := int(h.Offset() / 20)
		if !hasRow(x, first) || !hasRow(x, first+19) || hasRow(x, first-1) || hasRow(x, first+21) {
			t.Errorf("at %v the wrong rows are drawn", offset)
		}
		if b := x.Bounds("list", "row/"+strconv.Itoa(first)); b.W != 300 || b.H != 20 || float64(b.Y) != float64(first*20)-h.Offset() {
			t.Errorf("at %v row %d is at %v", offset, first, b)
		}
	}
	if x.Root().most > 22 {
		t.Errorf("%d rows were asked for", x.Root().most)
	}
	if !h.AtEnd() || h.Offset() != 100_000*20-400 || h.MaxOffset() != h.Offset() {
		t.Errorf("the end is at %v of %v", h.Offset(), h.MaxOffset())
	}
}

func TestUniformListScrollToItem(t *testing.T) {
	x := showEqualRows(t, 100_000, nil)
	h := x.Root().handle
	for _, c := range []struct {
		name string
		item int
		at   ScrollStrategy
		y    float32
	}{
		{"top", 50_000, ScrollTop, 0},
		{"center", 50_000, ScrollCenter, 190},
		{"bottom", 50_000, ScrollBottom, 380},
		{"nearest, visible", 49_990, ScrollNearest, 180},
		{"nearest, above", 40_000, ScrollNearest, 0},
		{"nearest, below", 50_000, ScrollNearest, 380},
		{"top, near the end", 99_999, ScrollTop, 380},
		{"center, near the start", 1, ScrollCenter, 20},
	} {
		h.ScrollToItem(c.item, c.at)
		x.Step()
		if y := x.Bounds("row/" + strconv.Itoa(c.item)).Y; y != c.y {
			t.Errorf("%s: the row is at %v, want %v", c.name, y, c.y)
		}
	}
	for item, want := range map[int]float64{-5: 0, 1 << 40: 100_000*20 - 400} {
		h.ScrollToItem(item, ScrollTop)
		if x.Step(); h.Offset() != want {
			t.Errorf("item %d scrolls to %v", item, h.Offset())
		}
	}
}

func TestUniformListChanges(t *testing.T) {
	x := showEqualRows(t, 1000, nil)
	v := x.Root()
	v.handle.SetOffset(math.Inf(1))
	x.Step()
	v.count = 100
	redraw(x)
	if v.handle.Offset() != 100*20-400 {
		t.Errorf("offset %v after rows were removed", v.handle.Offset())
	}
	v.height = 30
	redraw(x)
	if b := x.Bounds("row/" + strconv.Itoa(int(v.handle.Offset())/30+1)); b.H != 30 {
		t.Errorf("a taller row is at %v", b)
	}
	v.count = 3
	if redraw(x); v.handle.Offset() != 0 || !v.handle.AtEnd() {
		t.Errorf("offset %v when all rows fit", v.handle.Offset())
	}
	v.count = 0
	if redraw(x); hasRow(x, 0) || v.handle.Offset() != 0 {
		t.Error("an empty list shows a row")
	}
	v.count, v.height = 10, 0
	redraw(x)
	v.count = -4
	redraw(x)
}

func TestUniformListMouse(t *testing.T) {
	x := showEqualRows(t, 1000, nil)
	v := x.Root()
	x.Scroll(pt(10, 10), pt(0, -105))
	x.Move(pt(10, 10))
	x.Down(pt(10, 10))
	x.Up(pt(10, 10))
	v.clicks.expect(t, "a click after scrolling", "row 5")
	x.Down(pt(10, 10))
	v.count = 999 // the row under the mouse can be another one now
	redraw(x)
	x.Up(pt(10, 10))
	x.Scroll(pt(500, 10), pt(0, -50))
	if v.handle.Offset() != 105 {
		t.Errorf("scrolling elsewhere moved the list to %v", v.handle.Offset())
	}
	x.Send(ScrollEvent{Position: pt(10, 10), Delta: pt(0, 1e9), Precise: true})
	if v.handle.Offset() != 0 {
		t.Errorf("the start is at %v", v.handle.Offset())
	}
}

func TestUniformListPadding(t *testing.T) {
	x := showEqualRows(t, 100, func(l *UniformListElement) { l.P(8).Border(2) })
	h := x.Root().handle
	if b := x.Bounds("row/0"); b != bounds(10, 10, 280, 20) {
		t.Errorf("the first row is at %v", b)
	}
	h.SetOffset(math.Inf(1))
	x.Step()
	if b := x.Bounds("row/99"); b != bounds(10, 370, 280, 20) {
		t.Errorf("the last row is at %v", b)
	}
	if !hasRow(x, 80) {
		t.Error("the row in the padding is missing")
	}
}

func TestUniformListPrecision(t *testing.T) {
	x := showEqualRows(t, 10_000_000, nil)
	h := x.Root().handle
	h.SetOffset(math.Inf(1))
	x.Step()
	for range 5 {
		x.Scroll(pt(10, 10), pt(0, 0.5))
	}
	for i := range 19 {
		if b := x.Bounds("row/" + strconv.Itoa(9_999_980+i)); b != bounds(0, float32(i*20)+2.5, 300, 20) {
			t.Fatalf("row %d is at %v", i, b)
		}
	}
}

func TestUniformListRowState(t *testing.T) {
	h := NewUniformListHandle()
	x := show(t, func() Element {
		return UniformList("list", 100, func(from, to int, w *Window, cx *App) []Element {
			rows := make([]Element, 0, to-from)
			for i := from; i < to; i++ { // a row without an ID is known by its number
				rows = append(rows, Div().H(50).OverflowYScroll().Child(Div().ShrinkNone().H(200).Child(Div().ID("inner", i).H(10))))
			}
			return rows
		}).W(100).H(200).TrackScroll(h)
	})
	x.Scroll(pt(5, 60), pt(0, -30))
	if y := x.Bounds("inner/1").Y; y != 20 {
		t.Fatalf("the content of row 1 is at %v", y)
	}
	h.SetOffset(50)
	x.Step()
	if a, b := x.Bounds("inner/1").Y, x.Bounds("inner/2").Y; a != -30 || b != 50 {
		t.Errorf("after scrolling, the contents of rows 1 and 2 are at %v and %v", a, b)
	}
}

func TestUniformListInOther(t *testing.T) { // scrolling goes on to the outer element at the end
	outer, h := NewScrollHandle(), NewUniformListHandle()
	x := show(t, func() Element {
		return Div().Size(200).OverflowYScroll().TrackScroll(outer).Children(
			UniformList("list", 6, func(from, to int, w *Window, cx *App) []Element {
				var rows []Element
				for range to - from {
					rows = append(rows, Div().H(20))
				}
				return rows
			}).H(100).ShrinkNone().TrackScroll(h),
			Div().H(1000).ShrinkNone())
	})
	for _, want := range [][2]float64{{20, 0}, {20, -30}} {
		x.Scroll(pt(5, 5), pt(0, -30))
		if got := [2]float64{h.Offset(), float64(outer.Offset().Y)}; got != want {
			t.Errorf("offsets %v, want %v", got, want)
		}
	}
}

func TestListAllocations(t *testing.T) {
	x := showEqualRows(t, 100_000, nil)
	v := x.Root()
	offset := 0.0
	step := func() {
		offset += 13
		v.handle.SetOffset(offset)
		x.Step()
	}
	for range 200 {
		step()
	}
	app := 21*4 + 8 // the rows' handlers, their names, and the growing slice above
	if n := testing.AllocsPerRun(100, step); n >= float64(100+app) {
		t.Errorf("%v allocations in a frame", n)
	}
}

// Rows without an ID are known by their number and the number of rows, so a press
// is forgotten when rows come or go.
func TestUniformListPress(t *testing.T) {
	count, clicks := 100, 0
	x := show(t, func() Element {
		return UniformList("list", count, func(from, to int, _ *Window, _ *App) (rows []Element) {
			for range to - from {
				rows = append(rows, Div().H(20).OnClick(func(ClickEvent, *Window, *App) { clicks++ }))
			}
			return rows
		}).W(100).H(200)
	})
	for _, change := range []int{0, 1} {
		x.Move(pt(10, 10))
		x.Down(pt(10, 10))
		count += change
		redraw(x)
		x.Up(pt(10, 10))
		if clicks != 1 {
			t.Errorf("%d clicks after %d rows were added", clicks, change)
		}
	}
}
