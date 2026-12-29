package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestPattern(t *testing.T) {
	s := gpuitest.New(t, size, newPattern).Scene()
	slashes, gradients := 0, 0
	for _, q := range s.Quads {
		switch q.Background.Kind {
		case scene.BackgroundSlash:
			slashes++
		case scene.BackgroundLinearGradient:
			gradients++
		}
	}
	if slashes != 8 || gradients != 1 {
		t.Errorf("%d patterns and %d gradients, want 8 and 1", slashes, gradients)
	}
}
