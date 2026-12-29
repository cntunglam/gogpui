package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestIcons(t *testing.T) {
	got := gpuitest.New(t, size, newIcons).Scene().MonochromeSprites
	if len(got) != 3 {
		t.Fatalf("%d icons", len(got))
	}
	for i, s := range got {
		var want [4]float32
		want[i], want[3] = 1, 1
		if s.Color != want || s.AtlasBounds != got[0].AtlasBounds {
			t.Errorf("icon %d: color %v, bitmap at %v", i, s.Color, s.AtlasBounds)
		}
	}
}
