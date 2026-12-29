// Command anchor shows a popover at each corner and side of a button.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/anchor.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type anchors struct{ hovered int }

func newAnchors(*Window, *Context[anchors]) anchors { return anchors{hovered: -1} }

const middle = 4 // the place in the grid without a button

var buttons = []struct {
	label  string
	corner Corner
	x, y   float32 // of the corner in the button, from 0 to 1
}{
	{"TopLeft", TopLeft, 0, 1}, {"TopCenter", TopCenter, 0.5, 1}, {"TopRight", TopRight, 1, 1},
	{"LeftCenter", LeftCenter, 1, 0.5}, {}, {"RightCenter", RightCenter, 0, 0.5},
	{"BottomLeft", BottomLeft, 0, 0}, {"BottomCenter", BottomCenter, 0.5, 0}, {"BottomRight", BottomRight, 1, 0},
}

const width, height = 120, 65

func (v *anchors) Render(_ *Window, cx *Context[anchors]) Element {
	grid := Div().Size(512).Grid().GridCols(Repeat(3, Fr(1))).Gap(24)
	for i, b := range buttons {
		if i == middle {
			grid.Child(Div())
			continue
		}
		button := Div().ID("button", i).W(width).H(height).Flex().ItemsCenter().JustifyCenter().Bg(White).
			Border(1).Rounded(8).BorderColor(Black).
			Hover(func(s *StyleBuilder) { s.Bg(Black).TextColor(White) }).
			OnHover(func(hovered bool, _ *Window, _ *App) {
				if hovered {
					v.hovered = i
				} else if v.hovered == i {
					v.hovered = -1
				}
				cx.Notify()
			}).
			Child(Text(b.label))
		cell := Div().Child(button)
		if v.hovered == i {
			// The popover's own place is below the button.
			cell.Child(Deferred(Anchored().Anchor(b.corner).SnapToWindow(0).
				Offset(scene.Point{X: b.x * width, Y: (b.y - 1) * height}).
				Child(Div().ID("popover").Py(2).Px(8).MinW(100).Bg(Black.Opacity(0.75)).TextColor(White).
					Rounded(4).ShadowSm().TextSm().Child(Text(b.label)))))
		}
		grid.Child(cell)
	}
	return Div().FlexCol().SizeFull().ItemsCenter().JustifyCenter().Bg(White).Gap(16).P(40).
		Child(Text("Popover with Anchor")).Child(grid)
}

var size = scene.Size{W: 750, H: 600}

func main() { demo.Run("Anchor", size, newAnchors) }
