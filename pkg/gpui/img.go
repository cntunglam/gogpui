// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/img.rs and style.rs and changed.

package gpui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// ObjectFit selects how a picture fills an element with other proportions.
type ObjectFit uint8

const (
	FitContain   ObjectFit = iota // as large as possible, all of it visible
	FitCover                      // as small as possible, without a gap
	FitFill                       // stretched
	FitScaleDown                  // like FitContain, but not larger than the picture
	FitNone                       // in its own size, from the top left corner
)

// place returns where a picture goes. Parts outside b are cut off.
func (f ObjectFit) place(b scene.Bounds, w, h float32) scene.Bounds {
	x, y := b.W/w, b.H/h
	switch f {
	case FitFill:
		return b
	case FitNone:
		return scene.Bounds{X: b.X, Y: b.Y, W: w, H: h}
	case FitCover:
		x = max(x, y)
	case FitScaleDown:
		x = min(x, y, 1)
	default:
		x = min(x, y)
	}
	w, h = w*x, h*x
	return scene.Bounds{X: b.X + (b.W-w)/2, Y: b.Y + (b.H-h)/2, W: w, H: h}
}

// ImgElement is a picture.
type ImgElement struct {
	Styled[*ImgElement]
	key      pictureKey
	data     []byte
	fit      ObjectFit
	loading  func() Element
	fallback func() Element
	picture  *picture
	id       layout.LayoutID
	instead  child
	hitbox   Hitbox
}

// Img returns a picture from a file of App.SetAssets: a PNG, JPEG, or SVG, or a
// format that the application registers with the package image. Files are read and
// decoded in the background. A width or height that is not set follows from the
// proportions, and both from the size of the picture, one point for each pixel.
func Img(path string) *ImgElement {
	i := NewElement[ImgElement]()
	i.self, i.style = i, defaultStyle
	i.key = pictureKey{name: path}
	return i
}

// ImgBytes is like Img, for the content of a file. Pictures with the same key
// have the same content, which must not change.
func ImgBytes(key string, data []byte) *ImgElement {
	i := Img(key)
	i.key.bytes, i.data = true, data
	return i
}

// ObjectFit selects how the picture fills the element. The default is FitContain.
func (i *ImgElement) ObjectFit(f ObjectFit) *ImgElement { i.fit = f; return i }

// Loading sets what the element shows if it takes a while until the picture is
// there.
func (i *ImgElement) Loading(f func() Element) *ImgElement { i.loading = f; return i }

// Fallback sets what the element shows if the picture cannot be read.
func (i *ImgElement) Fallback(f func() Element) *ImgElement { i.fallback = f; return i }

// RequestLayout implements Element.
func (i *ImgElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	w.mustDraw()
	if i.style.layout.Display == layout.None {
		i.id = w.Layout(&i.style.layout, nil)
		return i.id
	}
	p := w.picture(i.key, i.data)
	i.picture = p
	i.style.layout.Natural = p.info.size
	p.patient = p.patient || i.loading != nil
	if p.err != nil && i.fallback != nil {
		i.instead.element = i.fallback()
	} else if i.loading != nil && p.late() {
		i.instead.element = i.loading()
	}
	if i.instead.element == nil {
		i.id = w.Layout(&i.style.layout, nil)
		return i.id
	}
	i.id = w.Layout(&i.style.layout, []layout.LayoutID{i.instead.requestLayout(w, cx)})
	return i.id
}

// Prepaint implements Element.
func (i *ImgElement) Prepaint(w *Window, cx *App, b scene.Bounds) {
	if i.picture == nil {
		return
	}
	if i.style.hasCursor {
		i.hitbox = w.InsertHitbox(b, HitboxNormal)
	}
	if i.instead.element != nil {
		outerMask, outerText := w.mask, w.text
		w.mask = i.style.mask(outerMask, b)
		i.style.text.apply(&w.text)
		i.instead.prepaint(w, cx)
		w.mask, w.text = outerMask, outerText
	}
}

// Paint implements Element.
func (i *ImgElement) Paint(w *Window, cx *App, b scene.Bounds) {
	if i.picture == nil {
		return
	}
	if i.style.hasCursor {
		w.next.cursors = append(w.next.cursors, cursorArea{i.hitbox, i.style.cursor})
	}
	outer := w.opacity
	w.opacity *= clampOpacity(i.style.opacity)
	i.style.paint(w, b, func() {
		i.paintPicture(w, b)
		if i.instead.element != nil {
			i.instead.paint(w, cx)
		}
	})
	w.opacity = outer
}

func (i *ImgElement) paintPicture(w *Window, b scene.Bounds) {
	p := i.picture
	box := w.contentBounds(i.id, b)
	if p.err != nil || !p.known() || !(box.W > 0 && box.H > 0) {
		return
	}
	at := i.fit.place(box, p.info.size.W, p.info.size.H)
	round := func(v float32) float32 { return float32(math.Round(float64(v * w.scale))) }
	x, y := round(at.X), round(at.Y)
	full := scene.Bounds{X: x, Y: y, W: max(round(at.X+at.W)-x, 1), H: max(round(at.Y+at.H)-y, 1)} // in pixels
	cut := w.pixels(box)
	seen := full.Intersect(scene.Bounds{X: cut[0], Y: cut[1], W: cut[2], H: cut[3]})
	mask := w.pixels(w.mask)
	if seen.Intersect(scene.Bounds{X: mask[0], Y: mask[1], W: mask[2], H: mask[3]}) == (scene.Bounds{}) {
		return
	}
	p.want(pictureSide(full.W), pictureSide(full.H))
	if p.texture == 0 || w.opacity == 0 {
		return
	}
	radii := i.style.radii
	inset := w.tree.Insets(i.id)
	for c, sides := range [4][2]int{{0, 3}, {0, 1}, {2, 1}, {2, 3}} { // from the top left corner clockwise
		radii[c] -= max(inset[sides[0]], inset[sides[1]])
	}
	sx, sy := float32(p.w)/full.W, float32(p.h)/full.H
	w.scene.AddPolychromeSprite(scene.PolychromeSprite{
		Opacity:     w.opacity,
		Texture:     p.texture,
		Bounds:      [4]float32{seen.X, seen.Y, seen.W, seen.H},
		ContentMask: mask,
		AtlasBounds: [4]float32{(seen.X - full.X) * sx, (seen.Y - full.Y) * sy, seen.W * sx, seen.H * sy},
		CornerRadii: w.pixelRadii(radii),
	})
}

func pictureSide(v float32) int { return int(min(max(v, 1), maxPictureSide)) }
