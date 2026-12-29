// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/div.rs and window.rs and changed.

package gpui

import (
	"reflect"
	"slices"
	"time"

	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// FilePaths is the value of files that the user drags from another application.
// Use it with OnDrop, DragOver, and OnDragMove.
type FilePaths []string

// DragMoveEvent reports that the mouse moved while a value was dragged.
type DragMoveEvent[T any] struct {
	MouseEvent
	Value  T
	Bounds scene.Bounds // of the element with the handler
}

// dragSource is what OnDrag sets.
type dragSource struct {
	typ     reflect.Type // nil without OnDrag
	value   any
	preview func(grabbed scene.Point, w *Window, cx *App) Element
}

// dragHandler has one of its functions.
type dragHandler struct {
	typ  reflect.Type
	drop func(value any, w *Window, cx *App)
	over func(*StyleBuilder)
	move func(e MouseEvent, value any, b scene.Bounds, w *Window, cx *App)
}

// drag is what the user drags in a window.
type drag struct {
	dragSource
	files  bool        // from another application
	offset scene.Point // of the mouse in the element that is dragged
	edge   time.Time   // of the last frame in which the drag scrolled something
}

// press is a press on an element with OnDrag, which becomes a drag when the mouse
// moves far enough.
type press struct {
	element    uint64 // or 0
	at, offset scene.Point
}

const dragDistance = 3

// OnDrag lets the user drag a value from the element to one with OnDrop for the
// same type. preview returns what follows the mouse; grabbed is the place in the
// element where the user holds it. The preview stands where the element would if
// it moved along. Without a preview, OnDragMove can use the drag to resize
// something.
func (d *DivElement) OnDrag[T any](value T, preview func(value T, grabbed scene.Point, w *Window, cx *App) Element) *DivElement {
	s := &d.interactive().drag
	*s = dragSource{typ: reflect.TypeFor[T](), value: value}
	if preview != nil {
		s.preview = func(grabbed scene.Point, w *Window, cx *App) Element { return preview(value, grabbed, w, cx) }
	}
	return d
}

func (d *DivElement) handleDrag(h dragHandler) *DivElement {
	a := d.interactive()
	a.drags = append(a.drags, h)
	return d
}

// OnDrop calls f when the user drops a value of type T on the element. Of nested
// elements, the innermost one receives it.
func (d *DivElement) OnDrop[T any](f func(value T, w *Window, cx *App)) *DivElement {
	return d.handleDrag(dragHandler{typ: reflect.TypeFor[T](), drop: func(value any, w *Window, cx *App) { f(as[T](value), w, cx) }})
}

// DragOver changes the look while a value of type T is dragged over the element.
// If the element has OnDrop for the type, that is while it would receive the
// value.
func (d *DivElement) DragOver[T any](f func(s *StyleBuilder)) *DivElement {
	return d.handleDrag(dragHandler{typ: reflect.TypeFor[T](), over: f})
}

// OnDragMove calls f when the mouse moves while a value of type T is dragged,
// wherever the mouse is.
func (d *DivElement) OnDragMove[T any](f func(e DragMoveEvent[T], w *Window, cx *App)) *DivElement {
	return d.handleDrag(dragHandler{typ: reflect.TypeFor[T](), move: func(e MouseEvent, value any, b scene.Bounds, w *Window, cx *App) {
		f(DragMoveEvent[T]{e, as[T](value), b}, w, cx)
	}})
}

// as returns the value as a T, which can be a nil interface.
func as[T any](value any) T {
	v, _ := value.(T)
	return v
}

// Dragging reports whether the user drags a value of type T in the window, and
// returns it.
func (w *Window) Dragging[T any]() (value T, ok bool) {
	w.app.check()
	if w.drag == nil || w.drag.typ != reflect.TypeFor[T]() {
		return value, false
	}
	return as[T](w.drag.value), true
}

// CancelDrag ends a drag without a drop.
func (w *Window) CancelDrag() {
	w.app.check()
	w.press = press{}
	if w.drag != nil {
		w.drag = nil
		w.Refresh()
	}
}

func (d *DivElement) hasDrag(typ reflect.Type, is func(*dragHandler) bool) bool {
	return d.act != nil && slices.ContainsFunc(d.act.drags, func(h dragHandler) bool { return h.typ == typ && is(&h) })
}

func isDrop(h *dragHandler) bool { return h.drop != nil }
func isOver(h *dragHandler) bool { return h.over != nil }

// dropTarget returns the element that would receive the dragged value, or nil.
func (w *Window) dropTarget(f *frame) (target *DivElement) {
	if w.drag == nil {
		return nil
	}
	for _, d := range f.targets {
		if d.hitbox.underMouse(w) && d.hasDrag(w.drag.typ, isDrop) && (target == nil || f.above(d.hitbox, target.hitbox)) {
			target = d
		}
	}
	return target
}

// draggedOver reports whether the styles of DragOver apply.
func (d *DivElement) draggedOver(w *Window) bool {
	if w.drag == nil || !d.hitbox.underMouse(w) || !d.hasDrag(w.drag.typ, isOver) {
		return false
	}
	if !d.hasDrag(w.drag.typ, isDrop) {
		return true
	}
	f := w.shown
	if d.hitbox.frame == w.next.id {
		f = w.next
	}
	target := w.dropTarget(f)
	return target == nil || target == d
}

// startDrag begins a drag once the mouse is far enough from the press.
func (w *Window) startDrag(e MouseEvent) {
	p := w.press
	x, y := e.Position.X-p.at.X, e.Position.Y-p.at.Y
	if p.element == 0 || x*x+y*y < dragDistance*dragDistance {
		return
	}
	w.press = press{}
	for _, d := range w.shown.sources {
		if d.scope.seal == p.element {
			w.drag = &drag{dragSource: d.act.drag, offset: p.offset}
			w.pressed = w.pressed[:0] // the release is no click
			w.Refresh()
			return
		}
	}
}

// dragMoved tells the elements around about the drag.
func (w *Window) dragMoved(e MouseEvent) {
	w.Refresh() // the preview follows the mouse
	f, id, dragged := w.shown, w.shown.id, w.drag
	for _, d := range f.targets {
		for i := range d.act.drags {
			if h := &d.act.drags[i]; h.move != nil && h.typ == dragged.typ {
				if h.move(e, dragged.value, d.act.bounds, w, w.app); !w.live(id) || w.drag != dragged {
					return
				}
			}
		}
	}
}

// drop gives the value to the element under the mouse and ends the drag.
func (w *Window) drop() (taken bool) {
	target, dragged, id := w.dropTarget(w.shown), w.drag, w.shown.id
	w.CancelDrag()
	if target == nil {
		return false
	}
	for i := range target.act.drags {
		if h := &target.act.drags[i]; h.drop != nil && h.typ == dragged.typ {
			if h.drop(dragged.value, w, w.app); !w.live(id) {
				break
			}
		}
	}
	return true
}

// fileDrop handles files from another application. It reports whether an element
// takes them.
func (w *Window) fileDrop(e platform.FileDropEvent) bool {
	w.mouse, w.mouseInside = e.Position, e.Kind != platform.FileExit
	if e.Kind == platform.FileEnter {
		w.press, w.pressed, w.buttonDown = press{}, w.pressed[:0], false
		w.drag = &drag{dragSource: dragSource{typ: reflect.TypeFor[FilePaths](), value: FilePaths(slices.Clone(e.Paths))}, files: true}
		w.hideTooltip()
	}
	if w.drag == nil || !w.drag.files {
		return false
	}
	w.mouseMoved()
	switch e.Kind {
	case platform.FileExit:
		w.CancelDrag()
		return false
	case platform.FileDrop:
		return w.drop()
	}
	w.dragMoved(MouseEvent{Kind: platform.MouseDrag, Position: e.Position})
	return !w.closed && w.dropTarget(w.shown) != nil
}

// edgeScroller is a listener whose content scrolls when a drag is near its edge.
type edgeScroller interface {
	// scrollEdge scrolls for a time in seconds. It reports whether the content moved.
	scrollEdge(w *Window, seconds float32) bool
}

// scrollEdges scrolls the innermost area that can move below a drag near its edge,
// a step in every frame.
func (w *Window) scrollEdges() {
	d := w.drag
	if d == nil || d.preview == nil && !d.files {
		return
	}
	now := w.app.clock.Now()
	seconds := float32(1) / 60
	if !d.edge.IsZero() {
		seconds = min(float32(now.Sub(d.edge).Seconds()), 0.05)
	}
	d.edge = time.Time{}
	for _, l := range slices.Backward(w.shown.listeners) {
		if s, ok := l.(edgeScroller); ok && s.scrollEdge(w, seconds) {
			d.edge = now
			w.Refresh()
			return
		}
	}
}

// edgeSpeed returns how fast an area scrolls for a mouse at a distance from its
// start, in points per second.
func edgeSpeed(at, size float32) float32 {
	const fastest = 1200
	zone := min(size/4, 40)
	if !(zone > 0) || at < 0 || at > size {
		return 0
	}
	if near := (zone - at) / zone; near > 0 {
		return -fastest * near * near
	}
	if near := (at - size + zone) / zone; near > 0 {
		return fastest * near * near
	}
	return 0
}

// scrollEdge implements edgeScroller.
func (d *DivElement) scrollEdge(w *Window, seconds float32) bool {
	a := d.act
	if a.scroll == [2]bool{} || a.scrollState == nil || !d.hitbox.scrolls(w) {
		return false
	}
	b, s := d.hitbox.in(w).bounds, a.scrollState
	before := s.offset
	if a.scroll[0] {
		s.offset.X -= edgeSpeed(w.mouse.X-b.X, b.W) * seconds
	}
	if a.scroll[1] {
		s.offset.Y -= edgeSpeed(w.mouse.Y-b.Y, b.H) * seconds
	}
	s.limit()
	return s.offset != before
}

// scrollEdge implements edgeScroller.
func (b *listBody) scrollEdge(w *Window, seconds float32) bool {
	if !b.hitbox.scrolls(w) {
		return false
	}
	area := b.hitbox.in(w).bounds
	v := edgeSpeed(w.mouse.Y-area.Y, area.H)
	return v != 0 && b.source.scrollRows(float64(v*seconds))
}
