package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestDataTable(t *testing.T) {
	x := gpuitest.New(t, size, newDataTable)
	x.Step()
	if r := x.Root(); r.from != 0 || r.to < 30 {
		t.Errorf("the rows from %d to %d are in view", r.from, r.to)
	}
	list := x.Bounds("items")
	x.Scroll(scene.Point{X: 100, Y: 500}, scene.Point{Y: -10})
	x.Step()
	bar := list.X + list.W - 5
	x.Down(scene.Point{X: bar, Y: list.Y + 8}) // the handle of the scroll bar
	x.Drag(scene.Point{X: bar, Y: 2000})
	x.Step()
	x.Up(scene.Point{X: bar, Y: 2000})
	if r := x.Root(); r.to != total {
		t.Errorf("at the end, the rows from %d to %d are in view", r.from, r.to)
	}
	if last := x.Bounds("quote/9999"); last.Y+last.H != list.Y+list.H {
		t.Errorf("the last row is at %v in %v", last, list)
	}
}
