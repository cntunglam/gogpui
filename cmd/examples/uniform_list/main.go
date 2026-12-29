// Command uniform_list shows a list whose rows have the same height.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/uniform_list.rs.
package main

import (
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type uniformList struct{ clicked func(item int) }

func (u *uniformList) Render(*Window, *Context[uniformList]) Element {
	return Div().SizeFull().Bg(White).Child(
		UniformList("entries", 50, func(from, to int, w *Window, cx *App) []Element {
			var items []Element
			for i := from; i < to; i++ {
				item := i + 1
				items = append(items, Div().ID("item", i).Px(Px(8)).CursorPointer().
					OnClick(func(ClickEvent, *Window, *App) { u.clicked(item) }).
					Child(Text(fmt.Sprintf("Item %d", item))))
			}
			return items
		}).HFull())
}

func newUniformList(*Window, *Context[uniformList]) uniformList {
	return uniformList{func(item int) { fmt.Printf("clicked Item %d\n", item) }}
}

var size = scene.Size{W: 300, H: 300}

func main() { demo.Run("Uniform list", size, newUniformList) }
