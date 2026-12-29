package main

import (
	"math"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestTextWrapper(t *testing.T) {
	x := gpuitest.New(t, size, newTextWrapper)
	const line = 20 * 1.618034
	for id, want := range map[string]int{"ellipsis": 1, "ellipsis 2": 2, "cut": 1, "cut 3": 3, "no wrap": 1} {
		if got := int(math.Round(float64((x.Bounds(id).H - 2) / line))); got != want {
			t.Errorf("%s has %d lines, want %d", id, got, want)
		}
	}
	if h := x.Bounds("all").H; h < 4*line {
		t.Errorf("the whole text is %v high", h)
	}
}
