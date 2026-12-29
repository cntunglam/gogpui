// Command window_movable shows windows that can and cannot be moved.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/window_movable.rs.
package main

import (
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type exampleWindow struct{ label string }

func (v *exampleWindow) Render(w *Window, _ *Context[exampleWindow]) Element {
	return Div().Relative().FlexCol().Gap(12).Bg(RGB(0x2e2e2e)).SizeFull().JustifyCenter().ItemsCenter().P(32).TextLg().TextColor(White).
		Child(Text(v.label)).
		Child(Div().TextSm().TextColor(RGB(0xb0b0b0)).Child(Text("Try to drag the titlebar."))).
		Child(Div().ID("titlebar").Absolute().Top(0).Left(0).Right(0).H(52).WindowDrag())
}

func open(cx *App, o WindowOptions) error {
	const w, h = 420, 280
	screen := cx.Displays()[0].Visible
	for i := range 4 {
		transparent := i >= 2
		o.NotMovable = i%2 == 1
		o.Titlebar = Titlebar{}
		if transparent {
			o.Titlebar = Titlebar{Transparent: true, TrafficLights: scene.Point{X: 20, Y: 18}}
		}
		o.Title = fmt.Sprintf("movable: %v, transparent titlebar: %v", !o.NotMovable, transparent)
		o.Bounds = scene.Bounds{X: screen.X + 60 + float32(i%2)*(w+20), Y: screen.Y + 60 + float32(i/2)*(h+50), W: w, H: h}
		if _, err := cx.OpenWindow(o, func(*Window, *Context[exampleWindow]) exampleWindow { return exampleWindow{o.Title} }); err != nil {
			return err
		}
	}
	cx.OnWindowClosed(func(cx *App) {
		if len(cx.Windows()) == 0 {
			cx.Quit()
		}
	})
	return nil
}

func main() { demo.RunApp(open) }
