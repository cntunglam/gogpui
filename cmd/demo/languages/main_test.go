package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestLanguages(t *testing.T) {
	s := gpuitest.New(t, size, newLanguages).Scene()
	if len(s.MonochromeSprites) < 200 || len(s.Underlines) != 2 {
		t.Errorf("%d glyphs, %d lines", len(s.MonochromeSprites), len(s.Underlines))
	}
}
