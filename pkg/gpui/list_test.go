package gpui_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type listItem struct {
	id     int
	height float32
}

// unequalRows shows a list of 300 × 400 points in which row i has the ID "row"
// and the number of its item.
type unequalRows struct {
	items []listItem
	next  int
	state ListState
	built int
	view  float32

	closing bool // a row closes the window
	color   Color
}

func (v *unequalRows) Render(*Window, *Context[unequalRows]) Element {
	v.built = 0
	return List("list", v.state, func(i int, w *Window, cx *App) Element {
		v.built++
		if v.closing {
			cx.Dispatch(func(*App) { w.Close() })
		}
		return Div().ID("row", v.items[i].id).H(Px(v.items[i].height)).Bg(v.color)
	}).W(300).H(Px(v.view))
}

// splice changes items and tells the list.
func (v *unequalRows) splice(from, to int, heights ...float32) {
	var items []listItem
	for _, h := range heights {
		items = append(items, listItem{v.next, h})
		v.next++
	}
	v.items = slices.Replace(v.items, from, to, items...)
	v.state.Splice(from, to, len(heights))
}

func showUnequalRows(t testing.TB, align ListAlignment, overdraw float32, heights ...float32) (*gpuitest.Test[unequalRows], *unequalRows) {
	x := gpuitest.New(t, scene.Size{W: 800, H: 600}, func(*Window, *Context[unequalRows]) unequalRows {
		v := unequalRows{state: NewListState(0, align, overdraw), view: 400}
		v.splice(0, 0, heights...)
		return v
	})
	return x, x.Root()
}

func repeat(n int, heights ...float32) []float32 { return slices.Repeat(heights, n) }

// rowY returns where the row of an item is, or NaN if it was not built.
func rowY(x *gpuitest.Test[unequalRows], id int) float32 {
	b, err := x.Window().FindElement(ElementID{Name: "row", Index: id})
	if err != nil {
		return float32(math.NaN())
	}
	return b.Y
}

func TestListBuildsVisibleRows(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(50_000, 30, 50)...)
	if v.built > 12 {
		t.Errorf("%d rows were built", v.built)
	}
	v.state.ScrollTo(ListOffset{60_000, 10})
	x.Step()
	if v.built > 13 || rowY(x, 60_000) != -10 || rowY(x, 60_001) != 20 {
		t.Errorf("%d rows were built, row 60000 is at %v", v.built, rowY(x, 60_000))
	}
	x, v = showUnequalRows(t, AlignTop, 100, repeat(500, 30, 50)...)
	v.state.ScrollTo(ListOffset{100, 0})
	if x.Step(); rowY(x, 97) != -130 || rowY(x, 112) != 480 || v.built > 20 {
		t.Errorf("with overdraw, %d rows were built from %v to %v", v.built, rowY(x, 97), rowY(x, 112))
	}
}

func TestListChangesAboveTheView(t *testing.T) {
	for _, overdraw := range []float32{0, 300} {
		x, v := showUnequalRows(t, AlignTop, overdraw, repeat(500, 30, 50)...)
		v.state.ScrollTo(ListOffset{100, 10})
		x.Step()
		check := func(name string) {
			t.Helper()
			redraw(x)
			if y := rowY(x, 102); y != 70 {
				t.Errorf("%s: row 102 is at %v", name, y)
			}
		}
		check("start")
		v.splice(0, 0, 10, 20, 30)
		check("rows were added above")
		v.splice(20, 40)
		check("rows were removed above")
		for i := range 60 {
			v.items[i].height = 77
		}
		v.state.Remeasure(0, 60)
		check("rows grew above")
		i := v.state.Top().Item
		v.splice(i, i+1)
		check("the row at the top was removed")
		v.splice(i-5, i+1, 5, 6)
		check("rows around the top were replaced")
	}
}

func TestListStart(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0)
	v.splice(0, 0, repeat(30, 50)...)
	if x.Step(); rowY(x, 0) != 0 {
		t.Errorf("the first row is at %v after the first rows came", rowY(x, 0))
	}
	v.splice(0, 0, 40)
	if x.Step(); rowY(x, 30) != 0 {
		t.Errorf("a new first row is at %v", rowY(x, 30))
	}
	v.state.ScrollBy(-5) // the user has been here
	x.Step()
	v.splice(0, 0, 60)
	if x.Step(); rowY(x, 30) != 0 {
		t.Errorf("the row at the top moved to %v", rowY(x, 30))
	}
}

func TestListEnds(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 30, 50)...)
	v.state.ScrollBy(1e9)
	if x.Step(); rowY(x, 199) != 350 || !v.state.AtEnd() {
		t.Errorf("the last row is at %v", rowY(x, 199))
	}
	if x.Send(ScrollEvent{Position: pt(5, 5), Delta: pt(0, -5), Precise: true}); rowY(x, 199) != 350 {
		t.Errorf("scrolled beyond the end, to %v", rowY(x, 199))
	}
	v.splice(150, 200)
	if x.Step(); rowY(x, 149) != 350 {
		t.Errorf("after rows at the end were removed, the last is at %v", rowY(x, 149))
	}
	x.Scroll(pt(5, 5), pt(0, 1e6))
	if rowY(x, 0) != 0 || v.state.AtEnd() {
		t.Errorf("the first row is at %v", rowY(x, 0))
	}
	v.splice(2, 150)
	if x.Step(); rowY(x, 1) != 30 || !v.state.AtEnd() {
		t.Errorf("a short list has row 1 at %v", rowY(x, 1))
	}
	v.splice(0, 2)
	x.Step()
	v.splice(0, 0, 500)
	if x.Step(); rowY(x, v.items[0].id) != 0 {
		t.Error("the list does not come back after it was empty")
	}
}

func TestListAlignBottom(t *testing.T) {
	x, v := showUnequalRows(t, AlignBottom, 0, 30, 50)
	if rowY(x, 0) != 320 || rowY(x, 1) != 350 {
		t.Errorf("a short list starts at %v", rowY(x, 0))
	}
	v.splice(2, 2, repeat(20, 60)...)
	if x.Step(); rowY(x, 21) != 340 || !v.state.Following() {
		t.Errorf("a long list ends at %v", rowY(x, 21))
	}
	x.Scroll(pt(5, 5), pt(0, 25))
	v.splice(22, 22, 60)
	if x.Step(); rowY(x, 21) != 365 || v.state.Following() {
		t.Errorf("after scrolling up, a new row moved row 21 to %v", rowY(x, 21))
	}
}

func TestListFollowsEnd(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(20, 60)...)
	v.state.FollowEnd(true)
	x.Step()
	bottom := func() float32 { return rowY(x, v.items[len(v.items)-1].id) + v.items[len(v.items)-1].height }
	for range 30 { // text streams into the last row, which becomes higher than the view
		v.items[19].height += 17.5
		redraw(x)
		if bottom() != 400 || !v.state.Following() {
			t.Fatalf("the end is at %v", bottom())
		}
	}
	x.Scroll(pt(5, 5), pt(0, 30))
	v.items[19].height += 100
	if redraw(x); bottom() != 530 || v.state.Following() {
		t.Errorf("after scrolling up the end is at %v", bottom())
	}
	x.Scroll(pt(5, 5), pt(0, -200))
	v.splice(20, 20, 40)
	if x.Step(); bottom() != 400 || !v.state.Following() {
		t.Errorf("after scrolling back the end is at %v", bottom())
	}
	v.state.FollowEnd(false)
	v.splice(21, 21, 40)
	if x.Step(); rowY(x, v.items[20].id) != 360 {
		t.Errorf("without following, the row before the new one is at %v", rowY(x, v.items[20].id))
	}
}

func TestListStaysWhilePressed(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(20, 60)...)
	v.state.FollowEnd(true)
	x.Step()
	mouse := func(kind platform.MouseKind, x1, y float32) {
		x.Send(platform.MouseEvent{Kind: kind, Position: pt(x1, y), ClickCount: 1})
		x.Step()
	}
	grow := func() (top float32) {
		v.items[19].height += 50
		redraw(x)
		return rowY(x, v.items[19].id)
	}
	top := rowY(x, v.items[19].id)
	mouse(platform.MouseDown, 5, 390)
	mouse(platform.MouseDrag, 7, 391)
	if at := grow(); at != top || !v.state.Following() {
		t.Errorf("while the button is down, the last row moves from %v to %v", top, at)
	}
	if mouse(platform.MouseUp, 7, 391); rowY(x, v.items[19].id) != top-50 {
		t.Errorf("after a click, the last row is at %v", rowY(x, v.items[19].id))
	}
	top -= 50
	mouse(platform.MouseDown, 5, 390)
	mouse(platform.MouseDrag, 50, 390)
	grow()
	mouse(platform.MouseUp, 50, 390)
	if at := grow(); at != top || v.state.Following() {
		t.Errorf("after a drag, the last row moves from %v to %v", top, at)
	}
	x.Scroll(pt(5, 5), pt(0, -500))
	if x.Step(); !v.state.Following() {
		t.Error("the list does not follow its end again")
	}
	mouse(platform.MouseDown, 5, 390)
	mouse(platform.MouseDrag, 50, 390)
	if mouse(platform.MouseMove, 60, 390); !v.state.Following() { // the release was elsewhere
		t.Error("a drag that ends at the end of the list stops it")
	}
}

func TestShortListStaysWhilePressed(t *testing.T) {
	x, v := showUnequalRows(t, AlignBottom, 0, 100, 100, 100)
	mouse := func(kind platform.MouseKind) {
		x.Send(platform.MouseEvent{Kind: kind, Position: pt(5, 390), ClickCount: 1})
		x.Step()
	}
	mouse(platform.MouseDown)
	for _, more := range []float32{50, 300} { // within the space above, and past it
		v.items[2].height += more
		if redraw(x); rowY(x, v.items[0].id) != 100 {
			t.Errorf("the first row moves to %v", rowY(x, v.items[0].id))
		}
		if v.state.AtEnd() {
			t.Error("the end is out of view, but AtEnd reports true")
		}
	}
	if mouse(platform.MouseUp); rowY(x, v.items[2].id) != -50 {
		t.Errorf("after the release, the last row is at %v", rowY(x, v.items[2].id))
	}
}

func TestListKeepsItsPlaceAfterADrag(t *testing.T) {
	x, v := showUnequalRows(t, AlignBottom, 0, repeat(50, 100)...)
	drag := func(y float32) {
		x.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: pt(5, y), ClickCount: 1})
		x.Send(platform.MouseEvent{Kind: platform.MouseDrag, Position: pt(60, y), ClickCount: 1})
	}
	drag(390)
	v.splice(50, 50, 100)
	if x.Step(); v.state.Top() != (ListOffset{Item: 46}) {
		t.Errorf("a new row during a drag moves the list to %v", v.state.Top())
	}
	for name, scroll := range map[string]func(v *unequalRows){
		"ScrollBy":       func(v *unequalRows) { v.state.ScrollBy(5000) },
		"ScrollToEnd":    func(v *unequalRows) { v.state.ScrollToEnd() },
		"ScrollToReveal": func(v *unequalRows) { v.state.ScrollToReveal(1) },
	} {
		x, v = showUnequalRows(t, AlignBottom, 0, 50, 50)
		drag(310)
		v.items[0].height = 1000
		redraw(x)
		if y := rowY(x, v.items[0].id); y != 300 {
			t.Errorf("the pressed row moves to %v", y)
		}
		v.state.ScrollBy(100)
		if x.Step(); rowY(x, v.items[0].id) != 200 {
			t.Errorf("scrolling by 100 moves the row to %v", rowY(x, v.items[0].id))
		}
		scroll(v)
		if x.Step(); rowY(x, v.items[1].id) != 350 || !v.state.AtEnd() {
			t.Errorf("%s: the last row is at %v", name, rowY(x, v.items[1].id))
		}
	}
}

func TestPressedRowStays(t *testing.T) {
	for name, change := range map[string]func(v *unequalRows){
		"a new row above":           func(v *unequalRows) { v.splice(0, 0, 60) },
		"a new row out of view":     func(v *unequalRows) { v.splice(0, 0, 500) },
		"another row above":         func(v *unequalRows) { v.splice(0, 1, 60) },
		"a row above that grows":    func(v *unequalRows) { v.items[0].height += 60 },
		"a row above that shrinks":  func(v *unequalRows) { v.items[0].height -= 10 },
		"a row below that grows":    func(v *unequalRows) { v.items[2].height += 60 },
		"rows above and one behind": func(v *unequalRows) { v.splice(3, 3, 30); v.splice(0, 0, 60, 70) },
	} {
		for _, height := range []float32{50, 150} {
			x, v := showUnequalRows(t, AlignBottom, 0, height, height, height)
			id := v.items[1].id
			before := rowY(x, id)
			x.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: pt(5, before+5), ClickCount: 1})
			x.Send(platform.MouseEvent{Kind: platform.MouseDrag, Position: pt(60, before+5), ClickCount: 1})
			change(v)
			redraw(x)
			if x.Step(); rowY(x, id) != before {
				t.Errorf("%s: the pressed row of %v points moves from %v to %v", name, height, before, rowY(x, id))
			}
		}
	}
}

func TestListFollowsPressesElsewhere(t *testing.T) {
	state, height, shown := NewListState(1, AlignTop, 0), float32(500), true
	x := show(t, func() Element {
		d := Div().W(200).H(400).Flex().Child(Div().W(50).HFull())
		if shown {
			d.Child(List("l", state, func(int, *Window, *App) Element { return Div().H(Px(height)) }).Flex1().HFull())
		}
		return d
	})
	state.FollowEnd(true)
	x.Step()
	grow := func() bool {
		height += 100
		redraw(x)
		return state.AtEnd()
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: pt(10, 10), ClickCount: 1})
	if !grow() {
		t.Error("a press beside the list stops it")
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: pt(10, 10), ClickCount: 1})
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: pt(100, 10), ClickCount: 1})
	if grow() {
		t.Error("a press on a row does not stop the list")
	}
	shown = false
	redraw(x)
	x.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: pt(100, 10), ClickCount: 1})
	shown = true
	redraw(x)
	if !grow() {
		t.Error("a list that missed the release does not follow its end")
	}
}

func TestListReveal(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 30, 50)...)
	v.items[150].height = 900
	for _, c := range []struct {
		row int
		y   float32
	}{{3, 110}, {30, 370}, {29, 320}, {5, 0}, {6, 50}, {150, 0}, {199, 350}, {1000, 350}, {-1, 0}} {
		v.state.ScrollToReveal(c.row)
		x.Step()
		if y := rowY(x, min(max(c.row, 0), 199)); y != c.y {
			t.Errorf("row %d is at %v, want %v", c.row, y, c.y)
		}
	}
	v.state.ScrollTo(ListOffset{})
	x.Step()
	v.state.ScrollToReveal(100)
	if x.Step(); hasRow(x, 0) {
		t.Error("a row that was only measured can be found")
	}
	x.Scroll(pt(5, 5), pt(0, -10))
	v.state.ScrollToReveal(0)
	if x.Step(); rowY(x, 0) != 0 {
		t.Errorf("a row that is cut off is at %v", rowY(x, 0))
	}
}

func TestListResize(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 30, 50)...)
	v.state.ScrollTo(ListOffset{40, 7})
	x.Step()
	for i := range v.items {
		v.items[i].height *= 1.7 // the text wraps differently
	}
	v.view = 250
	if redraw(x); rowY(x, 40) != -7 {
		t.Errorf("the row at the top is at %v", rowY(x, 40))
	}
	v.view = 0
	redraw(x)
	v.view = 250
	if redraw(x); rowY(x, 40) != -7 {
		t.Errorf("after the list had no height, the row is at %v", rowY(x, 40))
	}
}

func TestListReportsScrolling(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 100, repeat(100, 50)...)
	var got []ListScroll
	v.state.OnScroll(func(e ListScroll, _ *Window, _ *App) { got = append(got, e) })
	x.Scroll(pt(5, 5), pt(0, -10))
	redraw(x)
	x.RunUntilParked()
	x.Scroll(pt(5, 5), pt(0, -10000))
	x.RunUntilParked()
	if want := []ListScroll{{0, 9, 100, false, false}, {92, 100, 100, true, false}}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestListPixelOffset(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 30, 50)...)
	v.state.MeasureAll()
	redraw(x)
	v.state.ScrollTo(ListOffset{100, 5})
	x.Step()
	if at, end := v.state.PixelOffset(); at != 4005 || end != 8000-400 {
		t.Errorf("the offset is %v of %v", at, end)
	}
	if b, ok := v.state.ItemBounds(101); !ok || b != bounds(0, 25, 300, 50) {
		t.Errorf("row 101 is at %v, %v", b, ok)
	}
	if _, ok := v.state.ItemBounds(5); ok {
		t.Error("a row that is not built has a place")
	}
}

func TestListCannotChangeWhileDrawn(t *testing.T) {
	s := NewListState(5, AlignTop, 0)
	show(t, func() Element {
		return List("list", s, func(i int, w *Window, cx *App) Element {
			mustPanic(t, "while its rows", func() { s.Splice(0, 1, 0) })
			return Div().H(10)
		}).H(100)
	})
}

// TestListModel compares the list with a model that knows every height: whatever
// the changes, the rows in view stay in place, follow each other without a gap,
// and fill the view.
func TestListModel(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	height := func() float32 {
		return []float32{float32(r.IntN(120)), 0, 20.5, float32(r.IntN(1500))}[min(r.IntN(12), 11)/4+r.IntN(2)*r.IntN(2)]
	}
	x, v := showUnequalRows(t, AlignTop, 50)
	some := func(n int) (h []float32) {
		for range n {
			h = append(h, height())
		}
		return h
	}
	v.splice(0, 0, some(300)...)
	x.Step()
	for step := range 5000 {
		visible := map[int]float32{}
		for i, it := range v.items {
			if b, ok := v.state.ItemBounds(i); ok && b.Y+b.H > 0 && b.Y < 400 && b.H > 0 {
				visible[it.id] = b.Y
			}
		}
		n, moved, what := len(v.items), float32(0), ""
		wasEnd := v.state.AtEnd()
		switch k := r.IntN(10); {
		case k < 4 && n > 0:
			from := r.IntN(n)
			to := min(from+r.IntN(4), n)
			top := v.state.Top().Item
			if to > top {
				from, to = min(from, max(top-1, 0)), max(top-1, 0)
				from = min(from, to)
			}
			count := r.IntN(4)
			what = "splice " + strconv.Itoa(from) + " " + strconv.Itoa(to) + " " + strconv.Itoa(count)
			v.splice(from, to, some(count)...)
		case k < 5:
			what = "append"
			v.splice(n, n, some(3)...)
		case k < 9:
			moved = float32(r.IntN(1200)-600) / 2
			what = "scroll " + strconv.Itoa(int(moved))
			v.state.ScrollBy(moved)
		default:
			what = "jump"
			v.state.ScrollTo(ListOffset{r.IntN(n + 1), float32(r.IntN(50))})
			visible = nil
		}
		redraw(x)
		at, end := v.state.Top(), v.state.AtEnd()
		y, total := -at.Offset, float32(0)
		for i, it := range v.items {
			total += it.height
			if i < at.Item {
				continue
			}
			if b, ok := v.state.ItemBounds(i); y < 400 && (!ok || b.Y != y || b.H != it.height) {
				t.Fatalf("step %d, %s: row %d is at %v (%v), want %v and height %v", step, what, i, b, ok, y, it.height)
			}
			y += it.height
		}
		if at.Item < 0 || at.Offset < 0 || y < min(total, 400) || end != (y <= 400.5) {
			t.Fatalf("step %d, %s: top %v, the end is at %v, %v", step, what, at, y, end)
		}
		if end || wasEnd || at == (ListOffset{}) {
			continue // the ends limit the movement
		}
		for i, it := range v.items {
			if b, ok := v.state.ItemBounds(i); ok && b.H > 0 {
				if before, was := visible[it.id]; was && b.Y != before-moved {
					t.Fatalf("step %d, %s: row %d moved from %v to %v", step, what, i, before, b.Y)
				}
			}
		}
	}
}

func BenchmarkListScroll100k(b *testing.B) {
	x, v := showUnequalRows(b, AlignTop, 200, repeat(50_000, 30, 50)...)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if v.state.ScrollBy(13); i%7000 == 6999 {
			v.state.ScrollTo(ListOffset{i % 90_000, 0})
		}
		x.Step()
	}
}

func TestRowsFillTheWidth(t *testing.T) {
	row := func(i int) Element {
		return Div().ID("row", i).Flex().JustifyEnd().Mt(4).Child(Div().ID("end", i).W(50).H(20))
	}
	x := show(t, func() Element {
		return Div().FlexCol().Children(
			UniformList("equal", 9, func(from, to int, _ *Window, _ *App) (rows []Element) {
				for i := from; i < to; i++ {
					rows = append(rows, row(i))
				}
				return rows
			}).W(300).H(100),
			List("unequal", NewListState(9, AlignTop, 0), func(i int, _ *Window, _ *App) Element { return row(i) }).W(300).H(100))
	})
	for i, list := range []string{"equal", "unequal"} {
		if r, e := x.Bounds(list, "row/1"), x.Bounds(list, "end/1"); r != bounds(0, float32(100*i+28), 300, 20) || e.X != 250 {
			t.Errorf("%s: row 1 is at %v, and its content at %v", list, r, e)
		}
	}
}

func TestListSwipeSideways(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 50)...)
	if x.Scroll(pt(5, 5), pt(-60, 0)); v.state.Top() != (ListOffset{}) {
		t.Errorf("a horizontal swipe scrolled to %v", v.state.Top())
	}

	// A row that scrolls sideways leaves vertical swipes to the list.
	s, inner := NewListState(50, AlignTop, 0), NewScrollHandle()
	y := show(t, func() Element {
		return List("list", s, func(i int, _ *Window, _ *App) Element {
			d := Div().H(50).OverflowXScroll().Child(Div().W(150).H(50).ShrinkNone())
			if i == 0 {
				d.TrackScroll(inner)
			}
			return d
		}).W(100).H(200)
	})
	swipe := func(dx, dy float32) {
		y.Send(ScrollEvent{Position: pt(5, 5), Delta: pt(dx, dy), Precise: true})
		y.Step()
	}
	for range 5 {
		swipe(-25, 0)
	}
	if s.Top() != (ListOffset{}) || inner.Offset().X != -50 {
		t.Errorf("sideways, the list is at %v and the row at %v", s.Top(), inner.Offset())
	}
	if swipe(0, -30); s.Top() != (ListOffset{0, 30}) || inner.Offset().X != -50 {
		t.Errorf("down, the list is at %v and the row at %v", s.Top(), inner.Offset())
	}
}

func TestListSpliceBeforeAFrame(t *testing.T) {
	for _, overdraw := range []float32{0, 200} {
		at := func(item int) (*gpuitest.Test[unequalRows], *unequalRows) {
			x, v := showUnequalRows(t, AlignTop, overdraw, repeat(200, 20)...)
			v.state.ScrollTo(ListOffset{item, 0})
			x.Step()
			return x, v
		}
		check := func(name string, x *gpuitest.Test[unequalRows], id int, want float32) {
			t.Helper()
			if x.Step(); rowY(x, id) != want {
				t.Errorf("overdraw %v, %s: row %d is at %v, want %v", overdraw, name, id, rowY(x, id), want)
			}
		}
		x, v := at(40)
		v.state.ScrollTo(ListOffset{50, 0})
		v.splice(50, 51)
		check("a jump", x, 51, 0)

		x, v = at(40)
		v.state.ScrollBy(10)
		v.splice(40, 41)
		check("a scroll", x, 41, 10)

		x, v = at(40)
		v.splice(40, 62)
		check("all rows in view are removed", x, 62, 0)

		x, v = at(40)
		v.splice(45, 45, 20, 20)
		v.splice(40, 47)
		check("rows come and go", x, 45, 100)

		x, v = at(40)
		v.splice(40, 41)
		v.splice(40, 41)
		check("two rows, one after the other", x, 42, 40)
	}
}

func TestListRevealAfterSplice(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(200, 20)...)
	v.state.ScrollBy(1)
	v.state.ScrollToReveal(100)
	v.splice(0, 0, 20, 20)
	if x.Step(); rowY(x, 100) != 380 {
		t.Errorf("the revealed row is at %v", rowY(x, 100))
	}
	v.state.ScrollToReveal(10)
	v.splice(5, 20) // it is gone
	if x.Step(); rowY(x, 100) != 380 {
		t.Errorf("without the row to reveal, row 100 is at %v", rowY(x, 100))
	}
}

func TestListInvalidPlaces(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 20)...)
	for _, offset := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		v.state.ScrollTo(ListOffset{50, float32(offset)})
		if got := v.state.Top(); got != (ListOffset{50, 0}) {
			t.Errorf("offset %v scrolls to %v", offset, got)
		}
		v.state.ScrollBy(float32(math.NaN()))
		if x.Step(); rowY(x, 50) != 0 {
			t.Errorf("offset %v: the row is at %v", offset, rowY(x, 50))
		}
	}
}

func TestListInOther(t *testing.T) { // scrolling goes on to the outer element at the ends
	outer, s := NewScrollHandle(), NewListState(6, AlignTop, 0)
	x := show(t, func() Element {
		return Div().Size(200).OverflowYScroll().TrackScroll(outer).Children(
			List("list", s, func(int, *Window, *App) Element { return Div().H(20) }).H(100).ShrinkNone(),
			Div().H(1000).ShrinkNone())
	})
	for _, c := range []struct{ by, list, outer float32 }{{-30, 20, 0}, {-30, 20, -30}, {10, 10, -30}, {30, 0, -30}, {10, 0, -20}} {
		x.Scroll(pt(5, 5), pt(0, c.by))
		if at, _ := s.PixelOffset(); float32(at) != c.list || outer.Offset().Y != c.outer {
			t.Errorf("after %v the offsets are %v and %v, want %v and %v", c.by, at, outer.Offset().Y, c.list, c.outer)
		}
	}
}

func TestListPadding(t *testing.T) {
	s := NewListState(20, AlignTop, 0)
	x := show(t, func() Element {
		return List("list", s, func(i int, _ *Window, _ *App) Element { return Div().ID("row", i).H(50) }).
			W(300).H(200).Pt(10).Pr(20).Pb(30).Pl(40).Border(2)
	})
	if got := x.Bounds("list", "row/0"); got != bounds(42, 12, 236, 50) {
		t.Errorf("the first row is at %v", got)
	}
	s.ScrollToEnd()
	x.Step()
	if got := x.Bounds("list", "row/19"); got != bounds(42, 118, 236, 50) {
		t.Errorf("the last row is at %v", got)
	}
	if !hasRow(x, 16) || hasRow(x, 15) { // which ends 32 points above row 19, in the padding
		t.Error("the wrong rows are built in the padding")
	}
}

// Heights are whole pixels, so rows do not drift from their pixels.
func TestListWholePixels(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 20.3)...)
	v.state.MeasureAll()
	redraw(x)
	if y := rowY(x, 10); y != 205 {
		t.Errorf("row 10 is at %v", y)
	}
	if _, end := v.state.PixelOffset(); end != 100*20.5-400 {
		t.Errorf("the end is at %v", end)
	}
}

func TestListMeasuresWhatChanged(t *testing.T) {
	s, width, built := NewListState(500, AlignTop, 0).MeasureAll(), float32(300), 0
	x := show(t, func() Element {
		return List("list", s, func(i int, _ *Window, _ *App) Element {
			built++
			return Div().ID("row", i).WFull().Child(Text("some words that wrap"))
		}).W(Px(width)).H(100)
	})
	expect := func(name string, least, most int) {
		t.Helper()
		if redraw(x); built < least || built > most {
			t.Errorf("%s: %d rows were built, want %d to %d", name, built, least, most)
		}
		built = 0
	}
	_, wide := s.PixelOffset()
	built = 0
	expect("no change", 1, 20)
	s.Remeasure(499, 500)
	expect("one row changed", 2, 21)
	s.Splice(500, 500, 3)
	expect("rows were added", 4, 23)
	width = 60
	expect("a new width", 503, 523)
	if _, narrow := s.PixelOffset(); narrow < 1.5*wide {
		t.Errorf("the end is at %v, and before the text wrapped at %v", narrow, wide)
	}
	if hasRow(x, 400) {
		t.Error("a row that was only measured can be found")
	}
}

func TestListCloses(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 20)...)
	calls := 0
	v.state.OnScroll(func(ListScroll, *Window, *App) { calls++ })
	v.state.ScrollBy(100)
	x.RunUntilParked()
	v.closing = true
	v.state.ScrollBy(100)
	x.Platform().Step()
	x.App().Dispatch(func(*App) {})
	x.Platform().Step()
	if calls != 1 {
		t.Errorf("%d calls, want that before the window closed", calls)
	}
}

func TestListManyEmptyRows(t *testing.T) {
	n := 20_000
	s := NewListState(n, AlignTop, 0)
	start := time.Now()
	x := show(t, func() Element {
		return List("list", s, func(i int, _ *Window, _ *App) Element {
			if i < n-2 {
				return Div()
			}
			return Div().ID("row", i).H(20)
		}).W(100).H(100)
	})
	if b := x.Bounds("list", "row/"+strconv.Itoa(n-1)); b.Y != 20 {
		t.Errorf("the last row is at %v", b)
	}
	if d := time.Since(start); d > 500*time.Millisecond && !testing.Short() {
		t.Errorf("%d rows took %v", n, d)
	}
}

// The row with the focus receives keys while it is out of view.
func TestListFocusOutOfView(t *testing.T) {
	const n = 100
	handles, keys := map[int]FocusHandle{}, map[int]int{}
	state, uniform := NewListState(n, AlignTop, 0), NewUniformListHandle()
	row := func(i int, cx *App) Element {
		h, ok := handles[i]
		if !ok {
			h = cx.FocusHandle().TabStop(true)
			handles[i] = h
		}
		return Div().ID("row", i).H(20).TrackFocus(h).OnKeyDown(func(KeyEvent, *Window, *App) { keys[i]++ })
	}
	lists := map[string]struct {
		list   func() Element
		scroll func(item int)
	}{
		"List": {func() Element {
			return List("list", state, func(i int, _ *Window, cx *App) Element { return row(i, cx) }).W(100).H(200)
		}, func(i int) { state.ScrollTo(ListOffset{i, 0}) }},
		"UniformList": {func() Element {
			return UniformList("list", n, func(from, to int, _ *Window, cx *App) (rows []Element) {
				for i := from; i < to; i++ {
					rows = append(rows, row(i, cx))
				}
				return rows
			}).W(100).H(200).TrackScroll(uniform)
		}, func(i int) { uniform.ScrollToItem(i, ScrollTop) }},
	}
	for name, l := range lists {
		clear(handles)
		clear(keys)
		x := show(t, l.list)
		press := func(item, want int) {
			t.Helper()
			if x.Key("a"); keys[item] != want {
				t.Errorf("%s: row %d received %d keys, want %d", name, item, keys[item], want)
			}
		}
		l.scroll(50)
		x.Step()
		handles[52].Focus(x.Window())
		x.Step()
		press(52, 1)
		for i, top := range []int{0, 90, 51} {
			l.scroll(top)
			x.Step()
			press(52, i+2)
			if b := x.Bounds("list", "row/52"); top != 51 && b.Y < 200 && b.Y+b.H > 0 {
				t.Errorf("%s: with row %d at the top, row 52 is at %v", name, top, b)
			}
		}
		l.scroll(0)
		x.Step()
		if name == "List" {
			state.Splice(10, 10, 5)
			handles[57] = handles[52] // the app's rows move as well
			delete(handles, 52)
			x.Step()
			press(57, 1)
			state.Splice(10, 15, 0)
			handles[52] = handles[57]
			delete(handles, 57)
			x.Step()
			press(52, 5)
		}
		x.Window().Blur()
		redraw(x)
		redraw(x)
		if hasRow(x, 52) {
			t.Errorf("%s: row 52 is built without the focus", name)
		}
	}
}

// A swipe is hardly ever straight. The area that scrolls along its main axis moves.
func TestSwipesAskew(t *testing.T) {
	inner, outer := NewScrollHandle(), NewScrollHandle()
	var state ListState
	list := func(row func() Element) Element {
		return List("list", state, func(int, *Window, *App) Element { return row() }).W(100).H(100).ShrinkNone()
	}
	wide := func(e Element) Element {
		return Div().Flex().W(150).OverflowXScroll().TrackScroll(outer).Children(e, Div().W(500).H(100).ShrinkNone())
	}
	for name, c := range map[string]struct {
		build              func() Element
		by                 scene.Point
		list, inner, outer float32
	}{
		"down over wide rows": {func() Element {
			return list(func() Element {
				return Div().H(50).OverflowXScroll().TrackScroll(inner).Child(Div().W(500).H(50).ShrinkNone())
			})
		}, pt(-1, -30), 60, 0, 0},
		"sideways over a list": {func() Element { return wide(list(func() Element { return Div().H(50) })) }, pt(-30, -1), 0, 0, -60},
		"sideways over a Div": {func() Element {
			return wide(Div().W(100).H(100).ShrinkNone().OverflowYScroll().TrackScroll(inner).Child(Div().H(500).ShrinkNone()))
		}, pt(-30, -1), 0, 0, -60},
	} {
		state = NewListState(50, AlignTop, 0)
		inner, outer = NewScrollHandle(), NewScrollHandle()
		x := show(t, c.build)
		for range 2 {
			x.Scroll(pt(5, 5), c.by)
		}
		at, _ := state.PixelOffset()
		if name == "sideways over a Div" {
			at = 0
		}
		if float32(at) != c.list || inner.Offset() != pt(0, c.inner) || outer.Offset().X != c.outer {
			t.Errorf("%s: the list is at %v, the inner area at %v, the outer one at %v", name, at, inner.Offset(), outer.Offset())
		}
	}
}

// Rows that overlap lie on each other in their order.
func TestListPaintsInOrder(t *testing.T) {
	x, v := showUnequalRows(t, AlignTop, 0, repeat(40, 50)...)
	v.color = Red
	check := func(when string) {
		t.Helper()
		redraw(x)
		var y []float32
		for _, b := range colors(x, Red) {
			y = append(y, b.Y)
		}
		if len(y) < 8 || !slices.IsSorted(y) {
			t.Errorf("%s, rows are painted at %v", when, y)
		}
	}
	check("at the start")
	v.state.ScrollToEnd()
	check("at the end")
	v.state.ScrollBy(-175)
	check("after scrolling up")
}

func TestListReplacesTheTop(t *testing.T) {
	for _, heights := range [][]float32{{10}, {10, 10}, {90}} {
		x, v := showUnequalRows(t, AlignTop, 0, repeat(100, 50)...)
		v.state.ScrollTo(ListOffset{40, 30})
		x.Step()
		v.splice(40, 41, heights...)
		if x.Step(); rowY(x, 42) != 70 {
			t.Errorf("with %v in place of the row at the top, row 42 is at %v", heights, rowY(x, 42))
		}
	}
	x, v := showUnequalRows(t, AlignTop, 0, repeat(3, 2000)...)
	v.state.ScrollTo(ListOffset{1, 500})
	x.Step()
	v.splice(1, 2, 2100) // it fills the view
	if x.Step(); v.state.Top() != (ListOffset{1, 500}) {
		t.Errorf("a row that fills the view moved to %v", v.state.Top())
	}
}

func TestListMeasuresForPaddingAndScale(t *testing.T) {
	s, padding, height := NewListState(100, AlignTop, 0).MeasureAll(), float32(0), float32(0)
	x := show(t, func() Element {
		return List("list", s, func(int, *Window, *App) Element {
			if height > 0 {
				return Div().H(Px(height))
			}
			return Div().WFull().Child(Text("several words that wrap in a narrow list"))
		}).W(300).H(100).Px(Px(padding))
	})
	exact := func(what string) {
		t.Helper()
		redraw(x)
		_, got := s.PixelOffset()
		s.Remeasure(0, 100)
		x.Step()
		if _, want := s.PixelOffset(); got != want {
			t.Errorf("%s: the end is at %v, want %v", what, got, want)
		}
	}
	redraw(x)
	padding = 120
	exact("padding")
	height = 20.3
	s.Remeasure(0, 100)
	x.Step()
	x.Resize(scene.Size{W: 400, H: 400}, 1)
	exact("scale")
}

func TestListReportsMargins(t *testing.T) {
	s := NewListState(10, AlignTop, 0)
	var got ListScroll
	s.OnScroll(func(e ListScroll, _ *Window, _ *App) { got = e })
	x := show(t, func() Element {
		return List("list", s, func(int, *Window, *App) Element { return Div().Mt(50).H(20) }).W(100).H(140)
	})
	s.ScrollBy(30)
	x.RunUntilParked()
	if got.From != 0 || got.To != 3 {
		t.Errorf("rows %d to %d are in view", got.From, got.To)
	}
}

// focusList has rows with a field each, which can be in an overlay of the row.
type focusList struct {
	focus    []FocusHandle
	keys     int
	overlay  bool
	height   float32
	state    ListState
	uniform  UniformListHandle
	isEqual  bool
	overdraw float32
}

func (v *focusList) Render(_ *Window, _ *Context[focusList]) Element {
	row := func(i int) Element {
		field := Div().ID("field", i).Size(20).Bg(Red).TrackFocus(v.focus[i]).OnKeyDown(func(KeyEvent, *Window, *App) { v.keys++ })
		if v.overlay {
			return Div().H(20).Child(Deferred(field))
		}
		return Div().H(20).Child(field)
	}
	if v.isEqual {
		return UniformList("list", len(v.focus), func(from, to int, _ *Window, _ *App) (rows []Element) {
			for i := from; i < to; i++ {
				rows = append(rows, row(i))
			}
			return rows
		}).W(100).H(Px(v.height)).TrackScroll(v.uniform)
	}
	return List("list", v.state, func(i int, _ *Window, _ *App) Element { return row(i) }).W(100).H(Px(v.height))
}

func TestListKeepsTheFocus(t *testing.T) {
	for _, isEqual := range []bool{false, true} {
		for _, overlay := range []bool{false, true} {
			x := gpuitest.New(t, scene.Size{W: 400, H: 400}, func(_ *Window, cx *Context[focusList]) focusList {
				v := focusList{overlay: overlay, height: 200, isEqual: isEqual, state: NewListState(100, AlignTop, 0), uniform: NewUniformListHandle()}
				for range 100 {
					v.focus = append(v.focus, cx.FocusHandle())
				}
				return v
			})
			v := x.Root()
			scroll := func(row int) {
				v.state.ScrollTo(ListOffset{row, 0})
				v.uniform.ScrollToItem(row, ScrollTop)
			}
			press := func(when string) {
				t.Helper()
				v.keys = 0
				if x.Key("a"); v.keys != 1 {
					t.Errorf("equal %v, overlay %v, %s: the field received %d keys", isEqual, overlay, when, v.keys)
				}
			}
			v.focus[3].Focus(x.Window())
			scroll(50) // before a frame
			x.Step()
			press("below its row")
			if b := x.Bounds("list", "field/3"); b.Y != -940 {
				t.Errorf("equal %v, overlay %v: the field is at %v", isEqual, overlay, b)
			}
			scroll(0)
			x.Step()
			press("in view")
			v.height = 0
			redraw(x)
			press("without height")
			v.height = 200
			redraw(x)
			scroll(80)
			x.Step()
			v.focus[80].Focus(x.Window())
			scroll(0)
			x.Step()
			press("above its row")
			if b := x.Bounds("list", "field/80"); b.Y != 1600 {
				t.Errorf("equal %v, overlay %v: the field is at %v", isEqual, overlay, b)
			}
			if n := len(colors(x, Red)); n != 10 {
				t.Errorf("equal %v, overlay %v: %d fields are painted", isEqual, overlay, n)
			}
		}
	}
}

// TestListRandomChanges makes several changes before each frame.
func TestListRandomChanges(t *testing.T) {
	for seed := range uint64(12) {
		r := rand.New(rand.NewPCG(seed, 7))
		align := ListAlignment(seed % 2)
		x := gpuitest.New(t, scene.Size{W: 800, H: 600}, func(_ *Window, cx *Context[randomRows]) randomRows {
			v := randomRows{focus: map[int]FocusHandle{}, state: NewListState(0, align, float32(r.IntN(3)*40)), random: r}
			if r.IntN(3) == 0 {
				v.state.MeasureAll()
			}
			v.splice(0, 0, 60)
			return v
		})
		v := x.Root()
		x.Step()
		for step := range 250 {
			reveal, what := -1, ""
			for range 1 + r.IntN(4) {
				n := len(v.items)
				switch r.IntN(8) {
				case 0, 1, 2:
					from := r.IntN(n + 1)
					to := min(from+r.IntN(6), n)
					count := r.IntN(6)
					v.splice(from, to, count)
					what += fmt.Sprintf(" splice %d %d %d", from, to, count)
					switch {
					case reveal >= to:
						reveal += count - (to - from)
					case reveal >= from+count:
						reveal = -1
					}
				case 3:
					by := float32(r.IntN(900) - 450)
					v.state.ScrollBy(by)
					reveal = -1
					what += fmt.Sprintf(" scroll %v", by)
				case 4:
					to := ListOffset{r.IntN(n + 1), float32(r.IntN(60))}
					v.state.ScrollTo(to)
					reveal = -1
					what += fmt.Sprintf(" jump %v", to)
				case 5:
					if n > 0 {
						reveal = r.IntN(n)
						v.state.ScrollToReveal(reveal)
						what += fmt.Sprintf(" reveal %d", reveal)
					}
				case 6:
					v.state.Remeasure(r.IntN(n+1), r.IntN(n+1))
				case 7:
					if n > 0 { // a row that was in the last frame
						for i := range v.items {
							if _, ok := v.state.ItemBounds(i); ok {
								v.focused = v.items[i].id
								v.focus[v.focused].Focus(x.Window())
							}
						}
					}
				}
			}
			redraw(x)
			v.check(t, x, fmt.Sprintf("seed %d, step %d:%s", seed, step, what), reveal)
			if t.Failed() {
				return
			}
		}
	}
}

type randomRows struct {
	items   []listItem
	next    int
	state   ListState
	random  *rand.Rand
	focus   map[int]FocusHandle // by the ID of the item
	focused int                 // the ID of the item with the focus, or 0
	keys    int
}

func (v *randomRows) splice(from, to, count int) {
	var items []listItem
	for range count {
		v.next++
		items = append(items, listItem{v.next, []float32{0, 20, 33.5, 50, 700}[min(v.random.IntN(18)/4, 4)]})
	}
	v.items = slices.Replace(v.items, from, to, items...)
	v.state.Splice(from, to, count)
}

func (v *randomRows) Render(_ *Window, cx *Context[randomRows]) Element {
	return List("list", v.state, func(i int, _ *Window, _ *App) Element {
		id := v.items[i].id
		if _, ok := v.focus[id]; !ok {
			v.focus[id] = cx.FocusHandle()
		}
		return Div().H(Px(v.items[i].height)).TrackFocus(v.focus[id]).OnKeyDown(func(KeyEvent, *Window, *App) { v.keys++ })
	}).W(300).H(400)
}

// check compares the frame with what the heights of all rows ask for.
func (v *randomRows) check(t *testing.T, x *gpuitest.Test[randomRows], when string, reveal int) {
	t.Helper()
	top, total := v.state.Top(), float32(0)
	y := -top.Offset
	for i, it := range v.items {
		if total += it.height; i >= top.Item {
			y += it.height
		}
	}
	if top.Offset < 0 || y < min(total, 400) {
		t.Errorf("%s: top %v, the end is at %v of %v", when, top, y, total)
	}
	shift := float32(0)
	if total < 400 && v.state.Following() {
		shift = 400 - total
		if _, end := v.state.PixelOffset(); end != 0 {
			shift = 0
		}
	}
	y = -top.Offset + shift
	for i := top.Item; i < len(v.items) && y < 400; i++ {
		if b, ok := v.state.ItemBounds(i); !ok || b.Y != y || b.H != v.items[i].height {
			t.Errorf("%s: row %d is at %v (%v), want %v and height %v", when, i, b, ok, y, v.items[i].height)
			return
		}
		y += v.items[i].height
	}
	if reveal >= 0 {
		b, ok := v.state.ItemBounds(reveal)
		if fits := b.Y >= 0 && b.Y+b.H <= 400; !ok && v.items[reveal].height > 0 || !fits && !(b.H > 400 && b.Y <= 0 && b.Y+b.H >= 400) {
			t.Errorf("%s: row %d is at %v (%v)", when, reveal, b, ok)
		}
	}
	if v.focused != 0 && slices.ContainsFunc(v.items, func(i listItem) bool { return i.id == v.focused }) {
		before := v.keys
		if x.Key("a"); v.keys != before+1 {
			t.Errorf("%s: the field received %d keys", when, v.keys-before)
		}
	}
}

// colors returns the boxes of one color, from the back to the front.
func colors(x interface{ Scene() *scene.Scene }, c Color) (found []scene.Bounds) {
	for _, q := range x.Scene().Quads {
		if q.Background.Color0 == c {
			found = append(found, bounds(q.Bounds[0]/2, q.Bounds[1]/2, q.Bounds[2]/2, q.Bounds[3]/2))
		}
	}
	return found
}

// What happens before a frame decides whether a swipe at the end moves the list or
// the area around it.
func TestListLeavesItsEnd(t *testing.T) {
	for name, c := range map[string]struct {
		change func(s ListState, swipe func(dy float32))
		want   ListOffset
		outer  float32
	}{
		"nothing": {func(ListState, func(float32)) {}, ListOffset{4, 500}, -40},
		"up":      {func(_ ListState, swipe func(float32)) { swipe(60) }, ListOffset{4, 480}, 0},
		"jump":    {func(s ListState, _ func(float32)) { s.ScrollTo(ListOffset{}) }, ListOffset{0, 40}, 0},
		"rows":    {func(s ListState, _ func(float32)) { s.Splice(5, 5, 5) }, ListOffset{4, 540}, 0},
	} {
		s, outer := NewListState(5, AlignTop, 0), NewScrollHandle()
		x := show(t, func() Element {
			return Div().H(150).OverflowYScroll().TrackScroll(outer).
				Child(List("list", s, func(int, *Window, *App) Element { return Div().H(700) }).W(100).H(200).ShrinkNone())
		})
		s.ScrollToEnd()
		x.Step()
		swipe := func(dy float32) {
			x.Platform().Send(ScrollEvent{Position: pt(5, 5), Delta: pt(0, dy), Precise: true})
		}
		c.change(s, swipe)
		swipe(-40)
		if x.Step(); s.Top() != c.want || outer.Offset().Y != c.outer {
			t.Errorf("%s: the list is at %v, want %v, the outer area at %v, want %v", name, s.Top(), c.want, outer.Offset().Y, c.outer)
		}
	}
}
