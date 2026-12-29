// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/canvas.rs and changed.

package gpui

import (
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

type (
	// Path is a shape for Window.PaintPath.
	Path = text.Path
	// PathBuilder collects lines and curves, in points, and returns a Path.
	PathBuilder = text.PathBuilder

	FillRule = text.FillRule
	LineCap  = text.LineCap
	LineJoin = text.LineJoin
)

const (
	EvenOdd = text.EvenOdd
	NonZero = text.NonZero

	CapButt   = text.CapButt
	CapRound  = text.CapRound
	CapSquare = text.CapSquare

	JoinMiter = text.JoinMiter
	JoinRound = text.JoinRound
	JoinBevel = text.JoinBevel
)

// NewPath returns a builder for a path in the coordinates of the window.
func NewPath() *PathBuilder { return text.NewPath() }

// PaintPath draws a path. A gradient extends over the bounds of the path. The
// window remembers the shape, wherever it is drawn next.
func (w *Window) PaintPath(p *Path, f Fill) {
	w.mustDraw()
	if f.visible() && w.opacity > 0 {
		w.atlas.DrawPath(p, f.background(w.scale, w.opacity), w.mask)
	}
}

// CanvasElement is an area that a function draws.
type CanvasElement struct {
	Styled[*CanvasElement]
	before func(b scene.Bounds, w *Window, cx *App) any
	draw   func(b scene.Bounds, state any, w *Window, cx *App)
	state  any
	hitbox Hitbox
}

// Canvas returns an element whose content paint draws. If prepaint is not nil,
// it runs before anything of the frame is drawn, and its result is passed on to
// paint. The element has no size of its own.
func Canvas(prepaint func(b scene.Bounds, w *Window, cx *App) any, paint func(b scene.Bounds, state any, w *Window, cx *App)) *CanvasElement {
	c := NewElement[CanvasElement]()
	c.self, c.style = c, defaultStyle
	c.before, c.draw = prepaint, paint
	return c
}

// RequestLayout implements Element.
func (c *CanvasElement) RequestLayout(w *Window, _ *App) layout.LayoutID {
	w.mustDraw()
	return w.tree.Node(&c.style.layout, nil)
}

// Prepaint implements Element.
func (c *CanvasElement) Prepaint(w *Window, cx *App, b scene.Bounds) {
	if c.style.layout.Display == layout.None {
		return
	}
	if c.style.hasCursor {
		c.hitbox = w.InsertHitbox(b, HitboxNormal)
	}
	if c.before != nil {
		outerMask, outerText := w.mask, w.text
		w.mask = c.style.mask(outerMask, b)
		c.style.text.apply(&w.text)
		c.state = c.before(b, w, cx)
		w.mask, w.text = outerMask, outerText
	}
}

// Paint implements Element.
func (c *CanvasElement) Paint(w *Window, cx *App, b scene.Bounds) {
	if c.style.layout.Display == layout.None {
		return
	}
	if c.style.hasCursor {
		w.next.cursors = append(w.next.cursors, cursorArea{c.hitbox, c.style.cursor})
	}
	outer := w.opacity
	w.opacity *= clampOpacity(c.style.opacity)
	c.style.paint(w, b, func() {
		if c.draw != nil {
			c.draw(b, c.state, w, cx)
		}
	})
	w.opacity = outer
}
