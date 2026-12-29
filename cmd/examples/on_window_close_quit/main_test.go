package main

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestQuitsAfterTheLastWindow(t *testing.T) {
	p := platform.NewTestPlatform()
	if err := NewApp(p).Run(func(cx *App) {
		if err := open(cx, WindowOptions{}); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	p.Step()
	p.Send(platform.KeyEvent{Key: "w", Down: true, Modifiers: platform.ModCommand})
	if p.Quits() != 0 {
		t.Error("quit with a window open")
	}
	p.RequestClose()
	if p.Quits() != 1 {
		t.Errorf("quit %d times after the last window", p.Quits())
	}
}
