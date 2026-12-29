// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's styled.rs and changed.

package gpui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Flex arranges children with flexbox, in a row unless FlexCol is used.
func (s *Styled[S]) Flex() S {
	s.style.layout.Display = layout.Flex
	return s.self
}

// FlexRow arranges children from left to right.
func (s *Styled[S]) FlexRow() S {
	s.style.layout.Display, s.style.layout.Direction = layout.Flex, layout.Row
	return s.self
}

// FlexCol arranges children from top to bottom.
func (s *Styled[S]) FlexCol() S {
	s.style.layout.Display, s.style.layout.Direction = layout.Flex, layout.Column
	return s.self
}

// FlexRowReverse arranges children from right to left.
func (s *Styled[S]) FlexRowReverse() S {
	s.style.layout.Display, s.style.layout.Direction = layout.Flex, layout.RowReverse
	return s.self
}

// FlexColReverse arranges children from bottom to top.
func (s *Styled[S]) FlexColReverse() S {
	s.style.layout.Display, s.style.layout.Direction = layout.Flex, layout.ColumnReverse
	return s.self
}

// Grid arranges children in columns and rows, by default in one column. A child
// without a place takes the next free one, from left to right. Rows are added as
// they are needed.
func (s *Styled[S]) Grid() S {
	s.style.layout.Display = layout.Grid
	return s.self
}

// GridCols sets the columns of a Grid, such as GridCols(Px(200), Fr(1)).
func (s *Styled[S]) GridCols(tracks ...Track) S { return s.tracks(0, tracks) }

// GridRows sets the first rows of a Grid.
func (s *Styled[S]) GridRows(tracks ...Track) S { return s.tracks(1, tracks) }

func (s *Styled[S]) tracks(axis int, tracks []Track) S {
	t := &s.style.layout.Tracks[axis]
	*t = layout.AppendTracks((*t)[:0], tracks...)
	return s.self
}

func (s *Styled[S]) span(axis, n int) S {
	s.style.layout.Span[axis] = clampTrack(max(n, 1))
	return s.self
}

func (s *Styled[S]) start(axis, n int) S {
	s.style.layout.Start[axis] = clampTrack(n)
	return s.self
}

func clampTrack(n int) int16 { return int16(min(max(n, math.MinInt16), math.MaxInt16)) }

// ColSpan lets the element cover n columns of its parent's Grid.
func (s *Styled[S]) ColSpan(n int) S { return s.span(0, n) }

// RowSpan lets the element cover n rows of its parent's Grid.
func (s *Styled[S]) RowSpan(n int) S { return s.span(1, n) }

// ColSpanFull lets the element cover all columns of GridCols, or those from
// ColStart on.
func (s *Styled[S]) ColSpanFull() S {
	s.style.layout.Span[0] = layout.WholeSpan
	return s.self
}

// ColStart sets the column in which the element starts, counted from 1. Negative
// numbers count lines from the end: -1 is the right edge of the last column. The
// first column is the least. An Absolute element with a start is placed in that
// part of the grid, up to the edge of the grid unless ColSpan is set.
func (s *Styled[S]) ColStart(n int) S { return s.start(0, n) }

// RowStart sets the row in which the element starts, counted from 1.
func (s *Styled[S]) RowStart(n int) S { return s.start(1, n) }

// Block stacks children from top to bottom, which is the default.
func (s *Styled[S]) Block() S {
	s.style.layout.Display = layout.Block
	return s.self
}

// Hidden removes the element from layout and does not draw it.
func (s *Styled[S]) Hidden() S {
	s.style.layout.Display = layout.None
	return s.self
}

// Flex1 lets the element grow and shrink, ignoring its content's size.
func (s *Styled[S]) Flex1() S {
	s.style.layout.Grow, s.style.layout.Shrink, s.style.layout.Basis = 1, 1, 0
	return s.self
}

// FlexAuto lets the element grow and shrink from its content's size.
func (s *Styled[S]) FlexAuto() S {
	s.style.layout.Grow, s.style.layout.Shrink, s.style.layout.Basis = 1, 1, Auto()
	return s.self
}

// FlexNone keeps the element at its content's size.
func (s *Styled[S]) FlexNone() S {
	s.style.layout.Grow, s.style.layout.Shrink, s.style.layout.Basis = 0, 0, Auto()
	return s.self
}

// Wrap continues on another line when children do not fit.
func (s *Styled[S]) Wrap() S {
	s.style.layout.Wrap = true
	return s.self
}

// Grow lets the element take free space.
func (s *Styled[S]) Grow() S {
	s.style.layout.Grow = 1
	return s.self
}

// GrowBy sets the element's share of free space.
func (s *Styled[S]) GrowBy(share float32) S {
	s.style.layout.Grow = share
	return s.self
}

// Shrink lets the element get smaller than its content's size, which is the default.
func (s *Styled[S]) Shrink() S {
	s.style.layout.Shrink = 1
	return s.self
}

// ShrinkNone keeps the element's size when space is short.
func (s *Styled[S]) ShrinkNone() S {
	s.style.layout.Shrink = 0
	return s.self
}

// Basis sets the size along the main axis before growing and shrinking.
func (s *Styled[S]) Basis(l Length) S {
	s.style.layout.Basis = l
	return s.self
}

// W sets the width.
func (s *Styled[S]) W(l Length) S {
	s.style.layout.Size[0] = l
	return s.self
}

// MinW sets the smallest width.
func (s *Styled[S]) MinW(l Length) S {
	s.style.layout.Min[0] = l
	return s.self
}

// MaxW sets the largest width.
func (s *Styled[S]) MaxW(l Length) S {
	s.style.layout.Max[0] = l
	return s.self
}

// WFull takes the parent's width.
func (s *Styled[S]) WFull() S {
	s.style.layout.Size[0] = Rel(1)
	return s.self
}

// H sets the height.
func (s *Styled[S]) H(l Length) S {
	s.style.layout.Size[1] = l
	return s.self
}

// MinH sets the smallest height.
func (s *Styled[S]) MinH(l Length) S {
	s.style.layout.Min[1] = l
	return s.self
}

// MaxH sets the largest height.
func (s *Styled[S]) MaxH(l Length) S {
	s.style.layout.Max[1] = l
	return s.self
}

// HFull takes the parent's height.
func (s *Styled[S]) HFull() S {
	s.style.layout.Size[1] = Rel(1)
	return s.self
}

// Size sets the width and height.
func (s *Styled[S]) Size(l Length) S {
	s.style.layout.Size = [2]Length{l, l}
	return s.self
}

// SizeFull takes the parent's size.
func (s *Styled[S]) SizeFull() S {
	s.style.layout.Size = [2]Length{Rel(1), Rel(1)}
	return s.self
}

// Gap sets the space between children.
func (s *Styled[S]) Gap(l Length) S {
	s.style.layout.Gap = [2]Length{l, l}
	return s.self
}

// GapX sets the space between columns.
func (s *Styled[S]) GapX(l Length) S {
	s.style.layout.Gap[0] = l
	return s.self
}

// GapY sets the space between rows.
func (s *Styled[S]) GapY(l Length) S {
	s.style.layout.Gap[1] = l
	return s.self
}

// P sets the space inside the border on all sides.
func (s *Styled[S]) P(l Length) S {
	s.style.layout.Padding[0], s.style.layout.Padding[1], s.style.layout.Padding[2], s.style.layout.Padding[3] = l, l, l, l
	return s.self
}

// Px sets the space inside the border on the left and right.
func (s *Styled[S]) Px(l Length) S {
	s.style.layout.Padding[1], s.style.layout.Padding[3] = l, l
	return s.self
}

// Py sets the space inside the border on the top and bottom.
func (s *Styled[S]) Py(l Length) S {
	s.style.layout.Padding[0], s.style.layout.Padding[2] = l, l
	return s.self
}

// Pt sets the space inside the border on the top.
func (s *Styled[S]) Pt(l Length) S {
	s.style.layout.Padding[0] = l
	return s.self
}

// Pr sets the space inside the border on the right.
func (s *Styled[S]) Pr(l Length) S {
	s.style.layout.Padding[1] = l
	return s.self
}

// Pb sets the space inside the border on the bottom.
func (s *Styled[S]) Pb(l Length) S {
	s.style.layout.Padding[2] = l
	return s.self
}

// Pl sets the space inside the border on the left.
func (s *Styled[S]) Pl(l Length) S {
	s.style.layout.Padding[3] = l
	return s.self
}

// M sets the space around the element on all sides.
func (s *Styled[S]) M(l Length) S {
	s.style.layout.Margin[0], s.style.layout.Margin[1], s.style.layout.Margin[2], s.style.layout.Margin[3] = l, l, l, l
	return s.self
}

// Mx sets the space around the element on the left and right.
func (s *Styled[S]) Mx(l Length) S {
	s.style.layout.Margin[1], s.style.layout.Margin[3] = l, l
	return s.self
}

// My sets the space around the element on the top and bottom.
func (s *Styled[S]) My(l Length) S {
	s.style.layout.Margin[0], s.style.layout.Margin[2] = l, l
	return s.self
}

// Mt sets the space around the element on the top.
func (s *Styled[S]) Mt(l Length) S {
	s.style.layout.Margin[0] = l
	return s.self
}

// Mr sets the space around the element on the right.
func (s *Styled[S]) Mr(l Length) S {
	s.style.layout.Margin[1] = l
	return s.self
}

// Mb sets the space around the element on the bottom.
func (s *Styled[S]) Mb(l Length) S {
	s.style.layout.Margin[2] = l
	return s.self
}

// Ml sets the space around the element on the left.
func (s *Styled[S]) Ml(l Length) S {
	s.style.layout.Margin[3] = l
	return s.self
}

// Absolute positions the element against its parent, outside the layout of its siblings.
func (s *Styled[S]) Absolute() S {
	s.style.layout.Position = layout.Absolute
	return s.self
}

// Relative lays the element out among its siblings, which is the default.
func (s *Styled[S]) Relative() S {
	s.style.layout.Position = layout.Relative
	return s.self
}

// Inset sets the distance from the parent's edges.
func (s *Styled[S]) Inset(l Length) S {
	s.style.layout.Inset[0], s.style.layout.Inset[1], s.style.layout.Inset[2], s.style.layout.Inset[3] = l, l, l, l
	return s.self
}

// Top sets the distance from the parent's top edge.
func (s *Styled[S]) Top(l Length) S {
	s.style.layout.Inset[0] = l
	return s.self
}

// Right sets the distance from the parent's right edge.
func (s *Styled[S]) Right(l Length) S {
	s.style.layout.Inset[1] = l
	return s.self
}

// Bottom sets the distance from the parent's bottom edge.
func (s *Styled[S]) Bottom(l Length) S {
	s.style.layout.Inset[2] = l
	return s.self
}

// Left sets the distance from the parent's left edge.
func (s *Styled[S]) Left(l Length) S {
	s.style.layout.Inset[3] = l
	return s.self
}

// JustifyStart places children along the main axis at the start.
func (s *Styled[S]) JustifyStart() S {
	s.style.layout.Justify = layout.AlignStart
	return s.self
}

// JustifyEnd places children along the main axis at the end.
func (s *Styled[S]) JustifyEnd() S {
	s.style.layout.Justify = layout.AlignEnd
	return s.self
}

// JustifyCenter places children along the main axis in the center.
func (s *Styled[S]) JustifyCenter() S {
	s.style.layout.Justify = layout.AlignCenter
	return s.self
}

// JustifyBetween places children along the main axis with equal space between them.
func (s *Styled[S]) JustifyBetween() S {
	s.style.layout.Justify = layout.AlignBetween
	return s.self
}

// JustifyAround places children along the main axis with equal space around each.
func (s *Styled[S]) JustifyAround() S {
	s.style.layout.Justify = layout.AlignAround
	return s.self
}

// JustifyEvenly places children along the main axis with equal space everywhere.
func (s *Styled[S]) JustifyEvenly() S {
	s.style.layout.Justify = layout.AlignEvenly
	return s.self
}

// ItemsStart places children on the cross axis at the start.
func (s *Styled[S]) ItemsStart() S {
	s.style.layout.Items = layout.AlignStart
	return s.self
}

// ItemsEnd places children on the cross axis at the end.
func (s *Styled[S]) ItemsEnd() S {
	s.style.layout.Items = layout.AlignEnd
	return s.self
}

// ItemsCenter places children on the cross axis in the center.
func (s *Styled[S]) ItemsCenter() S {
	s.style.layout.Items = layout.AlignCenter
	return s.self
}

// ItemsStretch places children on the cross axis across the available space.
func (s *Styled[S]) ItemsStretch() S {
	s.style.layout.Items = layout.AlignStretch
	return s.self
}

// SelfStart places the element on its parent's cross axis at the start.
func (s *Styled[S]) SelfStart() S {
	s.style.layout.Self = layout.AlignStart
	return s.self
}

// SelfEnd places the element on its parent's cross axis at the end.
func (s *Styled[S]) SelfEnd() S {
	s.style.layout.Self = layout.AlignEnd
	return s.self
}

// SelfCenter places the element on its parent's cross axis in the center.
func (s *Styled[S]) SelfCenter() S {
	s.style.layout.Self = layout.AlignCenter
	return s.self
}

// SelfStretch places the element on its parent's cross axis across the available space.
func (s *Styled[S]) SelfStretch() S {
	s.style.layout.Self = layout.AlignStretch
	return s.self
}

// ContentStart places wrapped lines on the cross axis at the start.
func (s *Styled[S]) ContentStart() S {
	s.style.layout.Content = layout.AlignStart
	return s.self
}

// ContentEnd places wrapped lines on the cross axis at the end.
func (s *Styled[S]) ContentEnd() S {
	s.style.layout.Content = layout.AlignEnd
	return s.self
}

// ContentCenter places wrapped lines on the cross axis in the center.
func (s *Styled[S]) ContentCenter() S {
	s.style.layout.Content = layout.AlignCenter
	return s.self
}

// ContentBetween places wrapped lines on the cross axis with equal space between them.
func (s *Styled[S]) ContentBetween() S {
	s.style.layout.Content = layout.AlignBetween
	return s.self
}

// ContentAround places wrapped lines on the cross axis with equal space around each.
func (s *Styled[S]) ContentAround() S {
	s.style.layout.Content = layout.AlignAround
	return s.self
}

// ContentEvenly places wrapped lines on the cross axis with equal space everywhere.
func (s *Styled[S]) ContentEvenly() S {
	s.style.layout.Content = layout.AlignEvenly
	return s.self
}

// ContentStretch places wrapped lines on the cross axis across the available space.
func (s *Styled[S]) ContentStretch() S {
	s.style.layout.Content = layout.AlignStretch
	return s.self
}

// OverflowHidden clips children to the element's box.
func (s *Styled[S]) OverflowHidden() S {
	s.style.layout.Clips = [2]bool{true, true}
	return s.self
}

// OverflowXHidden clips children on the left and right.
func (s *Styled[S]) OverflowXHidden() S {
	s.style.layout.Clips[0] = true
	return s.self
}

// OverflowYHidden clips children at the top and bottom.
func (s *Styled[S]) OverflowYHidden() S {
	s.style.layout.Clips[1] = true
	return s.self
}

// Bg fills the element with a color.
func (s *Styled[S]) Bg(c Color) S {
	s.style.fill = Solid(c)
	return s.self
}

// BgFill fills the element with a gradient or pattern.
func (s *Styled[S]) BgFill(f Fill) S {
	s.style.fill = f
	return s.self
}

// Border sets the border's width on all sides, in points.
func (s *Styled[S]) Border(width float32) S {
	s.style.layout.Border[0], s.style.layout.Border[1], s.style.layout.Border[2], s.style.layout.Border[3] = width, width, width, width
	return s.self
}

// BorderX sets the border's width on the left and right, in points.
func (s *Styled[S]) BorderX(width float32) S {
	s.style.layout.Border[1], s.style.layout.Border[3] = width, width
	return s.self
}

// BorderY sets the border's width on the top and bottom, in points.
func (s *Styled[S]) BorderY(width float32) S {
	s.style.layout.Border[0], s.style.layout.Border[2] = width, width
	return s.self
}

// BorderT sets the border's width on the top, in points.
func (s *Styled[S]) BorderT(width float32) S {
	s.style.layout.Border[0] = width
	return s.self
}

// BorderR sets the border's width on the right, in points.
func (s *Styled[S]) BorderR(width float32) S {
	s.style.layout.Border[1] = width
	return s.self
}

// BorderB sets the border's width on the bottom, in points.
func (s *Styled[S]) BorderB(width float32) S {
	s.style.layout.Border[2] = width
	return s.self
}

// BorderL sets the border's width on the left, in points.
func (s *Styled[S]) BorderL(width float32) S {
	s.style.layout.Border[3] = width
	return s.self
}

// BorderColor sets the border's color.
func (s *Styled[S]) BorderColor(c Color) S {
	s.style.borderColor = c
	return s.self
}

// BorderDashed draws the border as dashes.
func (s *Styled[S]) BorderDashed() S {
	s.style.dashed = true
	return s.self
}

// Rounded rounds all corners, in points.
func (s *Styled[S]) Rounded(radius float32) S {
	s.style.radii[0], s.style.radii[1], s.style.radii[2], s.style.radii[3] = radius, radius, radius, radius
	return s.self
}

// RoundedT rounds the top corners, in points.
func (s *Styled[S]) RoundedT(radius float32) S {
	s.style.radii[0], s.style.radii[1] = radius, radius
	return s.self
}

// RoundedR rounds the right corners, in points.
func (s *Styled[S]) RoundedR(radius float32) S {
	s.style.radii[1], s.style.radii[2] = radius, radius
	return s.self
}

// RoundedB rounds the bottom corners, in points.
func (s *Styled[S]) RoundedB(radius float32) S {
	s.style.radii[2], s.style.radii[3] = radius, radius
	return s.self
}

// RoundedL rounds the left corners, in points.
func (s *Styled[S]) RoundedL(radius float32) S {
	s.style.radii[3], s.style.radii[0] = radius, radius
	return s.self
}

// RoundedTL rounds the top left corner, in points.
func (s *Styled[S]) RoundedTL(radius float32) S {
	s.style.radii[0] = radius
	return s.self
}

// RoundedTR rounds the top right corner, in points.
func (s *Styled[S]) RoundedTR(radius float32) S {
	s.style.radii[1] = radius
	return s.self
}

// RoundedBR rounds the bottom right corner, in points.
func (s *Styled[S]) RoundedBR(radius float32) S {
	s.style.radii[2] = radius
	return s.self
}

// RoundedBL rounds the bottom left corner, in points.
func (s *Styled[S]) RoundedBL(radius float32) S {
	s.style.radii[3] = radius
	return s.self
}

// RoundedFull makes the shorter sides semicircles.
func (s *Styled[S]) RoundedFull() S {
	s.style.radii = [4]float32{9999, 9999, 9999, 9999}
	return s.self
}

// Shadow draws shadows of the element's box.
func (s *Styled[S]) Shadow(shadows ...BoxShadow) S {
	s.style.shadows = shadows
	return s.self
}

// Shadow2xs draws a hairline shadow.
func (s *Styled[S]) Shadow2xs() S {
	s.style.shadows = shadow2xs
	return s.self
}

// ShadowXs draws a very small shadow.
func (s *Styled[S]) ShadowXs() S {
	s.style.shadows = shadowXs
	return s.self
}

// ShadowSm draws a small shadow.
func (s *Styled[S]) ShadowSm() S {
	s.style.shadows = shadowSm
	return s.self
}

// ShadowMd draws a medium shadow.
func (s *Styled[S]) ShadowMd() S {
	s.style.shadows = shadowMd
	return s.self
}

// ShadowLg draws a large shadow.
func (s *Styled[S]) ShadowLg() S {
	s.style.shadows = shadowLg
	return s.self
}

// ShadowXl draws a very large shadow.
func (s *Styled[S]) ShadowXl() S {
	s.style.shadows = shadowXl
	return s.self
}

// Shadow2xl draws the largest shadow.
func (s *Styled[S]) Shadow2xl() S {
	s.style.shadows = shadow2xl
	return s.self
}

// Opacity multiplies the alpha of the element and everything in it.
func (s *Styled[S]) Opacity(o float32) S {
	s.style.opacity = o
	return s.self
}

// TextColor sets the color of text in the element.
func (s *Styled[S]) TextColor(c Color) S {
	t := s.style.texts()
	t.color, t.set = c, t.set|setTextColor
	return s.self
}

// TextSize sets the size of text in the element, in points.
func (s *Styled[S]) TextSize(points float32) S {
	t := s.style.texts()
	t.size, t.set = points, t.set|setTextSize
	return s.self
}

// TextXs sets extra small text, 12 points.
func (s *Styled[S]) TextXs() S {
	return s.TextSize(12)
}

// TextSm sets small text, 14 points.
func (s *Styled[S]) TextSm() S {
	return s.TextSize(14)
}

// TextBase sets normal text, 16 points.
func (s *Styled[S]) TextBase() S {
	return s.TextSize(16)
}

// TextLg sets large text, 18 points.
func (s *Styled[S]) TextLg() S {
	return s.TextSize(18)
}

// TextXl sets extra large text, 20 points.
func (s *Styled[S]) TextXl() S {
	return s.TextSize(20)
}

// Text2xl sets double extra large text, 24 points.
func (s *Styled[S]) Text2xl() S {
	return s.TextSize(24)
}

// Text3xl sets triple extra large text, 30 points.
func (s *Styled[S]) Text3xl() S {
	return s.TextSize(30)
}

// LineHeight sets the distance between baselines: points, or Rel for a multiple of the text size.
func (s *Styled[S]) LineHeight(l Length) S {
	t := s.style.texts()
	t.lineHeight, t.set = l, t.set|setLineHeight
	return s.self
}

// Font sets the font of text in the element.
func (s *Styled[S]) Font(f *text.Font) S {
	t := s.style.texts()
	t.font, t.family, t.set = f, "", t.set|setFont
	return s.self
}

// FontFamily sets the font of text in the element to an installed family, or to
// Inter if there is none of this name.
func (s *Styled[S]) FontFamily(name string) S {
	t := s.style.texts()
	t.font, t.family, t.set = nil, name, t.set|setFont
	return s.self
}

// FontWeight sets the thickness of the letters.
func (s *Styled[S]) FontWeight(weight Weight) S {
	t := s.style.texts()
	t.weight, t.set = weight, t.set|setWeight
	return s.self
}

// FontMedium sets slightly thicker letters, weight 500.
func (s *Styled[S]) FontMedium() S {
	return s.FontWeight(WeightMedium)
}

// FontSemibold sets thick letters, weight 600.
func (s *Styled[S]) FontSemibold() S {
	return s.FontWeight(WeightSemibold)
}

// FontBold sets bold letters, weight 700.
func (s *Styled[S]) FontBold() S {
	return s.FontWeight(WeightBold)
}

// Italic sets slanted letters.
func (s *Styled[S]) Italic() S {
	t := s.style.texts()
	t.italic, t.set = true, t.set|setItalic
	return s.self
}

// NotItalic sets upright letters, which is the default.
func (s *Styled[S]) NotItalic() S {
	t := s.style.texts()
	t.italic, t.set = false, t.set|setItalic
	return s.self
}

// TextBg sets a color behind the lines of text.
func (s *Styled[S]) TextBg(c Color) S {
	t := s.style.texts()
	t.background, t.set = c, t.set|setTextBackground
	return s.self
}

// Underline draws a line of 1 point below text.
func (s *Styled[S]) Underline() S {
	return s.TextUnderline(TextLine{Thickness: 1})
}

// UnderlineWavy draws a wavy line below text, as for mistakes.
func (s *Styled[S]) UnderlineWavy() S {
	t := s.style.texts()
	line := t.underline
	line.Thickness, line.Wavy = max(line.Thickness, 1), true
	return s.TextUnderline(line)
}

// UnderlineColor draws a line below text in a color of its own.
func (s *Styled[S]) UnderlineColor(c Color) S {
	t := s.style.texts()
	line := t.underline
	line.Thickness, line.Color = max(line.Thickness, 1), c
	return s.TextUnderline(line)
}

// TextUnderline sets the line below text. The zero value removes it.
func (s *Styled[S]) TextUnderline(line TextLine) S {
	t := s.style.texts()
	t.underline, t.set = line, t.set|setUnderline
	return s.self
}

// LineThrough draws a line of 1 point through text.
func (s *Styled[S]) LineThrough() S {
	return s.TextLineThrough(TextLine{Thickness: 1})
}

// TextLineThrough sets the line through text. The zero value removes it.
func (s *Styled[S]) TextLineThrough(line TextLine) S {
	t := s.style.texts()
	t.lineThrough, t.set = line, t.set|setLineThrough
	return s.self
}

// TextEllipsis shortens text that does not fit on one line, or on the number of
// lines of LineClamp, and ends it with "…".
func (s *Styled[S]) TextEllipsis() S {
	return s.TextOverflow("…")
}

// TextOverflow is TextEllipsis with another ending, which may be empty.
func (s *Styled[S]) TextOverflow(ending string) S {
	t := s.style.texts()
	t.ellipsis, t.overflow, t.set = ending, true, t.set|setEllipsis
	if t.lines == 0 {
		return s.NoWrap()
	}
	return s.self
}

// Truncate shows one line of text, which ends with "…" where the space ends.
func (s *Styled[S]) Truncate() S {
	s.LineClamp(1)
	s.NoWrap()
	return s.TextEllipsis()
}

// LineClamp wraps text and shows at most a number of lines. Text that is cut off
// ends with "…", unless TextOverflow sets another ending. LineClamp(0) is
// WrapText.
func (s *Styled[S]) LineClamp(lines int) S {
	if lines <= 0 {
		return s.WrapText()
	}
	t := s.style.texts()
	t.lines, t.noWrap, t.set = lines, false, t.set|setLines|setNoWrap
	if !t.overflow {
		s.TextEllipsis()
	}
	return s.OverflowHidden()
}

// TextLeft places lines of text at the left.
func (s *Styled[S]) TextLeft() S {
	t := s.style.texts()
	t.align, t.set = alignLeft, t.set|setTextAlign
	return s.self
}

// TextCenter places lines of text in the center.
func (s *Styled[S]) TextCenter() S {
	t := s.style.texts()
	t.align, t.set = alignCenter, t.set|setTextAlign
	return s.self
}

// TextRight places lines of text at the right.
func (s *Styled[S]) TextRight() S {
	t := s.style.texts()
	t.align, t.set = alignRight, t.set|setTextAlign
	return s.self
}

// NoWrap keeps text on one line.
func (s *Styled[S]) NoWrap() S {
	t := s.style.texts()
	t.noWrap, t.set = true, t.set|setNoWrap
	return s.self
}

// WrapText wraps text at the element's width and shows all of it, which is the
// default. It undoes NoWrap, TextOverflow, and LineClamp.
func (s *Styled[S]) WrapText() S {
	t := s.style.texts()
	t.noWrap, t.lines, t.ellipsis, t.overflow = false, 0, "", false
	t.set |= setNoWrap | setLines | setEllipsis
	return s.self
}

// Cursor shows a cursor while the mouse is over the element.
func (s *Styled[S]) Cursor(c platform.Cursor) S {
	s.style.cursor, s.style.hasCursor = c, true
	return s.self
}

// CursorDefault shows the arrow while the mouse is over the element.
func (s *Styled[S]) CursorDefault() S {
	return s.Cursor(platform.CursorArrow)
}

// CursorPointer shows a pointing hand, as over links while the mouse is over the element.
func (s *Styled[S]) CursorPointer() S {
	return s.Cursor(platform.CursorPointingHand)
}

// CursorText shows the text cursor while the mouse is over the element.
func (s *Styled[S]) CursorText() S {
	return s.Cursor(platform.CursorText)
}

// CursorGrab shows an open hand while the mouse is over the element.
func (s *Styled[S]) CursorGrab() S {
	return s.Cursor(platform.CursorOpenHand)
}

// CursorGrabbing shows a closed hand while the mouse is over the element.
func (s *Styled[S]) CursorGrabbing() S {
	return s.Cursor(platform.CursorClosedHand)
}

// CursorCrosshair shows a crosshair while the mouse is over the element.
func (s *Styled[S]) CursorCrosshair() S {
	return s.Cursor(platform.CursorCrosshair)
}

// CursorVerticalText shows the cursor for vertical text while the mouse is over the element.
func (s *Styled[S]) CursorVerticalText() S {
	return s.Cursor(platform.CursorVerticalText)
}

// CursorNotAllowed shows a sign that the action is not possible while the mouse is over the element.
func (s *Styled[S]) CursorNotAllowed() S {
	return s.Cursor(platform.CursorNotAllowed)
}

// CursorContextMenu shows an arrow with a menu while the mouse is over the element.
func (s *Styled[S]) CursorContextMenu() S {
	return s.Cursor(platform.CursorContextMenu)
}

// CursorDragLink shows an arrow with a link while the mouse is over the element.
func (s *Styled[S]) CursorDragLink() S {
	return s.Cursor(platform.CursorDragLink)
}

// CursorDragCopy shows an arrow with a plus sign while the mouse is over the element.
func (s *Styled[S]) CursorDragCopy() S {
	return s.Cursor(platform.CursorDragCopy)
}

// CursorResizeLeft shows an arrow to the left while the mouse is over the element.
func (s *Styled[S]) CursorResizeLeft() S {
	return s.Cursor(platform.CursorResizeLeft)
}

// CursorResizeRight shows an arrow to the right while the mouse is over the element.
func (s *Styled[S]) CursorResizeRight() S {
	return s.Cursor(platform.CursorResizeRight)
}

// CursorResizeLeftRight shows arrows to the left and right while the mouse is over the element.
func (s *Styled[S]) CursorResizeLeftRight() S {
	return s.Cursor(platform.CursorResizeLeftRight)
}

// CursorResizeUp shows an arrow up while the mouse is over the element.
func (s *Styled[S]) CursorResizeUp() S {
	return s.Cursor(platform.CursorResizeUp)
}

// CursorResizeDown shows an arrow down while the mouse is over the element.
func (s *Styled[S]) CursorResizeDown() S {
	return s.Cursor(platform.CursorResizeDown)
}

// CursorResizeUpDown shows arrows up and down while the mouse is over the element.
func (s *Styled[S]) CursorResizeUpDown() S {
	return s.Cursor(platform.CursorResizeUpDown)
}

// CursorResizeUpLeftDownRight shows arrows to the top left and bottom right while the mouse is over the element.
func (s *Styled[S]) CursorResizeUpLeftDownRight() S {
	return s.Cursor(platform.CursorResizeUpLeftDownRight)
}

// CursorResizeUpRightDownLeft shows arrows to the top right and bottom left while the mouse is over the element.
func (s *Styled[S]) CursorResizeUpRightDownLeft() S {
	return s.Cursor(platform.CursorResizeUpRightDownLeft)
}

// CursorResizeColumn shows the cursor for changing a column's width while the mouse is over the element.
func (s *Styled[S]) CursorResizeColumn() S {
	return s.Cursor(platform.CursorResizeColumn)
}

// CursorResizeRow shows the cursor for changing a row's height while the mouse is over the element.
func (s *Styled[S]) CursorResizeRow() S {
	return s.Cursor(platform.CursorResizeRow)
}
