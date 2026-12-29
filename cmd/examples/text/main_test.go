package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestTypography(t *testing.T) {
	x := gpuitest.New(t, size, newTypography)
	if b := x.Bounds("page", "characters"); b.H != 8*62+7*8+32 {
		t.Errorf("%d characters at %v", len(characters), b)
	}
	for range families {
		x.Click("family")
		if n := len(x.Scene().MonochromeSprites); n < 100 {
			t.Errorf("%d letters in %q", n, families[x.Root().family])
		}
	}
	if x.Root().family != 0 {
		t.Error("the fonts do not start again")
	}
	x.Scroll(scene.Point{X: 100, Y: 400}, scene.Point{Y: -1e6})
	x.RunUntilParked()
	if b := x.Bounds("page", "characters"); b.Y > -500 {
		t.Errorf("after scrolling to the end the characters are at %v", b)
	}
}
