// Command svg_animation shows a hundred turning arrows and a hundred pulsing rings. A
// click on the button switches between moving the icons in the last picture and
// building the view for each frame, and the header counts how often it was built.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/svg_animation.rs.
package main

import (
	"embed"
	"flag"
	"fmt"
	"time"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

//go:embed image
var files embed.FS

var ring = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><circle cx="8" cy="8" r="5" fill="none" stroke="black" stroke-width="1.5"/></svg>`)

const count = 100

var (
	rebuild = flag.Bool("rebuild", false, "build the view for each frame")
	maxFPS  = flag.Float64("max-fps", 0, "the most frames per second")
)

type icons struct {
	rebuild bool
	builds  int
}

func newIcons(_ *Window, cx *Context[icons]) icons {
	cx.SetAssets(files)
	return icons{rebuild: *rebuild}
}

func turn(p float32) Transformation { return Transform().Rotate(360 * p) }

func pulse(p float32) Transformation {
	s := 1 + 0.5*EaseOutQuint(p)
	return Transform().Scale(s, s).Opacity(0.6 * (1 - p))
}

func (v *icons) moving(name string, i int, d time.Duration, icon *SVGElement, pose func(float32) Transformation) Element {
	id, a := ElementID{Name: name, Index: i}, Animation{Duration: d, Repeat: true, MaxFPS: float32(*maxFPS)}
	if !v.rebuild {
		return icon.TimedTransformation(id, a, pose)
	}
	return WithAnimation(id, a, icon, func(s *SVGElement, p float32) *SVGElement { return s.Transform(pose(p)) })
}

func (v *icons) Render(_ *Window, cx *Context[icons]) Element {
	v.builds++
	mode := "move the icons (TimedTransformation)"
	if v.rebuild {
		mode = "build the view (WithAnimation)"
	}
	row := func() *DivElement { return Div().Flex().FlexRow().Wrap().Gap(8) }
	arrows, rings := row(), row()
	for i := range count {
		arrows.Child(v.moving("arrow", i, 2*time.Second, SVG("image/arrow_circle.svg").Size(24).TextColor(RGB(0x3b82f6)), turn))
		rings.Child(Div().Relative().Size(24).Flex().ItemsCenter().JustifyCenter().
			Child(Div().Absolute().Top(9).Left(9).Size(6).RoundedFull().Bg(RGB(0x16a34a))).
			Child(v.moving("ring", i, 1750*time.Millisecond, SVGBytes(ring).Size(16).TextColor(RGB(0x16a34a)), pulse)))
	}
	return Div().FlexCol().SizeFull().Bg(White).TextColor(Black).P(16).Gap(12).
		Child(Div().Flex().FlexRow().ItemsCenter().Gap(16).
			Child(Div().ID("mode").Px(12).Py(4).Rounded(6).Bg(RGB(0xe5e7eb)).CursorPointer().
				Child(Text("Mode: "+mode)).
				OnClick(Listener(cx, func(v *icons, _ ClickEvent, _ *Window, cx *Context[icons]) {
					v.rebuild = !v.rebuild
					cx.Notify()
				}))).
			Child(Text(fmt.Sprintf("Builds: %d", v.builds)))).
		Children(arrows, rings)
}

var size = scene.Size{W: 720, H: 480}

func main() { demo.Run("SVG Animation", size, newIcons) }
