// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/div.rs and changed.

package gpui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// ScrollHandle reads and changes the scroll position of the element that it is
// given to with TrackScroll. Keep it in the view. NewScrollHandle creates it.
type ScrollHandle struct{ state *scrollState }

type scrollState struct {
	offset, max scene.Point // offset is negative once scrolled
	bounds      scene.Bounds
	target      int // the child to bring into view, or -1
	window      *Window
}

// NewScrollHandle returns a handle at the start of the content.
func NewScrollHandle() ScrollHandle { return ScrollHandle{&scrollState{target: -1}} }

func (h ScrollHandle) made() *scrollState {
	if h.state == nil {
		panic("gpui: a ScrollHandle must come from NewScrollHandle")
	}
	return h.state
}

// Offset returns how far the content has moved: 0 at the start, and negative
// further down or right.
func (h ScrollHandle) Offset() scene.Point { return h.made().offset }

// MaxOffset returns the largest distance from the start, as a positive number.
func (h ScrollHandle) MaxOffset() scene.Point { return h.made().max }

// Bounds returns the element's place in the window when it was last drawn.
func (h ScrollHandle) Bounds() scene.Bounds { return h.made().bounds }

// SetOffset scrolls to an offset. The next frame limits it to the content, so
// negative infinity is the end.
func (h ScrollHandle) SetOffset(p scene.Point) {
	s := h.made()
	s.check()
	s.offset = p
	s.refresh()
}

// ScrollToItem scrolls no further than needed to show the i-th child.
func (h ScrollHandle) ScrollToItem(i int) {
	s := h.made()
	s.check()
	s.target = i
	s.refresh()
}

func (s *scrollState) check() {
	if s.window != nil {
		s.window.app.check()
	}
}

func (s *scrollState) refresh() {
	if s.window != nil && !s.window.closed && s.window.app.drawing == nil {
		s.window.Refresh()
	}
}

func limitScroll(v, most float32) float32 {
	if v != v {
		return 0
	}
	return min(max(v, -most), 0)
}

func (s *scrollState) limit() {
	s.offset = scene.Point{X: limitScroll(s.offset.X, s.max.X), Y: limitScroll(s.offset.Y, s.max.Y)}
}

// reveal returns the offset nearest to v at which an item is inside a box. An
// item that is larger than the box starts where the box starts.
func reveal(v, item, itemSize, box, boxSize float32) float32 {
	switch {
	case itemSize > boxSize || item+v < box:
		return box - item
	case item+itemSize+v > box+boxSize:
		return box + boxSize - item - itemSize
	}
	return v
}

// OverflowScroll clips children and lets the user scroll in both directions.
func (d *DivElement) OverflowScroll() *DivElement { return d.OverflowXScroll().OverflowYScroll() }

// OverflowXScroll clips children on the left and right and lets the user scroll
// sideways.
func (d *DivElement) OverflowXScroll() *DivElement {
	d.interactive().scroll[0] = true
	return d.OverflowXHidden()
}

// OverflowYScroll clips children at the top and bottom and lets the user scroll
// up and down.
func (d *DivElement) OverflowYScroll() *DivElement {
	d.interactive().scroll[1] = true
	return d.OverflowYHidden()
}

// TrackScroll connects a handle to the element's scroll position. With
// OverflowHidden, only the handle moves the content.
func (d *DivElement) TrackScroll(h ScrollHandle) *DivElement {
	d.interactive().scrollState = h.made()
	return d
}

// movable returns the axes along which the content can move.
func (d *DivElement) movable() (axes [2]bool) {
	if a := d.act; a != nil {
		axes = a.scroll
		if a.scrollState != nil {
			clips := d.style.layout.Clips
			axes = [2]bool{axes[0] || clips[0], axes[1] || clips[1]}
		}
	}
	return axes
}

// prepaintScroll limits the scroll position to the content and returns it in
// whole pixels, so that children keep their sizes while they move.
func (d *DivElement) prepaintScroll(w *Window, b scene.Bounds) scene.Point {
	a, movable := d.act, d.movable()
	if a.scrollState == nil {
		s, isNew := stateAt[scrollState](w, d.scope.auto)
		if isNew {
			s.target = -1
		}
		a.scrollState = s
	}
	s := a.scrollState
	s.window, s.bounds = w, b
	box, content, border := w.tree.Bounds(d.layoutID), w.tree.ContentSize(d.layoutID), d.style.layout.Border
	most := func(axis int, v float32) float32 {
		if !movable[axis] {
			return 0
		}
		return max(float32(math.Round(float64(v)*100)/100), 0)
	}
	s.max = scene.Point{X: most(0, content.W+border[1]+border[3]-box.W), Y: most(1, content.H+border[0]+border[2]-box.H)}
	if s.target >= 0 && s.target < len(d.children) {
		item := w.LayoutBounds(d.children[s.target].id)
		byHandle := a.scroll == [2]bool{}
		if a.scroll[0] || byHandle {
			s.offset.X = reveal(s.offset.X, item.X, item.W, b.X, b.W)
		}
		if a.scroll[1] || byHandle {
			s.offset.Y = reveal(s.offset.Y, item.Y, item.H, b.Y, b.H)
		}
		s.target = -1
	}
	s.limit()
	return scene.Point{X: w.snap(s.offset.X), Y: w.snap(s.offset.Y)}
}

// scrolled returns the distance of an event in points. A swipe counts only along
// the axis on which it moves most.
func scrolled(e ScrollEvent, lineHeight float32) (x, y float32) {
	if e.Precise {
		if math.Abs(float64(e.Delta.X)) > math.Abs(float64(e.Delta.Y)) {
			return e.Delta.X, 0
		}
		return 0, e.Delta.Y
	}
	return e.Delta.X * lineHeight, e.Delta.Y * lineHeight
}

// scrollBy moves the content by what the user scrolled. It reports whether the
// content moved.
func (d *DivElement) scrollBy(e ScrollEvent) bool {
	a := d.act
	x, y := scrolled(e, a.lineHeight)
	switch a.scroll {
	case [2]bool{true, false}: // a plain wheel moves the only axis
		if x == 0 && !e.Precise {
			x = y
		}
		y = 0
	case [2]bool{false, true}:
		if y == 0 && !e.Precise {
			y = x
		}
		x = 0
	default:
		if math.Abs(float64(x)) > math.Abs(float64(y)) {
			y = 0
		} else {
			x = 0
		}
	}
	s := a.scrollState
	before := s.offset
	s.offset = scene.Point{X: before.X + x, Y: before.Y + y}
	s.limit()
	return s.offset != before
}
