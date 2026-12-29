package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestHelloWorld(t *testing.T) {
	s := gpuitest.New(t, size, newHelloWorld).Scene()
	dashed := 0
	for _, q := range s.Quads {
		dashed += int(q.BorderStyle)
	}
	if glyphs := len("Hello,World!"); dashed != 6 || len(s.MonochromeSprites) != glyphs || len(s.Shadows) != 2 {
		t.Errorf("%d dashed boxes, %d glyphs, %d shadows", dashed, len(s.MonochromeSprites), len(s.Shadows))
	}
}
