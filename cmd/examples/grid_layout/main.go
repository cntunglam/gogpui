// Command grid_layout shows a page with a header, three columns, and a footer.
// Its parts are stacked when the window is narrower than 400 points.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/grid_layout.rs.
package main

import (
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type page struct{}

func newPage(*Window, *Context[page]) page { return page{} }

func block(id string, c Color, label string) *DivElement {
	return Div().ID(id).SizeFull().Bg(c).Border(1).BorderDashed().Rounded(6).BorderColor(White).Child(Text(label))
}

func (*page) Render(*Window, *Context[page]) Element {
	return ContainerQuery(func(size scene.Size, _ *Window, _ *App) Element {
		header := block("header", White, fmt.Sprintf("Header — %vpx", size.W))
		contents := block("contents", Red, "Table of contents")
		content := block("content", Green, "Content")
		ad := block("ad", Blue, "AD :(").TextColor(White)
		footer := block("footer", Black, "Footer").TextColor(White)

		page := Div().Gap(4).Bg(RGB(0x505050)).ShadowLg().SizeFull()
		if size.W < 400 {
			return page.FlexCol().Children(
				header.H(48).FlexNone(), contents.H(80).FlexNone(), content.Flex1(), ad.H(80).FlexNone(), footer.H(48).FlexNone())
		}
		return page.Grid().GridCols(Repeat(5, Fr(1))).GridRows(Repeat(5, Fr(1))).Children(
			header.ColSpanFull(), contents.H(224), content.ColSpan(3).RowSpan(3), ad.RowSpan(3), footer.ColSpanFull())
	})
}

var size = scene.Size{W: 500, H: 500}

func main() { demo.Run("Grid Layout", size, newPage) }
