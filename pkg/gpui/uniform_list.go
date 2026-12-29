// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/uniform_list.rs and changed.

package gpui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// ScrollStrategy says where a list shows the row that it scrolls to.
type ScrollStrategy uint8

const (
	ScrollTop ScrollStrategy = iota
	ScrollCenter
	ScrollBottom
	ScrollNearest // no further than needed to show the row
)

// UniformListHandle reads and changes the scroll position of the list that it is
// given to with TrackScroll. Keep it in the view. It belongs to one list in one
// window. NewUniformListHandle creates it.
type UniformListHandle struct{ state *uniformState }

type uniformState struct {
	offset, max float64 // of the start of the content above the top of the view
	height, top float64 // of a row, and of the padding above the first one
	bounds      scene.Bounds
	target      int // the row to show, or -1
	strategy    ScrollStrategy
	nodes       rowNodes
	window      *Window
}

// NewUniformListHandle returns a handle at the first row.
func NewUniformListHandle() UniformListHandle { return UniformListHandle{&uniformState{target: -1}} }

func (h UniformListHandle) made() *uniformState {
	if h.state == nil {
		panic("gpui: a UniformListHandle must come from NewUniformListHandle")
	}
	return h.state
}

// Offset returns how far the list is scrolled down.
func (h UniformListHandle) Offset() float64 { return h.made().offset }

// MaxOffset returns the offset at the end of the list when it was last drawn.
func (h UniformListHandle) MaxOffset() float64 { return h.made().max }

// Bounds returns the list's place in the window when it was last drawn.
func (h UniformListHandle) Bounds() scene.Bounds { return h.made().bounds }

// AtEnd reports whether the end of the list is in view.
func (h UniformListHandle) AtEnd() bool { return h.made().offset >= h.made().max }

// RowHeight returns the height of a row when the list was last drawn, in whole pixels.
func (h UniformListHandle) RowHeight() float64 { return h.made().height }

// Splice tells the list that count rows took the place of the rows from up to, and
// without, to. The rows in view that stay keep their places, unless the list is at its
// start.
func (h UniformListHandle) Splice(from, to, count int) {
	s := h.made()
	checkList(s.window)
	from, count = max(from, 0), max(count, 0)
	to = max(to, from)
	moved := count - (to - from)
	switch {
	case s.target >= to:
		s.target += moved
	case s.target >= from+count:
		s.target = -1
	}
	if s.height > 0 && s.offset > 0 && !math.IsInf(s.offset, 1) {
		shift := float64(moved) * s.height
		switch first := int(max(s.offset-s.top, 0) / s.height); {
		case first >= to:
			s.offset += shift
		case first >= from && s.top+float64(to)*s.height < s.offset+float64(s.bounds.H):
			s.offset += shift // the first row that stays is in view
		case first >= from:
			s.offset = float64(from) * s.height
		}
	}
	s.nodes.splice(from, to, moved)
	refreshList(s.window)
}

// SetOffset scrolls to an offset. The next frame limits it to the rows, so
// infinity is the end.
func (h UniformListHandle) SetOffset(v float64) {
	s := h.made()
	checkList(s.window)
	s.offset, s.target = v, -1
	refreshList(s.window)
}

// ScrollToItem shows a row at the given place, as far as the ends of the list
// allow it.
func (h UniformListHandle) ScrollToItem(i int, at ScrollStrategy) {
	s := h.made()
	checkList(s.window)
	s.target, s.strategy = max(i, 0), at
	refreshList(s.window)
}

func checkList(w *Window) {
	if w != nil {
		w.app.check()
	}
}

func refreshList(w *Window) {
	if w != nil && !w.closed && w.app.drawing == nil {
		w.Refresh()
	}
}

// UniformListElement is a scrolling list whose rows have the same height.
type UniformListElement struct {
	Styled[*UniformListElement]
	box   *DivElement
	count int
	rows  func(from, to int, w *Window, cx *App) []Element
	state *uniformState
}

// UniformList returns a list of count rows that draws only those in view. rows
// returns the elements of the rows from up to, and without, to. All rows are as
// high as row 0 and as wide as the list. The list needs a height of its own or
// from its parent. A row without an ID is known by its number. The row with the
// focus is built even out of view, also by its number: call Splice on the handle when
// rows change their places. A NativeView receives no keys there.
func UniformList(id string, count int, rows func(from, to int, w *Window, cx *App) []Element) *UniformListElement {
	l := NewElement[UniformListElement]()
	l.self, l.style = l, defaultStyle
	l.count, l.rows = max(count, 0), rows
	l.box, _ = newList(ElementID{Name: id}, l)
	return l
}

// TrackScroll connects a handle to the list's scroll position.
func (l *UniformListElement) TrackScroll(h UniformListHandle) *UniformListElement {
	l.state = h.made()
	return l
}

// RequestLayout implements Element.
func (l *UniformListElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	l.box.style = l.style
	return l.box.OverflowHidden().RequestLayout(w, cx)
}

// Prepaint implements Element.
func (l *UniformListElement) Prepaint(w *Window, cx *App, b scene.Bounds) { l.box.Prepaint(w, cx, b) }

// Paint implements Element.
func (l *UniformListElement) Paint(w *Window, cx *App, b scene.Bounds) { l.box.Paint(w, cx, b) }

func (l *UniformListElement) prepaintRows(b *listBody, w *Window, cx *App) {
	if l.state == nil {
		s, isNew := stateAt[uniformState](w, b.scope.auto)
		if isNew {
			s.target = -1
		}
		l.state = s
	}
	s := l.state
	s.window, s.bounds = w, w.LayoutBounds(b.box.layoutID)
	focused := s.nodes.begin(w)
	b.nodes = &s.nodes
	var height float64
	if l.count > 0 {
		for _, e := range l.rows(0, 1, w, cx) {
			r := b.layoutRow(e, 0, l.count, float32(math.Inf(1)), w, cx)
			w.next.forget(r.first, r.last)
			height = w.snap64(float64(r.height))
			break
		}
		b.dropRows()
	}
	view, top, bottom := float64(b.view.H), float64(b.padding[0]), float64(b.padding[2])
	s.height, s.top = height, top
	s.max = max(top+float64(l.count)*height+bottom-view, 0)
	s.reveal(l.count, height, view, top, bottom)
	if s.offset != s.offset {
		s.offset = 0
	}
	s.offset = min(max(s.offset, 0), s.max)
	if !(height > 0) {
		return
	}
	offset := w.snap64(s.offset)
	from := min(max(int((offset-top)/height), 0), l.count)
	to := min(max(int(math.Ceil((offset+view-top)/height)), from), l.count)
	if view <= 0 {
		to = from
	}
	show := func(from, to int) {
		if from >= to {
			return
		}
		rows := l.rows(from, to, w, cx)
		for i, e := range rows[:min(len(rows), to-from)] {
			r := b.layoutRow(e, from+i, l.count, float32(height), w, cx)
			b.placeRow(r, float32(top+float64(from+i)*height-offset), w, cx)
		}
	}
	// The row with the focus receives keys even out of view.
	if focused >= 0 && focused < from {
		show(focused, focused+1)
	}
	show(from, to)
	if focused >= to && focused < l.count {
		show(focused, focused+1)
	}
}

// reveal applies ScrollToItem.
func (s *uniformState) reveal(count int, height, view, top, bottom float64) {
	if s.target < 0 {
		return
	}
	i := float64(min(s.target, max(count-1, 0)))
	s.target = -1
	atTop, atBottom := i*height, top+(i+1)*height+bottom-view
	strategy := s.strategy
	if strategy == ScrollNearest {
		switch {
		case height > view || top+i*height < s.offset:
			strategy = ScrollTop
		case top+(i+1)*height > s.offset+view:
			strategy = ScrollBottom
		default:
			return
		}
	}
	switch strategy {
	case ScrollTop:
		s.offset = atTop
	case ScrollCenter:
		s.offset = top + (i+0.5)*height - view/2
	case ScrollBottom:
		s.offset = atBottom
	}
}

func (l *UniformListElement) scrollRows(dy float64) bool {
	s := l.state
	before := s.offset
	s.offset = min(max(before+dy, 0), s.max)
	return s.offset != before
}
