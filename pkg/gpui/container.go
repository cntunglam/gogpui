// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/container_query.rs and changed.

package gpui

import (
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// ContainerElement is a box whose content depends on its size.
type ContainerElement struct {
	Styled[*ContainerElement]
	build   func(size scene.Size, w *Window, cx *App) Element
	content child
	id      layout.LayoutID
	hitbox  Hitbox
	scope   scope
}

// ContainerQuery returns a box that calls build with the size inside its border
// and padding, once that is known, and shows the result. The content does not
// influence the size of the box, which fills its parent unless W and H say
// otherwise.
func ContainerQuery(build func(size scene.Size, w *Window, cx *App) Element) *ContainerElement {
	c := NewElement[ContainerElement]()
	c.self, c.style, c.build = c, defaultStyle, build
	return c.SizeFull()
}

// RequestLayout implements Element.
func (c *ContainerElement) RequestLayout(w *Window, _ *App) layout.LayoutID {
	outer := w.scope
	outer.count++
	w.enterPosition()
	c.scope, w.scope = w.scope, outer
	c.id = w.Layout(&c.style.layout, nil)
	return c.id
}

// Prepaint implements Element.
func (c *ContainerElement) Prepaint(w *Window, cx *App, b scene.Bounds) {
	if c.style.layout.Display == layout.None {
		return
	}
	if c.style.hasCursor {
		c.hitbox = w.InsertHitbox(b, HitboxNormal)
	}
	in := w.tree.Insets(c.id)
	size := scene.Size{W: max(b.W-in[1]-in[3], 0), H: max(b.H-in[0]-in[2], 0)}
	outerScope, outerMask, outerOrigin, outerText := w.scope, w.mask, w.origin, w.text
	w.scope, w.origin = c.scope, scene.Point{X: b.X + in[3], Y: b.Y + in[0]}
	w.mask = c.style.mask(outerMask, b)
	c.style.text.apply(&w.text)
	if c.content.element = c.build(size, w, cx); c.content.element != nil {
		page, first := layout.DefaultStyle(), len(w.ids)
		page.Size = [2]Length{Px(size.W), Px(size.H)}
		w.ids = append(w.ids, c.content.requestLayout(w, cx))
		w.tree.Compute(w.tree.Node(&page, w.ids[first:]), layout.Size(size))
		w.ids = w.ids[:first]
		c.content.prepaint(w, cx)
	}
	w.scope, w.mask, w.origin, w.text = outerScope, outerMask, outerOrigin, outerText
	if c.style.hasCursor {
		w.closeHitbox(c.hitbox)
	}
}

// Paint implements Element.
func (c *ContainerElement) Paint(w *Window, cx *App, b scene.Bounds) {
	if c.style.layout.Display == layout.None {
		return
	}
	if c.style.hasCursor {
		w.next.cursors = append(w.next.cursors, cursorArea{c.hitbox, c.style.cursor})
	}
	outer := w.opacity
	w.opacity *= clampOpacity(c.style.opacity)
	c.style.paint(w, b, func() { c.content.paint(w, cx) })
	w.opacity = outer
}
