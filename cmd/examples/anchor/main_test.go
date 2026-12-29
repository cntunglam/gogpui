package main

import (
	"fmt"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestAnchors(t *testing.T) {
	x := gpuitest.New(t, size, newAnchors)
	for i, want := range [][2]float32{{0, 1}, {0.5, 1}, {1, 1}, {1, 0.5}, {}, {0, 0.5}, {0, 0}, {0.5, 0}, {1, 0}} {
		if i == middle {
			continue
		}
		name := fmt.Sprintf("button/%d", i)
		x.Hover(name)
		x.RunUntilParked()
		b, p := x.Bounds(name), x.Bounds("popover")
		corner := [][2]float32{{0, 0}, {0.5, 0}, {1, 0}, {0, 0.5}, {}, {1, 0.5}, {0, 1}, {0.5, 1}, {1, 1}}[i]
		dx, dy := p.X+corner[0]*p.W-b.X-want[0]*b.W, p.Y+corner[1]*p.H-b.Y-want[1]*b.H
		if max(dx, -dx, dy, -dy) > 0.5 {
			t.Errorf("%s: button at %v, popover at %v", buttons[i].label, b, p)
		}
	}
}
