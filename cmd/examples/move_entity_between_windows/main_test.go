package main

import (
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestMoves(t *testing.T) {
	p := platform.NewTestPlatform()
	app := NewApp(p)
	app.UseBundledFonts()
	var guest Entity[traveler]
	if err := app.Run(func(cx *App) {
		guest = NewEntity(cx, func(*Context[traveler]) traveler { return traveler{} })
		if err := show(cx, guest); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	p.Step()
	first := app.Windows()[0]
	p.Advance(time.Second)
	p.Step()
	b, err := first.FindElement(ElementID{Name: "move"})
	if err != nil {
		t.Fatal(err)
	}
	at := scene.Point{X: b.X + 5, Y: b.Y + 5}
	p.Send(platform.MouseEvent{Kind: platform.MouseMove, Position: at})
	p.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: at, ClickCount: 1})
	p.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: at, ClickCount: 1})
	p.Step()
	if w := app.Windows(); len(w) != 1 || w[0] == first {
		t.Fatalf("%d windows after a move", len(w))
	}
	p.Advance(time.Second)
	p.Step()
	if got := *guest.Read(app); got != (traveler{ticks: 2, moves: 1}) {
		t.Errorf("the entity has %+v", got)
	}
}
