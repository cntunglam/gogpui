// Command text_layout shows text at the left, center, and right, with lines and weights.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/text_layout.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type textLayout struct{}

func (*textLayout) Render(*Window, *Context[textLayout]) Element {
	box := func() *DivElement {
		return Div().Border(1).BorderColor(Blue).P(4).NoWrap().OverflowHidden()
	}
	return Div().Bg(White).FlexCol().Gap(8).P(16).SizeFull().
		Child(Div().Child(Text("Text left"))).
		Child(Div().TextCenter().Child(Text("Text center"))).
		Child(Div().TextRight().Child(Text("Text right"))).
		Child(Div().Underline().Child(Text("Text left (underline)"))).
		Child(Div().TextCenter().Underline().Child(Text("Text center (underline)"))).
		Child(Div().TextRight().Underline().Child(Text("Text right (underline)"))).
		Child(Div().LineThrough().Child(Text("Text left (line_through)"))).
		Child(Div().TextCenter().LineThrough().Child(Text("Text center (line_through)"))).
		Child(Div().TextRight().LineThrough().Child(Text("Text right (line_through)"))).
		Child(Div().Flex().Gap(8).JustifyBetween().
			Child(box().W(400).TextCenter().Child(Text("A long non-wrapping text align center"))).
			Child(box().W(128).TextRight().Child(Text("100%")))).
		Child(Div().Flex().Child(StyledText("ABCD",
			TextRun{Len: 1, Weight: WeightExtraBold},
			TextRun{Len: 1},
			TextRun{Len: 1, Italic: true},
		)))
}

func newTextLayout(*Window, *Context[textLayout]) textLayout { return textLayout{} }

var size = scene.Size{W: 800, H: 600}

func main() { demo.Run("Text Layout", size, newTextLayout) }
