package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestOpacity(t *testing.T) {
	x := gpuitest.New(t, size, newPanel)
	x.RunUntilParked()
	opacity := func() float32 {
		s := x.Scene()
		if len(s.PolychromeSprites) == 0 || s.PolychromeSprites[0].Texture == 0 {
			t.Fatal("no picture")
		}
		return s.PolychromeSprites[0].Opacity
	}
	if got := opacity(); got != 0.5 {
		t.Errorf("opacity %v at first", got)
	}
	x.Click("panel")
	x.Step()
	if got := opacity(); got > 0.02 {
		t.Errorf("opacity %v after a click", got)
	}
	x.RunUntilParked()
	if got := opacity(); got != 1 || x.Root().animating {
		t.Errorf("opacity %v at the end", got)
	}
}
