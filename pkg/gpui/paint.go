// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's window.rs and changed.

package gpui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Quad is a rectangle to paint. Lengths are in points.
type Quad struct {
	Bounds       scene.Bounds
	Fill         Fill
	BorderColor  Color
	BorderWidths [4]float32 // top, right, bottom, left
	BorderDashed bool
	CornerRadii  [4]float32 // top left, top right, bottom right, bottom left
}

// BoxShadow is a shadow of a box. Lengths are in points.
type BoxShadow struct {
	Color  Color
	Offset scene.Point
	Blur   float32 // the standard deviation of the blur, which reaches 3 times as far
	Spread float32 // how much larger than the box the shadow is
	Inset  bool    // inside the box
}

// WithMask calls f, in which nothing is drawn or clicked outside b.
func (w *Window) WithMask(b scene.Bounds, f func()) {
	outer := w.mask
	w.mask = outer.Intersect(b)
	f()
	w.mask = outer
}

// WithOpacity calls f, in which every color's alpha is multiplied by o.
func (w *Window) WithOpacity(o float32, f func()) {
	outer := w.opacity
	w.opacity *= clampOpacity(o)
	f()
	w.opacity = outer
}

func clampOpacity(o float32) float32 {
	if o != o {
		return 1
	}
	return min(max(o, 0), 1)
}

// pixels converts bounds to physical pixels.
func (w *Window) pixels(b scene.Bounds) [4]float32 {
	return [4]float32{b.X * w.scale, b.Y * w.scale, b.W * w.scale, b.H * w.scale}
}

func (w *Window) pixelRadii(r [4]float32) [4]float32 {
	for i := range r {
		r[i] = notNegative(r[i]) * w.scale
	}
	return r
}

// PaintQuad draws a rectangle.
func (w *Window) PaintQuad(q Quad) { w.paintQuad(&q) }

func (w *Window) paintQuad(q *Quad) {
	w.mustDraw()
	p := scene.Quad{
		Bounds:      w.pixels(q.Bounds),
		ContentMask: w.pixels(w.mask),
		Background:  q.Fill.background(w.scale, w.opacity),
		CornerRadii: w.pixelRadii(q.CornerRadii),
	}
	if q.BorderWidths != ([4]float32{}) {
		p.BorderColor = q.BorderColor.premultiply(w.opacity)
		for i, v := range q.BorderWidths {
			if v > 0 { // at least one whole pixel
				p.BorderWidths[i] = max(float32(math.Floor(float64(v*w.scale+0.01))), 1)
			}
		}
		if q.BorderDashed {
			p.BorderStyle = 1
		}
	}
	w.scene.AddQuad(p)
}

// PaintShadow draws a shadow of a box with rounded corners.
func (w *Window) PaintShadow(box scene.Bounds, radii [4]float32, s BoxShadow) {
	w.mustDraw()
	spread := s.Spread
	inset := uint32(0)
	if s.Inset {
		spread, inset = -spread, 1
	}
	b := scene.Bounds{X: box.X + s.Offset.X - spread, Y: box.Y + s.Offset.Y - spread, W: max(box.W+2*spread, 0), H: max(box.H+2*spread, 0)}
	r := radii
	if s.Inset {
		for i := range r {
			r[i] = notNegative(r[i] + spread)
		}
	}
	w.scene.AddShadow(scene.Shadow{
		BlurRadius:       max(s.Blur, 0) * w.scale,
		Inset:            inset,
		Bounds:           w.pixels(b),
		ContentMask:      w.pixels(w.mask),
		CornerRadii:      w.pixelRadii(r),
		ShapeBounds:      w.pixels(box),
		ShapeCornerRadii: w.pixelRadii(radii),
		Color:            s.Color.premultiply(w.opacity),
	})
}

// PaintText draws a shaped line with its baseline at a height, in points.
func (w *Window) PaintText(l *text.Line, x, baseline float32, c Color) {
	w.mustDraw()
	if c[3]*w.opacity > 0 {
		w.atlas.Draw(l, x, baseline, c.premultiply(w.opacity), w.mask)
	}
}

// TextSystem returns the shaper that windows share.
func (w *Window) TextSystem() *text.System { w.app.check(); return w.app.text }
