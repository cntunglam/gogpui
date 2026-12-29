package main

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestScrollable(t *testing.T) {
	x := gpuitest.New(t, size, newScrollable)
	at := x.Bounds("content")
	p := scene.Point{X: 100, Y: at.Y + 50}
	x.Scroll(p, scene.Point{X: -30, Y: -1})
	if b := x.Bounds("content"); b.X != at.X-30 || b.Y != at.Y {
		t.Errorf("a swipe to the side moved it from %v to %v", at, b)
	}
	x.Scroll(p, scene.Point{Y: -40})
	if b := x.Bounds("content"); b.X != at.X-30 || b.Y != at.Y-40 {
		t.Errorf("a swipe up moved it from %v to %v", at, b)
	}
	x.Move(p)
	hovered := false
	for _, q := range x.Scene().Quads {
		c := Green.Opacity(0.2)
		hovered = hovered || q.Background.Color0 == [4]float32{0, c[1] * c[3], 0, c[3]}
	}
	if !hovered {
		t.Error("the area does not look hovered")
	}
}
