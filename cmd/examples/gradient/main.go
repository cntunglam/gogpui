// Command gradient shows gradients in boxes and in a path, mixed in two color
// spaces.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/gradient.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type viewer struct{ oklab bool }

func newViewer(*Window, *Context[viewer]) viewer { return viewer{} }

func (v *viewer) mix(f Fill) Fill {
	if v.oklab {
		return f.Oklab()
	}
	return f
}

func (v *viewer) box(angle float32, from Color, start float32, to Color, end float32) *DivElement {
	return Div().Flex1().Rounded(12).BgFill(v.mix(LinearGradientStops(angle, from, start, to, end)))
}

func row(children ...Element) *DivElement { return Div().Flex().Flex1().Gap(12).Children(children...) }

func (v *viewer) trapezoid(b scene.Bounds, _ any, w *Window, _ *App) {
	const height, slope, drop = 80, 80, 30
	width := b.W * 0.8
	left, right := (b.W-width)/2, (b.W+width)/2
	p, err := NewPath().MoveTo(left, b.Y+height).LineTo(left+slope, b.Y+drop).
		LineTo(right-slope, b.Y+drop).LineTo(right, b.Y+height).Close().Build()
	if err != nil {
		return // the window has no sensible size
	}
	w.PaintPath(p, v.mix(LinearGradient(180, Red, Blue)))
}

func (v *viewer) Render(_ *Window, cx *Context[viewer]) Element {
	name := "sRGB"
	if v.oklab {
		name = "Oklab"
	}
	solid := func(c Color) Element {
		return Div().SizeFull().Rounded(12).Flex().ItemsCenter().JustifyCenter().Bg(c).TextColor(White).Child(Text("Solid Color"))
	}
	return Div().Bg(White).SizeFull().P(16).FlexCol().Gap(12).
		Child(Div().Flex().Gap(8).JustifyBetween().ItemsCenter().
			Child(Text("Gradient Examples")).
			Child(Div().ID("method").Px(12).Py(4).TextSm().Bg(Black).TextColor(White).Child(Text(name)).
				Active(func(s *StyleBuilder) { s.Opacity(0.8) }).
				OnClick(Listener(cx, func(v *viewer, _ ClickEvent, _ *Window, cx *Context[viewer]) {
					v.oklab = !v.oklab
					cx.Notify()
				})))).
		Child(row(solid(Red), solid(Blue))).
		Child(row(v.box(45, Red, 0, Blue, 1), v.box(135, Red, 0, Green, 1), v.box(225, Green, 0, Blue, 1), v.box(315, Green, 0, Yellow, 1)).H(96)).
		Child(row(v.box(0, Red, 0, White, 1), v.box(90, Blue, 0, White, 1), v.box(180, Green, 0, White, 1), v.box(360, Yellow, 0, White, 1)).H(96)).
		Child(v.box(0, Green, 0.05, Yellow, 0.95)).
		Child(v.box(90, Blue, 0.05, Red, 0.95)).
		Child(row(v.box(90, Blue, 0.5, Red, 0.5), v.box(180, Green, 0, Blue, 0.5))).
		Child(Div().H(96).Child(Canvas(nil, v.trapezoid)))
}

var size = scene.Size{W: 800, H: 600}

func main() { demo.Run("Gradient", size, newViewer) }
