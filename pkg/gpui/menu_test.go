package gpui_test

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestShowContextMenu(t *testing.T) {
	x := show(t, func() Element { return Div() })
	w, chosen := x.Window(), ""
	item := func(label string) MenuItem {
		return MenuItem{Label: label, OnSelect: func(*Window, *App) { chosen += label }}
	}
	at := scene.Point{X: 3, Y: 4}
	w.ShowContextMenu(at)
	if items, _ := x.Platform().ContextMenu(); items != nil {
		t.Errorf("a menu without items shows %v", items)
	}
	w.ShowContextMenu(at, item("a"), MenuItem{}, item("b"), MenuItem{Label: "c", Disabled: true}, MenuItem{Label: "d"})
	w.ShowContextMenu(at, item("other"))
	items, place := x.Platform().ContextMenu()
	if len(items) != 5 || items[0].Label != "a" || items[1].Label != "" || !items[3].Disabled || place != at {
		t.Errorf("the menu %v at %v", items, place)
	}
	x.Platform().CloseContextMenu(-1)
	if chosen != "" {
		t.Errorf("closing the menu chooses %q", chosen)
	}
	w.ShowContextMenu(at, item("a"), item("b"))
	x.ChooseMenuItem("b")
	w.ShowContextMenu(at, MenuItem{Label: "d"})
	x.ChooseMenuItem("d")
	reused := []MenuItem{item("x"), item("y")}
	w.ShowContextMenu(at, reused...)
	reused[0], reused[1] = reused[1], reused[0]
	x.ChooseMenuItem("x")
	if chosen != "bx" {
		t.Errorf("chosen: %q", chosen)
	}
}

func TestPressThatOpensAMenu(t *testing.T) {
	active, clicks := false, 0
	var hovered []bool
	x := show(t, func() Element {
		active = false
		return Div().ID("button").Size(50).Active(func(*StyleBuilder) { active = true }).
			OnHover(func(on bool, _ *Window, _ *App) { hovered = append(hovered, on) }).
			OnMouseDown(0, func(e MouseEvent, w *Window, _ *App) { w.ShowContextMenu(e.Position, MenuItem{Label: "a"}) }).
			OnClick(func(ClickEvent, *Window, *App) { clicks++ })
	})
	x.Down(scene.Point{X: 5, Y: 5}) // the menu takes the release
	x.RunUntilParked()
	if !active {
		t.Error("the pressed element does not look active")
	}
	x.Platform().CloseContextMenu(-1)
	x.RunUntilParked()
	if active || clicks != 0 {
		t.Errorf("after the menu: active %v, %d clicks", active, clicks)
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseExit, Position: scene.Point{X: -5, Y: -5}})
	if len(hovered) == 0 || hovered[len(hovered)-1] {
		t.Errorf("hover reports %v", hovered)
	}
}

func TestOpensContextMenu(t *testing.T) {
	for want, events := range map[bool][]MouseEvent{
		true:  {{Kind: MouseDown, Button: 1}, {Kind: MouseDown, Modifiers: ModControl}},
		false: {{Kind: MouseDown}, {Kind: platform.MouseUp, Button: 1}, {Kind: MouseDown, Button: 2}, {Kind: MouseDown, Modifiers: ModCommand}},
	} {
		for _, e := range events {
			if e.OpensContextMenu() != want {
				t.Errorf("%+v opens a menu: %v", e, !want)
			}
		}
	}
}

// menuPlatform keeps the function that a menu calls when it closes.
type menuPlatform struct {
	*platform.TestPlatform
	closed func(chosen int)
}

type menuWindow struct {
	platform.PlatformWindow
	p *menuPlatform
}

func (p *menuPlatform) OpenWindow(o platform.WindowOptions, h platform.WindowHandler) (platform.PlatformWindow, error) {
	w, err := p.TestPlatform.OpenWindow(o, h)
	return menuWindow{w, p}, err
}

func (w menuWindow) ShowContextMenu(_ []platform.MenuItem, _ scene.Point, closed func(int)) bool {
	w.p.closed = closed
	return true
}

func TestWindowClosesBeforeItsMenu(t *testing.T) {
	p := &menuPlatform{TestPlatform: platform.NewTestPlatform()}
	err := NewApp(p).Run(func(cx *App) {
		w, err := cx.OpenWindow(WindowOptions{Size: scene.Size{W: 100, H: 100}}, func(*Window, *Context[screen]) screen {
			return screen{func(*Window, *Context[screen]) Element { return Div() }}
		})
		if err != nil {
			t.Error(err)
			return
		}
		w.ShowContextMenu(scene.Point{}, MenuItem{Label: "a", OnSelect: func(*Window, *App) { t.Error("an item of a closed window runs") }})
		w.Close()
		p.closed(0)
	})
	if err != nil {
		t.Error(err)
	}
}
