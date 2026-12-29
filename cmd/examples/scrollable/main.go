// Command scrollable nests an area that scrolls sideways in one that scrolls
// down.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/scrollable.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type scrollable struct{}

func (*scrollable) Render(*Window, *Context[scrollable]) Element {
	return Div().SizeFull().ID("vertical").P(16).OverflowScroll().Bg(White).
		Child(Text("Example for test 2 way scroll in nested layout")).
		Child(Div().H(5000).Border(1).BorderColor(Blue).Bg(Blue.Opacity(0.05)).P(16).
			Child(Div().Mb(20).WFull().ID("horizontal").OverflowScroll().
				Child(Div().ID("content").W(2000).H(150).Bg(Green.Opacity(0.1)).
					Hover(func(s *StyleBuilder) { s.Bg(Green.Opacity(0.2)) }).
					Border(1).BorderColor(Green).P(16).
					Child(Text("Scroll Horizontal")))).
			Child(Text("Scroll Vertical")))
}

func newScrollable(*Window, *Context[scrollable]) scrollable { return scrollable{} }

var size = scene.Size{W: 500, H: 500}

func main() { demo.Run("Scrollable", size, newScrollable) }
