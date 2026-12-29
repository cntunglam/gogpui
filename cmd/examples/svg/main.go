// Command svg shows an icon in three colors.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/svg/svg.rs.
package main

import (
	"embed"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

//go:embed svg
var files embed.FS

type icons struct{}

func newIcons(_ *Window, cx *Context[icons]) icons {
	cx.SetAssets(files)
	return icons{}
}

func icon(c Color) Element { return SVG("svg/star.svg").Size(32).TextColor(c) }

func (*icons) Render(*Window, *Context[icons]) Element {
	return Div().Flex().FlexRow().SizeFull().JustifyCenter().ItemsCenter().Gap(32).Bg(White).
		Children(icon(RGB(0xff0000)), icon(RGB(0x00ff00)), icon(RGB(0x0000ff)))
}

var size = scene.Size{W: 300, H: 300}

func main() { demo.Run("SVG", size, newIcons) }
