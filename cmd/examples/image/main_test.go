package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestPictures(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 1100, H: 1100}, newShowcase)
	x.RunUntilParked()
	if n := len(x.Scene().PolychromeSprites); n < 6 {
		t.Errorf("%d pictures", n)
	}
	if b := x.Bounds("main", "limited"); b.W != 800 || b.H != 400 {
		t.Errorf("the large picture is at %v", b)
	}
	x.Resize(scene.Size{W: 442, H: 1100}, 2)
	x.RunUntilParked()
	if b := x.Bounds("main", "limited"); b.W != 400 || b.H != 200 {
		t.Errorf("in a narrow window the large picture is at %v", b)
	}
}
