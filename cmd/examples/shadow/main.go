// Command shadow shows shadows of several shapes, sizes, and directions.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/shadow.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type shadows struct{}

func shape(radius float32) *DivElement {
	return Div().Size(64).Bg(White).Rounded(radius).Border(1).BorderColor(Black.Opacity(0.1))
}

func circle() *DivElement       { return shape(9999) }
func square() *DivElement       { return shape(0) }
func roundedLarge() *DivElement { return shape(12) }

func shadow(x, y float32, c Color, blur, spread float32) BoxShadow {
	return BoxShadow{Offset: scene.Point{X: x, Y: y}, Color: c, Blur: blur, Spread: spread}
}

func inset(x, y, alpha, blur, spread float32) BoxShadow {
	s := shadow(x, y, Black.Opacity(alpha), blur, spread)
	s.Inset = true
	return s
}

func example(label string, e Element) Element {
	return Div().FlexCol().JustifyCenter().ItemsCenter().W(Rel(1. / 6)).BorderR(1).BorderColor(Black).
		Child(Div().Flex().ItemsCenter().JustifyCenter().Flex1().Py(48).Child(e)).
		Child(Div().WFull().BorderT(1).BorderColor(Black).P(4).Flex().ItemsCenter().Child(Text(label)))
}

func row(examples ...Element) Element {
	return Div().BorderB(1).BorderColor(Black).Flex().WFull().Children(examples...)
}

func (*shadows) Render(*Window, *Context[shadows]) Element {
	red, gray := HSLA(0, 0.5, 0.5, 0.3), Black.Opacity(0.3)
	below := shadow(0, 8, red, 8, 0)
	directions := func(name string, shape func() *DivElement) Element {
		return row(
			example(name+"Left", shape().Shadow(shadow(-8, 0, red, 8, 0))),
			example(name+"Right", shape().Shadow(shadow(8, 0, red, 8, 0))),
			example(name+"Top", shape().Shadow(shadow(0, -8, red, 8, 0))),
			example(name+"Bottom", shape().Shadow(below)),
		)
	}
	spread := func(label string, shape *DivElement, by float32) Element {
		return example(label, shape.Shadow(shadow(0, 8, gray, 8, by)))
	}
	blur := func(label string, by float32) Element {
		return example(label, circle().Shadow(shadow(0, 8, gray, by, 0)))
	}
	multiple := func(label string, shape *DivElement) Element {
		return example(label, shape.Shadow(
			shadow(0, -12, HSLA(0, 1, 0.5, 0.3), 8, 2),
			shadow(12, 0, HSLA(60./360, 1, 0.5, 0.3), 8, 2),
			shadow(0, 12, HSLA(120./360, 1, 0.5, 0.3), 8, 2),
			shadow(-12, 0, HSLA(240./360, 1, 0.5, 0.3), 8, 2),
		))
	}
	return Div().ID("shadow-example").OverflowYScroll().Bg(White).SizeFull().TextXs().Child(
		Div().FlexCol().WFull().Children(
			row(
				example("Square", square().Shadow(below)),
				example("Rounded 4", shape(4).Shadow(below)),
				example("Rounded 8", shape(8).Shadow(below)),
				example("Rounded 16", roundedLarge().Shadow(below)),
				example("Circle", circle().Shadow(below)),
			),
			row(
				example("None", circle()),
				example("2X Small", circle().Shadow2xs()),
				example("Extra Small", circle().ShadowXs()),
				example("Small", circle().ShadowSm()),
				example("Medium", circle().ShadowMd()),
				example("Large", circle().ShadowLg()),
				example("Extra Large", circle().ShadowXl()),
				example("2X Large", circle().Shadow2xl()),
			),
			row(blur("Blur 0", 0), blur("Blur 2", 2), blur("Blur 4", 4), blur("Blur 8", 8), blur("Blur 16", 16)),
			row(
				spread("Spread 0", circle(), 0),
				spread("Spread 2", circle(), 2),
				spread("Spread 4", circle(), 4),
				spread("Spread 8", circle(), 8),
				spread("Spread 16", circle(), 16),
			),
			row(
				spread("Square Spread 0", square(), 0),
				spread("Square Spread 8", square(), 8),
				spread("Square Spread 16", square(), 16),
			),
			row(
				spread("Rounded Large Spread 0", roundedLarge(), 0),
				spread("Rounded Large Spread 8", roundedLarge(), 8),
				spread("Rounded Large Spread 16", roundedLarge(), 16),
			),
			directions("", circle),
			directions("Square ", square),
			directions("Rounded Large ", roundedLarge),
			row(
				multiple("Circle Multiple", circle()),
				multiple("Square Multiple", square()),
				multiple("Rounded Large Multiple", roundedLarge()),
			),
			row(
				example("Inset basic", circle().Shadow(inset(0, 0, 0.5, 12, 0))),
				example("Inset offset", circle().Shadow(inset(6, 6, 0.5, 8, 0))),
				example("Inset spread", circle().Shadow(inset(0, 0, 0.5, 4, 8))),
				example("Inset rounded", roundedLarge().Shadow(inset(0, 4, 0.5, 10, 2))),
				example("Inset sharp", square().Shadow(inset(0, 0, 0.6, 0, 6))),
			),
			row(example("Drop + Inset", shape(8).Shadow(shadow(0, 8, Black.Opacity(0.25), 12, 0), inset(0, 2, 0.4, 4, 0)))),
		))
}

func newShadows(*Window, *Context[shadows]) shadows { return shadows{} }

var size = scene.Size{W: 1000, H: 800}

func main() { demo.Run("Shadow", size, newShadows) }
