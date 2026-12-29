package main

import (
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestMovableWindows(t *testing.T) {
	p := platform.NewTestPlatform()
	err := NewApp(p).Run(func(cx *App) {
		if err := open(cx, WindowOptions{}); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	p.Step()
	for _, want := range [][]string{nil, {"move"}, nil, {"move"}} { // the newest first
		p.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: scene.Point{X: 200, Y: 10}, ClickCount: 1})
		if got := p.WindowCalls(); !slices.Equal(got, want) {
			t.Errorf("a press on the titlebar: %q, want %q", got, want)
		}
		p.RequestClose()
	}
	if p.Quits() != 1 {
		t.Errorf("quit %d times", p.Quits())
	}
}
