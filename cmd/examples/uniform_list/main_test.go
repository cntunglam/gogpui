package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestUniformList(t *testing.T) {
	x := gpuitest.New(t, size, newUniformList)
	clicked := 0
	x.Root().clicked = func(item int) { clicked = item }
	x.Scroll(scene.Point{X: 50, Y: 50}, scene.Point{Y: -1e6})
	last := x.Bounds("item/49")
	if last.Y+last.H != size.H || last.W != size.W {
		t.Errorf("the last item is at %v", last)
	}
	if x.Click("item/49"); clicked != 50 {
		t.Errorf("clicked item %d", clicked)
	}
}
