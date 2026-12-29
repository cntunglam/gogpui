// Command hello_world shows centered text and a row of boxes.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/hello_world.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type helloWorld struct{ text string }

func (h *helloWorld) Render(*Window, *Context[helloWorld]) Element {
	box := func(fill, border Color) Element {
		return Div().Size(32).Bg(fill).Border(1).BorderDashed().Rounded(6).BorderColor(border)
	}
	return Div().FlexCol().Gap(12).Bg(RGB(0x505050)).Size(500).JustifyCenter().ItemsCenter().
		ShadowLg().Border(1).BorderColor(RGB(0x0000ff)).TextXl().TextColor(RGB(0xffffff)).
		Child(Text("Hello, " + h.text + "!")).
		Child(Div().Flex().Gap(8).Children(
			box(Red, White), box(Green, White), box(Blue, White),
			box(Yellow, White), box(Black, White), box(White, Black),
		))
}

func newHelloWorld(*Window, *Context[helloWorld]) helloWorld { return helloWorld{"World"} }

var size = scene.Size{W: 500, H: 500}

func main() { demo.Run("Hello World", size, newHelloWorld) }
