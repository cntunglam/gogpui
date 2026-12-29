package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type (
	open   struct{ name string }
	unused struct{}
)

// menuTest is a window with a focused element that handles open, another one, and a
// menu.
type menuTest struct {
	*gpuitest.Test[stage]
	t             *testing.T
	focus, other  gpui.FocusHandle
	top           float32 // of the trigger
	opened        []string
	closeButtonIn bool
}

func openMenuTest(t *testing.T) *menuTest {
	m := &menuTest{t: t, top: 60}
	entries := []gpui.MenuEntry{
		gpui.Separator(), gpui.ActionItem("One", open{"one"}).Checked(true), gpui.ActionItem("Unused", unused{}),
		gpui.ActionItem("Off", open{"off"}).Disabled(true), gpui.Separator(), gpui.ActionItem("Two", open{"two"}), gpui.SystemItem(gpui.QuitItem),
		gpui.SubMenu(gpui.Menu{Title: "More", Items: []gpui.MenuEntry{gpui.ActionItem("Three", open{"three"}), gpui.ActionItem("Four", open{"four"})}}),
	}
	m.Test = openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if m.focus == (gpui.FocusHandle{}) {
			m.focus, m.other = cx.FocusHandle(), cx.FocusHandle()
		}
		return Page(cx).
			Child(gpui.Div().ID("text").H(gpui.Px(20)).TrackFocus(m.focus).OnAction(func(o open, _ *gpui.Window, _ *gpui.App) { m.opened = append(m.opened, o.name) })).
			Child(gpui.Div().ID("other").H(gpui.Px(20)).TrackFocus(m.other)).
			Child(gpui.Div().Absolute().Left(gpui.Px(20)).Top(gpui.Px(m.top)).Child(Menu("file", Button("trigger", "File"), entries...)))
	})
	m.App().BindKeys(gpui.Bind("shift-cmd-t", open{"two"}, ""))
	m.focus.Focus(m.Window())
	m.Step()
	return m
}

func (m *menuTest) isOpen() bool {
	_, err := m.Window().FindElement(gpui.ElementID{Name: "file"}, gpui.ElementID{Name: "popover"})
	return err == nil
}

func (m *menuTest) expect(what string, isOpen bool, opened ...string) {
	m.t.Helper()
	m.Step()
	m.Step()
	if m.isOpen() != isOpen {
		m.t.Errorf("%s: the menu is open: %v", what, !isOpen)
	}
	if !slices.Equal(m.opened, opened) {
		m.t.Errorf("%s: the actions %v ran, want %v", what, m.opened, opened)
	}
	m.opened = nil
	if !isOpen && !m.focus.IsFocused(m.Window()) {
		m.t.Errorf("%s: the focus does not return", what)
	}
}

func TestMenu(t *testing.T) {
	m := openMenuTest(t)
	m.Click("trigger")
	m.expect("a click", true)
	b, trigger := m.Bounds("popover"), m.Bounds("trigger")
	if b.Y != trigger.Y+trigger.H+popoverGap || b.X != trigger.X {
		t.Errorf("below %v, the menu is at %v", trigger, b)
	}
	m.Click("trigger")
	m.expect("another click on the trigger", false)

	m.Click("trigger")
	m.Click("popover", "item/4")
	m.expect("a click on Two", false, "two")
	m.Click("trigger")
	m.Click("popover", "item/1")
	m.Click("popover", "item/2")
	m.expect("clicks on gray entries", true)
	m.Key("escape")
	m.expect("Escape", false)

	m.Click("trigger")
	for _, k := range []string{"down", "down", "enter"} {
		m.Key(k)
	}
	m.expect("Down skips to Two", false, "two")
	m.Click("trigger")
	for _, k := range []string{"up", "down", "space"} { // around the end
		m.Key(k)
	}
	m.expect("the first entry", false, "one")

	m.Click("trigger")
	for _, k := range []string{"end", "right", "down", "enter"} {
		m.Key(k)
	}
	m.expect("an entry of the submenu", false, "four")
	m.Click("trigger")
	for _, k := range []string{"end", "enter", "left", "up", "enter"} {
		m.Key(k)
	}
	m.expect("Left leaves the submenu", false, "two")
	m.Click("trigger")
	m.Hover("popover", "item/5")
	m.Step()
	more, sub := m.Bounds("popover", "item/5"), m.Bounds("popover", "item/5", "menu")
	if sub.X < more.X+more.W || sub.Y > more.Y {
		t.Errorf("the submenu of %v is at %v", more, sub)
	}
	m.Click("popover", "item/5", "menu", "item/0")
	m.expect("a click in the submenu", false, "three")
}

func TestMenuClosesAndFits(t *testing.T) {
	m := openMenuTest(t)
	m.Click("trigger")
	m.Down(scene.Point{X: 390, Y: 290})
	m.Up(scene.Point{X: 390, Y: 290})
	m.expect("a press on nothing", false)

	m.Click("trigger")
	m.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: scene.Point{X: 390, Y: 290}, ClickCount: 1})
	m.expect("a right click", false)

	m.Click("trigger")
	m.Send(platform.FocusEvent{})
	m.expect("a window without the keyboard", false)
	m.Send(platform.FocusEvent{Focused: true})

	m.Click("trigger")
	m.Click("other")
	m.Step()
	if m.isOpen() || !m.other.IsFocused(m.Window()) {
		t.Error("a press on another element does not give it the focus")
	}

	m.top = 260
	redrawStage(m.Test)
	m.Click("trigger")
	b, trigger := m.Bounds("popover"), m.Bounds("trigger")
	if b.Y+b.H != trigger.Y-popoverGap {
		t.Errorf("above %v, the menu is at %v", trigger, b)
	}
	m.Resize(scene.Size{W: 400, H: 90}, 2)
	m.Step()
	if b := m.Bounds("popover"); b.H > 90 {
		t.Errorf("in a low window, the menu is %v", b)
	}
}

func TestShortcutText(t *testing.T) {
	for _, c := range []struct{ keys, want string }{{"cmd-p", "⌘P"}, {"ctrl-alt-shift-cmd-left", "⌃⌥⇧⌘←"}, {"f5", "F5"}} {
		e, err := gpui.ParseKey(c.keys)
		if got := shortcutText(e); err != nil || got != c.want {
			t.Errorf("%s is %q (%v), want %q", c.keys, got, err, c.want)
		}
	}
}

// A menu in a popover closes alone, and a press in it keeps the popover open.
func TestPopoverWithAMenuInside(t *testing.T) {
	var closeIt func()
	ran := 0
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		return Page(cx).P(gpui.Px(10)).ItemsStart().
			OnAction(func(open, *gpui.Window, *gpui.App) { ran++ }).
			Child(Popover("info", gpui.Div().ID("label").Child(gpui.Text("Info")), func(close func(), _ *gpui.Window, _ *gpui.App) gpui.Element {
				closeIt = close
				return gpui.Div().W(gpui.Px(80)).H(gpui.Px(60)).Child(Menu("inner", Button("more", "More"), gpui.ActionItem(strings.Repeat("Long ", 8), open{})))
			}))
	})
	isOpen := func(path ...gpui.ElementID) bool {
		x.Step()
		_, err := x.Window().FindElement(path...)
		return err == nil
	}
	outer, inner := gpui.ElementID{Name: "label"}, gpui.ElementID{Name: "more"}
	menu := gpui.ElementID{Name: "item", Index: 0}
	if !isOpen(outer) || isOpen(inner) {
		t.Fatal("the popover does not start closed")
	}
	x.Click("info")
	x.Click("more")
	if !isOpen(menu) {
		t.Fatal("the inner menu does not open")
	}
	x.Key("escape")
	if isOpen(menu) || !isOpen(inner) {
		t.Error("Escape does not close only the inner menu")
	}
	x.Click("more")
	b := x.Bounds("popover", "popover", "item/0")
	at := scene.Point{X: b.X + b.W - 5, Y: b.Y + 5} // beside the outer popover
	x.Down(at)
	if !isOpen(inner) {
		t.Error("a press in the inner menu closes the popover")
	}
	x.Up(at)
	if ran != 1 || isOpen(menu) || !isOpen(inner) {
		t.Errorf("the entry ran %d times", ran)
	}
	closeIt()
	if isOpen(inner) {
		t.Error("close leaves the popover open")
	}
	x.Window().FocusNext()
	x.Key("space")
	if !isOpen(inner) {
		t.Error("Space does not open the popover")
	}
}

// Two events can arrive before the next frame.
func TestMenuBetweenFrames(t *testing.T) {
	m := openMenuTest(t)
	send := func(k platform.MouseKind, p scene.Point) {
		m.Platform().Send(platform.MouseEvent{Kind: k, Position: p, ClickCount: 1})
	}
	openSubmenu := func() (two, four scene.Point) {
		m.Click("trigger")
		m.Hover("popover", "item/5")
		m.Step()
		return middle(m.Bounds("popover", "item/4")), middle(m.Bounds("popover", "item/5", "menu", "item/1"))
	}
	two, four := openSubmenu()
	send(platform.MouseMove, two)
	send(platform.MouseMove, four)
	m.expect("the mouse leaves a submenu", true)
	m.Key("escape")

	two, four = openSubmenu()
	m.Platform().Send(platform.KeyEvent{Key: "left", Down: true})
	send(platform.MouseMove, four)
	send(platform.MouseDown, four)
	send(platform.MouseUp, four)
	m.expect("a click in a submenu that Left has closed", true)

	for range 2 {
		send(platform.MouseDown, two)
		send(platform.MouseUp, two)
	}
	m.expect("two clicks", false, "two")
}

func TestMenuTab(t *testing.T) {
	m := openMenuTest(t)
	m.Click("trigger")
	for _, k := range []string{"tab", "tab", "tab", "shift-tab", "enter"} {
		m.Key(k)
	}
	m.expect("Tab", false, "two")
}

func TestMenuLeavesOutEntries(t *testing.T) {
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		quit := gpui.SystemItem(gpui.QuitItem)
		return Page(cx).Child(Menu("m", Button("b", "Menu"), quit, gpui.Separator(), gpui.ActionItem("One", unused{}), gpui.Separator(), quit,
			gpui.Separator(), gpui.ActionItem("Two", unused{}), gpui.Separator(), quit))
	})
	x.Click("b")
	x.Step()
	one, two := x.Bounds("item/0"), x.Bounds("item/2")
	if two.Y-one.Y != 24+11 {
		t.Errorf("one line should be between the entries at %v and %v", one, two)
	}
}

func TestMenuActsInItsWindow(t *testing.T) {
	m, elsewhere := openMenuTest(t), 0
	_, err := m.App().OpenWindow[stage, *stage](gpui.WindowOptions{Size: scene.Size{W: 200, H: 200}}, func(*gpui.Window, *gpui.Context[stage]) stage {
		return stage{func(_ *gpui.Window, cx *gpui.App) gpui.Element {
			return Page(cx).OnAction(func(open, *gpui.Window, *gpui.App) { elsewhere++ })
		}}
	})
	if err != nil {
		t.Fatal(err)
	}
	m.Platform().Front(m.Window().Platform())
	m.Send(platform.FocusEvent{})
	m.Step()
	if m.Window().IsActive() {
		t.Fatal("the window is in front")
	}
	m.Click("trigger")
	m.Click("popover", "item/4")
	m.expect("an entry in a window behind another", false, "two")
	if elsewhere != 0 {
		t.Error("the action runs in the other window")
	}
}

func TestMenuWhileTheSystemChanges(t *testing.T) {
	m := openMenuTest(t)
	m.Click("trigger")
	dark := platform.PlatformAppearance{Dark: true}
	m.Platform().SetAppearance(dark)
	m.Step()
	m.Step()
	if want := inScene(MacTheme(dark).Raised); !m.isOpen() || boxOf(m.Test, "popover").Background.Color0 != want {
		t.Error("the open menu does not become dark")
	}
}

func TestMenuClosesWhenTheFocusLeaves(t *testing.T) {
	m := openMenuTest(t)
	for name, leave := range map[string]func(){
		"another element": func() { m.other.Focus(m.Window()) },
		"nothing":         func() { m.Window().Blur() },
		"the same element": func() {
			DismissPopovers(m.Window(), m.App())
			m.focus.Focus(m.Window())
		},
	} {
		m.Click("trigger")
		if m.Step(); !m.isOpen() {
			t.Fatal("the menu does not open")
		}
		leave()
		focus := m.Window().Focused()
		for range 3 {
			m.Step()
		}
		if m.isOpen() || m.Window().Focused() != focus {
			t.Errorf("the focus moves to %s: the menu is open: %v, the focus stays: %v", name, m.isOpen(), m.Window().Focused() == focus)
		}
		m.focus.Focus(m.Window())
		m.Step()
	}
	m.Click("trigger")
	m.Step()
	DismissPopovers(m.Window(), m.App())
	if !m.focus.IsFocused(m.Window()) {
		t.Error("the focus is not back at once")
	}
	m.expect("dismissed", false)
	m.Click("trigger")
	m.Step()
	other, err := m.App().OpenWindow[stage, *stage](gpui.WindowOptions{Size: scene.Size{W: 200, H: 200}}, func(*gpui.Window, *gpui.Context[stage]) stage {
		return stage{func(_ *gpui.Window, cx *gpui.App) gpui.Element { return Page(cx) }}
	})
	if err != nil {
		t.Fatal(err)
	}
	DismissPopovers(other, m.App())
	if m.focus.IsFocused(m.Window()) {
		t.Error("dismissing in another window closes the menu")
	}
	redrawStage(m.Test)
	m.expect("dismissed in another window", true)
}

func TestDismissNestedPopovers(t *testing.T) {
	var focus, inside gpui.FocusHandle
	last := true
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if focus == (gpui.FocusHandle{}) {
			focus, inside = cx.FocusHandle(), cx.FocusHandle()
		}
		return Page(cx).Child(gpui.Div().Size(gpui.Px(20)).TrackFocus(focus)).
			Child(Popover("outer", Button("b", "Open"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
				return Popover("inner", Button("more", "More"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
					d := gpui.Div()
					if last {
						d.Child(gpui.Div().ID("last").Size(gpui.Px(20)).TrackFocus(inside))
					}
					return d
				})
			}))
	})
	focus.Focus(x.Window())
	x.Step()
	open := func() int { return len(gpui.Global[openPopovers](x.App()).open) }
	openBoth := func() {
		x.Click("b")
		x.Step()
		x.Click("more")
		if x.Step(); open() != 2 {
			t.Fatalf("%d popovers are open", open())
		}
		inside.Focus(x.Window())
		x.Step()
	}
	openBoth()
	last = false // the control with the focus goes away
	redrawStage(x)
	x.Step()
	if x.Step(); open() != 2 {
		t.Errorf("%d popovers stay open without the focused control", open())
	}
	x.Key("escape")
	if x.Step(); open() != 1 {
		t.Errorf("after Escape, %d popovers are open", open())
	}
	last = true
	DismissPopovers(x.Window(), x.App())
	x.Step()
	openBoth()
	if DismissPopovers(x.Window(), x.App()); open() != 0 || !focus.IsFocused(x.Window()) {
		t.Errorf("%d popovers stay open, the focus is back: %v", open(), focus.IsFocused(x.Window()))
	}
	x.Step()
	openBoth()
	if x.Window().Close(); open() != 0 {
		t.Errorf("%d popovers of a closed window stay", open())
	}
}

// The content may change to controls that no frame has shown yet.
func TestPopoverKeepsNewFocus(t *testing.T) {
	second := false
	var focus gpui.FocusHandle
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if focus == (gpui.FocusHandle{}) {
			focus = cx.FocusHandle()
		}
		return Page(cx).Child(Popover("p", Button("b", "Open"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
			d := gpui.Div().Child(Button("next", "Next"))
			if second {
				d.Child(gpui.Div().ID("late").Size(gpui.Px(20)).TrackFocus(focus))
			}
			return d
		}))
	})
	x.Click("b")
	x.Step()
	second = true
	focus.Focus(x.Window())
	redrawStage(x)
	x.Step()
	if _, err := x.Window().FindElement(gpui.ElementID{Name: "popover"}); err != nil || !focus.IsFocused(x.Window()) {
		t.Errorf("the popover closes: %v", err)
	}
	second = false // the control with the focus goes away
	redrawStage(x)
	x.Step()
	x.Step()
	if _, err := x.Window().FindElement(gpui.ElementID{Name: "popover"}); err != nil {
		t.Errorf("the popover closes with its control: %v", err)
	}
	x.Key("escape")
	x.Step()
	if _, err := x.Window().FindElement(gpui.ElementID{Name: "popover"}); err == nil {
		t.Error("Escape does not close the popover whose control went away")
	}
}

func TestPopoversAndNativeViews(t *testing.T) {
	var native *gpui.NativeView
	x := openStage(t, func(w *gpui.Window, cx *gpui.App) gpui.Element {
		d := Page(cx).Child(Menu("m", Button("b", "Menu"), gpui.ActionItem("One", unused{})))
		if native != nil {
			d.Child(gpui.Div().ID("native").Absolute().Left(gpui.Px(250)).Top(gpui.Px(200)).Size(gpui.Px(60)).Child(native.Element()))
		}
		return d
	})
	native, err := gpui.NewNativeView(7, x.Window())
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	redrawStage(x)
	x.Click("b")
	x.Step()
	x.Click("native")
	x.Step()
	x.Step()
	if _, err := x.Window().FindElement(gpui.ElementID{Name: "popover"}); err == nil {
		t.Error("a press on a native view leaves the menu open")
	}
	if !native.FocusHandle().IsFocused(x.Window()) {
		t.Error("the native view does not keep the focus")
	}
}

// A menu that closes leaves the selection of a text field alone.
func TestMenuKeepsTheSelection(t *testing.T) {
	for _, lines := range []int{1, 3} {
		for how, want := range map[string]string{"escape": "Xllo world", "cut": "Xllo world", "trigger": "Xllo world"} {
			var in gpui.Entity[TextInput]
			x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
				if in == (gpui.Entity[TextInput]{}) {
					in = NewTextInput(cx)
					in.Read(cx).Lines(1, lines)
				}
				return Page(cx).Child(gpui.ViewOf(in)).Child(gpui.Div().Flex().Child(Menu("m", Button("b", "Edit"), gpui.ActionItem("Cut", Cut{}))))
			})
			f := in.Read(x.App())
			f.FocusHandle().Focus(x.Window())
			x.Step()
			x.Type("hello world")
			x.Edit(gpui.MoveToLineStart)
			x.Edit(gpui.MoveRight | gpui.Selecting)
			x.Edit(gpui.MoveRight | gpui.Selecting)
			x.Click("b")
			x.Step()
			switch how {
			case "escape":
				x.Key("escape")
			case "cut":
				if x.Click("popover", "item/0"); f.Value() != "llo world" {
					t.Errorf("%d lines: Cut leaves %q", lines, f.Value())
				}
			case "trigger":
				x.Click("b")
			}
			x.Step()
			if x.Type("X"); f.Value() != want {
				t.Errorf("%d lines, %s: typing gives %q, want %q", lines, how, f.Value(), want)
			}
		}
	}
}

func TestPopoverWithAField(t *testing.T) {
	var in gpui.Entity[TextInput]
	behind, done, off := 0, 0, false
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if in == (gpui.Entity[TextInput]{}) {
			in = NewTextInput(cx)
		}
		return Page(cx).
			Child(Popover("p", Button("b", "Rename").Disabled(off), func(func(), *gpui.Window, *gpui.App) gpui.Element {
				return gpui.Div().W(gpui.Px(100)).Child(gpui.ViewOf(in)).Child(Button("ok", "OK").OnClick(func(*gpui.Window, *gpui.App) { done++ }))
			})).
			Child(Button("behind", "Behind").OnClick(func(*gpui.Window, *gpui.App) { behind++ }))
	})
	isOpen := func() bool {
		x.Step()
		_, err := x.Window().FindElement(gpui.ElementID{Name: "popover"})
		return err == nil
	}
	x.Click("b")
	x.Step()
	x.Type("abc")
	if v := in.Read(x.App()).Value(); v != "abc" {
		t.Errorf("typing in the new popover gives %q", v)
	}
	for range 3 { // the button, the field, the button
		x.Key("tab")
	}
	x.Key("space")
	x.Key("shift-tab")
	if x.Type("d"); done != 1 || behind != 0 || in.Read(x.App()).Value() != "d" {
		t.Errorf("Tab leaves the popover: %d clicks inside, %d behind, the text %q", done, behind, in.Read(x.App()).Value())
	}
	if x.Key("escape"); isOpen() {
		t.Error("Escape leaves the popover open")
	}
	x.Click("b")
	off = true
	redrawStage(x)
	if x.Click("b"); isOpen() {
		t.Error("a click on the trigger that is off now leaves the popover open")
	}
}

// The focus returns when an open popover vanishes with its trigger.
func TestPopoverVanishes(t *testing.T) {
	show := true
	var focus gpui.FocusHandle
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if focus == (gpui.FocusHandle{}) {
			focus = cx.FocusHandle()
		}
		d := Page(cx).Child(gpui.Div().H(gpui.Px(20)).TrackFocus(focus))
		if show {
			d.Child(Popover("outer", Button("b", "Item"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
				return Popover("inner", Button("more", "More"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
					return Button("delete", "Delete").OnClick(func(w *gpui.Window, _ *gpui.App) { show = false; w.Refresh() })
				})
			}))
		}
		return d
	})
	for range 20 { // in any order of the two popovers
		show = true
		focus.Focus(x.Window())
		redrawStage(x)
		x.Click("b")
		x.Step()
		x.Click("more")
		x.Step()
		x.Click("delete")
		if x.RunUntilParked(); !focus.IsFocused(x.Window()) {
			t.Fatal("the focus does not return")
		}
	}
}

func TestMenusCostLittle(t *testing.T) {
	if gpui.Debug { // whose checks allocate
		t.Skip("counts allocations")
	}
	entries := []gpui.MenuEntry{gpui.ActionItem("One", unused{})}
	tabs := slices.Repeat([]Tab{{Label: "Tab", Dot: true, Closable: true}}, 20)
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		d := Page(cx).Child(Tabs("tabs", 3, tabs...))
		for i := range 30 {
			d.Child(gpui.Div().ID("row", i).Child(Menu("menu", Button("more", "More"), entries...)))
		}
		return d
	})
	redrawStage(x)
	redrawStage(x)
	if n := testing.AllocsPerRun(50, func() { redrawStage(x) }); n > 20 {
		t.Errorf("a frame with 20 tabs and 30 menus has %v allocations", n)
	}
}

// The content can choose what gets the focus, before or after it calls close.
func TestPopoverMovesTheFocus(t *testing.T) {
	for _, closeFirst := range []bool{false, true} {
		var in gpui.Entity[TextInput]
		x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
			if in == (gpui.Entity[TextInput]{}) {
				in = NewTextInput(cx)
			}
			return Page(cx).Child(gpui.ViewOf(in)).Child(Popover("p", Button("b", "Open"), func(close func(), _ *gpui.Window, _ *gpui.App) gpui.Element {
				return Button("edit", "Edit name").OnClick(func(w *gpui.Window, cx *gpui.App) {
					if closeFirst {
						close()
					}
					in.Read(cx).FocusHandle().Focus(w)
					close()
				})
			}))
		})
		x.Click("b")
		x.Step()
		x.Click("edit")
		x.RunUntilParked()
		if !in.Read(x.App()).FocusHandle().IsFocused(x.Window()) {
			t.Errorf("close first: %v: the field does not have the focus", closeFirst)
		}
	}
}

type stopIt struct{}

// A binding for something inside a popover comes before the popover, which comes before
// those for the whole window, in whatever order the app adds them.
func TestEscapeBindingsInAPopover(t *testing.T) {
	for _, late := range []bool{false, true} {
		for context, want := range map[string]string{"": "closed", "TextInput": "action", "Popover": "action", "Outside": "closed"} {
			ran := 0
			var in gpui.Entity[TextInput]
			x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
				if in == (gpui.Entity[TextInput]{}) {
					in = NewTextInput(cx)
				}
				return Page(cx).KeyContext("Outside").OnAction(func(stopIt, *gpui.Window, *gpui.App) { ran++ }).
					Child(Popover("p", Button("b", "Rename"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
						return gpui.Div().W(gpui.Px(100)).Child(gpui.ViewOf(in))
					}))
			})
			bind := func() { x.App().BindKeys(gpui.Bind("escape", stopIt{}, context)) }
			if !late {
				bind()
			}
			x.Click("b")
			x.Step()
			in.Read(x.App()).FocusHandle().Focus(x.Window())
			x.Step()
			if late {
				bind()
			}
			x.Key("escape")
			x.Step()
			_, err := x.Window().FindElement(gpui.ElementID{Name: "popover"})
			if closed := err != nil; closed != (want == "closed") || (ran == 1) != (want == "action") {
				t.Errorf("context %q, late %v: closed %v, the action ran %d times", context, late, closed, ran)
			}
		}
	}
}

// Escape belongs to an open popover, whatever the app does with it and wherever the
// focus is inside.
func TestEscapeInAPopoverOfAnApp(t *testing.T) {
	stopped := 0
	in := map[string]gpui.Entity[TextInput]{}
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if len(in) == 0 {
			in["outer"], in["inner"] = NewTextInput(cx), NewTextInput(cx)
			cx.BindKeys(gpui.Bind("escape", stopIt{}, ""))
		}
		field := func(name string) gpui.Element { return gpui.Div().W(gpui.Px(100)).Child(gpui.ViewOf(in[name])) }
		return Page(cx).OnAction(func(stopIt, *gpui.Window, *gpui.App) { stopped++ }).
			Child(Popover("p", Button("b", "Rename"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
				return gpui.Div().Child(field("outer")).Child(Popover("q", Button("c", "More"), func(func(), *gpui.Window, *gpui.App) gpui.Element {
					return field("inner")
				}))
			}))
	})
	opened := func() (n int) {
		x.Step()
		for _, f := range in {
			if f.Read(x.App()).FocusHandle().IsFocused(x.Window()) {
				n++
			}
		}
		return n
	}
	x.Click("b")
	x.Step()
	in["outer"].Read(x.App()).FocusHandle().Focus(x.Window())
	x.Click("c")
	x.Step()
	in["inner"].Read(x.App()).FocusHandle().Focus(x.Window())
	if opened() != 1 {
		t.Fatal("the field in the inner popover has no focus")
	}
	for i := range 2 {
		if x.Key("escape"); stopped != 0 {
			t.Fatalf("Escape %d reaches the app", i+1)
		}
		in["outer"].Read(x.App()).FocusHandle().Focus(x.Window())
		x.Step()
	}
	if _, err := x.Window().FindElement(gpui.ElementID{Name: "popover"}); err == nil {
		t.Error("the popover is still open")
	}
	x.Click("b")
	x.Key("escape")
	x.Step()
	if x.Key("escape"); stopped != 1 {
		t.Errorf("without a popover, Escape reaches the app %d times", stopped)
	}
}
