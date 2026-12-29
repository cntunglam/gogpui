package platform

import (
	"math"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestPlaceWindow(t *testing.T) {
	screen := func(id DisplayID, x, y, w, h float32) Display {
		return Display{ID: id, Bounds: scene.Bounds{X: x, Y: y, W: w, H: h}, Visible: scene.Bounds{X: x, Y: y + 25, W: w, H: h - 25}}
	}
	first, left := screen(1, 0, 0, 1000, 825), screen(2, -2000, -100, 2000, 1025)
	size, nan, inf := scene.Size{W: 400, H: 300}, float32(math.NaN()), float32(math.Inf(1))
	for name, c := range map[string]struct {
		o        WindowOptions
		displays []Display
		want     scene.Bounds
	}{
		"centered":                    {WindowOptions{Size: size}, []Display{first, left}, scene.Bounds{X: 300, Y: 275, W: 400, H: 300}},
		"on the second display":       {WindowOptions{Size: size, Display: 2}, []Display{first, left}, scene.Bounds{X: -1200, Y: 275, W: 400, H: 300}},
		"on a display that is gone":   {WindowOptions{Size: size, Display: 2}, []Display{first}, scene.Bounds{X: 300, Y: 275, W: 400, H: 300}},
		"in a place":                  {WindowOptions{Bounds: scene.Bounds{X: -1500, Y: 100, W: 400, H: 300}}, []Display{first, left}, scene.Bounds{X: -1500, Y: 100, W: 400, H: 300}},
		"in a place that is gone":     {WindowOptions{Bounds: scene.Bounds{X: -1500, Y: 100, W: 400, H: 300}}, []Display{first}, scene.Bounds{X: 300, Y: 275, W: 400, H: 300}},
		"partly beside the display":   {WindowOptions{Bounds: scene.Bounds{X: 900, Y: 700, W: 400, H: 300}}, []Display{first}, scene.Bounds{X: 900, Y: 700, W: 400, H: 300}},
		"almost out of reach":         {WindowOptions{Bounds: scene.Bounds{X: 980, Y: 100, W: 400, H: 300}}, []Display{first}, scene.Bounds{X: 300, Y: 275, W: 400, H: 300}},
		"smaller than the minimum":    {WindowOptions{Size: size, MinSize: scene.Size{W: 500, H: 100}}, []Display{first}, scene.Bounds{X: 250, Y: 275, W: 500, H: 300}},
		"larger than the display":     {WindowOptions{Size: scene.Size{W: 3000, H: 2000}}, []Display{first}, scene.Bounds{Y: 25, W: 3000, H: 2000}},
		"in the middle of two points": {WindowOptions{Size: scene.Size{W: 401, H: 301}}, []Display{first}, scene.Bounds{X: 300, Y: 275, W: 401, H: 301}},
		"no numbers":                  {WindowOptions{Size: scene.Size{W: nan, H: 300}, Bounds: scene.Bounds{X: 5, W: inf, H: inf}, MinSize: scene.Size{W: 400, H: inf}}, []Display{first}, scene.Bounds{X: 300, Y: 275, W: 400, H: 300}},
		"no position":                 {WindowOptions{Bounds: scene.Bounds{X: nan, Y: 100, W: 400, H: 300}}, []Display{first}, scene.Bounds{Y: 100, W: 400, H: 300}},
		"without a display":           {WindowOptions{Size: size}, nil, scene.Bounds{W: 400, H: 300}},
	} {
		if got := c.o.Place(c.displays); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
