package gpui_test

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type openFile struct{ name string }

func TestMenuItems(t *testing.T) {
	var got log
	handles, focus := true, FocusHandle{}
	x := show(t, func() Element {
		return Div().OnAction(func(a openFile, _ *Window, _ *App) { got.add("outer " + a.name) }).
			Child(Div().TrackFocus(focus).Size(20).When(handles, func(d *DivElement) {
				d.OnAction(func(a openFile, _ *Window, cx *App) {
					got.add("inner " + a.name)
					if a.name == "b" {
						cx.Propagate()
					}
				})
			}))
	})
	focus = x.App().FocusHandle()
	a, p := x.App(), x.Platform()
	x.Send(platform.FocusEvent{Focused: true})
	a.SetMenus(AppMenu(), Menu{Title: "File", Items: []MenuEntry{
		ActionItem("A", openFile{"a"}), ActionItem("B", openFile{"b"}).Checked(true), Separator(),
		SubMenu(Menu{Title: "More", Items: []MenuEntry{ActionItem("C", openFile{"c"}), ActionItem("Off", openFile{"d"}).Disabled(true)}}),
		SubMenu(Menu{Title: "Closed", Disabled: true, Items: []MenuEntry{ActionItem("E", openFile{"e"})}}),
		ActionItem("Save", Save{}),
	}})
	redraw(x)
	focus.Focus(x.Window())
	x.Step()
	for _, c := range []struct {
		path []string
		want []string
	}{
		{[]string{"File", "A"}, []string{"inner a"}},
		{[]string{"File", "B"}, []string{"inner b", "outer b"}},
		{[]string{"File", "More", "C"}, []string{"inner c"}},
		{[]string{"File", "More", "Off"}, nil},
		{[]string{"File", "Closed", "E"}, nil},
		{[]string{"File", "Save"}, nil},
	} {
		got = nil
		if enabled := p.ChooseMenuItem(c.path...); enabled != (c.want != nil) || !slices.Equal(got, c.want) {
			t.Errorf("%v: enabled %v, ran %v, want %v", c.path, enabled, got, c.want)
		}
	}
	if e, _ := p.MenuItem("File", "B"); !e.Checked {
		t.Error("B has no check mark")
	}

	// The application handles what no element does.
	got = nil
	a.OnAction(func(Save, *App) { got.add("first") })
	a.OnAction(func(_ Save, cx *App) { got.add("second"); cx.Propagate() })
	a.OnAction(func(f openFile, _ *App) { got.add("app " + f.name) })
	if !p.ChooseMenuItem("File", "Save") || !p.ChooseMenuItem("File", "A") {
		t.Error("an item is gray")
	}
	got.expect(t, "in the application", "second", "first", "inner a")
	x.Window().Close()
	if !p.ChooseMenuItem("File", "A") {
		t.Error("an item is gray without a window")
	}
	got.expect(t, "without a window", "app a")
}

func TestMenuShortcuts(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().KeyContext("Page").OnAction(func(a openFile, _ *Window, _ *App) { got.add(a.name) }).
			OnKeyDown(func(e KeyEvent, _ *Window, _ *App) { got.add("key " + e.Key) })
	})
	a, p := x.App(), x.Platform()
	x.Send(platform.FocusEvent{Focused: true})
	a.SetMenus(Menu{}, Menu{Title: "File", Items: []MenuEntry{ActionItem("A", openFile{"a"}), ActionItem("B", openFile{"b"})}}, EditMenu())
	shortcut := func(path ...string) KeyEvent {
		x.Step()
		e, _ := p.MenuItem(path...)
		return e.Shortcut
	}
	if k := shortcut("File", "A"); k != (KeyEvent{}) {
		t.Errorf("A shows %+v", k)
	}
	if k := shortcut("Edit", "Redo"); k != (KeyEvent{Key: "z", Modifiers: platform.ModCommand | platform.ModShift}) {
		t.Errorf("Redo shows %+v", k)
	}
	a.BindKeys(Bind("cmd-1", openFile{"a"}, "Page"), Bind("cmd-2", openFile{"b"}, "Elsewhere"))
	if k := shortcut("File", "A"); k != (KeyEvent{Key: "1", Modifiers: platform.ModCommand}) {
		t.Errorf("A shows %+v", k)
	}
	a.BindKeys(Bind("cmd-shift-a", openFile{"a"}, ""))
	if k := shortcut("File", "A"); k != (KeyEvent{Key: "a", Modifiers: platform.ModCommand | platform.ModShift}) {
		t.Errorf("A shows %+v after a new binding", k)
	}
	x.Key("cmd-shift-a")
	x.Key("cmd-1") // still bound, but not shown
	got.expect(t, "through the keymap", "a", "a")
	got = nil
	x.Key("cmd-2") // no binding here, so the menu runs it
	got.expect(t, "through the menu", "key 2", "b")
	got = nil
	x.Key("cmd-z") // nothing undoes
	got.expect(t, "a gray item", "key z")
}

func TestStandardMenus(t *testing.T) {
	x := show(t, func() Element { return Div() })
	menus := x.Platform().Menus()
	if len(menus) != 3 || menus[1].Title != "Edit" || menus[2].Title != "Window" || menus[0].Entries[len(menus[0].Entries)-1].System != QuitItem {
		t.Errorf("menus %+v", menus)
	}
	if _, enabled := x.Platform().MenuItem("Edit", "Copy"); enabled {
		t.Error("Copy is on although nothing copies")
	}
	x.App().SetMenus(Menu{Title: "App", Items: []MenuEntry{ActionItem("Quit", Quit{})}})
	if e, enabled := x.Platform().MenuItem("App", "Quit"); !enabled || e.Shortcut.Key != "q" {
		t.Errorf("Quit is %v with %+v", enabled, e.Shortcut)
	}
	x.Key("cmd-q")
	if x.Platform().Quits() != 1 {
		t.Errorf("quit %d times", x.Platform().Quits())
	}
}

func TestPanels(t *testing.T) {
	x := show(t, func() Element { return Div() })
	a, p := x.App(), x.Platform()
	x.Send(platform.FocusEvent{Focused: true})
	var got log
	opened := func(paths []string, err error) {
		if err != nil {
			t.Error(err)
		}
		got.add("open")
		for _, s := range paths {
			got.add(s)
		}
	}
	saved := func(path string, err error) {
		if err != nil {
			t.Error(err)
		}
		got.add("save " + path)
	}
	o := OpenOptions{Folders: true, Multiple: true, Folder: "/a", Message: "Choose"}
	a.OpenPanel(o, opened)
	a.OpenPanel(OpenOptions{}, opened)
	a.SavePanel(SaveOptions{Name: "Tiếng Việt.txt"}, saved)
	a.SavePanel(SaveOptions{}, saved)
	if first, ok := p.Panel().(OpenOptions); !ok || !first.Folders || first.Folder != "/a" {
		t.Errorf("the panel has %+v", p.Panel())
	}
	p.ChoosePaths("/a/1", "/a/2")
	p.ChoosePaths()
	p.ChoosePaths("/b")
	p.ChoosePaths()
	got.expect(t, "panels", "open", "/a/1", "/a/2", "open", "save /b", "save ")

	got = nil
	answer := func(i int) { got.add([]string{"yes", "no"}[i]) }
	x.Window().Prompt(PromptCritical, "Delete?", "It is gone then.", []string{"Yes", "No"}, answer)
	if q, ok := p.Panel().(platform.Prompt); !ok || q.Level != PromptCritical || q.Detail != "It is gone then." || len(q.Buttons) != 2 {
		t.Errorf("the question is %+v", p.Panel())
	}
	p.ChooseButton(1)
	got.expect(t, "a question", "no")

	got = nil
	x.Send(platform.FocusEvent{})
	other, err := a.OpenWindow(WindowOptions{Size: scene.Size{W: 100, H: 100}}, func(*Window, *Context[screen]) screen {
		return screen{build: func(*Window, *Context[screen]) Element { return Div() }}
	})
	if err != nil {
		t.Fatal(err)
	}
	p.Send(platform.FocusEvent{Focused: true})
	if a.ActiveWindow() != other {
		t.Error("the new window is not active")
	}
	other.OpenPanel(OpenOptions{}, opened)
	x.Window().SavePanel(SaveOptions{}, saved)
	other.Close()
	p.ChoosePaths("/d")
	got.expect(t, "a panel of a window that is not active", "save /d")
	other.SavePanel(SaveOptions{}, saved)
	if p.Panel() != nil {
		t.Error("a closed window opens a panel")
	}
	x.Send(platform.FocusEvent{Focused: true})

	got = nil
	a.OpenPanel(OpenOptions{}, opened)
	a.SavePanel(SaveOptions{}, saved)
	x.Window().Prompt(PromptInfo, "Close?", "", nil, answer)
	x.Window().Close()
	if got.expect(t, "after the window closed"); p.Panel() != nil {
		t.Errorf("%+v is still open", p.Panel())
	}
	a.OpenPanel(OpenOptions{}, opened)
	p.ChoosePaths("/c")
	got.expect(t, "without a window", "open", "/c")
}

func TestLinks(t *testing.T) {
	x := show(t, func() Element { return Div() })
	for _, bad := range []string{"", " ", "example.com", "https:", "https://", "://a", "http://[", "https://a b"} {
		if x.App().OpenURL(bad) == nil {
			t.Errorf("%q opens", bad)
		}
	}
	good := []string{"https://example.com/tiếng?q=1", "mailto:a@example.com", "file:///tmp"}
	for _, s := range good {
		if err := x.App().OpenURL(s); err != nil {
			t.Error(err)
		}
	}
	if got := x.Platform().OpenedURLs(); !slices.Equal(got, good) {
		t.Errorf("opened %q", got)
	}
	if err := x.App().RevealInFinder("/tmp"); err != nil || !slices.Equal(x.Platform().Revealed(), []string{"/tmp"}) {
		t.Errorf("revealed %q, %v", x.Platform().Revealed(), err)
	}
}

// A shortcut that a menu shows runs its action once, also if the handlers let it go
// on.
func TestPropagatedShortcut(t *testing.T) {
	for i := range 4 {
		inApp, active := i&1 != 0, i&2 != 0
		var got log
		x := show(t, func() Element {
			d := Div().OnKeyDown(func(e KeyEvent, _ *Window, _ *App) { got.add("key " + e.Key) })
			if !inApp {
				d.OnAction(func(a openFile, _ *Window, cx *App) { got.add(a.name); cx.Propagate() })
			}
			return d
		})
		a, p := x.App(), x.Platform()
		if active {
			x.Send(platform.FocusEvent{Focused: true})
		}
		if inApp {
			a.OnAction(func(o openFile, cx *App) { got.add(o.name); cx.Propagate() })
		}
		a.BindKeys(Bind("cmd-1", openFile{"a"}, ""), Bind("cmd-2", openFile{"b"}, "Elsewhere"))
		a.SetMenus(Menu{Title: "File", Items: []MenuEntry{ActionItem("A", openFile{"a"}), ActionItem("B", openFile{"b"})}})
		x.Key("cmd-1")
		p.ChooseMenuItem("File", "A")
		x.Key("cmd-2")
		x.Key("cmd-1")
		a.BindKeys(Bind("cmd-3", openFile{"a"}, "Elsewhere"))
		x.Step()
		x.Key("cmd-3") // which only the menu knows
		want := []string{"a", "key 1", "a", "key 2", "b", "a", "key 1", "key 3", "a"}
		if !active && !inApp { // the menu finds no window
			want = []string{"a", "key 1", "key 2", "a", "key 1", "key 3"}
		}
		if inApp {
			x.Window().Close()
			x.Key("cmd-3")
			want = append(want, "a")
		}
		got.expect(t, fmt.Sprint("in the application: ", inApp), want...)
	}
}

func TestDisabledSubmenus(t *testing.T) {
	var got log
	x := show(t, func() Element { return Div() })
	a, p := x.App(), x.Platform()
	x.Send(platform.FocusEvent{Focused: true})
	a.OnAction(func(o openFile, _ *App) { got.add(o.name) })
	items := func(name, key string) []MenuEntry {
		a.BindKeys(Bind(key, openFile{name}, "Elsewhere"))
		return []MenuEntry{ActionItem(name, openFile{name})}
	}
	a.SetMenus(Menu{Title: "File", Items: []MenuEntry{
		SubMenu(Menu{Title: "One", Items: items("a", "cmd-1")}).Disabled(true),
		SubMenu(Menu{Title: "Two", Disabled: true, Items: []MenuEntry{SubMenu(Menu{Title: "Deep", Items: items("b", "cmd-2")})}}),
		SubMenu(Menu{Title: "Three", Items: items("c", "cmd-3")}),
	}})
	for _, key := range []string{"cmd-1", "cmd-2", "cmd-3"} {
		x.Key(key)
	}
	for _, path := range [][]string{{"File", "One", "a"}, {"File", "Two", "Deep", "b"}, {"File", "Three", "c"}} {
		if p.ChooseMenuItem(path...) != (path[1] == "Three") {
			t.Errorf("%v", path)
		}
	}
	got.expect(t, "items of submenus", "c", "c")
}

func TestNoMenus(t *testing.T) {
	p := platform.NewTestPlatform()
	a := NewApp(p)
	a.SetMenus()
	if err := a.Run(func(*App) {}); err != nil || len(p.Menus()) != 0 {
		t.Errorf("%d menus, %v", len(p.Menus()), err)
	}
}

func TestDefaultKeysInMenus(t *testing.T) {
	x := show(t, func() Element { return Div() })
	x.App().SetMenus(Menu{Title: "File", Items: []MenuEntry{ActionItem("A", openFile{"a"})}})
	x.App().BindDefaultKeys("test", Bind("cmd-9", openFile{"a"}, ""))
	x.Step()
	if e, _ := x.Platform().MenuItem("File", "A"); e.Shortcut.Key != "9" {
		t.Errorf("A shows %+v", e.Shortcut)
	}
}

func TestHandlerClosesTheWindow(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().OnKeyDown(func(e KeyEvent, _ *Window, _ *App) { got.add("key " + e.Key) })
	})
	x.Send(platform.FocusEvent{Focused: true})
	x.App().OnAction(func(_ openFile, cx *App) { x.Window().Close(); cx.Propagate() })
	x.App().OnAction(func(reserve, *App) { got.add("another action") })
	x.App().BindKeys(Bind("cmd-1", reserve{}, ""), Bind("cmd-1", openFile{"a"}, ""))
	x.Key("cmd-2")
	if !x.Platform().Send(KeyEvent{Key: "1", Down: true, Modifiers: platform.ModCommand}) {
		t.Error("the key that closed the window goes on to the menus")
	}
	if len(x.App().Windows()) != 0 {
		t.Error("the window is still open")
	}
	got.expect(t, "keys", "key 2")
}
