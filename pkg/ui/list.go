package ui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/gpui"
)

// List is a list of rows that the user can select with the mouse and the keyboard.
// It builds only the rows in view, and fills its parent.
//
//	files := ui.NewList(cx, len(names), func(i int, selected bool, w *gpui.Window, cx *gpui.App) gpui.Element {
//		return gpui.Text(names[i])
//	})
//	files.Read(cx).RowHeight(24).OnOpen(open)
//	// in Render:
//	gpui.ViewOf(files)
//
// A list belongs to one place in one window.
type List struct {
	cx       *gpui.App
	self     gpui.Entity[List]
	focus    gpui.FocusHandle
	count    int
	row      func(i int, selected bool, w *gpui.Window, cx *gpui.App) gpui.Element
	height   float32 // of every row, or 0
	multiple bool
	onSelect func(i int, w *gpui.Window, cx *gpui.App)
	onOpen   func(i int, w *gpui.Window, cx *gpui.App)

	ids      rowIDs
	selected ranges
	head     int  // the row that arrow keys start from, or -1
	gap      int  // where the row of head was removed, or -1
	removed  bool // rows, since the last frame
	anchor   int  // the other end of a selection with Shift, or -1
	uniform  gpui.UniformListHandle
	state    gpui.ListState
}

// NewList returns a list of count rows, whose content comes from row.
func NewList(cx *gpui.App, count int, row func(i int, selected bool, w *gpui.Window, cx *gpui.App) gpui.Element) gpui.Entity[List] {
	return gpui.NewEntity(cx, func(c *gpui.Context[List]) List {
		return List{
			cx: cx, self: c.Entity(), focus: cx.FocusHandle(), count: max(count, 0), ids: newRowIDs(max(count, 0)), row: row, head: -1, gap: -1, anchor: -1,
			uniform: gpui.NewUniformListHandle(), state: gpui.NewListState(count, gpui.AlignTop, 0),
		}
	})
}

// RowHeight gives all rows the same height, which makes long lists exact and fast.
// With 0, each row is as high as its content.
func (l *List) RowHeight(points float32) *List {
	if points = max(points, 0); points != l.height {
		l.height = points
		l.changed()
	}
	return l
}

// Multiple lets the user select several rows, with Shift and Command.
func (l *List) Multiple(on bool) *List { l.multiple = on; return l }

// OnSelect sets a function that is called when the user changes the selection. i is
// the row that was chosen last.
func (l *List) OnSelect(f func(i int, w *gpui.Window, cx *gpui.App)) *List { l.onSelect = f; return l }

// OnOpen sets a function for a double click on a row and for Enter.
func (l *List) OnOpen(f func(i int, w *gpui.Window, cx *gpui.App)) *List { l.onOpen = f; return l }

// FocusHandle returns the handle that gives the list the keyboard.
func (l *List) FocusHandle() gpui.FocusHandle { return l.focus }

// Count returns the number of rows.
func (l *List) Count() int { return l.count }

// SetCount adds rows at the end or removes the last ones.
func (l *List) SetCount(n int) {
	if n = max(n, 0); n < l.count {
		l.Splice(n, l.count, 0)
	} else {
		l.Splice(l.count, l.count, n-l.count)
	}
}

// Splice tells the list that count rows took the place of the rows from up to, and
// without, to. The other rows stay selected, and keep what is open in them.
func (l *List) Splice(from, to, count int) {
	from = min(max(from, 0), l.count)
	to, count = min(max(to, from), l.count), max(count, 0)
	moved := count - (to - from)
	if from == to && count == 0 {
		return
	}
	l.removed = l.removed || to > from
	l.ids.splice(from, to, count)
	l.count += moved
	l.selected.splice(from, to, count)
	switch {
	case l.head >= from && l.head < to || l.gap > from && l.gap < to:
		l.gap = from
	case l.gap >= to:
		l.gap += moved
	}
	for _, i := range []*int{&l.head, &l.anchor} {
		if *i >= to {
			*i += moved
		} else if *i >= from {
			*i = -1
		}
	}
	l.uniform.Splice(from, to, count)
	l.state.Splice(from, to, count)
	l.changed()
}

// Select selects a row and shows it. With -1, no row is selected.
func (l *List) Select(i int) {
	l.selected, l.head, l.gap, l.anchor = l.selected[:0], -1, -1, -1
	if i >= 0 && i < l.count {
		l.selected.add(i, i+1)
		l.head, l.anchor = i, i
		l.reveal(i)
	}
	l.changed()
}

// Selected returns the selected rows from the top to the bottom.
func (l *List) Selected() []int {
	var all []int
	for _, r := range l.selected {
		for i := r.Start; i < r.End; i++ {
			all = append(all, i)
		}
	}
	return all
}

// IsSelected reports whether a row is selected.
func (l *List) IsSelected(i int) bool { return l.selected.contains(i) }

func (l *List) changed() {
	l.self.Update(l.cx, func(_ *List, cx *gpui.Context[List]) { cx.Notify() })
}

func (l *List) reveal(i int) {
	if l.height > 0 {
		l.uniform.ScrollToItem(i, gpui.ScrollNearest)
	} else {
		l.state.ScrollToReveal(i)
	}
}

// choose changes the selection as a click or an arrow key on row i does.
func (l *List) choose(i int, mods gpui.Modifiers, w *gpui.Window, cx *gpui.App) {
	switch {
	case l.multiple && mods&gpui.ModShift != 0 && l.anchor >= 0:
		l.selected = l.selected[:0]
		l.selected.add(min(i, l.anchor), max(i, l.anchor)+1)
	case l.multiple && mods&gpui.ModCommand != 0:
		if l.selected.contains(i) {
			l.selected.remove(i, i+1)
		} else {
			l.selected.add(i, i+1)
		}
		l.anchor = i
	default:
		l.selected = l.selected[:0]
		l.selected.add(i, i+1)
		l.anchor = i
	}
	l.head, l.gap = i, -1
	l.changed()
	if l.onSelect != nil {
		l.onSelect(i, w, cx)
	}
}

func (l *List) selectAll(w *gpui.Window, cx *gpui.App) {
	if l.count == 0 {
		return
	}
	l.selected = l.selected[:0]
	l.selected.add(0, l.count)
	if l.head < 0 {
		l.head, l.gap, l.anchor = 0, -1, 0
	}
	l.changed()
	if l.onSelect != nil {
		l.onSelect(l.head, w, cx)
	}
}

// page returns how many rows Page Up and Page Down move by.
func (l *List) page() int {
	if h := l.uniform.RowHeight(); l.height > 0 && h > 0 {
		return max(int(float64(l.uniform.Bounds().H)/h)-1, 1)
	}
	view, n := l.state.Bounds(), 0
	for i := l.state.Top().Item; i < l.count; i++ {
		b, ok := l.state.ItemBounds(i)
		if !ok || b.Y+b.H > view.Y+view.H {
			break
		}
		n++
	}
	return max(n-1, 1)
}

func (l *List) key(e gpui.KeyEvent, w *gpui.Window, cx *gpui.App) {
	if l.count == 0 || !l.focus.IsFocused(w) { // a control in a row has the focus
		return
	}
	command := e.Modifiers&gpui.ModCommand != 0
	if e.Modifiers&^(gpui.ModShift|gpui.ModCommand) != 0 {
		return
	}
	to := l.head
	if to < 0 {
		to = l.gap
	}
	switch e.Key {
	case "up":
		if to--; to < -1 {
			to = l.count - 1
		}
		if command {
			to = 0
		}
	case "down":
		if l.gap < 0 {
			to++
		}
		if command {
			to = l.count - 1
		}
	case "home":
		to = 0
	case "end":
		to = l.count - 1
	case "pageup":
		to -= l.page()
	case "pagedown":
		to += l.page()
	case "a":
		if command && l.multiple {
			l.selectAll(w, cx)
			cx.StopPropagation()
		}
		return
	case "enter":
		if e.Modifiers != 0 || !l.selected.contains(l.head) || l.onOpen == nil {
			return
		}
		if !e.Repeat {
			l.onOpen(l.head, w, cx)
		}
		cx.StopPropagation()
		return
	default:
		return
	}
	to = min(max(to, 0), l.count-1)
	l.choose(to, e.Modifiers&gpui.ModShift, w, cx)
	if to < l.count { // OnSelect can remove rows
		l.reveal(to)
	}
	cx.StopPropagation()
}

// press is for a row by its ID. The row can be gone before a frame hides it.
func (l *List) press(id int, m gpui.MouseEvent, w *gpui.Window, cx *gpui.App) {
	i := l.ids.find(id)
	if i < 0 || i >= l.count {
		return
	}
	if m.ClickCount == 2 && m.Modifiers == 0 {
		if l.onOpen != nil {
			l.onOpen(i, w, cx)
		}
		return
	}
	if m.ClickCount < 2 || m.Modifiers != 0 {
		l.choose(i, m.Modifiers, w, cx)
	}
}

// Render implements gpui.View.
func (l *List) Render(w *gpui.Window, cx *gpui.Context[List]) gpui.Element {
	if l.removed && l.focus.ContainsFocused(w) {
		cx.App.Dispatch(func(*gpui.App) {
			if w.FocusMissing() { // it was in a removed row
				l.focus.Focus(w)
			}
		})
	}
	l.removed = false
	t := ThemeOf(cx.App)
	mark, ink := t.Pressed, t.Text
	if l.focus.IsFocused(w) && w.IsActive() {
		mark, ink = t.Accent, t.OnAccent
	}
	build := func(i int, w *gpui.Window, cx *gpui.App) gpui.Element {
		on, id := l.selected.contains(i), l.ids.at(i)
		d := gpui.Div().ID("row", id).Role(gpui.RoleListItem).Mx(gpui.Px(6)).Px(gpui.Px(8)).Rounded(t.Radius).Flex().ItemsCenter().
			OnMouseDown(0, func(m gpui.MouseEvent, w *gpui.Window, cx *gpui.App) { l.press(id, m, w, cx) })
		if l.height > 0 {
			d.H(gpui.Px(l.height))
		}
		if on {
			d.Bg(mark).TextColor(ink)
		}
		return d.Child(l.row(i, on, w, cx))
	}
	var rows gpui.Element
	var of Scrollable = l.uniform
	right := float32(0)
	if cx.Appearance().ScrollbarsAlwaysVisible {
		right = barWidth
	}
	if l.height > 0 {
		rows = gpui.UniformList("rows", l.count, func(from, to int, w *gpui.Window, cx *gpui.App) []gpui.Element {
			all := make([]gpui.Element, 0, to-from)
			for i := from; i < to; i++ {
				all = append(all, build(i, w, cx))
			}
			return all
		}).TrackScroll(l.uniform).SizeFull().Pr(gpui.Px(right))
	} else {
		rows = gpui.List("rows", l.state, build).SizeFull().Pr(gpui.Px(right))
		of = ListScroll(l.state)
	}
	box := fill(gpui.Div().ID("list"))
	if l.multiple { // for the Edit menu
		box.OnAction(func(_ SelectAll, w *gpui.Window, cx *gpui.App) {
			if l.focus.IsFocused(w) {
				l.selectAll(w, cx)
			} else {
				cx.Propagate()
			}
		})
	}
	return box.TextColor(t.Text).TextSize(t.TextSize).FontFamily(t.Font).
		TrackFocus(l.focus.TabStop(true)).OnKeyDown(l.key).
		Child(rows).Child(Scrollbar("bar", of))
}

// rowIDs gives every row a number that it keeps when others come and go. A new list
// numbers its rows from 0.
type rowIDs struct {
	runs []idRun // sorted; the last one has no end
	next int     // for new rows
}

// idRun holds rows with consecutive numbers.
type idRun struct{ start, id int }

func newRowIDs(count int) rowIDs { return rowIDs{[]idRun{{0, 0}}, count} }

// at returns the number of a row.
func (s *rowIDs) at(i int) int {
	k, found := slices.BinarySearchFunc(s.runs, i, func(r idRun, i int) int { return r.start - i })
	if !found {
		k--
	}
	return s.runs[k].id + i - s.runs[k].start
}

// find returns the row with a number, or -1. The row can lie behind the end of the
// list.
func (s *rowIDs) find(id int) int {
	for k, r := range s.runs {
		if i := r.start + id - r.id; i >= r.start && (k == len(s.runs)-1 || i < s.runs[k+1].start) {
			return i
		}
	}
	return -1
}

// splice follows List.Splice.
func (s *rowIDs) splice(from, to, count int) {
	var out []idRun
	add := func(start, id int) {
		if n := len(out); n > 0 && out[n-1].start == start {
			out = out[:n-1]
		}
		if n := len(out); n == 0 || out[n-1].id+start-out[n-1].start != id {
			out = append(out, idRun{start, id})
		}
	}
	for _, r := range s.runs {
		if r.start < from {
			add(r.start, r.id)
		}
	}
	after := s.at(to)
	if count > 0 {
		add(from, s.next)
		s.next += count
	}
	add(from+count, after)
	for _, r := range s.runs {
		if r.start > to {
			add(r.start+count-(to-from), r.id)
		}
	}
	s.runs = out
}

// ranges is a set of rows, as sorted ranges that do not touch.
type ranges []gpui.Range

func (s ranges) contains(i int) bool {
	k, _ := slices.BinarySearchFunc(s, i, func(r gpui.Range, i int) int { return r.End - 1 - i })
	return k < len(s) && s[k].Start <= i
}

func (s *ranges) add(from, to int) {
	out := make(ranges, 0, len(*s)+1)
	for _, r := range *s {
		if r.End < from || r.Start > to {
			out = append(out, r)
		} else {
			from, to = min(from, r.Start), max(to, r.End)
		}
	}
	out = append(out, gpui.Range{Start: from, End: to})
	slices.SortFunc(out, func(a, b gpui.Range) int { return a.Start - b.Start })
	*s = out
}

func (s *ranges) remove(from, to int) {
	var out ranges
	for _, r := range *s {
		if a := (gpui.Range{Start: r.Start, End: min(r.End, from)}); a.Start < a.End {
			out = append(out, a)
		}
		if b := (gpui.Range{Start: max(r.Start, to), End: r.End}); b.Start < b.End {
			out = append(out, b)
		}
	}
	*s = out
}

// splice follows List.Splice. New rows are not selected.
func (s *ranges) splice(from, to, count int) {
	s.remove(from, to)
	var out ranges
	for _, r := range *s {
		switch moved := count - (to - from); {
		case r.End <= from:
			out = append(out, r)
		case r.Start >= to:
			out = append(out, gpui.Range{Start: r.Start + moved, End: r.End + moved})
		default: // rows were inserted in the middle
			out = append(out, gpui.Range{Start: r.Start, End: from}, gpui.Range{Start: from + count, End: r.End + moved})
		}
	}
	*s = out[:len(out):len(out)]
}
