package gpui_test

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func red(s *StyleBuilder) { s.Bg(Red) }

func TestTabOrder(t *testing.T) {
	x := show(t, func() Element { return Div() })
	handle := x.App().FocusHandle
	item := func(i int) FocusHandle { return handle().TabIndex(i).TabStop(true) }
	items := []FocusHandle{item(1), item(2), item(3), handle(), item(2)}
	root, last := handle(), handle()
	root.Focus(x.Window())
	focused := ""
	button := func(name string, index int) Element {
		return Div().ID(name).H(10).TabIndex(index).Focus(func(*StyleBuilder) { focused = name })
	}
	group := func(index int) Element {
		d := Div().TabIndex(index).TabGroup().TabStop(false).Focus(func(*StyleBuilder) { focused = "group" })
		for i := 1; i <= 3; i++ {
			d.Child(button(fmt.Sprintf("%d,%d", index, i), i))
		}
		return d
	}
	x.Root().build = func(*Window, *Context[screen]) Element {
		focused = "none"
		d := Div().TrackFocus(root)
		for i, h := range items {
			d.Child(Div().TrackFocus(h).Focus(func(*StyleBuilder) { focused = fmt.Sprint("item ", i) }))
		}
		return d.Children(button("4", 4), button("5", 5), group(7), group(6), Div().TrackFocus(last))
	}
	redraw(x)
	order := []string{"item 0", "item 1", "item 4", "item 2", "4", "5", "6,1", "6,2", "6,3", "7,1", "7,2", "7,3"}
	press := func(key string) string { x.Key(key); return focused }
	for _, want := range append(order, order[0]) {
		if got := press("tab"); got != want {
			t.Errorf("tab: %s, want %s", got, want)
		}
	}
	slices.Reverse(order)
	for _, want := range order {
		if got := press("shift-tab"); got != want {
			t.Errorf("shift-tab: %s, want %s", got, want)
		}
	}
	items[3].Focus(x.Window())
	if x.Step(); focused != "item 3" {
		t.Errorf("focus %s", focused)
	}
	x.Window().Blur()
	if got := press("shift-tab"); got != "7,3" {
		t.Errorf("shift-tab without a focus: %s", got)
	}
	x.Root().build = func(*Window, *Context[screen]) Element { return Div() }
	redraw(x)
	x.Key("tab") // nothing to stop at
}

func TestFocusNextEntersGroup(t *testing.T) {
	x := show(t, func() Element { return Div() })
	group := []FocusHandle{x.App().FocusHandle(), x.App().FocusHandle()}
	item := []FocusHandle{x.App().FocusHandle().TabStop(true), x.App().FocusHandle().TabStop(true)}
	x.Root().build = func(*Window, *Context[screen]) Element {
		d := Div()
		for i := range group {
			d.Child(Div().TrackFocus(group[i]).TabGroup().Child(Div().TrackFocus(item[i])))
		}
		return d
	}
	group[1].Focus(x.Window())
	redraw(x)
	x.Window().FocusNext()
	if !item[1].IsFocused(x.Window()) {
		t.Error("the focus did not enter the group")
	}
}

func TestClickMovesFocus(t *testing.T) {
	x := show(t, func() Element { return Div() })
	outer, inner := x.App().FocusHandle(), x.App().FocusHandle()
	down := func(*Window) {}
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().Size(100).TrackFocus(outer).Child(
			Div().Size(50).TrackFocus(inner).OnMouseDown(0, func(_ MouseEvent, w *Window, _ *App) { down(w) }))
	}
	redraw(x)
	w := x.Window()
	x.Down(pt(5, 5))
	if !inner.IsFocused(w) || !outer.ContainsFocused(w) || inner.ContainsFocused(w) != true {
		t.Error("a click did not focus the innermost element")
	}
	x.Down(pt(70, 70))
	if !outer.IsFocused(w) || inner.ContainsFocused(w) {
		t.Error("a click did not focus the outer element")
	}
	down = func(w *Window) { w.PreventDefault() }
	x.Down(pt(5, 5))
	if !outer.IsFocused(w) {
		t.Error("PreventDefault did not keep the focus")
	}
	other := x.App().FocusHandle()
	down = func(w *Window) { other.Focus(w) }
	x.Down(pt(5, 5))
	if !other.IsFocused(w) {
		t.Error("the click took the focus from where the handler put it")
	}
}

func TestFocusStyles(t *testing.T) {
	x := show(t, func() Element {
		return Div().Children(
			Div().ID("a").Size(20).Bg(White).TabIndex(0).FocusVisible(red),
			Div().ID("b").Size(20).Bg(White).TabIndex(0).Focus(func(s *StyleBuilder) { s.Bg(Blue) }))
	})
	expect := func(name string, want ...Color) {
		t.Helper()
		if got := fills(x); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	x.Click("a")
	expect("clicked", White, White)
	x.Key("x")
	expect("a key after the click", Red, White)
	x.Key("tab")
	expect("tab", White, Blue)
	x.Key("shift-tab")
	expect("shift-tab", Red, White)
	x.Move(pt(100, 100))
	expect("the mouse moved", White, White)
	x.Click("b")
	expect("clicked b", White, Blue)
}

func TestKeyboardClick(t *testing.T) {
	var got log
	var event ClickEvent
	x := show(t, func() Element {
		return Div().Children(
			Div().ID("a").Size(20).TabIndex(0).OnClick(func(e ClickEvent, _ *Window, _ *App) { event = e; got.add("a") }),
			Div().ID("b").Size(20).TabIndex(0).OnClick(got.click("b")))
	})
	key := func(k string, down bool) bool { return x.Send(KeyEvent{Key: k, Down: down}) }
	x.Key("enter")
	got.expect(t, "nothing focused")
	x.Key("tab")
	if !x.Key("enter") || !x.Key("space") {
		t.Error("the key was not handled")
	}
	got.expect(t, "enter and space", "a", "a")
	if want := (ClickEvent{Position: pt(10, 10), Count: 1, Keyboard: true}); event != want {
		t.Errorf("event %+v, want %+v", event, want)
	}
	x.Key("cmd-enter")
	got.expect(t, "with a modifier")
	key("enter", true)
	key("x", true)
	key("x", false)
	key("enter", false)
	got.expect(t, "another key in between")
	key("enter", true)
	x.Window().FocusNext()
	x.Step()
	key("enter", false)
	got.expect(t, "the focus moved in between")
	key("space", true)
	x.Send(KeyEvent{Key: "space", Down: true, Repeat: true})
	key("space", false)
	got.expect(t, "held down", "b")
}

// field is a text field that records what it receives.
type field struct {
	text   string
	marked bool
	edits  []platform.EditCommand
}

func (f *field) SelectedRange() platform.Range { return platform.Range{} }
func (f *field) MarkedRange() (platform.Range, bool) {
	return platform.Range{}, f.marked
}
func (f *field) Text(r platform.Range) (string, platform.Range)          { return "", r }
func (f *field) Replace(_ *platform.Range, s string)                     { f.text += s }
func (f *field) SetMarked(_ *platform.Range, _ string, _ platform.Range) { f.marked = true }
func (f *field) Unmark()                                                 { f.marked = false }
func (f *field) BoundsForRange(platform.Range) scene.Bounds              { return scene.Bounds{} }
func (f *field) IndexForPoint(scene.Point) int                           { return 0 }
func (f *field) Edit(c platform.EditCommand) bool                        { f.edits = append(f.edits, c); return true }

func TestTextInput(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	one, two := &field{}, &field{}
	h1, h2 := x.App().FocusHandle().TabStop(true), x.App().FocusHandle().TabStop(true)
	input := func(h FocusHandle, f *field) Element {
		p := newProbe()
		p.paint = func(w *Window, _ *App, _ scene.Bounds) { w.HandleInput(h, f) }
		return Div().TrackFocus(h).OnClick(got.click("click")).Child(p)
	}
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().OnAction(func(Save, *Window, *App) { got.add("save") }).Children(input(h1, one), input(h2, two))
	}
	x.App().BindKeys(Bind("cmd-s", Save{}, ""), Bind("s", Save{}, "Nowhere"))
	redraw(x)
	x.Type("lost")
	h1.Focus(x.Window())
	x.Type("as ")
	x.Key("cmd-s")
	if !x.Edit(platform.DeleteBackward) {
		t.Error("the field did not get the command")
	}
	got.expect(t, "actions", "save")
	x.Platform().Send(KeyEvent{Key: "tab", Down: true})
	x.Type("b") // before the next frame
	if one.text != "as " || two.text != "b" || !slices.Equal(one.edits, []platform.EditCommand{platform.DeleteBackward}) {
		t.Errorf("fields %+v and %+v", one, two)
	}
	two.marked = true
	h1.Focus(x.Window())
	if two.marked {
		t.Error("the composition goes on without the focus")
	}
	one.marked = true
	x.Send(platform.FocusEvent{Focused: true})
	if !x.Window().IsActive() || !one.marked {
		t.Error("the window is not active")
	}
	x.Send(platform.FocusEvent{})
	if x.Window().IsActive() || one.marked {
		t.Error("the composition goes on in an inactive window")
	}
}
