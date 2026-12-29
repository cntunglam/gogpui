package main

import (
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestModes(t *testing.T) {
	x := gpuitest.New(t, size, newIcons)
	run := func() (builds int) {
		t.Helper()
		before := x.Root().builds
		for range 10 {
			x.Platform().Advance(10 * time.Millisecond)
			if !x.Platform().Pending() {
				t.Fatal("the icons stopped")
			}
			x.Step()
		}
		return x.Root().builds - before
	}
	if n := run(); n != 0 {
		t.Errorf("%d builds while icons move", n)
	}
	x.Click("mode")
	x.Step()
	if n := run(); n != 10 {
		t.Errorf("%d builds for 10 frames", n)
	}
}
