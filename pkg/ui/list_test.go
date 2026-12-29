package ui

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type listTest struct {
	*gpuitest.Test[stage]
	t     testing.TB
	list  *List
	names []string
}

// openList returns a window with a list of rows, which has the focus.
func openList(t testing.TB, count int, height float32) *listTest {
	l := &listTest{t: t}
	for i := range count {
		l.names = append(l.names, fmt.Sprint("name ", i))
	}
	var e gpui.Entity[List]
	l.Test = openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if l.list == nil {
			e = NewList(cx, count, func(i int, _ bool, _ *gpui.Window, _ *gpui.App) gpui.Element {
				d := gpui.Div().Child(gpui.Text(l.names[i]))
				if height == 0 {
					d.H(gpui.Px(float32(20 + i%3*10)))
				}
				return d
			})
			l.list = e.Read(cx).RowHeight(height)
		}
		return Page(cx).Child(gpui.ViewOf(e))
	})
	l.list.FocusHandle().Focus(l.Window())
	l.Step()
	return l
}

func (l *listTest) expect(what string, want ...int) {
	l.t.Helper()
	l.Step()
	if got := l.list.Selected(); !slices.Equal(got, want) {
		l.t.Errorf("%s: rows %v are selected, want %v", what, got, want)
	}
}

// bounds returns the place of a row, whose ID is the number that it keeps.
func (l *listTest) bounds(row int) scene.Bounds {
	l.t.Helper()
	return l.Bounds("list", "rows", fmt.Sprint("row/", l.list.ids.at(row)))
}

func (l *listTest) press(row, count int, mods platform.Modifiers) {
	l.t.Helper()
	p := middle(l.bounds(row))
	for _, k := range []platform.MouseKind{platform.MouseDown, platform.MouseUp} {
		l.Send(platform.MouseEvent{Kind: k, Position: p, ClickCount: count, Modifiers: mods})
	}
}

// inView fails the test unless a row is in view as a whole.
func (l *listTest) inView(row int) {
	l.t.Helper()
	if b := l.bounds(row); b.Y < -0.1 || b.Y+b.H > 300.1 {
		l.t.Errorf("row %d is out of view at %v", row, b)
	}
}

func TestListKeys(t *testing.T) {
	for _, height := range []float32{0, 25} {
		l := openList(t, 1000, height)
		var last int
		l.list.OnSelect(func(i int, _ *gpui.Window, _ *gpui.App) { last = i })
		for _, c := range []struct {
			key  string
			want int
		}{{"down", 0}, {"down", 1}, {"up", 0}, {"up", 0}, {"end", 999}, {"down", 999}, {"home", 0}, {"cmd-down", 999}, {"cmd-up", 0}} {
			if !l.Key(c.key) {
				t.Errorf("%s is not handled", c.key)
			}
			l.expect(c.key, c.want)
			l.inView(c.want)
			if last != c.want {
				t.Errorf("%s: OnSelect gets %d, want %d", c.key, last, c.want)
			}
		}
		at := 0
		for range 5 {
			l.Key("pagedown")
			l.Step()
			now := l.list.Selected()[0]
			if now < at+5 || now > at+14 {
				t.Errorf("height %v: Page Down leads from %d to %d", height, at, now)
			}
			at = now
			l.inView(at)
		}
		for range 5 {
			l.Key("pageup")
			l.Step()
		}
		if now := l.list.Selected()[0]; now > 5 {
			t.Errorf("height %v: as many Page Up lead to %d", height, now)
		}
		if l.Key("x") || l.Key("ctrl-down") {
			t.Error("the list takes keys that it does not use")
		}
	}
}

func TestListMouse(t *testing.T) {
	l := openList(t, 100, 25)
	opened := []int{}
	l.list.OnOpen(func(i int, _ *gpui.Window, _ *gpui.App) { opened = append(opened, i) })
	l.Window().Blur()
	l.press(3, 1, 0)
	l.expect("a click", 3)
	if !l.list.FocusHandle().IsFocused(l.Window()) {
		t.Error("a click does not focus the list")
	}
	l.press(5, 1, platform.ModShift)
	l.expect("a Shift click in a list for one row", 5)
	l.press(5, 2, 0)
	l.press(5, 3, 0)
	if !slices.Equal(opened, []int{5}) {
		t.Errorf("a double click opens %v", opened)
	}
	l.Key("enter")
	if !slices.Equal(opened, []int{5, 5}) {
		t.Errorf("Enter opens %v", opened)
	}
}

func TestListWithSeveralSelected(t *testing.T) {
	l := openList(t, 100, 25)
	l.list.Multiple(true)
	l.press(3, 1, 0)
	l.press(6, 1, platform.ModShift)
	l.expect("a Shift click", 3, 4, 5, 6)
	l.press(1, 1, platform.ModShift)
	l.expect("a Shift click on the other side", 1, 2, 3)
	l.press(2, 1, platform.ModCommand)
	l.press(8, 1, platform.ModCommand)
	l.expect("Cmd clicks", 1, 3, 8)
	l.Key("shift-down")
	l.Key("shift-down")
	l.expect("Shift-Down", 8, 9, 10)
	l.Key("shift-up")
	l.expect("Shift-Up", 8, 9)
	l.Key("cmd-a")
	if n := len(l.list.Selected()); n != 100 {
		t.Errorf("Cmd-A selects %d rows", n)
	}
	l.press(4, 1, 0)
	l.expect("a plain click", 4)
	l.Window().DispatchAction(SelectAll{})
	if n := len(l.list.Selected()); n != 100 {
		t.Errorf("the Edit menu selects %d rows", n)
	}
}

func TestListChanges(t *testing.T) {
	for _, height := range []float32{0, 25} {
		l := openList(t, 100, height)
		l.list.Select(50)
		l.expect("Select", 50)
		l.inView(50)
		before := l.bounds(50)
		l.names = slices.Insert(l.names, 0, "new", "newer", "newest")
		l.list.Splice(0, 0, 3)
		l.expect("rows above", 53)
		if now := l.bounds(53); now != before {
			t.Errorf("height %v: the selected row moves from %v to %v", height, before, now)
		}
		l.Key("up")
		l.expect("Up", 52)
		l.names = slices.Delete(l.names, 50, 55)
		l.list.Splice(50, 55, 0)
		l.expect("the selected row goes")
		l.list.SetCount(0)
		l.expect("an empty list")
		for _, k := range []string{"down", "up", "end", "pagedown", "enter", "cmd-a"} {
			l.Key(k)
		}
		l.expect("keys in an empty list")
		l.list.Select(4)
		l.expect("a row that does not exist")
	}
}

func TestRanges(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var s ranges
	model := make([]bool, 40)
	for step := range 5000 {
		from := r.Intn(len(model) + 1)
		to := from + r.Intn(len(model)-from+1)
		switch r.Intn(3) {
		case 0:
			if from < to {
				s.add(from, to)
			}
			for i := from; i < to; i++ {
				model[i] = true
			}
		case 1:
			s.remove(from, to)
			for i := from; i < to; i++ {
				model[i] = false
			}
		case 2:
			n := max(40-len(model)+to-from, 0) // back to 40 rows
			if r.Intn(2) == 0 {
				n = r.Intn(5)
			}
			s.splice(from, to, n)
			model = slices.Replace(model, from, to, make([]bool, n)...)
		}
		for i, want := range model {
			if s.contains(i) != want {
				t.Fatalf("step %d: row %d is %v in %v", step, i, !want, s)
			}
		}
		for i, v := range s {
			if v.Start >= v.End || i > 0 && s[i-1].End > v.Start {
				t.Fatalf("step %d: %v is not sorted", step, s)
			}
		}
	}
}

func TestListCostsLittle(t *testing.T) {
	if gpui.Debug { // whose checks allocate
		t.Skip("counts allocations")
	}
	for _, height := range []float32{0, 25} {
		l := openList(t, 100_000, height)
		redrawStage(l.Test)
		if n := testing.AllocsPerRun(50, func() {
			l.Scroll(scene.Point{X: 50, Y: 50}, scene.Point{Y: -7})
			l.Step()
		}); n > 60 {
			t.Errorf("height %v: a frame while scrolling has %v allocations", height, n)
		}
	}
}

// Rows above the view go and come without moving it.
func TestListKeepsItsPlace(t *testing.T) {
	for _, height := range []float32{0, 25, 25.3} {
		l := openList(t, 1000, height)
		scroll := func(row int) {
			l.uniform(func(h gpui.UniformListHandle) { h.SetOffset(float64(row) * h.RowHeight()) })
			l.list.state.ScrollTo(gpui.ListOffset{Item: row})
			l.Step()
		}
		scroll(110)
		l.names = slices.Delete(l.names, 100, 200)
		l.list.Splice(100, 200, 0)
		l.Step()
		if b := l.bounds(100); abs(b.Y) > 1 {
			t.Errorf("height %v: after the rows in view are removed, the next one is at %v", height, b)
		}
		scroll(500)
		before := l.bounds(503)
		l.names = slices.Insert(l.names, 0, make([]string, 200)...)
		l.list.Splice(0, 0, 200)
		l.Step()
		if b := l.bounds(703); abs(b.Y-before.Y) > 0.1 {
			t.Errorf("height %v: with 200 rows above, a row moves from %v to %v", height, before, b)
		}
		l.list.Select(900)
		l.names = slices.Insert(l.names, 0, "a", "b", "c")
		l.list.Splice(0, 0, 3)
		l.expect("Select and Splice", 903)
		l.inView(903)
	}
}

func (l *listTest) uniform(f func(gpui.UniformListHandle)) {
	if l.list.height > 0 {
		f(l.list.uniform)
	}
}

func TestListAfterItsRowIsGone(t *testing.T) {
	l := openList(t, 100, 25)
	remove := func(from, to int) {
		l.names = slices.Delete(l.names, from, to)
		l.list.Splice(from, to, 0)
	}
	opened := 0
	l.list.Multiple(true).OnOpen(func(int, *gpui.Window, *gpui.App) { opened++ })
	l.list.Select(50)
	remove(50, 51)
	l.Key("down")
	l.expect("Down after the selected row went", 50)
	remove(50, 51)
	remove(0, 10)
	l.Key("up")
	l.expect("Up", 39)
	remove(39, 90-2)
	l.Key("down")
	l.expect("Down at the end", 38)
	l.list.Select(0)
	l.Step()
	l.press(3, 1, 0)
	l.press(3, 1, platform.ModCommand)
	l.expect("a second Cmd click")
	if l.Key("enter"); opened != 0 {
		t.Error("Enter opens a row that is not selected")
	}

	l.Step()
	p := middle(l.bounds(5))
	l.list.SetCount(3)
	l.Platform().Send(platform.MouseEvent{Kind: platform.MouseDown, Position: p, ClickCount: 1})
	l.expect("a press on a row that is gone")
}

func TestListAtRest(t *testing.T) {
	l := openList(t, 5, 25)
	l.Step()
	l.Step()
	l.list.RowHeight(25).SetCount(5)
	l.list.Splice(2, 2, 0)
	if l.Platform().Pending() {
		t.Error("a list that stays the same draws a frame")
	}
}

// Keys go to what has the focus in a row, and to popovers that a row opens.
func TestListWithControls(t *testing.T) {
	for _, height := range []float32{0, 30} {
		var l gpui.Entity[List]
		var in gpui.Entity[TextInput]
		names := []string{"a", "b", "c", "d", "e"}
		clicks, opened, deleted := 0, 0, ""
		x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
			if l == (gpui.Entity[List]{}) {
				in = NewTextInput(cx)
				l = NewList(cx, len(names), func(i int, _ bool, _ *gpui.Window, _ *gpui.App) gpui.Element {
					name := names[i]
					d := gpui.Div().Flex().Child(Button("run", "Run").OnClick(func(*gpui.Window, *gpui.App) { clicks++ })).
						Child(Popover("sure", Button("delete", "Delete"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
							return Button("yes", "Yes").OnClick(func(*gpui.Window, *gpui.App) { deleted = name })
						}))
					if name == "c" {
						d.Child(gpui.Div().W(gpui.Px(100)).Child(gpui.ViewOf(in)))
					}
					return d
				})
				l.Read(cx).RowHeight(height).Multiple(true).OnOpen(func(int, *gpui.Window, *gpui.App) { opened++ })
			}
			return Page(cx).Child(gpui.ViewOf(l))
		})
		list := l.Read(x.App())
		expect := func(what string, want ...int) {
			t.Helper()
			if got := list.Selected(); !slices.Equal(got, want) {
				t.Errorf("%s: rows %v are selected, want %v", what, got, want)
			}
		}
		list.Select(3)
		list.FocusHandle().Focus(x.Window())
		x.Step()
		x.Key("tab")
		x.Key("enter")
		if clicks != 1 || opened != 0 {
			t.Errorf("Enter on a button in a row: %d clicks, %d rows open", clicks, opened)
		}
		in.Read(x.App()).FocusHandle().Focus(x.Window())
		x.Step()
		x.Key("up")
		x.Key("cmd-a")
		expect("keys in a text field", 3)
		list.FocusHandle().Focus(x.Window())
		x.Click("row/1", "delete")
		x.Step()
		for _, k := range []string{"down", "pageup", "cmd-a", "shift-up"} {
			x.Key(k)
		}
		expect("keys while a popover is open", 3)

		names = slices.Insert(names, 0, "new", "newer")
		list.Splice(0, 0, 2)
		x.Step()
		x.Click("yes")
		if deleted != "b" {
			t.Errorf("the popover of b deletes %q", deleted)
		}
		names = names[5:]
		list.Splice(0, 5, 0)
		x.RunUntilParked()
		if !list.FocusHandle().IsFocused(x.Window()) {
			t.Error("the focus does not return to the list from a row that is gone")
		}
	}
}

func TestRowIDs(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	ids, model, next := newRowIDs(10), []int{}, 10
	for i := range 10 {
		model = append(model, i)
	}
	for step := range 5000 {
		from := r.Intn(len(model) + 1)
		to := from + r.Intn(min(len(model)-from, 8)+1)
		if r.Intn(3) == 0 {
			from, to = len(model), len(model)
		}
		n := r.Intn(8)
		ids.splice(from, to, n)
		var added []int
		for range n {
			added = append(added, next)
			next++
		}
		gone := slices.Clone(model[from:to])
		model = slices.Replace(model, from, to, added...)
		for i, want := range model {
			if ids.at(i) != want || ids.find(want) != i {
				t.Fatalf("step %d: row %d is %d and found at %d, want %d", step, i, ids.at(i), ids.find(want), want)
			}
		}
		for _, id := range gone {
			if i := ids.find(id); i >= 0 && i < len(model) {
				t.Fatalf("step %d: the removed row %d is found at %d", step, id, i)
			}
		}
	}
	ids = newRowIDs(0)
	for i := range 1000 {
		ids.splice(i, i, 1)
	}
	if len(ids.runs) > 2 {
		t.Errorf("rows added at the end make %d runs", len(ids.runs))
	}
}

// A row that is deleted with the keyboard leaves the focus in the list.
func TestListRemovesTheFocusedRow(t *testing.T) {
	for _, height := range []float32{0, 30} {
		var l gpui.Entity[List]
		names := []string{"a", "b", "c"}
		x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
			if l == (gpui.Entity[List]{}) {
				l = NewList(cx, len(names), func(i int, _ bool, _ *gpui.Window, _ *gpui.App) gpui.Element {
					return Popover("sure", Button("delete", names[i]), func(func(), *gpui.Window, *gpui.App) gpui.Element {
						return Button("yes", "Delete").OnClick(func(_ *gpui.Window, cx *gpui.App) {
							names = slices.Delete(names, i, i+1)
							l.Read(cx).Splice(i, i+1, 0)
						})
					})
				})
				l.Read(cx).RowHeight(height)
			}
			return Page(cx).Child(gpui.ViewOf(l))
		})
		list := l.Read(x.App())
		list.FocusHandle().Focus(x.Window())
		x.Step()
		for _, k := range []string{"tab", "space", "tab", "space"} {
			x.Key(k)
			x.Step()
		}
		x.RunUntilParked()
		if len(names) != 2 || !list.FocusHandle().IsFocused(x.Window()) {
			t.Errorf("height %v: %v are left, and the list has the focus: %v", height, names, list.FocusHandle().IsFocused(x.Window()))
		}
	}
}
