package gpui_test

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type sharedCounter struct{ n int }

func (c *sharedCounter) Render(_ *Window, cx *Context[sharedCounter]) Element {
	return Div().ID("count").Size(100).Bg(Red).
		OnClick(Listener(cx, func(c *sharedCounter, _ ClickEvent, _ *Window, cx *Context[sharedCounter]) { c.n++; cx.Notify() })).
		Child(Text(fmt.Sprint("clicks: ", c.n)))
}

// sharedWindow shows a counter that other windows show too.
type sharedWindow struct {
	counter Entity[sharedCounter]
	closing func(*Window)
}

func (v *sharedWindow) Render(w *Window, _ *Context[sharedWindow]) Element {
	return Div().SizeFull().Child(ViewOf(v.counter)).Child(Div().ID("close").Size(20).OnClick(func(_ ClickEvent, w *Window, _ *App) { w.Close() }))
}

func TestOneEntityInTwoWindows(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 200, H: 200}, func(_ *Window, cx *Context[sharedWindow]) sharedWindow {
		return sharedWindow{counter: NewEntity(cx.App, func(*Context[sharedCounter]) sharedCounter { return sharedCounter{} })}
	})
	p := x.Platform()
	p.SetDisplays(p.Displays()[0], Display{ID: 2, Bounds: scene.Bounds{X: 1440, W: 1000, H: 800}, Visible: scene.Bounds{X: 1440, W: 1000, H: 800}, Scale: 1})
	shared := x.Root().counter
	other, err := x.App().OpenWindow(WindowOptions{Size: scene.Size{W: 200, H: 200}, Display: 2}, func(*Window, *Context[sharedWindow]) sharedWindow {
		return sharedWindow{counter: shared}
	})
	if err != nil {
		t.Fatal(err)
	}
	x.RunUntilParked()
	first := x.Window()
	if first.ScaleFactor() != 2 || other.ScaleFactor() != 1 {
		t.Fatalf("scales %v and %v", first.ScaleFactor(), other.ScaleFactor())
	}
	if b := other.Bounds(); b != bounds(1840, 300, 200, 200) {
		t.Errorf("the other window is at %v", b)
	}
	widths := func() (w [2]float32) {
		for i, win := range []*Window{first, other} {
			s := p.SceneOf(win.Platform())
			if len(s.Quads) == 0 || len(s.MonochromeSprites) == 0 {
				t.Fatalf("window %d shows nothing", i)
			}
			w[i] = s.Quads[0].Bounds[2]
		}
		return w
	}
	if w := widths(); w != [2]float32{200, 100} {
		t.Errorf("the boxes are %v pixels wide", w)
	}
	letters := func(w *Window) []scene.MonochromeSprite {
		return slices.Clone(p.SceneOf(w.Platform()).MonochromeSprites)
	}
	a, b := letters(first), letters(other)
	x.Click("count") // in the other window, which is the newest
	x.RunUntilParked()
	if shared.Read(x.App()).n != 1 || slices.Equal(a, letters(first)) || slices.Equal(b, letters(other)) {
		t.Errorf("after click %d a window shows the old number", shared.Read(x.App()).n)
	}
	other.Close()
	x.RunUntilParked()
	x.Click("count")
	if x.RunUntilParked(); shared.Read(x.App()).n != 2 || len(letters(first)) == 0 {
		t.Error("the first window does not work without the other one")
	}
}

func TestWindowClosesItself(t *testing.T) {
	closed, asked, allow := 0, 0, false
	x := gpuitest.New(t, scene.Size{W: 200, H: 200}, func(w *Window, cx *Context[sharedWindow]) sharedWindow {
		w.OnShouldClose(func(*Window, *App) bool { asked++; return allow })
		return sharedWindow{counter: NewEntity(cx.App, func(*Context[sharedCounter]) sharedCounter { return sharedCounter{} })}
	})
	x.App().OnWindowClosed(func(*App) { closed++ })
	x.Platform().RequestClose()
	if closed != 0 || asked != 1 {
		t.Errorf("closed %d times after %d questions", closed, asked)
	}
	allow = true
	x.Platform().RequestClose()
	if closed != 1 || asked != 2 || x.Platform().Quits() != 0 {
		t.Errorf("closed %d times after %d questions, quit %d times", closed, asked, x.Platform().Quits())
	}

	y := gpuitest.New(t, scene.Size{W: 200, H: 200}, func(w *Window, cx *Context[sharedWindow]) sharedWindow {
		w.OnShouldClose(func(*Window, *App) bool { t.Error("Close asks"); return false })
		return sharedWindow{counter: NewEntity(cx.App, func(*Context[sharedCounter]) sharedCounter { return sharedCounter{} })}
	})
	w := y.Window()
	y.Click("close")
	if len(y.App().Windows()) != 0 {
		t.Error("the window is still open")
	}
	for _, f := range []func(){w.Minimize, w.Zoom, w.ToggleFullscreen, w.Activate, w.StartMove, func() { w.SetTitle("a") }} {
		f()
	}
	if w.Bounds() != (scene.Bounds{}) || w.IsFullscreen() {
		t.Error("a closed window has a place")
	}
}

func TestReopen(t *testing.T) {
	x := show(t, func() Element { return Div() })
	opened := 0
	x.App().OnReopen(func(*App) { opened++ })
	x.Platform().Reopen()
	x.Window().Close()
	x.Platform().Reopen()
	if opened != 1 {
		t.Errorf("reopened %d times", opened)
	}
	x.App().Hide()
	x.App().Activate()
	if got := x.Platform().AppCalls(); !slices.Equal(got, []string{"hide", "activate"}) {
		t.Errorf("calls %v", got)
	}
}

func TestWindowDrag(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Child(Div().W(300).H(40).Flex().WindowDrag().OnClick(got.click("bar")).
			Child(Div().ID("label").Size(40)).
			Child(Div().Size(40).OnClick(got.click("button"))).
			Child(Div().Size(40).OnMouseDown(0, func(_ MouseEvent, w *Window, _ *App) { w.PreventDefault() })))
	})
	calls := func(what string, want ...string) {
		t.Helper()
		all := x.Platform().WindowCalls()
		if !slices.Equal(all, want) {
			t.Errorf("%s: %q, want %q", what, all, want)
		}
	}
	x.Down(pt(60, 5))
	x.Up(pt(60, 5))
	got.expect(t, "the button", "button", "bar")
	calls("a click on the button")
	x.Down(pt(100, 5))
	x.Up(pt(100, 5))
	calls("a press that is used")
	x.Send(MouseEvent{Kind: platform.MouseDown, Position: pt(10, 5), Button: 1, ClickCount: 1})
	x.Send(MouseEvent{Kind: platform.MouseUp, Position: pt(10, 5), Button: 1, ClickCount: 1})
	calls("the right button")
	got = nil
	x.Down(pt(10, 5)) // no release follows
	calls("a press on the label", "move")
	x.Move(pt(200, 100))
	x.Up(pt(10, 5))
	got.expect(t, "after a move")
	x.Send(MouseEvent{Kind: platform.MouseDown, Position: pt(250, 5), ClickCount: 2})
	calls("a double click", "move", "double-click")
}

// A press in a titlebar goes to one element only.
func TestTitlebarPressIsUsedOnce(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Size(200).OnClick(got.click("outer")).OnDrag(card{"ace"}, noPreview).Child(Div().Size(100).WindowDrag().
			Child(Div().Size(40).WindowDrag()).Child(Div().Size(40).OnDrag(card{"king"}, noPreview)))
	})
	expect := func(what string, want ...string) {
		t.Helper()
		if all := x.Platform().WindowCalls(); !slices.Equal(all, want) {
			t.Errorf("%s: %q, want %q", what, all, want)
		}
	}
	x.Down(pt(5, 5))
	expect("a titlebar in another one", "move")
	x.Up(pt(5, 5))
	got.expect(t, "a press that moves the window")
	x.Down(pt(5, 5))
	x.Drag(pt(50, 50))
	if _, ok := x.Window().Dragging[card](); ok {
		t.Error("the press drags an element as well")
	}
	x.Up(pt(50, 50))
	x.Send(MouseEvent{Kind: platform.MouseDown, Position: pt(5, 5), ClickCount: 2})
	expect("a double click", "move", "move", "double-click")
	x.Up(pt(5, 5))
	x.Down(pt(5, 60))
	x.Drag(pt(50, 90))
	if c, _ := x.Window().Dragging[card](); c.name != "king" {
		t.Errorf("%q is dragged", c.name)
	}
	expect("an element that can be dragged", "move", "move", "double-click")
}

func TestTitlebarAlone(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div().Child(Div().Size(50).WindowDrag().OnClick(got.click("bar"))) })
	x.Send(MouseEvent{Kind: platform.MouseDown, Position: pt(5, 5), ClickCount: 1})
	x.Send(MouseEvent{Kind: platform.MouseUp, Position: pt(5, 5), ClickCount: 1})
	got.expect(t, "a press that moves the window")
	if all := x.Platform().WindowCalls(); !slices.Equal(all, []string{"move"}) {
		t.Errorf("calls %q", all)
	}
}

func TestWindowMethods(t *testing.T) {
	x := show(t, func() Element { return Div() })
	w := x.Window()
	w.SetTitle("Tiếng Việt")
	w.Minimize()
	w.Zoom()
	w.Activate()
	if w.ToggleFullscreen(); !w.IsFullscreen() {
		t.Error("not fullscreen")
	}
	if got, want := x.Platform().WindowCalls(), []string{"title Tiếng Việt", "minimize", "zoom", "activate", "fullscreen"}; !slices.Equal(got, want) {
		t.Errorf("calls %q", got)
	}
}

func TestCanceledOnWindowClosed(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	a := x.App()
	var second *Subscription
	first := a.OnWindowClosed(func(*App) { got.add("first"); second.Cancel() })
	second = a.OnWindowClosed(func(*App) { got.add("second") })
	third := a.OnWindowClosed(func(*App) { got.add("third") })
	closeOne := func() {
		w, err := a.OpenWindow(WindowOptions{Size: scene.Size{W: 50, H: 50}}, func(*Window, *Context[screen]) screen {
			return screen{build: func(*Window, *Context[screen]) Element { return Div() }}
		})
		if err != nil {
			t.Fatal(err)
		}
		w.Close()
		x.Step()
	}
	closeOne()
	got.expect(t, "canceled while a window closes", "first", "third")
	first.Cancel()
	first.Cancel()
	closeOne()
	got.expect(t, "canceled before", "third")
	third.Cancel()
	closeOne()
	got.expect(t, "none left")
}
