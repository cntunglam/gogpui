// Command image shows pictures from files and from memory, in several sizes.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/image/image.rs.
package main

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/png"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

//go:embed image
var files embed.FS

type showcase struct{ landscape []byte }

func newShowcase(_ *Window, cx *Context[showcase]) showcase {
	cx.SetAssets(files)
	return showcase{landscape: landscape()}
}

// landscape returns a PNG of a sun above hills.
func landscape() []byte {
	const w, h = 800, 400
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{uint8(90 + y/4), uint8(150 + y/5), 235, 255}
			if dx, dy := x-600, y-120; dx*dx+dy*dy < 60*60 {
				c = color.RGBA{255, 214, 90, 255}
			}
			if dx := x - 250; y > 200+dx*dx/900 {
				c = color.RGBA{70, 140, 90, 255}
			}
			if dx := x - 620; y > 270+dx*dx/1500 {
				c = color.RGBA{40, 110, 70, 255}
			}
			m.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func (s *showcase) memory() *ImgElement { return ImgBytes("landscape", s.landscape) }

func (s *showcase) Render(*Window, *Context[showcase]) Element {
	titled := func(title string, picture Element) Element { return Div().Child(Text(title)).Child(picture) }
	return Div().ID("main").Bg(White).OverflowYScroll().P(20).SizeFull().Child(
		Div().FlexCol().JustifyCenter().ItemsCenter().Gap(32).Children(
			Div().Flex().JustifyCenter().ItemsCenter().Gap(32).Children(
				titled("Image loaded from a file with EXIF orientation", Img("image/exif-orientation-rotate-180.jpg").Size(256)),
				titled("Image loaded from memory", s.memory().Size(256)),
				titled("Image loaded from an SVG file", Img("image/color.svg").Size(256)),
			),
			Div().Flex().Gap(32).Children(
				titled("Auto Width", s.memory().H(180)),
				titled("Auto Height", s.memory().W(180)),
			),
			Div().FlexCol().JustifyCenter().ItemsCenter().WFull().Border(1).BorderColor(RGB(0xC0C0C0)).Children(
				Text("image with max width 100%"),
				Div().ID("limited").MaxW(Rel(1)).Child(s.memory().MaxW(Rel(1))),
			),
		))
}

var size = scene.Size{W: 1100, H: 600}

func main() { demo.Run("Image Example", size, newShowcase) }
