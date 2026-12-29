//go:build darwin

package darwin

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
)

type menuLog struct {
	enabled bool
	chosen  []int
	offered bool // the last one
}

func (l *menuLog) MenuEnabled(int) bool { return l.enabled }
func (l *menuLog) MenuChosen(id int, offered bool) {
	l.chosen, l.offered = append(l.chosen, id), offered
}

func menuItem(menu objc.ID, i int) objc.ID { return menu.Send(objcrt.Sel("itemAtIndex:"), i) }
func str(id objc.ID, name string) string   { return objcrt.GoString(id.Send(objcrt.Sel(name))) }

func TestMenuBar(t *testing.T) {
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			p, l := newPlatform(nil), &menuLog{enabled: true}
			p.SetMenus([]platform.Menu{
				{Entries: []platform.MenuEntry{{System: platform.AboutItem}, {}, {System: platform.ServicesItem}, {System: platform.HideOthersItem}, {System: platform.QuitItem}}},
				{Title: "Tệp", Entries: []platform.MenuEntry{
					{ID: 1, Label: "Mở", Shortcut: platform.KeyEvent{Key: "o", Modifiers: platform.ModCommand | platform.ModShift}},
					{ID: 2, Label: "Off", Disabled: true},
					{ID: 3, Label: "Up", Checked: true, Shortcut: platform.KeyEvent{Key: "up", Modifiers: platform.ModCommand}},
					{Submenu: &platform.Menu{Title: "More", Entries: []platform.MenuEntry{{ID: 4, Label: "Deep"}}}},
					{Submenu: &platform.Menu{Title: "Closed", Disabled: true, Entries: []platform.MenuEntry{{ID: 5, Label: "Never"}}}},
				}},
				{Title: "Window", Entries: []platform.MenuEntry{{System: platform.BringAllToFrontItem}}},
			}, l)
			bar := p.app.Send(objcrt.Sel("mainMenu"))
			if n := get[int](bar, "numberOfItems"); n != 3 {
				t.Errorf("%d menus", n)
			}
			app, file := menuItem(bar, 0).Send(objcrt.Sel("submenu")), menuItem(bar, 1).Send(objcrt.Sel("submenu"))
			if str(menuItem(app, 0), "title") != "About "+appName() || !get[bool](menuItem(app, 1), "isSeparatorItem") ||
				menuItem(app, 2).Send(objcrt.Sel("submenu")) != p.app.Send(objcrt.Sel("servicesMenu")) || get[uint](menuItem(app, 3), "keyEquivalentModifierMask") != 1<<19|1<<20 {
				t.Error("the first menu is wrong")
			}
			if quit := menuItem(app, 4); str(quit, "keyEquivalent") != "q" || get[objc.SEL](quit, "action") != objcrt.Sel("terminate:") {
				t.Error("Quit does not quit")
			}
			if p.app.Send(objcrt.Sel("windowsMenu")) != menuItem(bar, 2).Send(objcrt.Sel("submenu")) {
				t.Error("no menu lists the windows")
			}
			if open := menuItem(file, 0); str(open, "title") != "Mở" || str(open, "keyEquivalent") != "o" || get[uint](open, "keyEquivalentModifierMask") != 1<<17|1<<20 {
				t.Errorf("the item is %q with %q", str(open, "title"), str(open, "keyEquivalent"))
			}
			if up := menuItem(file, 2); str(up, "keyEquivalent") != "\uf700" || get[int](up, "state") != 1 {
				t.Errorf("the item has the key %q and state %d", str(up, "keyEquivalent"), get[int](up, "state"))
			}
			state := func() (s string) {
				file.Send(objcrt.Sel("update"))
				for i := range 5 {
					s += fmt.Sprint(get[bool](menuItem(file, i), "isEnabled"), " ")
				}
				return s
			}
			if got := state(); got != "true false true true false " {
				t.Errorf("enabled: %s", got)
			}
			l.enabled = false
			if got := state(); got != "false false false true false " {
				t.Errorf("enabled when nothing handles the actions: %s", got)
			}
			l.enabled = true
			if first := menuItem(menuItem(bar, 2).Send(objcrt.Sel("submenu")), 0); str(first, "title") != "Bring All to Front" {
				t.Errorf("the window menu starts with %q", str(first, "title"))
			}
			state()
			file.Send(objcrt.Sel("performActionForItemAtIndex:"), 0)
			menuItem(file, 3).Send(objcrt.Sel("submenu")).Send(objcrt.Sel("performActionForItemAtIndex:"), 0)
			if !slices.Equal(l.chosen, []int{1, 4}) {
				t.Errorf("chosen %v", l.chosen)
			}
			// A menu that is still open belongs to former items.
			l.chosen = nil
			file.Send(objcrt.Sel("retain")).Send(objcrt.Sel("autorelease"))
			old := menuItem(file, 0)
			p.SetMenus([]platform.Menu{{Title: "New", Entries: []platform.MenuEntry{{ID: 1, Label: "Delete"}, {ID: 2, Label: "Open"}}}}, l)
			objc.Send[bool](p.app, objcrt.Sel("sendAction:to:from:"), objcrt.Sel("gogpuiMenu:"), old.Send(objcrt.Sel("target")), old)
			if len(l.chosen) != 0 {
				t.Errorf("an old item runs entry %v", l.chosen)
			}
		})
	})
}

// commandKey returns Command with the key C.
func commandKey() objc.ID { return keyEvent(8, true, 1<<20) }

func TestShortcutOrder(t *testing.T) {
	const c, o, f5, up, control, function, shift = 8, 31, 96, 126, 1 << 18, 1 << 23, 1 << 17
	keys := map[string]objc.ID{} // that AppKit offers to menus
	maintest.Run(t, func() {
		keys = map[string]objc.ID{"cmd-c": commandKey(), "ctrl-o": keyEvent(o, true, control), "f5": keyEvent(f5, true, function), "shift-up": keyEvent(up, true, shift|function)}
		for _, e := range keys {
			e.Send(objcrt.Sel("retain"))
		}
	})
	for name, x := range map[string]struct {
		uses, composing, takes bool
		handled                bool
		events                 int // that the handler receives until keyDown has run
	}{
		"the handler uses it":                  {uses: true, handled: true, events: 1},
		"nothing uses it":                      {events: 1},
		"the input method takes it":            {composing: true, takes: true, handled: true, events: 0},
		"the input method leaves it":           {composing: true, uses: true, handled: true, events: 1},
		"nothing uses it during a composition": {composing: true, events: 1},
	} {
		in := &fakeDocument{}
		h := &handler{handled: x.uses, input: in}
		hidden(t, h, func(w *Window, _ *fakeRenderer) {
			w.interpretKeys = func(objc.ID) {}
			w.inputMethodTakes = func(objc.ID) bool { return x.takes }
			if x.composing {
				in.SetMarked(nil, "việ", platform.Range{Start: 3, End: 3})
			}
			for key, event := range keys {
				h.events = nil
				got := objc.Send[bool](w.view, objcrt.Sel("performKeyEquivalent:"), event)
				if !got { // the menu does not use it either
					w.view.Send(objcrt.Sel("keyDown:"), event)
				}
				if got != x.handled || len(h.events) != x.events {
					t.Errorf("%s, %s: handled %v after %d events", key, name, got, len(h.events))
				}
			}
			h.events = nil
			objc.Send[bool](w.view, objcrt.Sel("performKeyEquivalent:"), keyEvent(c, false, 1<<20))
			field := objcrt.Class("NSTextField").Send(objcrt.Sel("new")).Send(objcrt.Sel("autorelease"))
			w.root.Send(objcrt.Sel("addSubview:"), field)
			w.window.Send(objcrt.Sel("makeFirstResponder:"), field)
			h.events = nil
			if objc.Send[bool](w.view, objcrt.Sel("performKeyEquivalent:"), commandKey()) || len(h.events) != 0 {
				t.Errorf("%s: a release, or a key for another view, is offered", name)
			}
		})
	}
}

// fakePanels keeps panels from opening. It returns what was asked to open.
func fakePanels(t *testing.T) *[]func(response int) {
	var open []func(int)
	real := showPanel
	showPanel = func(_, _ objc.ID, done func(int)) { open = append(open, done) }
	t.Cleanup(func() { showPanel = real })
	return &open
}

func TestPrompt(t *testing.T) {
	open := fakePanels(t)
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		var got []int
		for _, o := range []platform.Prompt{{Message: "a"}, {Message: "b", Buttons: []string{"Xóa", "Giữ", "Hủy"}}} {
			w.Prompt(o, func(i int) { got = append(got, i) })
		}
		(*open)[0](1000)
		(*open)[1](1002)
		(*open)[0](0)
		(*open)[1](1003)
		if !slices.Equal(got, []int{0, 2, -1, -1}) {
			t.Errorf("answers %v", got)
		}
		alert := newAlert(platform.Prompt{Level: platform.PromptCritical, Message: "Xóa?", Detail: "d", Buttons: []string{"Xóa", "Giữ", "Hủy"}})
		var keys []string
		buttons := alert.Send(objcrt.Sel("buttons"))
		for i := range get[uint](buttons, "count") {
			b := buttons.Send(objcrt.Sel("objectAtIndex:"), i)
			keys = append(keys, str(b, "title")+str(b, "keyEquivalent"))
		}
		if str(alert, "messageText") != "Xóa?" || get[uint](alert, "alertStyle") != 2 || !slices.Equal(keys, []string{"Xóa\r", "Giữ", "Hủy\x1b"}) {
			t.Errorf("the question has buttons %q", keys)
		}
		for _, buttons := range [][]string{nil, {"Close"}} {
			alert := newAlert(platform.Prompt{Buttons: buttons})
			pressed := 0
			block := objc.NewBlock(func(_ objc.Block, response int) { pressed = response })
			alert.Send(objcrt.Sel("layout"))
			alert.Send(objcrt.Sel("beginSheetModalForWindow:completionHandler:"), w.window, block)
			used := objc.Send[bool](alert.Send(objcrt.Sel("window")), objcrt.Sel("performKeyEquivalent:"), keyEvent(53, true, 0))
			turnRunLoop()
			if block.Release(); !used || pressed != 1000 {
				t.Errorf("%q: Escape is used %v, answer %d", buttons, used, pressed)
			}
		}
	})
}

func TestCloseEndsSheets(t *testing.T) {
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		var got []int
		for i := range 2 {
			sheet := objcrt.Class("NSPanel").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithContentRect:styleMask:backing:defer:"), objcrt.CGRect{W: 50, H: 50}, uint(1), uint(2), true)
			block := objc.NewBlock(func(_ objc.Block, code int) { got = append(got, i, code) })
			w.window.Send(objcrt.Sel("beginSheet:completionHandler:"), sheet, block)
			block.Release()
		}
		w.Close()
		if w.window.Send(objcrt.Sel("attachedSheet")) != 0 {
			t.Error("a sheet remains")
		}
		if !slices.Equal(got, []int{0, 0, 1, 0}) { // sheet, answer
			t.Errorf("answers %v", got)
		}
	})
}

func TestLinks(t *testing.T) {
	var opened []string
	realOpen, realReveal := openURL, revealURL
	defer func() { openURL, revealURL = realOpen, realReveal }()
	openURL = func(u objc.ID) bool { opened = append(opened, str(u, "absoluteString")); return true }
	revealURL = func(u objc.ID) { opened = append(opened, filePath(u)) }
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "Tiếng Việt #1.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	maintest.Run(t, func() {
		p := newPlatform(nil)
		if p.Reveal("") == nil || p.OpenURL("") == nil || p.OpenURL("example.com") == nil || p.Reveal(filepath.Join(folder, "gone")) == nil {
			t.Error("a bad address opens")
		}
		if err := p.OpenURL("https://example.com/tiếng?q=a b"); err != nil {
			t.Error(err)
		}
		if err := p.Reveal(file); err != nil {
			t.Error(err)
		}
	})
	if want := []string{"https://example.com/ti%E1%BA%BFng?q=a%20b", file}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
}

func TestSavePath(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			for _, name := range []string{"Ti\u1ebfng Vi\u1ec7t.txt", "a.txt"} {
				if got := filePath(fileURL(filepath.Join(folder, name))); got != filepath.Join(folder, name) {
					t.Errorf("%+q, want %+q", got, name)
				}
			}
			if got := filePath(fileURL("/")); got != "/" {
				t.Errorf("the root is %q", got)
			}
		})
	})
}

// The Edit menu works in a text field of AppKit, whatever the application handles.
func TestEditMenuInNativeField(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, _ *fakeRenderer) {
		field := objcrt.Class("NSTextView").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithFrame:"), objcrt.CGRect{W: 100, H: 24})
		field.Send(objcrt.Sel("setString:"), objcrt.NSString("Xin chào"))
		attach(t, w, 7, field)
		w.scale = 2
		if err := w.Draw(sceneWith([4]float32{})); err != nil { // a hidden field can lose the keyboard
			t.Error(err)
		}
		realKey := keyWindow
		defer func() { keyWindow = realKey }()
		keyWindow = func() objc.ID { return w.window }
		all := platform.MenuEntry{ID: 1, Edit: platform.EditSelectAll}
		w.window.Send(objcrt.Sel("makeFirstResponder:"), w.view)
		if nativeEdit(all) != 0 {
			t.Error("AppKit edits the text of our view")
		}
		w.window.Send(objcrt.Sel("makeFirstResponder:"), field)
		if nativeEdit(all) != objcrt.Sel("selectAll:") || nativeEdit(platform.MenuEntry{ID: 2}) != 0 {
			t.Error("the field does not get the Edit menu")
		}
		p, l := w.platform, &menuLog{}
		p.SetMenus([]platform.Menu{{Title: "Edit", Entries: []platform.MenuEntry{all, {ID: 2, Edit: platform.EditUndo}, {ID: 3, Edit: platform.EditCopy}}}}, l)
		menu := menuItem(p.app.Send(objcrt.Sel("mainMenu")), 0).Send(objcrt.Sel("submenu"))
		enabled := func() (s []bool) {
			for i := range 3 {
				item := menuItem(menu, i)
				s = append(s, objc.Send[bool](item.Send(objcrt.Sel("target")), objcrt.Sel("validateMenuItem:"), item))
			}
			return s
		}
		realTarget := editTarget
		defer func() { editTarget = realTarget }()
		editTarget = func(action objc.SEL, _ objc.ID) objc.ID { // the application is not active
			if objc.Send[bool](field, objcrt.Sel("respondsToSelector:"), action) {
				return field
			}
			return w.window
		}
		if got := enabled(); !slices.Equal(got, []bool{true, false, false}) {
			t.Errorf("with nothing chosen and nothing to undo: %v", got)
		}
		menu.Send(objcrt.Sel("update"))
		menu.Send(objcrt.Sel("performActionForItemAtIndex:"), 0)
		if r := objc.Send[objcrt.NSRange](field, objcrt.Sel("selectedRange")); r.Length != 8 || len(l.chosen) != 0 {
			t.Errorf("the field selects %+v", r)
		}
		if got := enabled(); !slices.Equal(got, []bool{true, false, true}) {
			t.Errorf("with a selection: %v", got)
		}
	})
}

func TestPanelOptions(t *testing.T) {
	real := showPanel
	defer func() { showPanel = real }()
	var panel objc.ID
	showPanel = func(p, _ objc.ID, _ func(int)) { panel = p.Send(objcrt.Sel("retain")) }
	folder := t.TempDir()
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		p := w.platform
		types := func() (names []string) {
			list := panel.Send(objcrt.Sel("allowedContentTypes"))
			for i := range get[uint](list, "count") {
				names = append(names, str(list.Send(objcrt.Sel("objectAtIndex:"), i), "preferredFilenameExtension"))
			}
			return names
		}
		p.OpenPanel(platform.OpenOptions{}, w, nil)
		if !get[bool](panel, "canChooseFiles") || get[bool](panel, "canChooseDirectories") || get[bool](panel, "allowsMultipleSelection") || len(types()) != 0 {
			t.Error("a panel without options does not choose one file")
		}
		p.OpenPanel(platform.OpenOptions{Folders: true, Multiple: true, Folder: folder, Extensions: []string{".png", "tar.gz", "foo bar"}, Message: "Chọn", Button: "Mở"}, w, nil)
		if get[bool](panel, "canChooseFiles") || !get[bool](panel, "canChooseDirectories") || !get[bool](panel, "allowsMultipleSelection") || str(panel, "message") != "Chọn" || str(panel, "prompt") != "Mở" {
			t.Error("the panel ignores its options")
		}
		if got := types(); !slices.Equal(got, []string{"png", "gz"}) {
			t.Errorf("types %q", got)
		}
		if got := filepath.Base(str(panel.Send(objcrt.Sel("directoryURL")), "path")); got != filepath.Base(folder) {
			t.Errorf("the panel starts in %q", got)
		}
		p.SavePanel(platform.SaveOptions{Name: "Ghi chú.txt"}, w, nil)
		if got := str(panel, "nameFieldStringValue"); got != "Ghi chú.txt" {
			t.Errorf("the name is %q", got)
		}
	})
}

func TestReopenWithWindows(t *testing.T) {
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		p, n := w.platform, 0
		outer := running
		defer func() { running = outer }()
		running = p
		p.reopen = func() { n++ }
		delegate := objc.ID(appDelegate()).Send(objcrt.Sel("new"))
		ask := func() {
			objc.Send[bool](delegate, objcrt.Sel("applicationShouldHandleReopen:hasVisibleWindows:"), p.app, false)
		}
		if ask(); n != 0 {
			t.Error("another window opens")
		}
		w.Close()
		if ask(); n != 1 {
			t.Errorf("reopened %d times without windows", n)
		}
	})
}

// An item knows whether the window had its key before.
func TestOfferedShortcut(t *testing.T) {
	realEvent, realKey := currentEvent, keyWindow
	defer func() { currentEvent, keyWindow = realEvent, realKey }()
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		l := &menuLog{enabled: true}
		w.platform.SetMenus([]platform.Menu{{Title: "File", Entries: []platform.MenuEntry{{ID: 1, Label: "A"}}}}, l)
		menu := menuItem(w.platform.app.Send(objcrt.Sel("mainMenu")), 0).Send(objcrt.Sel("submenu"))
		key := commandKey()
		keyWindow = func() objc.ID { return w.window }
		choose := func(event objc.ID, want bool) {
			t.Helper()
			currentEvent = func() objc.ID { return event }
			menu.Send(objcrt.Sel("update"))
			menu.Send(objcrt.Sel("performActionForItemAtIndex:"), 0)
			if l.offered != want {
				t.Errorf("offered %v, want %v", l.offered, want)
			}
		}
		choose(key, false)
		objc.Send[bool](w.view, objcrt.Sel("performKeyEquivalent:"), key)
		choose(key, true)
		choose(mouseEvent(w, 1, 5, 5, 0), false)
		choose(0, false)
	})
}
