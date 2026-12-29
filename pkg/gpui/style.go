// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's style.rs and styled.rs and changed.

package gpui

import (
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Length is a distance in points, a fraction of the parent, or a sum of both. A
// plain number is a distance in points.
type Length = layout.Length

// Px returns a length in points.
func Px(points float32) Length { return layout.Px(points) }

// Rel returns a fraction of the parent's size.
func Rel(fraction float32) Length { return layout.Rel(fraction) }

// Auto returns the length that layout chooses.
func Auto() Length { return layout.Auto() }

// Track describes columns or rows of a Grid: a Length, or the result of Fr,
// MinContent, MaxContent, or Repeat.
type Track = layout.Track

// Fr returns a column or row that takes a share of the space that the others
// leave, whatever its content.
func Fr(share float32) Track { return layout.Fr(share) }

// MinContent returns a column or row that is as small as its content allows.
func MinContent() Track { return layout.MinContent() }

// MaxContent returns a column or row that is as large as its content without
// wrapping.
func MaxContent() Track { return layout.MaxContent() }

// Repeat stands for n columns or rows like t.
func Repeat(n int, t Track) Track { return layout.Repeat(n, t) }

// Styled provides chainable style methods to a type that embeds it. S is the
// type that the methods return.
type Styled[S any] struct {
	self  S
	style style
}

// StyleBuilder collects the styles of a state, such as Hover.
type StyleBuilder struct{ Styled[*StyleBuilder] }

type style struct {
	layout      layout.Style
	fill        Fill
	borderColor Color
	radii       [4]float32
	shadows     []BoxShadow
	opacity     float32
	dashed      bool
	hasCursor   bool
	cursor      platform.Cursor
	text        *textRefinement // nil if nothing changes
}

// texts returns the changes to text, ready to be set.
func (s *style) texts() *textRefinement {
	if s.text == nil {
		s.text = NewElement[textRefinement]()
	}
	return s.text
}

var defaultStyle = style{layout: layout.DefaultStyle(), opacity: 1}

type textAlign uint8

const (
	alignLeft textAlign = iota
	alignCenter
	alignRight
)

// textStyle is how text is drawn at a place in the tree.
type textStyle struct {
	color       Color
	background  Color
	font        *text.Font // takes the place of family
	family      string
	size        float32
	lineHeight  Length // Rel is a multiple of size
	underline   TextLine
	lineThrough TextLine
	ellipsis    string
	lines       int // the most lines, or 0
	weight      Weight
	italic      bool
	align       textAlign
	noWrap      bool
	overflow    bool // cuts text off, with ellipsis at the end
}

type textFields uint16

const (
	setTextColor textFields = 1 << iota
	setTextSize
	setLineHeight
	setFont
	setTextAlign
	setNoWrap
	setTextBackground
	setWeight
	setItalic
	setUnderline
	setLineThrough
	setEllipsis
	setLines
)

// textRefinement changes the fields of a textStyle that are listed in set.
type textRefinement struct {
	textStyle
	set textFields
}

func (r *textRefinement) apply(t *textStyle) {
	if r == nil {
		return
	}
	if r.set&setTextColor != 0 {
		t.color = r.color
	}
	if r.set&setTextSize != 0 {
		t.size = r.size
	}
	if r.set&setLineHeight != 0 {
		t.lineHeight = r.lineHeight
	}
	if r.set&setFont != 0 {
		t.font, t.family = r.font, r.family
	}
	if r.set&setTextAlign != 0 {
		t.align = r.align
	}
	if r.set&setNoWrap != 0 {
		t.noWrap = r.noWrap
	}
	if r.set < setTextBackground {
		return
	}
	if r.set&setTextBackground != 0 {
		t.background = r.background
	}
	if r.set&setWeight != 0 {
		t.weight = r.weight
	}
	if r.set&setItalic != 0 {
		t.italic = r.italic
	}
	if r.set&setUnderline != 0 {
		t.underline = r.underline
	}
	if r.set&setLineThrough != 0 {
		t.lineThrough = r.lineThrough
	}
	if r.set&setEllipsis != 0 {
		t.ellipsis, t.overflow = r.ellipsis, r.overflow
	}
	if r.set&setLines != 0 {
		t.lines = r.lines
	}
}

func defaultTextStyle() textStyle {
	return textStyle{color: Black, size: 16, lineHeight: Rel(1.618034)}
}

func (t *textStyle) shaping() text.Style {
	return text.Style{Font: t.font, Family: t.family, Size: t.size, Weight: t.weight, Italic: t.italic}
}

// limits returns the limits for lines, without a width.
func (t *textStyle) limits() text.Limits {
	return text.Limits{Lines: t.lines, Ellipsis: t.ellipsis, NoWrap: t.noWrap, Cut: t.overflow}
}

// linePoints returns the line height in points, before rounding to pixels.
func (t *textStyle) linePoints() float32 { return real(t.lineHeight) + imag(t.lineHeight)*t.size }

func dropShadow(y, blur, spread, alpha float32) BoxShadow {
	return BoxShadow{Color: Black.Opacity(alpha), Offset: scene.Point{Y: y}, Blur: blur, Spread: spread}
}

var (
	shadow2xs = []BoxShadow{dropShadow(1, 0, 0, 0.05)}
	shadowXs  = []BoxShadow{dropShadow(1, 2, 0, 0.05)}
	shadowSm  = []BoxShadow{dropShadow(1, 3, 0, 0.1), dropShadow(1, 2, -1, 0.1)}
	shadowMd  = []BoxShadow{dropShadow(4, 6, -1, 0.1), dropShadow(2, 4, -2, 0.1)}
	shadowLg  = []BoxShadow{dropShadow(10, 15, -3, 0.1), dropShadow(4, 6, -4, 0.1)}
	shadowXl  = []BoxShadow{dropShadow(20, 25, -5, 0.1), dropShadow(8, 10, -6, 0.1)}
	shadow2xl = []BoxShadow{dropShadow(25, 50, -12, 0.25)}
)

// notNegative returns 0 for negative numbers and NaN.
func notNegative(v float32) float32 {
	if v > 0 {
		return v
	}
	return 0
}

// mask returns the part of an element's box that its children may cover.
func (s *style) mask(outer, b scene.Bounds) scene.Bounds {
	clips := s.layout.Clips
	if !clips[0] && !clips[1] {
		return outer
	}
	w := s.layout.Border
	for i := range w {
		w[i] = notNegative(w[i])
	}
	inner := scene.Bounds{X: b.X + w[3], Y: b.Y + w[0], W: b.W - w[1] - w[3], H: b.H - w[0] - w[2]}
	if !clips[0] {
		inner.X, inner.W = outer.X, outer.W
	}
	if !clips[1] {
		inner.Y, inner.H = outer.Y, outer.H
	}
	return outer.Intersect(inner)
}

// paint draws the element's box around the drawing of its children.
func (s *style) paint(w *Window, b scene.Bounds, children func()) {
	for i := range s.shadows {
		if !s.shadows[i].Inset {
			w.PaintShadow(b, s.radii, s.shadows[i])
		}
	}
	if s.fill.visible() {
		w.paintQuad(&Quad{Bounds: b, Fill: s.fill, CornerRadii: s.radii})
	}
	for i := range s.shadows {
		if s.shadows[i].Inset {
			w.PaintShadow(b, s.radii, s.shadows[i])
		}
	}
	outerMask, outerText := w.mask, w.text
	w.mask = s.mask(outerMask, b)
	s.text.apply(&w.text)
	children()
	w.mask, w.text = outerMask, outerText
	if s.borderColor[3] > 0 && s.layout.Border != ([4]float32{}) {
		w.paintQuad(&Quad{Bounds: b, BorderColor: s.borderColor, BorderWidths: s.layout.Border, BorderDashed: s.dashed, CornerRadii: s.radii})
	}
}
