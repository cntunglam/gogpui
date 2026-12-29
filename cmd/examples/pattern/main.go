// Command pattern shows slanted lines that continue across elements.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/pattern.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type pattern struct{}

func (*pattern) Render(*Window, *Context[pattern]) Element {
	slash := func(w, h float32, c Color, width, interval float32) Element {
		return Div().W(Px(w)).H(Px(h)).BgFill(Slash(c, width, interval))
	}
	framed := func() *DivElement { return Div().FlexCol().Border(1).BorderColor(Blue) }
	bar := func() *DivElement { return Div().Border(1).BorderColor(Blue).W(240).H(40) }
	return Div().FlexCol().Gap(12).Bg(White).Size(600).JustifyCenter().ItemsCenter().ShadowLg().TextXl().TextColor(Black).
		Child(Text("Pattern Example")).
		Child(framed().Children(
			slash(54, 18, Red, 18./4, 18./4),
			slash(54, 18, Red, 18./4, 18./4),
			slash(54, 18, Red, 18./4, 18./4),
			slash(54, 18, Red, 18./4, 18./2),
		)).
		Child(framed().Bg(Green.Opacity(0.16)).Children(
			Text("Elements the same height should align"),
			slash(256, 56, Red, 56./6, 56./6),
			slash(256, 56, Green, 56./6, 56./6),
			slash(256, 56, Blue, 56./6, 56./6),
			slash(256, 26, Yellow, 56./6, 56./6),
		)).
		Child(bar().Bg(Red)).
		Child(bar().BgFill(LinearGradient(45, Red, Blue)))
}

func newPattern(*Window, *Context[pattern]) pattern { return pattern{} }

var size = scene.Size{W: 600, H: 600}

func main() { demo.Run("Pattern", size, newPattern) }
