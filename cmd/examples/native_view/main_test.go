//go:build darwin

package main

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestNativeView(t *testing.T) {
	const field = 5
	p := platform.NewTestPlatform()
	if err := NewApp(p).Run(func(cx *App) {
		if err := open(cx, WindowOptions{}, field); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	p.Send(platform.FocusEvent{Focused: true})
	p.Step()
	place, _, shown := p.NativePlace(field)
	if !shown {
		t.Fatal("the field is not shown")
	}
	for i, want := range []uintptr{field, 0, 0, field} {
		if p.Send(platform.KeyEvent{Key: "tab", Down: true}); p.FocusedNative() != want {
			t.Errorf("after %d tabs the keyboard is at %d", i+1, p.FocusedNative())
		}
		p.Step()
	}
	press := func(x, y float32) {
		for _, kind := range []platform.MouseKind{platform.MouseMove, platform.MouseDown, platform.MouseUp} {
			p.Send(platform.MouseEvent{Kind: kind, Position: scene.Point{X: x, Y: y}, ClickCount: 1})
		}
		p.Step()
	}
	scale := float32(2)
	left, right, y := place.Bounds[0]/scale+5, (place.Bounds[0]+place.Bounds[2])/scale-40, place.Bounds[1]/scale+10
	clicks := func() int { _, n := p.NativeInput(field); return n }
	press(right, y)
	press(60, 255) // the button that covers the field
	press(right, y)
	press(left, y)
	if clicks() != 2 {
		t.Errorf("the field got %d clicks", clicks())
	}
}
