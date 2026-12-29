package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestShadow(t *testing.T) {
	x := gpuitest.New(t, size, newShadows)
	top := len(x.Scene().Shadows)
	b := x.Bounds("shadow-example")
	x.Scroll(scene.Point{X: b.W / 2, Y: b.H / 2}, scene.Point{Y: -100_000})
	inset := 0
	for _, s := range x.Scene().Shadows {
		inset += int(s.Inset)
	}
	if top < 20 || inset != 6 {
		t.Errorf("%d shadows at the top, %d inset ones at the bottom", top, inset)
	}
}
