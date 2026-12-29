package main

import (
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func center(b scene.Bounds) scene.Point { return scene.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }

func TestDrop(t *testing.T) {
	x := gpuitest.New(t, size, newBoard)
	from, to := center(x.Bounds("item/1")), center(x.Bounds("drop-target"))
	x.Move(from)
	x.Down(from)
	x.Drag(to)
	if got := x.Root().dropped; got != nil {
		t.Errorf("dropped %v too early", got)
	}
	x.Up(to)
	if got := x.Root().dropped; got == nil || got.number != 1 || got.color != Red {
		t.Errorf("dropped %v", got)
	}
	files := []string{"/tmp/a.txt", "/tmp/b.txt"}
	x.Send(platform.FileDropEvent{Kind: platform.FileEnter, Position: to, Paths: files})
	x.Send(platform.FileDropEvent{Kind: platform.FileDrop, Position: to})
	if got := x.Root().files; !slices.Equal(got, files) {
		t.Errorf("dropped files %v", got)
	}
}
