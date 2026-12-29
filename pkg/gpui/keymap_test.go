package gpui_test

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
)

type (
	Save struct{}
	Go   struct{ Line int }
)

func TestActions(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	h := x.App().FocusHandle()
	pass := false
	shown := true
	on := func(name string) func(Save, *Window, *App) {
		return func(_ Save, _ *Window, cx *App) {
			got.add(name)
			if pass {
				cx.Propagate()
			}
		}
	}
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().OnAction(on("root")).OnAction(func(g Go, _ *Window, _ *App) { got.add(fmt.Sprint("go ", g.Line)) }).
			OnKeyDown(func(e KeyEvent, _ *Window, _ *App) { got.add("key " + e.Key) }).
			Child(Div().OnAction(on("side"))).
			When(shown, func(d *DivElement) {
				d.Child(Div().OnAction(on("middle")).Child(Div().TrackFocus(h)))
			})
	}
	x.App().BindKeys(Bind("cmd-s", Save{}, ""), Bind("g", Go{7}, ""), Bind("ctrl--", Go{8}, ""))
	h.Focus(x.Window())
	redraw(x)
	if !x.Key("cmd-s") {
		t.Error("the key was not handled")
	}
	got.expect(t, "the nearest handler", "middle")
	pass = true
	x.Key("cmd-s")
	got.expect(t, "every handler passes it on", "middle", "root", "key s")
	x.Key("g")
	x.Key("ctrl--")
	got.expect(t, "arguments", "go 7", "go 8")
	if x.Key("cmd-shift-s") {
		t.Error("an unbound key was handled")
	}
	got.expect(t, "another combination", "key s")
	pass = false
	x.Window().DispatchAction(Save{})
	got.expect(t, "DispatchAction", "middle")
	shown = false
	redraw(x)
	x.Key("cmd-s")
	got.expect(t, "the focused element is gone", "root")
	x.Window().Blur()
	x.Step()
	x.Key("cmd-s")
	got.expect(t, "without a focus", "root")
}

func TestBindingPrecedence(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	h := x.App().FocusHandle()
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().KeyContext("Workspace os=macos").OnAction(func(g Go, _ *Window, _ *App) { got.add(fmt.Sprint(g.Line)) }).Child(
			Div().KeyContext("Pane").Child(Div().KeyContext("Editor mode = full").TrackFocus(h).TabStop(true)))
	}
	h.Focus(x.Window())
	redraw(x)
	n := 0
	for _, c := range []struct {
		context string
		applies bool
	}{
		{"Editor", true}, {"Workspace", true}, {"Menu", false}, {"mode == full", true}, {"mode == half", false},
		{"mode != half", true}, {"Editor && mode != full", false}, {"!Menu", true}, {"!Workspace", false},
		{"Editor && !Menu", true}, {"Menu || Editor", true}, {"Menu || mode == half", false}, {"Workspace > Editor", true},
		{"Workspace > Pane > Editor", true}, {"Editor > Pane", false}, {"Workspace > !Menu", true},
		{"(Menu || Pane) > (Editor && mode == full)", true}, {" Menu||Pane&&Editor ", false}, {"os == macos", true},
		{"Workspace > Editor || Terminal", true}, {"Menu > Editor || Editor", false}, {"Workspace > Editor && !Menu", true},
		{"Pane > Workspace || Editor", true}, {"missing != x", true}, {"Workspace > !Pane", false}, {"Workspace > Pane > !Workspace", true},
		{"(Workspace > Pane) && !Menu", true},
	} {
		n++
		key := fmt.Sprintf("f%d", n)
		x.App().BindKeys(Bind(key, Go{n}, c.context))
		x.Key(key)
		if applies := len(got) == 1; applies != c.applies {
			t.Errorf("%q applies: %v, want %v", c.context, applies, c.applies)
		}
		got = nil
	}
	x.App().BindKeys(Bind("a", Go{1}, "Editor"), Bind("a", Go{2}, "Workspace"))
	x.Key("a")
	got.expect(t, "the deeper context wins", "1")
	x.App().BindKeys(Bind("a", Go{3}, "Editor"))
	x.Key("a")
	got.expect(t, "the later binding wins", "3")
	x.App().BindKeys(Bind("tab", Go{4}, "Workspace"))
	x.Key("tab")
	got.expect(t, "tab can be bound", "4")
}

func TestMalformedBindings(t *testing.T) {
	x := show(t, func() Element { return Div() })
	for _, b := range []KeyBinding{Bind("", Save{}, ""), Bind("cmd-", Save{}, ""), Bind("hyper-x", Save{}, "")} {
		mustPanic(t, "key combination", func() { x.App().BindKeys(b) })
	}
	for _, c := range []string{"(", "Editor)", "a &&", "a b", "== x", "a == ", "!", "a & b", " "} {
		mustPanic(t, "binding context", func() { x.App().BindKeys(Bind("a", Save{}, c)) })
	}
}

func TestActionHandlersMayChangeEverything(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	act := func(*Window) {}
	x.Root().build = func(*Window, *Context[screen]) Element {
		return Div().OnAction(func(Save, *Window, *App) { got.add("outer") }).Child(
			Div().TabIndex(0).OnAction(func(_ Save, w *Window, cx *App) { got.add("inner"); act(w); cx.Propagate() }))
	}
	x.App().BindKeys(Bind("cmd-s", Save{}, ""))
	redraw(x)
	x.Key("tab")
	act = func(*Window) { redraw(x); redraw(x) }
	x.Key("cmd-s")
	got.expect(t, "the tree was replaced", "inner")
	act = func(w *Window) { w.Close() }
	x.Key("cmd-s")
	got.expect(t, "the window was closed", "inner")
}

func TestDefaultKeys(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().KeyContext("Outer").OnAction(func(Save, *Window, *App) { got.add("save") }).OnAction(func(Quit, *Window, *App) { got.add("quit") }).
			Child(Div().KeyContext("Inner").TabIndex(0))
	})
	for range 2 {
		x.App().BindDefaultKeys("test", Bind("cmd-k", Save{}, "Inner"), Bind("tab", Save{}, "Inner"))
	}
	x.App().BindDefaultKeys("test", Bind("cmd-j", Save{}, ""))
	x.Key("cmd-k")
	got.expect(t, "outside of the context")
	x.Key("tab")
	x.Key("cmd-k")
	x.Key("tab")
	got.expect(t, "a default key", "save", "save")
	if x.Key("cmd-j") {
		t.Error("the second call for an owner adds bindings")
	}
	x.App().BindKeys(Bind("cmd-k", Quit{}, "Outer"))
	x.Key("cmd-k")
	got.expect(t, "a key of the app", "quit")
}

func TestCanceledHandlers(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	a := x.App()
	var first, second *Subscription
	first = a.OnAction(func(Save, *App) { got.add("first") })
	second = a.OnAction(func(_ Save, cx *App) { got.add("second"); cx.Propagate() })
	last := a.OnAction(func(_ Save, cx *App) { got.add("last"); cx.Propagate() })
	a.DispatchAction(Save{})
	got.expect(t, "all", "last", "second", "first")
	last.Cancel()
	last.Cancel()
	a.DispatchAction(Save{})
	got.expect(t, "without the last", "second", "first")

	a.OnAction(func(_ Save, cx *App) { got.add("cancels"); second.Cancel(); cx.Propagate() })
	a.DispatchAction(Save{})
	got.expect(t, "canceled while the action runs", "cancels", "first")
	if !a.CanRun(Save{}) || a.CanRun(Go{}) {
		t.Error("wrong actions can run")
	}
	only := a.OnAction(func(Go, *App) {})
	only.Cancel()
	if a.CanRun(Go{}) {
		t.Error("an action without a handler can run")
	}
	first.Cancel()
	a.DispatchAction(Save{})
	got.expect(t, "the rest", "cancels")
}

func TestCanceledHandlerIsFreed(t *testing.T) {
	x := show(t, func() Element { return Div() })
	freed := make(chan bool, 1)
	s := func() *Subscription {
		v := new([1 << 16]byte)
		runtime.AddCleanup(v, func(c chan bool) { c <- true }, freed)
		return x.App().OnAction(func(Save, *App) { v[0]++ })
	}()
	s.Cancel()
	for range 100 {
		runtime.GC()
		select {
		case <-freed:
			runtime.KeepAlive(s)
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Error("the function of a canceled handler stays in memory")
}

func TestCanceledKeys(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	a := x.App()
	a.OnAction(func(Save, *App) { got.add("save") })
	a.OnAction(func(g Go, _ *App) { got.add(fmt.Sprint("go ", g.Line)) })
	a.BindKeys(Bind("cmd-s", Save{}, ""))
	shared := []KeyBinding{Bind("cmd-s", Go{1}, ""), Bind("cmd-g", Go{2}, "")}
	one, two := a.BindKeys(shared...), a.BindKeys(shared...)
	a.SetMenus(Menu{Title: "File", Items: []MenuEntry{ActionItem("Go", Go{2})}})
	x.Step()
	if e, _ := x.Platform().MenuItem("File", "Go"); e.Shortcut.Key != "g" {
		t.Errorf("the menu shows %v", e.Shortcut)
	}
	x.Key("cmd-s")
	got.expect(t, "the binding added last", "go 1")
	two.Cancel()
	x.Key("cmd-s")
	x.Key("cmd-g")
	got.expect(t, "the same bindings from another call", "go 1", "go 2")
	one.Cancel()
	one.Cancel()
	x.Key("cmd-s")
	x.Key("cmd-g")
	got.expect(t, "the binding below", "save")
	x.Step()
	if e, _ := x.Platform().MenuItem("File", "Go"); e.Shortcut.Key != "" {
		t.Errorf("the menu shows %v for an action without a key", e.Shortcut)
	}
}
