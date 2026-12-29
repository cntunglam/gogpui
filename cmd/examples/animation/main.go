// Command animation shows an arrow that turns back and forth, and a ball that rolls
// to its next place after a click.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/animation.rs.
package main

import (
	"embed"
	"time"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

//go:embed image
var files embed.FS

type example struct{ clicks int }

func newExample(_ *Window, cx *Context[example]) example {
	cx.SetAssets(files)
	return example{}
}

// place returns where the ball is after some clicks.
func place(clicks int) float32 { return float32(max(clicks, 0)%3) * 98 }

func (e *example) ball(cx *Context[example]) Element {
	from, to := place(e.clicks-1), place(e.clicks)
	roll := Animation{Duration: 600 * time.Millisecond, Easing: EaseOutQuint}
	return Div().ID("track").Relative().W(240).H(48).P(8).Rounded(6).Bg(Black.Opacity(0.06)).CursorPointer().
		OnClick(Listener(cx, func(e *example, _ ClickEvent, _ *Window, cx *Context[example]) {
			e.clicks++
			cx.Notify()
		})).
		Child(WithAnimation(ElementID{Name: "roll", Index: e.clicks}, roll,
			Div().ID("ball").Absolute().Top(12).Size(24).RoundedFull().Bg(RGB(0x3b82f6)),
			func(d *DivElement, p float32) *DivElement { return d.Left(Px(8 + from + (to-from)*p)) }))
}

func (e *example) Render(_ *Window, cx *Context[example]) Element {
	turn := Animation{Duration: 2 * time.Second, Repeat: true, Easing: Bounce(EaseInOut)}
	return Div().FlexCol().SizeFull().Bg(White).TextColor(Black).
		Child(Div().FlexCol().Flex1().WFull().JustifyCenter().ItemsCenter().TextXl().Gap(16).
			Child(Text("Hello Animation")).
			Child(e.ball(cx)).
			Child(WithAnimation(ElementID{Name: "arrow"}, turn, SVG("image/arrow_circle.svg").Size(80).TextColor(Black),
				func(s *SVGElement, p float32) *SVGElement { return s.Rotate(360 * p) }))).
		Child(Div().Flex().H(64).WFull().P(8).JustifyCenter().ItemsCenter().
			BorderT(1).BorderColor(Black.Opacity(0.1)).Bg(Black.Opacity(0.05)).Child(Text("Other Panel")))
}

var size = scene.Size{W: 300, H: 300}

func main() { demo.Run("Animation", size, newExample) }
