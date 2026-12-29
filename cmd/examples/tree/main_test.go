package main

import (
	"fmt"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestTree(t *testing.T) {
	x := gpuitest.New(t, size, newTree)
	if n := len(x.Scene().Quads); n != 51 {
		t.Errorf("%d boxes are drawn", n)
	}
	for i := range 51 {
		want := scene.Bounds{X: float32(2 * i), Y: float32(2 * i), W: size.W - float32(4*i), H: float32(4 * (51 - i))}
		if i == 0 {
			want.H = size.H
		}
		if b := x.Bounds(fmt.Sprint("level/", i)); b != want {
			t.Fatalf("level %d is at %v, want %v", i, b, want)
		}
	}
	x.Update(func(v *tree, cx *gpui.Context[tree]) { v.depth = 1000; cx.Notify() })
	x.Step()
	if b := x.Bounds("level/1"); b.H != 4*1000 {
		t.Errorf("999 levels are %v high", b.H)
	}
}
