package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestGradient(t *testing.T) {
	x := gpuitest.New(t, size, newViewer)
	for _, space := range []uint32{0, 1} {
		s := x.Scene()
		gradients := 0
		for _, q := range s.Quads {
			if q.Background.Kind == scene.BackgroundLinearGradient {
				gradients++
				if q.Background.ColorSpace != space {
					t.Errorf("color space %d, want %d", q.Background.ColorSpace, space)
				}
			}
		}
		if gradients != 12 || len(s.Paths) == 0 {
			t.Errorf("%d boxes and %d tiles of the path", gradients, len(s.Paths))
		}
		for _, p := range s.Paths {
			// 80% of 768 points, and 50 points high.
			if p.FillBounds[2] < 1228 || p.FillBounds[2] > 1230 || p.FillBounds[3] != 100 || p.Background.ColorSpace != space {
				t.Errorf("the path fills %v in color space %d", p.FillBounds, p.Background.ColorSpace)
			}
		}
		x.Click("method")
	}
}
