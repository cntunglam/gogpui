package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestPainting(t *testing.T) {
	x := gpuitest.New(t, size, newViewer)
	before := len(x.Scene().Paths)
	if before < 16 {
		t.Fatalf("%d paths", before)
	}
	x.Down(scene.Point{X: 100, Y: 500})
	x.Move(scene.Point{X: 200, Y: 520})
	x.Move(scene.Point{X: 300, Y: 500})
	x.Up(scene.Point{X: 300, Y: 500})
	x.Move(scene.Point{X: 400, Y: 500})
	if lines := x.Root().lines; len(lines) != 1 || len(lines[0]) != 3 {
		t.Errorf("lines %v", lines)
	}
	if n := len(x.Scene().Paths); n <= before {
		t.Errorf("%d paths after drawing", n)
	}
	for name, want := range map[string]int{"scribble": 30, "grid": 163, "clear": 0} {
		x.Click(name)
		if n := len(x.Root().lines); n != want {
			t.Errorf("%s: %d lines, want %d", name, n, want)
		}
	}
	x.Click("dashed")
	if !x.Root().dashed {
		t.Error("the lines are not dashed")
	}
}
