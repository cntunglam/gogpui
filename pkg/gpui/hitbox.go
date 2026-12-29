// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's window.rs and changed.

package gpui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// HitboxBehavior says what an area does to the areas beneath it.
type HitboxBehavior uint8

const (
	HitboxNormal            HitboxBehavior = iota // the areas beneath receive the mouse too
	HitboxOcclude                                 // hides the mouse from everything beneath
	HitboxBlockExceptScroll                       // the areas beneath receive only scrolling
)

// Hitbox is an area of one frame that notices the mouse.
type Hitbox struct {
	frame uint64
	index int32
}

type hitbox struct {
	bounds   scene.Bounds
	behavior HitboxBehavior
	native   bool  // a view of the platform takes the clicks
	end      int32 // the index after the areas of the elements inside
	hovered  bool  // the mouse is over it, and nothing above blocks it
	scrolls  bool  // it receives scrolling
}

type cursorArea struct {
	hitbox Hitbox
	cursor platform.Cursor
}

// The shapes of the mouse pointer.
const (
	CursorArrow                 = platform.CursorArrow
	CursorText                  = platform.CursorText
	CursorCrosshair             = platform.CursorCrosshair
	CursorClosedHand            = platform.CursorClosedHand
	CursorOpenHand              = platform.CursorOpenHand
	CursorPointingHand          = platform.CursorPointingHand
	CursorResizeLeft            = platform.CursorResizeLeft
	CursorResizeRight           = platform.CursorResizeRight
	CursorResizeLeftRight       = platform.CursorResizeLeftRight
	CursorResizeUp              = platform.CursorResizeUp
	CursorResizeDown            = platform.CursorResizeDown
	CursorResizeUpDown          = platform.CursorResizeUpDown
	CursorResizeUpLeftDownRight = platform.CursorResizeUpLeftDownRight
	CursorResizeUpRightDownLeft = platform.CursorResizeUpRightDownLeft
	CursorResizeColumn          = platform.CursorResizeColumn
	CursorResizeRow             = platform.CursorResizeRow
	CursorVerticalText          = platform.CursorVerticalText
	CursorNotAllowed            = platform.CursorNotAllowed
	CursorDragLink              = platform.CursorDragLink
	CursorDragCopy              = platform.CursorDragCopy
	CursorContextMenu           = platform.CursorContextMenu
)

type groupArea struct {
	name   string
	hitbox Hitbox
}

// InsertHitbox adds an area above those inserted before it. Call it in Prepaint.
// The mask of the enclosing elements clips the area.
func (w *Window) InsertHitbox(b scene.Bounds, behavior HitboxBehavior) Hitbox {
	w.mustDraw()
	f := w.next
	f.hitboxes = append(f.hitboxes, hitbox{bounds: b.Intersect(w.mask), behavior: behavior})
	return Hitbox{frame: f.id, index: int32(len(f.hitboxes) - 1)}
}

// closeHitbox ends the element of an area: those inserted since then are inside.
func (w *Window) closeHitbox(h Hitbox) { w.next.hitboxes[h.index].end = int32(len(w.next.hitboxes)) }

func (h Hitbox) in(w *Window) *hitbox {
	for _, f := range [...]*frame{w.next, w.shown} {
		if h.frame != 0 && f.id == h.frame {
			return &f.hitboxes[h.index]
		}
	}
	return nil
}

// SetCursor changes the mouse pointer over an area. Call it in Paint; of several
// areas under the mouse, the last call counts.
func (w *Window) SetCursor(h Hitbox, c Cursor) {
	w.mustDraw()
	w.next.cursors = append(w.next.cursors, cursorArea{h, c})
}

// Hovered reports whether the mouse is over the area. It is false after a key
// press until the mouse moves. It is valid from Paint until the next frame is
// drawn.
func (h Hitbox) Hovered(w *Window) bool { return !w.typing && h.underMouse(w) }

func (h Hitbox) underMouse(w *Window) bool {
	b := h.in(w)
	return b != nil && b.hovered
}

func (h Hitbox) scrolls(w *Window) bool {
	b := h.in(w)
	return b != nil && b.scrolls
}

func (h Hitbox) contains(w *Window, p scene.Point) bool {
	b := h.in(w)
	return b != nil && b.bounds.Contains(p)
}

// above reports whether a is drawn above b. Both belong to the frame.
func (f *frame) above(a, b Hitbox) bool {
	layer := func(h Hitbox) int {
		return slices.IndexFunc(f.deferred, func(d *DeferredElement) bool { return d.first <= int(h.index) && int(h.index) < d.last })
	}
	if x, y := layer(a), layer(b); x != y {
		return x > y
	}
	return a.index > b.index
}

// hitTest finds the areas under the mouse.
func (f *frame) hitTest(p scene.Point, inside bool) {
	open := passing{hover: inside, scroll: inside, native: -1}
	for _, d := range slices.Backward(f.deferred) {
		open.hitTest(f.hitboxes, d.first, d.last, p)
	}
	open.hitTest(f.hitboxes, 0, f.plain, p)
}

// blocker returns the topmost area at a point that keeps the mouse from those below.
func (f *frame) blocker(p scene.Point) (index int32, ok bool) {
	in := func(first, last int) bool {
		for i := last - 1; i >= first; i-- {
			if b := &f.hitboxes[i]; b.behavior != HitboxNormal && b.bounds.Contains(p) {
				index = int32(i)
				return true
			}
		}
		return false
	}
	for _, d := range slices.Backward(f.deferred) {
		if in(d.first, d.last) {
			return index, true
		}
	}
	return index, in(0, f.plain)
}

// passing tells what areas leave through to those beneath them.
type passing struct {
	hover, scroll bool
	native        int32 // the topmost native area at the point, or -1: only the elements around it are hovered
}

// hitTest marks areas that are ordered from the back to the front.
func (o *passing) hitTest(boxes []hitbox, first, last int, p scene.Point) {
	for i := last - 1; i >= first; i-- {
		b := &boxes[i]
		b.hovered, b.scrolls = false, false
		if !o.scroll || !b.bounds.Contains(p) {
			continue
		}
		b.hovered, b.scrolls = o.hover && (o.native < 0 || int32(i) < o.native && b.end > o.native), true
		switch {
		case b.native:
			if o.native < 0 {
				o.native = int32(i)
			}
		case b.behavior == HitboxOcclude:
			o.hover, o.scroll = false, false
		case b.behavior == HitboxBlockExceptScroll:
			o.hover = false
		}
	}
}
