// Command opacity shows a panel over text, which fades in after a click.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/opacity.rs.
package main

import (
	"embed"
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

//go:embed image
var files embed.FS

type panel struct {
	opacity   float32
	animating bool
}

func newPanel(_ *Window, cx *Context[panel]) panel {
	cx.SetAssets(files)
	return panel{opacity: 0.5}
}

func (p *panel) Render(w *Window, cx *Context[panel]) Element {
	if p.animating {
		if p.opacity += 0.005; p.opacity >= 1 {
			p.opacity, p.animating = 1, false
		} else {
			w.Refresh()
		}
	}
	emoji := Div().Flex()
	for i, s := range []string{"🎊", "✈️", "🎉", "🎈", "🎁", "🎂"} {
		emoji.Child(Div().ID("emoji", i).Child(Text(s)).Hover(func(s *StyleBuilder) { s.Opacity(0.5) }))
	}
	return Div().Flex().FlexRow().SizeFull().Bg(RGB(0xe0e0e0)).TextXl().
		Child(Div().Flex().SizeFull().JustifyCenter().ItemsCenter().Border(1).TextColor(Blue).
			Child(Text("This is background text."))).
		Child(Div().ID("panel").Absolute().Top(32).Left(32).Right(32).Bottom(32).Opacity(p.opacity).
			Flex().JustifyCenter().ItemsCenter().Bg(White).Border(3).BorderColor(Red).TextColor(Yellow).
			OnClick(Listener(cx, func(p *panel, _ ClickEvent, _ *Window, cx *Context[panel]) {
				p.opacity, p.animating = 0, true
				cx.Notify()
			})).
			Child(Div().FlexCol().Gap(8).JustifyCenter().ItemsCenter().Size(300).Bg(Blue).Border(3).BorderColor(Black).
				Shadow(BoxShadow{Offset: scene.Point{X: 10, Y: 10}, Color: Black.Opacity(0.5), Blur: 1, Spread: 5}).
				Child(Img("image/icon.png").Size(32)).
				Child(Text("Opacity Panel (Click to test)")).
				Child(Div().Flex().JustifyCenter().ItemsCenter().P(16).Bg(Black).TextColor(White).
					TextUnderline(TextLine{Color: Red, Thickness: 2, Wavy: true}).
					Child(Text(fmt.Sprintf("opacity: %.1f", p.opacity)))).
				Child(SVG("image/arrows.svg").TextColor(Black).Size(32)).
				Child(emoji)))
}

var size = scene.Size{W: 500, H: 500}

func main() { demo.Run("Opacity", size, newPanel) }
