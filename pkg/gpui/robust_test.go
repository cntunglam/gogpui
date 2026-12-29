package gpui_test

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestPressWithoutIDs(t *testing.T) {
	for name, parent := range map[string]func(...Element) Element{
		"div": func(es ...Element) Element { return Div().Children(es...) },
		"anchored": func(es ...Element) Element {
			a := Anchored()
			for _, e := range es {
				a.Child(e)
			}
			return Div().Child(a)
		},
	} {
		var got log
		names := []string{"first", "second"}
		x := show(t, func() Element {
			var es []Element
			for _, n := range names {
				es = append(es, Div().Size(50).OnClick(got.click(n)))
			}
			return parent(es...)
		})
		x.Down(pt(5, 5))
		names = names[1:]
		redraw(x)
		x.Up(pt(5, 5))
		got.expect(t, name+": the pressed element is gone")
		x.Down(pt(5, 5))
		redraw(x)
		x.Up(pt(5, 5))
		got.expect(t, name+": a frame in between", "second")
	}
}

func TestFocusWithoutIDs(t *testing.T) {
	var got log
	banner := false
	x := show(t, func() Element {
		d := Div()
		if banner {
			d.Child(Div().Size(20))
		}
		return d.Children(Div().Size(20).TabIndex(0).OnClick(got.click("save")), Div().Size(20).TabIndex(0).OnClick(got.click("delete")))
	})
	x.Key("tab")
	x.Key("tab")
	x.Key("enter")
	got.expect(t, "the second button", "delete")
	banner = true
	redraw(x)
	x.Key("enter")
	got.expect(t, "the buttons moved")
}

// subtree is an element that lays out another one by itself.
type subtree struct {
	content func() Element
	element Element
	bounds  scene.Bounds
}

func (s *subtree) RequestLayout(w *Window, _ *App) layout.LayoutID {
	style := layout.DefaultStyle()
	style.Size = [2]Length{Px(50), Px(50)}
	return w.Layout(&style, nil)
}

func (s *subtree) Prepaint(w *Window, _ *App, b scene.Bounds) {
	s.element = s.content()
	w.LayoutSubtree(s.element, scene.Size{W: 50, H: 50})
	s.bounds = w.PrepaintAt(s.element, scene.Point{X: b.X, Y: b.Y})
}

func (s *subtree) Paint(w *Window, cx *App, _ scene.Bounds) { s.element.Paint(w, cx, s.bounds) }

func TestSubtreeHasItsOwnState(t *testing.T) {
	list := func(id string) Element {
		return Div().Size(50).OverflowYScroll().Child(Div().ID(id).H(500).ShrinkNone())
	}
	x := show(t, func() Element {
		return Div().Children(list("a"), &subtree{content: func() Element { return list("b") }},
			&subtree{content: func() Element { return list("c") }},
			Deferred(&subtree{content: func() Element { return list("d") }}), Deferred(&subtree{content: func() Element { return list("e") }}))
	})
	want := []float32{0, 50, 100, 150, 200}
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		x.Scroll(pt(5, float32(50*i+5)), pt(0, -30))
		want[i] -= 30
		var got []float32
		for _, id := range []string{"a", "b", "c", "d", "e"} {
			got = append(got, x.Bounds(id).Y)
		}
		if !slices.Equal(got, want) {
			t.Errorf("after scrolling %s: %v, want %v", id, got, want)
		}
	}
}

type valueElement struct{ items []string }

func (valueElement) RequestLayout(w *Window, _ *App) layout.LayoutID {
	s := layout.DefaultStyle()
	return w.Layout(&s, nil)
}
func (valueElement) Prepaint(*Window, *App, scene.Bounds) {}
func (valueElement) Paint(*Window, *App, scene.Bounds)    {}

func TestSubtreeNeedsPointers(t *testing.T) {
	show(t, func() Element {
		p := newProbe()
		p.prepaint = func(w *Window, _ *App, _ scene.Bounds) {
			mustPanic(t, "must be a pointer", func() { w.LayoutSubtree(valueElement{}, scene.Size{W: 10, H: 10}) })
		}
		return Div().Child(p)
	})
}

func TestCompositionEndsWithItsField(t *testing.T) {
	x := show(t, func() Element { return Div() })
	f, h, shown := &field{marked: true}, x.App().FocusHandle(), true
	x.Root().build = func(*Window, *Context[screen]) Element {
		p := newProbe()
		p.paint = func(w *Window, _ *App, _ scene.Bounds) {
			if shown {
				w.HandleInput(h, f)
			}
		}
		return Div().TrackFocus(h).Child(p)
	}
	h.Focus(x.Window())
	redraw(x)
	redraw(x)
	if !f.marked {
		t.Error("the composition ended while its field was shown")
	}
	shown = false
	redraw(x)
	if f.marked {
		t.Error("the composition goes on without its field")
	}
}

func TestMalformedKeyContext(t *testing.T) {
	show(t, func() Element {
		mustPanic(t, `key context "Editor.main"`, func() { Div().KeyContext("Editor.main") })
		return Div()
	})
}

func TestParseKeyIgnoresCase(t *testing.T) {
	for s, want := range map[string]KeyEvent{
		"cmd-S":     {Key: "s", Modifiers: platform.ModCommand | platform.ModShift},
		"cmd-Enter": {Key: "enter", Modifiers: platform.ModCommand},
		"Cmd-Ư":     {Key: "ư", Modifiers: platform.ModCommand | platform.ModShift},
		"F5":        {Key: "f5"},
	} {
		if got, err := ParseKey(s); got != want || err != nil {
			t.Errorf("%q is %+v, %v; want %+v", s, got, err, want)
		}
	}
}

func TestScrollByProgramOnly(t *testing.T) {
	h := NewScrollHandle()
	x := show(t, func() Element {
		return Div().Size(100).OverflowHidden().TrackScroll(h).Child(Div().ID("content").ShrinkNone().H(500))
	})
	h.SetOffset(pt(0, -50))
	x.Step()
	if y := x.Bounds("content").Y; y != -50 || h.MaxOffset() != pt(0, 400) || h.Bounds() != bounds(0, 0, 100, 100) {
		t.Errorf("content at %v, max %v, bounds %v", y, h.MaxOffset(), h.Bounds())
	}
	x.Scroll(pt(5, 5), pt(0, -10))
	if y := x.Bounds("content").Y; y != -50 {
		t.Errorf("the wheel moved the content to %v", y)
	}
}

func TestChecksGoroutine(t *testing.T) {
	if !Debug {
		t.Skip("needs the gogpui_debug tag")
	}
	h := NewScrollHandle()
	x := show(t, func() Element { return Div().ID("a").Size(10).OverflowYScroll().TrackScroll(h) })
	a, w := x.App(), x.Window()
	for name, f := range map[string]func(){
		"Windows": func() { a.Windows() }, "OnWindowClosed": func() { a.OnWindowClosed(func(*App) {}) },
		"Appearance": func() { a.Appearance() }, "ReadClipboard": func() { a.ReadClipboard() },
		"WriteClipboard": func() { a.WriteClipboard("") }, "Quit": a.Quit, "Now": func() { a.Now() }, "FocusHandle": func() { a.FocusHandle() },
		"BindKeys": func() { a.BindKeys() }, "BindDefaultKeys": func() { a.BindDefaultKeys("a") }, "ShowCharacterPalette": a.ShowCharacterPalette, "Size": func() { w.Size() }, "ScaleFactor": func() { w.ScaleFactor() },
		"Platform": func() { w.Platform() }, "NativeHandle": func() { w.NativeHandle() }, "MousePosition": func() { w.MousePosition() },
		"Displays": func() { a.Displays() }, "Hide": a.Hide, "OnReopen": func() { a.OnReopen(func(*App) {}) }, "Bounds": func() { w.Bounds() },
		"SetTitle": func() { w.SetTitle("") }, "Minimize": w.Minimize, "StartMove": w.StartMove, "OnShouldClose": func() { w.OnShouldClose(nil) },
		"IsActive": func() { w.IsActive() }, "TextSystem": func() { w.TextSystem() },
		"FindElement": func() { _, _ = w.FindElement(ElementID{Name: "a"}) }, "InputHandler": func() { w.InputHandler() }, "FocusSerial": func() { w.FocusSerial() },
		"Refresh": w.Refresh, "FocusNext": w.FocusNext, "Blur": w.Blur, "DispatchAction": func() { w.DispatchAction(Save{}) },
		"SetOffset": func() { h.SetOffset(pt(0, 0)) }, "ScrollToItem": func() { h.ScrollToItem(0) },
	} {
		failure := make(chan any)
		go func() {
			defer func() { failure <- recover() }()
			f()
		}()
		if r := <-failure; !strings.Contains(fmt.Sprint(r), "goroutine") {
			t.Errorf("%s from another goroutine: %v", name, r)
		}
	}
}

func TestFocusVisibleAfterScrolling(t *testing.T) {
	x := show(t, func() Element { return Div().Child(Div().Size(20).Bg(White).TabIndex(0).FocusVisible(red)) })
	x.Key("tab")
	x.Scroll(pt(100, 100), pt(0, -5))
	if !slices.Contains(fills(x), Red) {
		t.Error("scrolling hid the focus")
	}
	x.Move(pt(101, 100))
	if slices.Contains(fills(x), Red) {
		t.Error("the mouse did not hide the focus")
	}
}

func TestOnHoverWaitsForTheButton(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Child(Div().Size(50).OnHover(func(on bool, _ *Window, _ *App) { got.add(fmt.Sprint(on)) }))
	})
	x.Move(pt(5, 5))
	x.Down(pt(5, 5))
	x.Send(MouseEvent{Kind: platform.MouseDrag, Position: pt(100, 5)})
	got.expect(t, "dragged away", "true")
	x.Up(pt(100, 5))
	got.expect(t, "released", "false")
}

func TestTooltipLetsTheMouseThrough(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Child(Div().Size(50).OnClick(got.click("button")).Child(
			Div().Size(20).Tooltip(func(*Window, *App) Element { return Div().Size(30).Bg(Green) })).
			Tooltip(func(*Window, *App) Element { return Div().Size(30).Bg(Red).Occlude().OnClick(got.click("tooltip")) }))
	})
	x.Move(pt(30, 30))
	x.Advance(time.Second)
	if !slices.Contains(fills(x), Red) {
		t.Fatal("no tooltip")
	}
	x.Move(pt(40, 40)) // onto the tooltip
	if !slices.Contains(fills(x), Red) {
		t.Error("the tooltip took the mouse from its element")
	}
	x.Down(pt(40, 40))
	x.Up(pt(40, 40))
	got.expect(t, "click", "button")
	x.Move(pt(5, 5))
	x.Advance(time.Second)
	if c := fills(x); !slices.Contains(c, Green) || slices.Contains(c, Red) {
		t.Errorf("over the inner element: %v", c)
	}
	x.Move(pt(200, 5))
	x.Down(pt(200, 5))
	x.Send(MouseEvent{Kind: platform.MouseDrag, Position: pt(5, 5)})
	x.Advance(time.Second)
	if slices.Contains(fills(x), Green) {
		t.Error("a tooltip appeared during a drag")
	}
}

func TestScrollToItemStaysOnItsAxis(t *testing.T) {
	h := NewScrollHandle()
	x := show(t, func() Element {
		return Div().ID("list").Size(100).P(10).OverflowXHidden().OverflowYScroll().TrackScroll(h).Children(
			Div().H(300).W(400), Div().H(20).W(400))
	})
	h.ScrollToItem(1)
	x.Step()
	if got := h.Offset(); got.X != 0 || got.Y != -230 {
		t.Errorf("offset %v", got)
	}
}

func TestScrollOffsetIsWholePixels(t *testing.T) {
	x := show(t, func() Element {
		return Div().Size(100).OverflowYScroll().Child(Div().ID("a").H(500))
	})
	x.Scroll(pt(5, 5), pt(0, -10.3))
	if y := x.Bounds("a").Y; y != -10.5 {
		t.Errorf("the content is at %v, want -10.5 at 2 pixels per point", y)
	}
}

func TestKeyBetweenPressAndRelease(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div().Child(Div().Size(50).OnClick(got.click("a"))) })
	x.Down(pt(5, 5))
	x.Key("x")
	x.Up(pt(5, 5))
	got.expect(t, "click", "a")
}

func TestWindowRedraws(t *testing.T) {
	renders := 0
	x := show(t, func() Element { renders++; return Div() })
	for _, e := range []platform.Event{platform.AppearanceChanged{}, platform.FocusEvent{Focused: true}, platform.FocusEvent{}} {
		before := renders
		if x.Send(e); renders != before+1 {
			t.Errorf("%T: %d frames", e, renders-before)
		}
	}
}

func TestInactiveWindowForgetsTheKey(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div().Child(Div().Size(20).TabIndex(0).OnClick(got.click("a"))) })
	x.Key("tab")
	x.Send(KeyEvent{Key: "enter", Down: true})
	x.Send(platform.FocusEvent{})
	x.Send(KeyEvent{Key: "enter"})
	got.expect(t, "released after the window became inactive")
}

func TestWindowFreesItsAtlas(t *testing.T) {
	x := show(t, func() Element { return Text("a") })
	s := x.Window().TextSystem()
	if s.AtlasBytes() == 0 {
		t.Fatal("no atlas")
	}
	x.Window().Close()
	if n := s.AtlasBytes(); n != 0 {
		t.Errorf("%d bytes after the window closed", n)
	}
}

func TestNearestGroupWins(t *testing.T) {
	x := show(t, func() Element {
		return Div().Child(Div().Group("g").Size(100).Child(Div().Group("g").Size(50).Child(
			Div().Size(10).Bg(White).GroupHover("g", red))))
	})
	x.Move(pt(80, 80)) // in the outer group only
	if slices.Contains(fills(x), Red) {
		t.Error("the outer group counts")
	}
	x.Move(pt(40, 40))
	if !slices.Contains(fills(x), Red) {
		t.Error("the inner group does not count")
	}
}

func TestHoverChangesOpacity(t *testing.T) {
	x := show(t, func() Element {
		return Div().Child(Div().Size(50).Hover(func(s *StyleBuilder) { s.Opacity(0.5) }).Child(Div().Size(10).Bg(White)))
	})
	x.Move(pt(5, 5))
	if c := fills(x); len(c) != 1 || c[0] != (Color{0.5, 0.5, 0.5, 0.5}) {
		t.Errorf("colors %v", c)
	}
}

func TestStopPropagationOfKeys(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	f, h := &field{}, x.App().FocusHandle()
	x.Root().build = func(*Window, *Context[screen]) Element {
		p := newProbe()
		p.paint = func(w *Window, _ *App, _ scene.Bounds) { w.HandleInput(h, f) }
		return Div().OnKeyDown(func(e KeyEvent, _ *Window, _ *App) { got.add("outer " + e.Key) }).Child(
			Div().TrackFocus(h).Child(p).OnKeyDown(func(e KeyEvent, _ *Window, cx *App) {
				if got.add("inner " + e.Key); e.Key == "x" {
					cx.StopPropagation()
				}
			}))
	}
	h.Focus(x.Window())
	redraw(x)
	x.Type("xy")
	got.expect(t, "handlers", "inner x", "inner y", "outer y")
	if f.text != "y" {
		t.Errorf("the field received %q", f.text)
	}
}

func TestQuit(t *testing.T) {
	x := show(t, func() Element { return Div() })
	x.App().BindKeys(Bind("cmd-q", Quit{}, ""))
	if !x.Key("cmd-q") || x.Platform().Quits() != 1 {
		t.Errorf("quit %d times", x.Platform().Quits())
	}
}

func TestBindingWithoutContextWins(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().KeyContext("Editor").OnAction(func(g Go, _ *Window, _ *App) { got.add(fmt.Sprint(g.Line)) })
	})
	x.App().BindKeys(Bind("a", Go{1}, "Editor"), Bind("a", Go{2}, ""))
	x.Key("a")
	got.expect(t, "the later one", "2")
	x.App().BindKeys(Bind("a", Go{3}, "Editor"))
	x.Key("a")
	got.expect(t, "the later one, with a context as deep", "3")
}

func TestNoContextIsAsDeepAsTheFocus(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	h := x.App().FocusHandle()
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().KeyContext("Workspace").OnAction(func(g Go, _ *Window, _ *App) { got.add(fmt.Sprint(g.Line)) }).
			Child(Div().KeyContext("Editor").TrackFocus(h))
	}
	h.Focus(x.Window())
	redraw(x)
	x.App().BindKeys(Bind("a", Go{1}, ""), Bind("a", Go{2}, "Workspace"))
	x.Key("a")
	got.expect(t, "action", "1")
}

func TestKeyboardClickCanBePrevented(t *testing.T) {
	var got log
	prevent, typing := false, false
	x := show(t, func() Element { return Div() })
	h, f := x.App().FocusHandle(), &field{}
	x.Root().build = func(*Window, *Context[screen]) Element {
		p := newProbe()
		p.paint = func(w *Window, _ *App, _ scene.Bounds) {
			if typing {
				w.HandleInput(h, f)
			}
		}
		return Div().Child(Div().Size(20).TrackFocus(h).Child(p).OnClick(got.click("click")).OnKeyDown(func(_ KeyEvent, w *Window, _ *App) {
			if prevent {
				w.PreventDefault()
			}
		}))
	}
	h.Focus(x.Window())
	redraw(x)
	x.Key("enter")
	got.expect(t, "enter", "click")
	prevent = true
	if x.Key("enter") {
		t.Error("the prevented key was handled")
	}
	got.expect(t, "prevented")
	prevent, typing = false, true
	redraw(x)
	x.Type("a b\nC")
	got.expect(t, "in a text field")
	if f.text != "a b\nC" {
		t.Errorf("the field received %q", f.text)
	}
}

func TestRepeatedKeyDoesNotStartAClick(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div().Child(Div().Size(20).TabIndex(0).OnClick(got.click("a"))) })
	x.Key("tab")
	x.Send(KeyEvent{Key: "enter", Down: true, Repeat: true}) // held down since before the focus came here
	x.Send(KeyEvent{Key: "enter"})
	got.expect(t, "click")
}

func TestActionInsideAnAction(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	h, other := x.App().FocusHandle(), x.App().FocusHandle()
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().OnAction(func(Save, *Window, *App) { got.add("outer") }).Child(Div().TrackFocus(other).OnAction(func(Go, *Window, *App) { got.add("go") })).Child(
			Div().OnAction(func(_ Save, _ *Window, cx *App) { got.add("middle"); cx.Propagate() }).Child(
				Div().TrackFocus(h).OnAction(func(_ Save, w *Window, cx *App) {
					got.add("inner")
					other.Focus(w)
					w.DispatchAction(Go{})
					cx.Propagate()
				})))
	}
	h.Focus(x.Window())
	redraw(x)
	for range 2 {
		h.Focus(x.Window())
		x.Window().DispatchAction(Save{})
		got.expect(t, "actions", "inner", "go", "middle", "outer")
	}
}

func TestActionFromDeferred(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	h := x.App().FocusHandle()
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().Children(
			Div().OnAction(func(Save, *Window, *App) { got.add("opener") }).Child(Deferred(Div().Child(Div().TrackFocus(h)))),
			Div().OnAction(func(Save, *Window, *App) { got.add("sibling") }))
	}
	h.Focus(x.Window())
	redraw(x)
	x.Window().DispatchAction(Save{})
	got.expect(t, "handler around the deferred element", "opener")
}

func TestShiftTabStartsAtTheLastStop(t *testing.T) {
	focused := ""
	stop := func(name string) Element {
		return Div().ID(name).TabIndex(0).Focus(func(*StyleBuilder) { focused = name })
	}
	x := show(t, func() Element { return Div().Children(stop("a"), stop("b"), stop("c")) })
	if x.Key("shift-tab"); focused != "c" {
		t.Errorf("focus on %q", focused)
	}
}

func TestFocusMovesTheCaret(t *testing.T) {
	x := show(t, func() Element { return Div() })
	h := x.App().FocusHandle()
	before := x.Platform().CaretMoves()
	h.Focus(x.Window())
	if x.Platform().CaretMoves() == before {
		t.Error("the caret was not reported")
	}
}

func TestSubtreeInheritsTheTextStyle(t *testing.T) {
	var sizes []scene.Size
	sub := func() Element {
		p := newProbe()
		p.prepaint = func(w *Window, _ *App, _ scene.Bounds) {
			sizes = append(sizes, w.LayoutSubtree(Text("Hello"), scene.Size{W: 300, H: 300}))
		}
		return p
	}
	show(t, func() Element {
		return Div().Children(sub(), Div().TextSize(32).LineHeight(40).Children(sub(), Deferred(Div().Child(sub()))), sub())
	})
	var heights []float32
	for _, s := range sizes {
		heights = append(heights, s.H)
	}
	if want := []float32{26, 40, 26, 40}; !slices.Equal(heights, want) {
		t.Errorf("heights %v, want %v", heights, want)
	}
}

func TestSubtreeUsesItsLastLayout(t *testing.T) {
	x := show(t, func() Element {
		p := newProbe()
		p.prepaint = func(w *Window, _ *App, _ scene.Bounds) {
			a, b := Div().ID("a").H(Rel(1)).Child(Div().ID("child").Size(3)), Div().H(5)
			for _, size := range []float32{300, 50} {
				w.LayoutSubtree(a, scene.Size{W: size, H: size})
				w.LayoutSubtree(b, scene.Size{W: size, H: size})
			}
			if got := w.PrepaintAt(a, pt(0, 0)); got != bounds(0, 0, 50, 50) {
				t.Errorf("bounds %v", got)
			}
			if got := w.PrepaintAt(b, pt(0, 0)); got != bounds(0, 0, 50, 5) {
				t.Errorf("bounds %v", got)
			}
		}
		return Div().Child(p)
	})
	if got := x.Bounds("a"); got != bounds(0, 0, 50, 50) {
		t.Errorf("a at %v", got)
	}
	if got := x.Bounds("a", "child"); got != bounds(0, 0, 3, 3) {
		t.Errorf("child at %v", got)
	}
}

func TestSubtreesInAnchored(t *testing.T) {
	list := func(id string) Element {
		return &subtree{content: func() Element {
			return Div().Size(50).OverflowYScroll().Child(Div().ID(id).H(500).ShrinkNone())
		}}
	}
	x := show(t, func() Element {
		return Div().Children(Anchored().Child(list("a")), Anchored().Position(pt(0, 100)).Child(list("b")))
	})
	x.Scroll(pt(5, 5), pt(0, -30))
	if a, b := x.Bounds("a").Y, x.Bounds("b").Y; a != -30 || b != 100 {
		t.Errorf("lists at %v and %v", a, b)
	}
}

func TestDeferredInTooltip(t *testing.T) {
	x := show(t, func() Element {
		return Div().Child(Div().Size(50).Tooltip(func(*Window, *App) Element {
			return Div().Size(40).Bg(White).Child(Deferred(Div().Size(10).Bg(Red).Child(Div().Size(5).Bg(Blue))))
		})).Child(Deferred(Div().Absolute().Top(10).Left(10).Size(20).Bg(Green)))
	})
	x.Move(pt(5, 5))
	x.Advance(time.Second)
	qs := slices.Clone(x.Scene().Quads)
	slices.SortFunc(qs, func(a, b scene.Quad) int { return int(a.Order) - int(b.Order) })
	var colors []Color
	for _, q := range qs {
		colors = append(colors, q.Background.Color0)
	}
	if want := []Color{Green, White, Red, Blue}; !slices.Equal(colors, want) {
		t.Errorf("painted %v, want %v", colors, want)
	}
	x.Move(pt(8, 8)) // the mouse passes through all of it
	if !slices.Contains(fills(x), Red) {
		t.Error("the tooltip took the mouse from its element")
	}
}

func TestPanicInDeferred(t *testing.T) {
	fail := false
	box := func(c Color) *DivElement { return Div().Absolute().Top(0).Left(0).Size(10).Bg(c) }
	x := show(t, func() Element {
		p := newProbe()
		p.prepaint = func(*Window, *App, scene.Bounds) {
			if fail {
				panic("broken content")
			}
		}
		return Div().Children(Deferred(p).Priority(9), Deferred(box(Red)).Priority(2), Deferred(box(Blue)).Priority(1))
	})
	fail = true
	x.Window().Refresh()
	mustPanic(t, "broken content", x.Step)
	fail = false
	redraw(x)
	if q := x.Scene().Quads; len(q) != 2 || (q[0].Order > q[1].Order) != (q[0].Background.Color0 == Red) {
		t.Errorf("quads %+v", q)
	}
}

func TestTooltipOfTheTopmostElement(t *testing.T) {
	tip := func(c Color) func(*Window, *App) Element {
		return func(*Window, *App) Element { return Div().Size(10).Bg(c) }
	}
	x := show(t, func() Element {
		return Div().Children(
			Deferred(Div().Absolute().Top(0).Left(0).Size(50).Tooltip(tip(Red))).Priority(2),
			Deferred(Div().Absolute().Top(0).Left(0).Size(50).Tooltip(tip(Blue))).Priority(1),
			Div().Absolute().Top(0).Left(0).Size(50).Tooltip(tip(Green)))
	})
	x.Move(pt(10, 10))
	x.Advance(time.Second)
	if got := fills(x); !slices.Equal(got, []Color{Red}) {
		t.Errorf("tooltips %v", got)
	}
}

func TestParseKeyRejectsUnknownNames(t *testing.T) {
	for _, s := range []string{"cmd-esc", "entr", "f0", "f36", "ab", " ", "cmd- ", "\n", "\x00"} {
		if _, err := ParseKey(s); err == nil {
			t.Errorf("%q was accepted", s)
		}
	}
	for _, s := range []string{"cmd-escape", "F12", "pagedown", "?", "é", "ctrl--"} {
		if _, err := ParseKey(s); err != nil {
			t.Error(err)
		}
	}
}

func TestOddBordersStayFinite(t *testing.T) {
	nan := float32(math.NaN())
	x := show(t, func() Element {
		return Div().Size(50).Border(nan).BorderColor(Red).Rounded(nan).Bg(White).ShadowLg().OverflowHidden().Child(Div().Size(10).Bg(Red))
	})
	for _, q := range x.Scene().Quads {
		for _, v := range slices.Concat(q.Bounds[:], q.ContentMask[:], q.CornerRadii[:], q.BorderWidths[:]) {
			if v-v != 0 {
				t.Fatalf("%+v", q)
			}
		}
	}
	for _, s := range x.Scene().Shadows {
		for _, v := range slices.Concat(s.CornerRadii[:], s.ShapeCornerRadii[:]) {
			if v-v != 0 {
				t.Fatalf("%+v", s)
			}
		}
	}
}

// Every test has an application of its own.
func TestParallelTests(t *testing.T) {
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			x := show(t, func() Element {
				return Div().Children(Div().ID("row", 1).KeyContext("Row").Size(10), Div().ID("row", 2).Child(Text("text")))
			})
			for range 200 {
				redraw(x)
			}
			if b := x.Bounds("row/1"); b != bounds(0, 0, 10, 10) {
				t.Errorf("a row is at %v", b)
			}
		})
	}
}

func TestDrawInsideOfAnotherApp(t *testing.T) {
	if !Debug {
		t.Skip("needs the gogpui_debug tag")
	}
	mustPanic(t, "another one's frame", func() {
		show(t, func() Element { show(t, func() Element { return Div() }); return Div() })
	})
	show(t, func() Element { return Div() }) // the panic leaves the way free
}

func TestStatesWithoutNew(t *testing.T) {
	for name, f := range map[string]func(){
		"NewListState":         func() { ListState{}.Count() },
		"NewScrollHandle":      func() { ScrollHandle{}.SetOffset(pt(0, 0)) },
		"NewUniformListHandle": func() { UniformListHandle{}.ScrollToItem(1, ScrollTop) },
	} {
		mustPanic(t, name, f)
	}
	mustPanic(t, "NewScrollHandle", func() { show(t, func() Element { return Div().TrackScroll(ScrollHandle{}) }) })
	mustPanic(t, "NewUniformListHandle", func() {
		show(t, func() Element {
			return UniformList("list", 1, func(int, int, *Window, *App) []Element { return nil }).TrackScroll(UniformListHandle{})
		})
	})
	mustPanic(t, "NewListState", func() {
		show(t, func() Element { return List("list", ListState{}, func(int, *Window, *App) Element { return Div() }) })
	})
}

func TestSecondIndex(t *testing.T) {
	mustPanic(t, "one index", func() { show(t, func() Element { return Div().ID("cell", 1, 2) }) })
}
