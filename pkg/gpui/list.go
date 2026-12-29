// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/list.rs and changed.

package gpui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// ListAlignment says at which end a list starts.
type ListAlignment uint8

const (
	AlignTop    ListAlignment = iota
	AlignBottom               // like a chat: it starts at the end and stays there until the user scrolls up
)

// ListOffset is a place in a list: a row, and a distance below its top. An Item
// equal to the number of rows is the end.
type ListOffset struct {
	Item   int
	Offset float32
}

// ListScroll tells what a list shows.
type ListScroll struct {
	From, To  int // the rows in view, without To
	Count     int
	AtEnd     bool
	Following bool // see ListState.FollowEnd
}

// ListState holds the rows' heights and the scroll position of a List. Keep it in
// the view, and tell it when rows come and go. It belongs to one list in one
// window: a view that is shown twice needs one for each place. NewListState creates it.
type ListState struct{ state *listState }

type listState struct {
	heights  heights
	align    ListAlignment
	overdraw float32
	window   *Window

	item      int     // the row at the top of the view, or the number of rows for the end
	offset    float64 // of the view below the top of that row; it can be negative or too large until the next frame
	since     float64 // the distance scrolled after the last frame, or NaN after a jump
	reveal    int     // the row to bring into view, or -1
	untouched bool    // nothing has scrolled the list
	follow    bool
	following bool
	atEnd     bool

	measureAll bool
	measured   rowSize // for which rows were measured by measureAll
	nodes      rowNodes
	placing    bool // rows are being laid out
	bounds     scene.Bounds
	view       float64 // the height between the paddings
	rows       []placedRow
	onScroll   func(ListScroll, *Window, *App)
	told       ListScroll
	hitbox     Hitbox // of the rows
	mouse      func(MouseEvent, Phase, *Window, *App)
	pressed    scene.Point
	held       bool    // the mouse button is down on a row, whose place has to stay
	shift      float64 // how far the rows of a short list were moved down in the last frame
	anchor     int     // the row that keeps its place while held, or -1 for the top one
	anchorY    float64 // its place in the view
	dragged    bool
}

// rowSize is what the heights of rows depend on.
type rowSize struct{ width, scale float32 }

type placedRow struct {
	index  int
	y      float64 // below the top of the view in the last frame
	height float64 // with margins
	bounds scene.Bounds
}

// NewListState returns the state of a list with count rows. Rows within overdraw
// points above and below the view are built too, which keeps their state and
// loads their images early.
func NewListState(count int, align ListAlignment, overdraw float32) ListState {
	s := &listState{align: align, overdraw: max(overdraw, 0)}
	s.mouse = s.onMouse
	s.reset(count)
	return ListState{s}
}

func (l ListState) made() *listState {
	if l.state == nil {
		panic("gpui: a ListState must come from NewListState")
	}
	return l.state
}

func (s *listState) reset(count int) {
	count = max(count, 0)
	s.heights = heights{}
	s.heights.splice(0, 0, count)
	s.item, s.offset, s.reveal, s.untouched, s.rows, s.measured = 0, 0, -1, true, nil, rowSize{}
	s.since, s.nodes.rows, s.shift, s.anchor = 0, nil, 0, -1
	if s.following = s.follows(); s.following {
		s.item = count
	}
}

// follows reports whether the list stays at its end once it is there.
func (s *listState) follows() bool { return s.follow || s.align == AlignBottom }

// onMouse keeps the rows in place while the user presses one, such as to select text. A
// drag stops following the end, as scrolling up does.
func (s *listState) onMouse(e MouseEvent, phase Phase, w *Window, _ *App) {
	const far = 4 // points, which no click moves
	switch {
	case phase != Capture:
	case e.Kind == platform.MouseDown && e.Button == 0:
		if s.held, s.dragged, s.pressed = s.hitbox.underMouse(w), false, e.Position; s.held {
			s.anchorAt(e.Position)
		}
	case !s.held:
	case e.Kind == platform.MouseUp && e.Button == 0 || e.Kind == platform.MouseMove:
		s.held = false
		refreshList(w)
	case e.Kind == platform.MouseDrag && !s.dragged && math.Hypot(float64(e.Position.X-s.pressed.X), float64(e.Position.Y-s.pressed.Y)) >= far:
		s.dragged, s.following, s.untouched = true, false, false
		refreshList(w)
	}
}

// anchorAt keeps the row at a point in its place.
func (s *listState) anchorAt(p scene.Point) {
	s.anchor = -1
	top, row := -1, -1
	for i, r := range s.rows {
		if r.index == s.item {
			top = i
		}
		if r.bounds.Y <= p.Y && p.Y < r.bounds.Y+r.bounds.H {
			row = i
		}
	}
	if top >= 0 && row >= 0 {
		s.anchor, s.anchorY = s.rows[row].index, s.rows[row].y-s.rows[top].y+s.shift-s.offset
	}
}

func (s *listState) change() {
	checkList(s.window)
	s.atEnd = false // until the next frame tells
	if s.placing {
		panic("gpui: a list cannot change while its rows are laid out")
	}
}

// Count returns the number of rows.
func (l ListState) Count() int { return l.made().heights.count }

// Splice tells the list that count rows took the place of the rows from up to,
// and without, to. What is in view stays where it is; a list that nothing has
// scrolled stays at its start. A function that builds a row, or moves an animation,
// cannot call it: use App.Dispatch there.
func (l ListState) Splice(from, to, count int) {
	s := l.made()
	s.change()
	n := s.heights.count
	from = min(max(from, 0), n)
	to, count = min(max(to, from), n), max(count, 0)
	moved := count - (to - from)
	s.heights.splice(from, to, count)
	switch {
	case !s.following && (n == 0 || s.untouched):
		s.item, s.offset = 0, 0
	case s.item >= to:
		s.item += moved
	case s.item >= from:
		if moved != 0 {
			s.item, s.offset = from, 0
		}
		for _, r := range s.rows {
			if y := r.y - s.since; r.index == to && y < s.view { // the first row in view that stays
				s.item, s.offset = from+count, -y
				break
			}
		}
	}
	s.nodes.splice(from, to, moved)
	switch {
	case s.anchor >= to:
		s.anchor += moved
	case s.anchor >= from && moved != 0:
		s.anchor = -1
	}
	switch {
	case s.reveal >= to:
		s.reveal += moved
	case s.reveal >= from+count:
		s.reveal = -1
	}
	kept := s.rows[:0]
	for _, r := range s.rows {
		if r.index >= to {
			r.index += moved
			kept = append(kept, r)
		} else if r.index < from {
			kept = append(kept, r)
		}
	}
	s.rows = kept
	refreshList(s.window)
}

// Reset replaces all rows and returns to the start of the list. What Splice says about
// functions that build rows holds here too.
func (l ListState) Reset(count int) {
	s := l.made()
	s.change()
	s.reset(count)
	refreshList(s.window)
}

// Remeasure forgets the heights of the rows from up to, and without, to. Rows in
// view are measured in every frame; for the others the heights only affect the
// estimates of PixelOffset.
func (l ListState) Remeasure(from, to int) {
	s := l.made()
	s.change()
	from = min(max(from, 0), s.heights.count)
	to = min(max(to, from), s.heights.count)
	s.heights.splice(from, to, to-from)
	refreshList(s.window)
}

// MeasureAll lays out rows that were not measured, and every row whenever the width
// of the list changes, so that PixelOffset is exact. That takes time in a long
// list.
func (l ListState) MeasureAll() ListState {
	s := l.made()
	s.change()
	s.measureAll = true
	return l
}

// ScrollBy moves the view down by a distance, or up if it is negative.
func (l ListState) ScrollBy(distance float32) {
	s := l.made()
	s.change()
	s.scroll(float64(distance))
	refreshList(s.window)
}

func (s *listState) scroll(dy float64) {
	switch {
	case dy != dy:
		return
	case math.IsInf(dy, 1):
		s.item, s.offset, s.since, s.shift, s.anchor = s.heights.count, 0, math.NaN(), 0, -1
	case math.IsInf(dy, -1):
		s.item, s.offset, s.since, s.shift, s.anchor = 0, 0, math.NaN(), 0, -1
	default:
		s.since += dy
		s.offset += dy
		s.anchorY -= dy
	}
	s.reveal, s.untouched = -1, false
	if dy < 0 {
		s.following = false
	}
}

// ScrollTo puts a place at the top of the view, as far as the end of the list
// allows it.
func (l ListState) ScrollTo(p ListOffset) {
	s := l.made()
	s.change()
	s.item, s.offset, s.reveal = min(max(p.Item, 0), s.heights.count), float64(p.Offset), -1
	s.untouched, s.since, s.shift, s.anchor = false, math.NaN(), 0, -1
	if s.offset-s.offset != 0 || s.item == s.heights.count {
		s.offset = 0
	}
	s.following = s.item == s.heights.count && s.follows()
	refreshList(s.window)
}

// ScrollToReveal scrolls no further than needed to show row i. A row that is
// higher than the view starts at its top.
func (l ListState) ScrollToReveal(i int) {
	s := l.made()
	s.change()
	if s.heights.count > 0 {
		s.reveal = min(max(i, 0), s.heights.count-1)
		s.following, s.untouched, s.shift, s.anchor = false, false, 0, -1
	}
	refreshList(s.window)
}

// ScrollToEnd shows the end of the list.
func (l ListState) ScrollToEnd() { l.ScrollTo(ListOffset{Item: l.made().heights.count}) }

// FollowEnd scrolls to the end, and keeps the end in view while rows are added or
// grow. Scrolling up or dragging in the rows pauses it until the end is in view again, and
// so does holding the mouse button down on a row.
func (l ListState) FollowEnd(on bool) {
	s := l.made()
	s.change()
	if s.follow = on; on {
		l.ScrollToEnd()
	} else {
		s.following = s.following && s.follows()
	}
}

// Following reports whether the list stays at its end.
func (l ListState) Following() bool { return l.made().following }

// Top returns the place at the top of the view when the list was last drawn, with
// the scrolling since then.
func (l ListState) Top() ListOffset {
	s := l.made()
	return ListOffset{s.item, float32(s.offset)}
}

// AtEnd reports whether the end of the list was in view when it was last drawn.
func (l ListState) AtEnd() bool { return l.made().atEnd }

// Bounds returns the list's place in the window when it was last drawn.
func (l ListState) Bounds() scene.Bounds { return l.made().bounds }

// ItemBounds returns the place of row i in the window when the list was last
// drawn. It reports false for a row that was not built.
func (l ListState) ItemBounds(i int) (scene.Bounds, bool) {
	for _, r := range l.made().rows {
		if r.index == i {
			return r.bounds, true
		}
	}
	return scene.Bounds{}, false
}

// PixelOffset returns how far the list is scrolled and the offset at its end, for
// a scroll bar. Rows that were not measured count with the average height.
func (l ListState) PixelOffset() (offset, end float64) {
	s := l.made()
	end = max(s.heights.total()-s.view, 0)
	return min(max(s.heights.top(s.item)+s.offset, 0), end), end
}

// OnScroll calls f after a frame in which the rows in view or another part of
// ListScroll changed.
func (l ListState) OnScroll(f func(e ListScroll, w *Window, cx *App)) { l.made().onScroll = f }

// ListElement is a scrolling list whose rows have different heights.
type ListElement struct {
	Styled[*ListElement]
	box   *DivElement
	state *listState
	row   func(i int, w *Window, cx *App) Element
}

// List returns a list that builds only the rows near the view, with row. It needs
// a height of its own or from its parent. A row without an ID is known by its
// number. The row with the focus is built even out of view, though a NativeView
// receives no keys there. Leave rows that are hidden out of the count: a list builds
// all of those next to the view.
func List(id string, state ListState, row func(i int, w *Window, cx *App) Element) *ListElement {
	l := NewElement[ListElement]()
	l.self, l.style = l, defaultStyle
	l.state, l.row = state.made(), row
	l.box, _ = newList(ElementID{Name: id}, l)
	return l
}

// RequestLayout implements Element.
func (l *ListElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	l.box.style = l.style
	return l.box.OverflowHidden().RequestLayout(w, cx)
}

// Prepaint implements Element.
func (l *ListElement) Prepaint(w *Window, cx *App, b scene.Bounds) { l.box.Prepaint(w, cx, b) }

// Paint implements Element.
func (l *ListElement) Paint(w *Window, cx *App, b scene.Bounds) {
	w.OnMouse(l.state.mouse)
	l.box.Paint(w, cx, b)
}

// listLayout lays out the rows of one frame.
type listLayout struct {
	*listState
	list *ListElement
	body *listBody
	w    *Window
	cx   *App
}

// height lays out row i, unless this frame has done so, and returns its height in
// whole pixels.
func (l *listLayout) height(i int) float64 {
	if r := l.body.row(i); r != nil {
		return float64(r.height)
	}
	r := l.body.layoutRow(l.list.row(i, l.w, l.cx), i, l.heights.count, float32(math.Inf(1)), l.w, l.cx)
	r.height = float32(l.w.snap64(float64(r.height)))
	l.heights.set(i, r.height)
	return float64(r.height)
}

func (l *ListElement) prepaintRows(b *listBody, w *Window, cx *App) {
	s := l.state
	s.window, s.bounds, s.rows = w, w.LayoutBounds(b.box.layoutID), s.rows[:0]
	s.hitbox = b.hitbox
	s.view = max(float64(b.view.H-b.padding[0]-b.padding[2]), 0)
	focused := s.nodes.begin(w)
	b.nodes = &s.nodes
	s.placing = true
	defer func() { s.placing = false }()
	p := listLayout{s, l, b, w, cx}
	if s.measureAll {
		p.measure()
	}
	shift := p.settle()
	p.place(shift, focused)
	s.since = 0
	s.report()
}

// measure lays out the rows whose heights are not known for this width.
func (l *listLayout) measure() {
	b := l.body
	if now := (rowSize{b.view.W - b.padding[1] - b.padding[3], l.w.scale}); l.measured != now {
		l.heights.splice(0, l.heights.count, l.heights.count)
		l.measured = now
	}
	for i := l.heights.unknown(0); i < l.heights.count; i = l.heights.unknown(i + 1) {
		l.height(i)
		r := &l.body.rows[0]
		l.w.next.forget(r.first, r.last)
		l.body.dropRows()
	}
}

// settle finds the row at the top of the view, so that no space is left beyond
// the ends of the list. It returns how far the rows of a short list move down.
func (l *listLayout) settle() (shift float64) {
	count := l.heights.count
	l.held = l.held && l.w.buttonDown
	if l.following && !l.held {
		l.item, l.offset, l.reveal = count, 0, -1
	}
	if l.held && l.reveal < 0 {
		if l.anchor >= 0 {
			l.item, l.offset = l.anchor, -l.anchorY
		} else {
			l.offset -= l.shift
		}
	}
	l.normalize()
	if l.reveal >= 0 {
		l.showRow(l.reveal)
		l.reveal = -1
		l.normalize()
	}
	if l.held && l.align == AlignBottom && l.offset < 0 {
		if shift = -l.offset; l.since < 0 { // scrolling up ends at the first row
			shift = min(shift, l.shift)
		}
	}
	l.offset = max(l.offset, 0)
	i, y := l.item, shift-l.offset
	for ; i < count && y <= l.view; i++ { // rows without height can follow the last one in view
		y += l.height(i)
	}
	if gap := l.view - y; i == count && gap > 0 {
		l.offset -= gap + shift
		shift = 0
		l.normalize()
		if l.offset < 0 { // all rows are in view
			if l.align == AlignBottom {
				shift = -l.offset
			}
			l.offset = 0
		}
		y = l.view
	}
	if l.shift = shift; l.held {
		at := shift - l.offset
		if l.anchor < l.item || l.anchor >= i {
			l.anchor = l.item
		}
		for k := l.item; k < l.anchor; k++ {
			at += l.height(k)
		}
		l.anchorY = at
	}
	const almost = 0.5
	l.atEnd = i == count && y <= l.view+almost
	if !l.held {
		l.following = l.atEnd && l.follows()
	}
	return shift
}

// normalize moves the offset into the row at the top of the view. It stays
// negative above the first row, and positive below the last.
func (l *listLayout) normalize() {
	count := l.heights.count
	if far := 2*l.view + 1000; l.offset > far || l.offset < -far { // skip rows by their estimated heights
		if count > 0 && l.heights.known == 0 {
			l.height(min(l.item, count-1))
		}
		if y := l.heights.top(l.item) + l.offset; count > 0 {
			l.item, l.offset = l.heights.at(max(y, 0))
		}
	}
	for l.offset < 0 && l.item > 0 {
		l.item--
		l.offset += l.height(l.item)
	}
	for l.offset > 0 && l.item < count {
		h := l.height(l.item)
		if l.offset < h {
			break
		}
		l.item++
		l.offset -= h
	}
	if l.item == count {
		l.offset = min(l.offset, 0)
	}
}

// showRow scrolls to a row that is not fully in view.
func (l *listLayout) showRow(target int) {
	if target <= l.item {
		l.item, l.offset = target, 0
		return
	}
	y := -l.offset
	for i := l.item; i < target && y <= l.view; i++ {
		y += l.height(i)
	}
	h := l.height(target)
	switch {
	case h > l.view:
		l.item, l.offset = target, 0
	case y+h > l.view:
		l.item, l.offset = target+1, -l.view
	}
}

// place puts the rows in view and those near it into the window, and the row with
// the focus, which receives keys even out of view.
func (l *listLayout) place(shift float64, focused int) {
	b, w := l.body, l.w
	above := float64(b.padding[0] + l.overdraw)
	below := l.view + float64(b.padding[2]+l.overdraw)
	first, y := l.item, shift-w.snap64(l.offset)
	for first > 0 && y > -above {
		first--
		y -= l.height(first)
	}
	put := func(i int, y float64) {
		h := l.height(i)
		r := b.row(i)
		b.placeRow(r, float32(y)+b.padding[0], w, l.cx)
		l.rows = append(l.rows, placedRow{i, y, h, r.bounds})
	}
	distance := func(i int) float64 { return w.snap64(l.heights.top(i) - l.heights.top(first)) }
	if focused >= 0 && focused < first {
		h := l.height(focused)
		put(focused, min(y+distance(focused), -above-h))
	}
	i, start := first, y
	for ; i < l.heights.count && y < below; i++ {
		put(i, y)
		y += l.height(i)
	}
	if focused >= i && focused < l.heights.count {
		l.height(focused)
		put(focused, max(start+distance(focused), below))
	}
	for k := range b.rows {
		if r := &b.rows[k]; !r.placed {
			w.next.forget(r.first, r.last)
		}
	}
}

// report tells the OnScroll handler what changed, once the frame is shown.
func (s *listState) report() {
	now := ListScroll{Count: s.heights.count, AtEnd: s.atEnd, Following: s.following}
	for _, r := range s.rows {
		if r.y+r.height > 0 && r.y < s.view {
			if now.To == 0 {
				now.From = r.index
			}
			now.To = r.index + 1
		}
	}
	if now == s.told {
		return
	}
	s.told = now
	if f, w := s.onScroll, s.window; f != nil {
		w.app.Dispatch(func(cx *App) {
			if !w.closed {
				f(now, w, cx)
			}
		})
	}
}

func (l *ListElement) scrollRows(dy float64) bool {
	s := l.state
	if dy < 0 && s.item == 0 && s.offset <= 0 || dy > 0 && s.atEnd && s.since == 0 {
		return false
	}
	s.scroll(dy)
	return true
}
