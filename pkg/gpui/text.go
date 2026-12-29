// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's text.rs and line.rs and changed.

package gpui

import (
	"math"
	"slices"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Weight is the thickness of letters, from 1 to 1000.
type Weight = text.Weight

const (
	WeightThin       = text.WeightThin
	WeightExtraLight = text.WeightExtraLight
	WeightLight      = text.WeightLight
	WeightNormal     = text.WeightNormal
	WeightMedium     = text.WeightMedium
	WeightSemibold   = text.WeightSemibold
	WeightBold       = text.WeightBold
	WeightExtraBold  = text.WeightExtraBold
	WeightBlack      = text.WeightBlack
)

// TextLine is a line under or through text. Without a thickness there is none.
type TextLine struct {
	Thickness float32 // in points
	Color     Color   // the zero value means the color of the text
	Wavy      bool
}

// TextRun changes the style of a part of a text. Fields with their zero value
// keep the style of the elements around the text.
type TextRun struct {
	Len                    int // in bytes
	Color, Background      Color
	Family                 string
	Font                   *text.Font // takes the place of Family
	Weight                 Weight
	Italic                 bool
	Size                   float32 // in points
	Underline, LineThrough TextLine
}

// TextStyle is how text looks at a place in the tree.
type TextStyle struct {
	text.Style
	Color      Color
	LineHeight float32 // in points, rounded to whole pixels
	Align      float32 // the share of the free space to the left: 0, 0.5, or 1
}

// TextStyle returns the style of text in the element being drawn, for elements
// that draw text on their own.
func (w *Window) TextStyle() TextStyle {
	w.mustDraw()
	return TextStyle{w.text.shaping(), w.text.color, max(w.snap(w.text.linePoints()), 0), float32(w.text.align) / 2}
}

// TextElement is a paragraph in the style of the elements around it.
type TextElement struct {
	content   string
	runs      []TextRun
	shaped    []text.Run // for runs, and one for the rest of the text
	system    *text.System
	style     textStyle
	id        layout.LayoutID
	wrapped   *text.Paragraph // at wrappedAt
	wrappedAt float32
	selected  [2]int
	selection Color
	info      TextLayout

	// For eachRun.
	around, part TextRun
}

func clearText(t *TextElement) {
	shaped := t.shaped
	clear(shaped)
	*t = TextElement{shaped: shaped[:0]}
}

// Text returns an element that shows s, wrapped at the available width.
func Text(s string) *TextElement {
	t := NewElement[TextElement]()
	t.content = s
	return t
}

// StyledText returns an element that shows s, with styles for parts of it. The
// runs follow each other from the start. The element keeps them until it is
// drawn.
func StyledText(s string, runs ...TextRun) *TextElement {
	t := Text(s)
	t.runs = runs
	return t
}

// Selected marks the text between two UTF-16 offsets with a color behind it.
func (t *TextElement) Selected(start, end int, c Color) *TextElement {
	t.selected, t.selection = [2]int{start, end}, c
	return t
}

// LayoutInfo returns the positions of the text. They are known from Prepaint on
// and valid until the next frame.
func (t *TextElement) LayoutInfo() *TextLayout { return &t.info }

func (t *TextElement) wrap(width float32) *text.Paragraph {
	limits := t.style.limits()
	if limits.NoWrap && !limits.Cut {
		width = float32(math.Inf(1))
	}
	if t.wrapped == nil || t.wrappedAt != width {
		// Lines that fit a narrower space stay as they are.
		if t.wrapped != nil && t.wrappedAt > width && t.wrapped.Width <= width {
			return t.wrapped
		}
		limits.Width = width
		t.wrapped, t.wrappedAt = t.layout(limits), width
	}
	return t.wrapped
}

func (t *TextElement) layout(limits text.Limits) *text.Paragraph {
	if len(t.shaped) > 0 {
		return t.system.Layout(t.content, t.shaped, limits)
	}
	return t.system.Fit(t.content, t.style.shaping(), limits)
}

// Measure implements layout.Measurer.
func (t *TextElement) Measure(known, available layout.Size) layout.Size {
	width := known.W
	if width != width {
		width = available.W
		if limits := t.style.limits(); limits.Cut {
			if limits.Width = width; limits.NoWrap {
				limits.Width = float32(math.Inf(1))
			} else if width == 0 {
				limits.Lines, limits.Ellipsis, limits.Cut = 0, "", false
			}
			return layout.Size{W: t.layout(limits).Width}
		}
	}
	p := t.wrap(width)
	return layout.Size{W: p.Width, H: float32(len(p.Lines)) * t.info.lineHeight}
}

// Shortest implements layout.Shortener.
func (t *TextElement) Shortest() float32 {
	if t.style.overflow {
		return 0
	}
	return t.Measure(layout.Size{W: float32(math.NaN())}, layout.Size{}).W
}

// RequestLayout implements Element.
func (t *TextElement) RequestLayout(w *Window, _ *App) layout.LayoutID {
	t.system, t.style = w.app.text, w.text
	t.wrapped, t.shaped = nil, t.shaped[:0]
	t.info.lineHeight = max(w.snap(t.style.linePoints()), 0)
	if len(t.runs) > 0 {
		t.shaped = slices.Grow(t.shaped, len(t.runs)+1)
		for i := range t.runs {
			t.shaped = append(t.shaped, text.Run{Len: t.runs[i].Len, Style: t.runs[i].shaping(&t.style)})
		}
		t.shaped = append(t.shaped, text.Run{Style: t.style.shaping()})
	}
	t.id = w.LayoutLeaf(&textLayout, t)
	return t.id
}

// shaping returns the font of a run inside text of a style.
func (r *TextRun) shaping(around *textStyle) text.Style {
	st := around.shaping()
	if r.Font != nil || r.Family != "" {
		st.Font, st.Family = r.Font, r.Family
	}
	if r.Weight != 0 {
		st.Weight = r.Weight
	}
	if r.Size > 0 {
		st.Size = r.Size
	}
	st.Italic = st.Italic || r.Italic
	return st
}

var textLayout = layout.DefaultStyle()

// Prepaint implements Element.
func (t *TextElement) Prepaint(w *Window, _ *App, b scene.Bounds) {
	// The width before rounding makes lines break as measured.
	t.info.paragraph = t.wrap(w.tree.Bounds(t.id).W)
	t.info.bounds, t.info.align = b, t.style.align
}

// Paint implements Element.
func (t *TextElement) Paint(w *Window, _ *App, b scene.Bounds) {
	if b.Intersect(w.mask) == (scene.Bounds{}) && b.W > 0 && b.H > 0 {
		return
	}
	l := &t.info
	l.bounds = b
	decorated := len(t.runs) > 0 || w.text.decorated()
	if decorated {
		t.paintBackground(w)
	}
	if t.selected[0] < t.selected[1] {
		for _, box := range l.Selection(t.selected[0], t.selected[1]) {
			w.paintQuad(&Quad{Bounds: box, Fill: Solid(t.selection)})
		}
	}
	if decorated {
		t.paintUnderlines(w)
	}
	for i := range t.shaped {
		c := w.text.color
		if i < len(t.runs) && t.runs[i].Color != (Color{}) {
			c = t.runs[i].Color
		}
		t.shaped[i].Color = c.premultiply(w.opacity)
	}
	for i, line := range l.paragraph.Lines {
		x, baseline := l.lineX(i), l.baseline(i)
		if len(t.shaped) > 0 {
			w.mustDraw()
			w.atlas.DrawRuns(l.paragraph, i, t.shaped, x, baseline, w.mask)
		} else {
			w.PaintText(line, x, baseline, w.text.color)
		}
	}
	if decorated {
		t.paintLinesThrough(w)
	}
}

func (t *TextElement) paintBackground(w *Window) {
	t.eachRun(w, func(r *TextRun, start, end int) {
		if r.Background[3] > 0 {
			t.info.eachBox(w, start, end, func(box scene.Bounds, _ *text.Line) {
				w.paintQuad(&Quad{Bounds: box, Fill: Solid(r.Background)})
			})
		}
	})
}

func (t *TextElement) paintUnderlines(w *Window) {
	t.eachRun(w, func(r *TextRun, start, end int) {
		t.info.paintLine(w, r.Underline, r.Color, start, end, func(line *text.Line, padding float32) float32 {
			return padding + line.Ascent + line.Descent*0.618
		})
	})
}

func (t *TextElement) paintLinesThrough(w *Window) {
	t.eachRun(w, func(r *TextRun, start, end int) {
		t.info.paintLine(w, r.LineThrough, r.Color, start, end, func(line *text.Line, padding float32) float32 {
			return (line.Ascent*0.5 + padding + line.Ascent) * 0.5
		})
	})
}

func (t *textStyle) decorated() bool {
	return t.background[3] > 0 || t.underline.Thickness > 0 || t.lineThrough.Thickness > 0
}

// eachRun calls f for the parts of the text that have a background or lines,
// with the styles of the elements around it filled in.
func (t *TextElement) eachRun(w *Window, f func(r *TextRun, start, end int)) {
	t.around = TextRun{Color: w.text.color, Background: w.text.background, Underline: w.text.underline, LineThrough: w.text.lineThrough}
	around, r := &t.around, &t.part
	start := 0
	for i := range t.runs {
		if *r = t.runs[i]; !around.decorated() && !r.decorated() {
			start += min(max(r.Len, 0), len(t.content)-start)
			continue
		}
		if r.Color == (Color{}) {
			r.Color = around.Color
		}
		if r.Background == (Color{}) {
			r.Background = around.Background
		}
		if r.Underline.Thickness == 0 {
			r.Underline = around.Underline
		}
		if r.LineThrough.Thickness == 0 {
			r.LineThrough = around.LineThrough
		}
		end := start + min(max(r.Len, 0), len(t.content)-start)
		if r.decorated() && start < end {
			f(r, start, end)
		}
		start = end
	}
	if around.decorated() && start < len(t.content) {
		f(around, start, len(t.content))
	}
}

func (r *TextRun) decorated() bool {
	return r.Background[3] > 0 || r.Underline.Thickness > 0 || r.LineThrough.Thickness > 0
}

// TextLayout tells where the parts of a text are. Offsets count UTF-16 units,
// positions are in points in the window.
type TextLayout struct {
	paragraph  *text.Paragraph
	bounds     scene.Bounds
	lineHeight float32
	align      textAlign
}

// Bounds returns the box of the text.
func (l *TextLayout) Bounds() scene.Bounds { return l.bounds }

// LineHeight returns the distance between lines.
func (l *TextLayout) LineHeight() float32 { return l.lineHeight }

// Paragraph returns the lines of the text.
func (l *TextLayout) Paragraph() *text.Paragraph { return l.paragraph }

func (l *TextLayout) lineX(i int) float32 {
	free := l.bounds.W - l.paragraph.Lines[i].Width
	switch l.align {
	case alignCenter:
		return l.bounds.X + free/2
	case alignRight:
		return l.bounds.X + free
	}
	return l.bounds.X
}

func (l *TextLayout) top(line int) float32 { return l.bounds.Y + float32(line)*l.lineHeight }

// padding is the space above the letters of a line.
func (l *TextLayout) padding(line *text.Line) float32 {
	return (l.lineHeight - line.Ascent - line.Descent) / 2
}

func (l *TextLayout) baseline(i int) float32 {
	line := l.paragraph.Lines[i]
	return l.top(i) + l.padding(line) + line.Ascent
}

// IndexForPosition returns the offset nearest to a position. Above and below the
// text, the first and the last line count.
func (l *TextLayout) IndexForPosition(p scene.Point) int {
	last := len(l.paragraph.Lines) - 1
	line := 0
	if y := (p.Y - l.bounds.Y) / l.lineHeight; y > 0 {
		line = int(min(y, float32(last)))
	}
	return l.paragraph.IndexForX(line, p.X-l.lineX(line))
}

// PositionForIndex returns the top of the caret at an offset.
func (l *TextLayout) PositionForIndex(index int) scene.Point {
	line := l.paragraph.LineAt(index)
	return scene.Point{X: l.lineX(line) + l.paragraph.XForIndex(line, index), Y: l.top(line)}
}

// Selection returns the boxes of the text between two offsets.
func (l *TextLayout) Selection(start, end int) (boxes []scene.Bounds) {
	if start >= end {
		return nil
	}
	var parts []text.Interval
	for i := l.paragraph.LineAt(start); i <= l.paragraph.LineAt(end); i++ {
		parts = l.paragraph.Selection(parts[:0], i, start, end)
		for _, v := range parts {
			boxes = append(boxes, scene.Bounds{X: l.lineX(i) + v.Left, Y: l.top(i), W: v.Right - v.Left, H: l.lineHeight})
		}
	}
	return boxes
}

// eachBox calls f for the boxes of a range of bytes in the lines that are not
// hidden by the mask.
func (l *TextLayout) eachBox(w *Window, start, end int, f func(scene.Bounds, *text.Line)) {
	var parts []text.Interval
	for i, line := range l.paragraph.Lines {
		if y := l.top(i); y > w.mask.Y+w.mask.H || y+l.lineHeight < w.mask.Y {
			continue
		}
		parts = l.paragraph.BytesOnLine(parts[:0], i, start, end)
		for _, v := range parts {
			f(scene.Bounds{X: l.lineX(i) + v.Left, Y: l.top(i), W: v.Right - v.Left, H: l.lineHeight}, line)
		}
	}
}

// paintLine draws a line along a range of bytes. at returns its distance from the
// top of a line of text.
func (l *TextLayout) paintLine(w *Window, t TextLine, c Color, start, end int, at func(line *text.Line, padding float32) float32) {
	if !(t.Thickness > 0) {
		return
	}
	if t.Color != (Color{}) {
		c = t.Color
	}
	l.eachBox(w, start, end, func(box scene.Bounds, line *text.Line) {
		box.Y += at(line, l.padding(line))
		w.PaintTextLine(scene.Point{X: box.X, Y: box.Y}, box.W, t.Thickness, c, t.Wavy)
	})
}

// PaintTextLine draws a horizontal line, as below text, from its top left corner.
func (w *Window) PaintTextLine(at scene.Point, width, thickness float32, c Color, wavy bool) {
	w.mustDraw()
	round := func(v float32) float32 { return float32(math.Floor(float64(v*w.scale) + 0.5)) }
	stroke := max(round(thickness), 1)
	u := scene.Underline{
		Bounds:      [4]float32{round(at.X), round(at.Y), round(at.X+width) - round(at.X), stroke},
		ContentMask: w.pixels(w.mask),
		Thickness:   stroke,
		Color:       c.premultiply(w.opacity),
	}
	if wavy {
		u.Wavy = 1
		u.Bounds[3] = 3 * stroke
	}
	if c[3]*w.opacity > 0 && u.Bounds[2] > 0 {
		w.scene.AddUnderline(u)
	}
}
