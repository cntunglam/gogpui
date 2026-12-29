package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestGridLayout(t *testing.T) {
	x := gpuitest.New(t, size, newPage)
	header, content, footer := x.Bounds("header"), x.Bounds("content"), x.Bounds("footer")
	if header.W != 500 || footer.W != 500 || footer.Y+footer.H != 500 {
		t.Errorf("header at %v, footer at %v", header, footer)
	}
	if ad := x.Bounds("ad"); ad.Y != content.Y || ad.X != content.X+content.W+4 {
		t.Errorf("content at %v, ad at %v", content, ad)
	}
	x.Resize(scene.Size{W: 399, H: 500}, 2)
	if content := x.Bounds("content"); content.W != 399 || content.H != 500-48-80-80-48-4*4 {
		t.Errorf("content of a narrow window at %v", content)
	}
}
