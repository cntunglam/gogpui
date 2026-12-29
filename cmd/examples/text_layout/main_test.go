package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestTextLayout(t *testing.T) {
	s := gpuitest.New(t, size, newTextLayout).Scene()
	if len(s.Underlines) != 6 {
		t.Fatalf("%d lines, want 3 under and 3 through text", len(s.Underlines))
	}
	for i := 0; i < 6; i += 3 {
		left, center, right := s.Underlines[i].Bounds, s.Underlines[i+1].Bounds, s.Underlines[i+2].Bounds
		if middle := center[0] + center[2]/2; left[0] != 32 || middle < 798 || middle > 802 || right[0]+right[2] != 1568 {
			t.Errorf("lines at %v, %v, %v", left, center, right)
		}
	}
}
