// Command tree shows boxes inside each other, 50 levels deep unless
// GOGPUI_TREE_DEPTH says otherwise.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/tree.rs.
package main

import (
	"os"
	"strconv"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type tree struct{ depth int }

var colors = []Color{Red, Blue, Green, Yellow}

func (t *tree) Render(*Window, *Context[tree]) Element {
	box := Div()
	for i := range t.depth + 1 {
		box = Div().ID("level", t.depth-i).P(Px(2)).Bg(colors[i%len(colors)]).Child(box)
	}
	return box.SizeFull()
}

func newTree(*Window, *Context[tree]) tree {
	if n, err := strconv.Atoi(os.Getenv("GOGPUI_TREE_DEPTH")); err == nil && n >= 0 {
		return tree{n}
	}
	return tree{50}
}

var size = scene.Size{W: 300, H: 300}

func main() { demo.Run("Tree", size, newTree) }
