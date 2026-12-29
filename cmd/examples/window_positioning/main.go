// Command window_positioning places windows at the edges and in the middle of every display.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/window_positioning.rs.
package main

import (
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type label struct {
	text   string
	bounds scene.Bounds
	color  Color
}

func (l *label) Render(w *Window, _ *Context[label]) Element {
	line := func(name string, b scene.Bounds) Element {
		return Text(fmt.Sprintf("%s: %v, %v size: %v, %v", name, b.X, b.Y, b.W, b.H))
	}
	return Div().FlexCol().Bg(l.color).SizeFull().ItemsCenter().TextColor(White).Child(Text(l.text)).
		Child(Div().FlexCol().TextSm().ItemsCenter().Children(line("asked for", l.bounds), line("Window.Bounds", w.Bounds())))
}

// labels returns the windows for a display.
func labels(d Display) (all []label) {
	const w, h, margin = 350, 75, 150
	b := d.Bounds
	left, center, right := b.X+margin, b.X+(b.W-w)/2, b.X+b.W-w-margin
	top, middle, bottom := b.Y+margin, b.Y+(b.H-h)/2, b.Y+b.H-h-margin
	add := func(name string, x, y float32, c Color) {
		all = append(all, label{fmt.Sprintf("%s, %s", name, d.Name), scene.Bounds{X: x, Y: y, W: w, H: h}, c})
	}
	add("Top Left", left, top, Red)
	add("Top Right", right, top, Red)
	add("Bottom Left", left, bottom, Blue)
	add("Bottom Right", right, bottom, Blue)
	add("Top Center", center, top, Black)
	add("Left Center", left, middle, Black)
	add("Center", center, middle, Black)
	add("Right Center", right, middle, Black)
	add("Bottom Center", center, bottom, Black)
	return all
}

func open(cx *App, o WindowOptions) error {
	o.Kind, o.Background, o.NotMovable, o.ShowInactive = WindowPopup, WindowTransparent, true, true
	for _, d := range cx.Displays() {
		for _, l := range labels(d) {
			o.Bounds = l.bounds
			if _, err := cx.OpenWindow(o, func(*Window, *Context[label]) label { return l }); err != nil {
				return err
			}
		}
	}
	return nil
}

func main() { demo.RunApp(open) }
