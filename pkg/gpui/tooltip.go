// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/div.rs and window.rs and changed.

package gpui

import (
	"time"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const tooltipDelay = 500 * time.Millisecond

// tooltip is the state of a window's tooltip. An element's tooltip shows once
// for each time that the mouse enters it.
type tooltip struct {
	element uint64 // the element with a tooltip under the mouse, or 0
	cancel  func() // stops the timer; nil unless it runs
	visible bool
	mouse   scene.Point // where the mouse was when it became visible
	content child
}

// Tooltip shows what build returns when the mouse rests on the element.
func (d *DivElement) Tooltip(build func(w *Window, cx *App) Element) *DivElement {
	d.interactive().tooltip = build
	return d
}

func (w *Window) hideTooltip() {
	t := &w.tooltip
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	if t.visible {
		t.visible = false
		w.Refresh()
	}
}

// tooltipOwner returns the topmost element with a tooltip under the mouse.
func (f *frame) tooltipOwner(w *Window) *DivElement {
	var owner *DivElement
	for _, d := range f.tooltips {
		if d.hitbox.underMouse(w) && (owner == nil || f.above(d.hitbox, owner.hitbox)) {
			owner = d
		}
	}
	return owner
}

// updateTooltip starts the timer when the mouse enters an element, and hides the
// tooltip when it leaves.
func (w *Window) updateTooltip() {
	t := &w.tooltip
	var element uint64
	if d := w.shown.tooltipOwner(w); d != nil {
		element = d.scope.auto
	}
	if element == t.element {
		return
	}
	w.hideTooltip()
	t.element = element
	if element != 0 && !w.buttonDown && w.drag == nil {
		t.cancel = w.After(tooltipDelay, func(w *Window, _ *App) {
			t.cancel, t.visible, t.mouse = nil, true, w.mouse
			w.Refresh()
		})
	}
}

// prepaintTooltip builds what floats at the mouse: the preview of a drag, or a
// tooltip if its element is still under the mouse.
func (w *Window) prepaintTooltip() {
	t := &w.tooltip
	t.content = child{}
	if d := w.drag; d != nil {
		if d.preview != nil && w.mouseInside {
			w.scope = scope{named: dragMark, auto: dragMark, seal: dragMark, in: -1}
			if e := d.preview(d.offset, w, w.app); w.drag == d {
				w.prepaintFloating(e, func(scene.Size) scene.Point {
					return scene.Point{X: w.mouse.X - d.offset.X, Y: w.mouse.Y - d.offset.Y}
				})
			}
		}
		return
	}
	if !t.visible {
		return
	}
	d := w.next.tooltipOwner(w)
	if d == nil || d.scope.auto != t.element {
		return
	}
	named := mix(d.scope.named, viewMark)
	w.scope = scope{named: named, auto: named, seal: named, in: d.scope.in}
	place := func(mouse, size, limit float32) float32 {
		if mouse+1+size > limit {
			return max(mouse-1-size, 0)
		}
		return mouse + 1
	}
	w.prepaintFloating(d.act.tooltip(w, w.app), func(size scene.Size) scene.Point {
		return scene.Point{X: place(t.mouse.X, size.W, w.size.W), Y: place(t.mouse.Y, size.H, w.size.H)}
	})
}

// dragMark is the scope of what follows the mouse in a drag.
const dragMark = 0x9e3779b97f4a7c15

// prepaintFloating places an element above everything else. The mouse passes
// through it.
func (w *Window) prepaintFloating(e Element, at func(scene.Size) scene.Point) {
	t := &w.tooltip
	style := layout.DefaultStyle() // as wide as the text, up to the window's width
	style.Position, style.Max[0] = layout.Absolute, Rel(1)
	t.content.element = e
	id := t.content.requestLayout(w, w.app)
	box := w.tree.Node(&style, []layout.LayoutID{id})
	page := layout.DefaultStyle()
	page.Size = [2]Length{Px(w.size.W), Px(w.size.H)}
	w.tree.Compute(w.tree.Node(&page, []layout.LayoutID{box}), layout.Size(w.size))

	size := w.tree.Bounds(id)
	outer := w.origin
	w.origin = at(scene.Size{W: size.W, H: size.H})
	// Its deferred elements, hitboxes, and drag handlers stay out of the frame's own.
	f, plain, targets := w.next, w.next.plain, len(w.next.targets)
	f.deferred, f.inTooltip = f.inTooltip, f.deferred
	t.content.prepaint(w, w.app)
	w.prepaintDeferred()
	f.deferred, f.inTooltip, f.plain = f.inTooltip, f.deferred, plain
	clear(f.targets[targets:])
	f.targets = f.targets[:targets]
	w.origin = outer
}

func (w *Window) paintTooltip() {
	t := &w.tooltip
	t.content.paint(w, w.app)
	w.paintDeferred(w.next.inTooltip)
	t.content = child{}
}
