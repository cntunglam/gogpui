// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/svg.rs and changed.

package gpui

import (
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// SVGElement is an icon in the color of the text.
type SVGElement struct {
	Styled[*SVGElement]
	path      string
	data      []byte // takes the place of path
	svg       *text.SVG
	id        layout.LayoutID
	hitbox    Hitbox
	transform Transformation
	moving    movingIcon // if it has a pose
	timer     ElementID
}

// SVG returns an icon from a file of App.SetAssets. It is drawn in the color of
// the text, and only the alpha of its own colors counts. A width or height that
// is not set follows from the proportions, and both from the size in the file.
func SVG(path string) *SVGElement {
	s := NewElement[SVGElement]()
	s.self, s.style = s, defaultStyle
	s.path, s.transform = path, Transform()
	return s
}

// SVGBytes is like SVG, for the content of a file.
func SVGBytes(data []byte) *SVGElement {
	s := SVG("")
	s.data = data
	return s
}

// Rotate turns the icon clockwise around its center, by degrees. Like Scale and
// Translate it changes only the drawing. The icon is scaled, turned, and then
// moved.
func (s *SVGElement) Rotate(degrees float32) *SVGElement {
	s.transform.degrees = degrees
	return s
}

// Scale changes the size of the icon about its center.
func (s *SVGElement) Scale(x, y float32) *SVGElement {
	s.transform.scale = [2]float32{x, y}
	return s
}

// Translate moves the icon by points.
func (s *SVGElement) Translate(x, y float32) *SVGElement {
	s.transform.move = scene.Point{X: x, Y: y}
	return s
}

// Transform sets all that Rotate, Scale, and Translate set, and an opacity.
func (s *SVGElement) Transform(t Transformation) *SVGElement { s.transform = t; return s }

// TimedTransformation moves the icon in an animation, in place of Transform.
// The window draws its last picture again with the icon moved and
// builds no view for it, so a turning icon costs little. pose returns the
// transformation for a progress from 0 to 1. The ID is like that of WithAnimation.
func (s *SVGElement) TimedTransformation(id ElementID, a Animation, pose func(progress float32) Transformation) *SVGElement {
	s.timer, s.moving.animation, s.moving.pose = id, a, pose
	return s
}

// RequestLayout implements Element.
func (s *SVGElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	w.mustDraw()
	if s.moving.pose != nil {
		s.moving.state = w.animation(s.timer)
	}
	if s.data != nil {
		s.svg = cx.iconData(s.data)
	} else {
		s.svg = cx.iconFile(s.path)
	}
	if s.svg != nil {
		s.style.layout.Natural = layout.Size{W: s.svg.Width, H: s.svg.Height}
	}
	s.id = w.Layout(&s.style.layout, nil)
	return s.id
}

// Prepaint implements Element.
func (s *SVGElement) Prepaint(w *Window, _ *App, b scene.Bounds) {
	if s.style.hasCursor && s.style.layout.Display != layout.None {
		s.hitbox = w.InsertHitbox(b, HitboxNormal)
	}
}

// Paint implements Element.
func (s *SVGElement) Paint(w *Window, _ *App, b scene.Bounds) {
	if s.style.layout.Display == layout.None {
		return
	}
	if s.style.hasCursor {
		w.next.cursors = append(w.next.cursors, cursorArea{s.hitbox, s.style.cursor})
	}
	outer := w.opacity
	w.opacity *= clampOpacity(s.style.opacity)
	s.style.paint(w, b, func() {
		c := w.text.color
		if s.svg == nil || !(c[3]*w.opacity > 0) {
			return
		}
		if s.moving.pose != nil {
			s.moving.color, s.moving.opacity = c, w.opacity
			s.moving.draw(w, s.svg, w.contentBounds(s.id, b))
			return
		}
		w.atlas.DrawSVG(s.svg, w.contentBounds(s.id, b), s.transform.matrix(), c.premultiply(w.opacity*clampOpacity(s.transform.opacity)), w.mask)
	})
	w.opacity = outer
}
