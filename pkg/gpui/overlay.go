// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/deferred.rs and elements/anchored.rs and changed.

package gpui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// DeferredElement draws its content above the rest of the window. The content
// keeps its place in the layout, and nothing clips it.
type DeferredElement struct {
	content  child
	priority int
	scope    scope
	origin   scene.Point
	text     textStyle
	node     int32
	first    int // its hitboxes are frame.hitboxes[first:last]
	last     int
}

// Deferred returns an element that draws e above everything outside it, such as
// a menu.
func Deferred(e Element) *DeferredElement {
	d := NewElement[DeferredElement]()
	d.content.element = e
	return d
}

// Priority orders deferred elements: the higher ones are drawn above. An element
// inside a deferred one is at least as high as that one.
func (d *DeferredElement) Priority(p int) *DeferredElement { d.priority = p; return d }

// RequestLayout implements Element.
func (d *DeferredElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	d.text = w.text
	return d.content.requestLayout(w, cx)
}

// Prepaint implements Element.
func (d *DeferredElement) Prepaint(w *Window, _ *App, b scene.Bounds) {
	d.content.bounds, d.scope, d.origin, d.node = b, w.part(), w.origin, w.node
	if w.deferring != nil {
		d.priority = max(d.priority, w.deferring.priority)
	}
	w.next.deferred = append(w.next.deferred, d)
}

// Paint implements Element. The window paints the content later.
func (d *DeferredElement) Paint(*Window, *App, scene.Bounds) {}

// prepaintDeferred runs Prepaint on the content of deferred elements, which may
// contain further ones, and puts them into the order of painting.
func (w *Window) prepaintDeferred() {
	f, outer := w.next, w.text
	f.plain = len(f.hitboxes)
	for i := 0; i < len(f.deferred); i++ {
		d := f.deferred[i]
		w.scope, w.origin, w.node, w.deferring, w.text = d.scope, d.origin, d.node, d, d.text
		d.first = len(f.hitboxes)
		d.content.prepaint(w, w.app)
		d.last = len(f.hitboxes)
	}
	w.origin, w.node, w.deferring, w.text = scene.Point{}, -1, nil, outer
	slices.SortStableFunc(f.deferred, func(a, b *DeferredElement) int { return a.priority - b.priority })
}

func (w *Window) paintDeferred(deferred []*DeferredElement) {
	outer := w.text
	for _, d := range deferred {
		w.scope, w.text = d.scope, d.text
		d.content.paint(w, w.app)
	}
	w.text = outer
}

// Corner is a corner of a box or the middle of one of its sides.
type Corner uint8

const (
	TopLeft Corner = iota
	TopCenter
	TopRight
	LeftCenter
	RightCenter
	BottomLeft
	BottomCenter
	BottomRight
)

// sides returns where a corner is along each axis: 0 left or top, 1 right or
// bottom.
func (c Corner) sides() [2]float32 {
	return [...][2]float32{{0, 0}, {0.5, 0}, {1, 0}, {0, 0.5}, {1, 0.5}, {0, 1}, {0.5, 1}, {1, 1}}[c]
}

type anchorPlace uint8

const (
	anchorInPlace anchorPlace = iota
	anchorAt
	anchorAttached
)

// AnchoredElement places its children at a point and keeps them inside the
// window.
type AnchoredElement struct {
	children []child
	scope    scope
	anchor   Corner
	place    anchorPlace
	target   scene.Bounds
	corner   Corner
	offset   scene.Point
	snap     bool
	margin   float32
}

// Anchored returns an element for menus and other popovers, usually inside
// Deferred. Its corner is where its parent puts it, unless Position or Attach
// says otherwise. When there is no room, it changes to another corner.
func Anchored() *AnchoredElement { return NewElement[AnchoredElement]() }

func clearAnchored(a *AnchoredElement) {
	children := a.children
	clear(children)
	*a = AnchoredElement{children: children[:0]}
}

// Child adds a child. It ignores nil.
func (a *AnchoredElement) Child(e Element) *AnchoredElement {
	if e != nil {
		a.children = append(a.children, child{element: e})
	}
	return a
}

// Anchor sets which corner of the element is placed. It is the top left one
// unless set.
func (a *AnchoredElement) Anchor(c Corner) *AnchoredElement { a.anchor = c; return a }

// Position puts the element's corner at a point of the window.
func (a *AnchoredElement) Position(p scene.Point) *AnchoredElement {
	a.place, a.target = anchorAt, scene.Bounds{X: p.X, Y: p.Y}
	return a
}

// Attach puts the element's corner on a corner of a box in the window. Where the
// element does not fit, it moves to the opposite side of the box if there is
// more room.
func (a *AnchoredElement) Attach(box scene.Bounds, c Corner) *AnchoredElement {
	a.place, a.target, a.corner = anchorAttached, box, c
	return a
}

// Offset moves the element away from its place.
func (a *AnchoredElement) Offset(p scene.Point) *AnchoredElement { a.offset = p; return a }

// SnapToWindow moves an element that does not fit back into the window, to a
// distance from its edge, and keeps its corner.
func (a *AnchoredElement) SnapToWindow(margin float32) *AnchoredElement {
	a.snap, a.margin = true, margin
	return a
}

var anchoredStyle = func() layout.Style {
	s := layout.DefaultStyle()
	s.Position, s.Display = layout.Absolute, layout.Flex
	return s
}()

// RequestLayout implements Element.
func (a *AnchoredElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	outer := w.scope
	outer.count++
	w.enterPosition()
	a.scope = w.scope
	w.scope.seal = mix(w.scope.seal, positions(a.children))
	first := len(w.ids)
	for i := range a.children {
		id := a.children[i].requestLayout(w, cx)
		w.ids = append(w.ids, id)
	}
	id := w.tree.Node(&anchoredStyle, w.ids[first:])
	w.ids, w.scope = w.ids[:first], outer
	return id
}

// overflow returns how much of a range lies outside [0, limit].
func overflow(start, size, limit float32) float32 {
	return max(-start, 0) + max(start+size-limit, 0)
}

// position returns where the element starts along one axis.
func (a *AnchoredElement) position(axis int, target, targetSize, size, offset, limit float32) float32 {
	anchor, corner := a.anchor.sides()[axis], a.corner.sides()[axis]
	at := func(anchor, corner, offset float32) float32 { return target + corner*targetSize + offset - anchor*size }
	start := at(anchor, corner, offset)
	if out := overflow(start, size, limit); out > 0 {
		switch {
		case a.place == anchorAttached:
			if corner != 0.5 && anchor == 1-corner { // beside the target
				if other := at(1-anchor, 1-corner, -offset); overflow(other, size, limit) < out {
					start = other
				}
			}
		case !a.snap && anchor != 0.5:
			if other := at(1-anchor, corner, 0); overflow(other, size, limit) == 0 {
				start = other
			}
		}
	}
	if start+size > limit {
		start = limit - size - a.margin
	}
	if start < 0 {
		start = a.margin
	}
	return start
}

// Prepaint implements Element.
func (a *AnchoredElement) Prepaint(w *Window, cx *App, b scene.Bounds) {
	if a.place == anchorInPlace {
		a.target = scene.Bounds{X: b.X, Y: b.Y}
	}
	var right, bottom float32
	for i := range a.children {
		c := w.LayoutBounds(a.children[i].id)
		right, bottom = max(right, c.X+c.W-b.X), max(bottom, c.Y+c.H-b.Y)
	}
	x := a.position(0, a.target.X, a.target.W, right, a.offset.X, w.size.W)
	y := a.position(1, a.target.Y, a.target.H, bottom, a.offset.Y, w.size.H)
	outer, outerScope := w.origin, w.scope
	w.origin, w.scope = scene.Point{X: outer.X + w.snap(x-b.X), Y: outer.Y + w.snap(y-b.Y)}, a.scope
	for i := range a.children {
		a.children[i].prepaint(w, cx)
	}
	w.origin, w.scope = outer, outerScope
}

// Paint implements Element.
func (a *AnchoredElement) Paint(w *Window, cx *App, _ scene.Bounds) {
	outer := w.scope
	w.scope = a.scope
	for i := range a.children {
		a.children[i].paint(w, cx)
	}
	w.scope = outer
}
