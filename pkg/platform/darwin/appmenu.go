//go:build darwin

package darwin

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
)

// menuBar holds what the items of the main menu stand for. AppKit has one per
// process.
var menuBar struct {
	class   objc.Class
	target  objc.ID
	handler platform.MenuHandler
	entries []platform.MenuEntry // by the item's tag, from first
	first   int                  // above the tags of former menus, which can still be open
}

// SetMenus implements platform.MenuBar.
func (p *Platform) SetMenus(menus []platform.Menu, h platform.MenuHandler) {
	p.menus = true
	menuBar.first += len(menuBar.entries)
	menuBar.handler, menuBar.entries = h, nil
	objcrt.Pool(func() {
		bar := newMenu("")
		for i, m := range menus {
			if i == 0 && m.Title == "" {
				m.Title = appName()
			}
			root := newItem(m.Title, "", platform.KeyEvent{})
			root.Send(objcrt.Sel("setSubmenu:"), p.nativeMenu(m))
			bar.Send(objcrt.Sel("addItem:"), root)
		}
		p.app.Send(objcrt.Sel("setMainMenu:"), bar)
	})
}

func (p *Platform) nativeMenu(m platform.Menu) objc.ID {
	menu, listsWindows := newMenu(m.Title), false
	for _, e := range m.Entries {
		var item objc.ID
		switch {
		case e.ID > 0:
			item = newItem(e.Label, "gogpuiMenu:", e.Shortcut)
			item.Send(objcrt.Sel("setTag:"), menuBar.first+len(menuBar.entries))
			menuBar.entries = append(menuBar.entries, e)
			item.Send(objcrt.Sel("setTarget:"), menuTarget())
		case e.Submenu != nil:
			item = newItem(e.Submenu.Title, "", platform.KeyEvent{})
			if !e.Submenu.Disabled && !e.Disabled { // AppKit grays an item with nothing to do
				item.Send(objcrt.Sel("setSubmenu:"), p.nativeMenu(*e.Submenu))
			}
		case e.System != 0:
			item = p.systemItem(e)
			listsWindows = listsWindows || e.System == platform.BringAllToFrontItem
		default:
			item = objcrt.Class("NSMenuItem").Send(objcrt.Sel("separatorItem"))
		}
		if e.Checked {
			item.Send(objcrt.Sel("setState:"), 1)
		}
		menu.Send(objcrt.Sel("addItem:"), item)
	}
	if listsWindows { // which adds them at the end
		p.app.Send(objcrt.Sel("setWindowsMenu:"), menu)
	}
	return menu
}

// systemItem returns an item that AppKit runs. An item without a target finds the
// object that responds to its action by itself.
func (p *Platform) systemItem(e platform.MenuEntry) objc.ID {
	const cmd, option, control = platform.ModCommand, platform.ModOption, platform.ModControl
	label, action, key, mods := "", "", "", cmd
	switch e.System {
	case platform.AboutItem:
		label, action = "About "+appName(), "orderFrontStandardAboutPanel:"
	case platform.ServicesItem:
		label = "Services"
	case platform.HideAppItem:
		label, action, key = "Hide "+appName(), "hide:", "h"
	case platform.HideOthersItem:
		label, action, key, mods = "Hide Others", "hideOtherApplications:", "h", cmd|option
	case platform.ShowAllItem:
		label, action = "Show All", "unhideAllApplications:"
	case platform.QuitItem:
		label, action, key = "Quit "+appName(), "terminate:", "q"
	case platform.CloseWindowItem:
		label, action, key = "Close Window", "performClose:", "w"
	case platform.MinimizeItem:
		label, action, key = "Minimize", "performMiniaturize:", "m"
	case platform.ZoomItem:
		label, action = "Zoom", "performZoom:"
	case platform.FullscreenItem:
		label, action, key, mods = "Enter Full Screen", "toggleFullScreen:", "f", cmd|control
	case platform.BringAllToFrontItem:
		label, action = "Bring All to Front", "arrangeInFront:"
	}
	if e.Label != "" {
		label = e.Label
	}
	if e.Disabled {
		action = ""
	}
	item := newItem(label, action, platform.KeyEvent{Key: key, Modifiers: mods})
	if e.System == platform.ServicesItem && !e.Disabled {
		services := newMenu(label)
		item.Send(objcrt.Sel("setSubmenu:"), services)
		p.app.Send(objcrt.Sel("setServicesMenu:"), services)
	}
	return item
}

func newMenu(title string) objc.ID {
	return objcrt.Class("NSMenu").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithTitle:"), objcrt.NSString(title)).Send(objcrt.Sel("autorelease"))
}

func newItem(title, action string, key platform.KeyEvent) objc.ID {
	var sel objc.SEL
	if action != "" {
		sel = objcrt.Sel(action)
	}
	item := objcrt.Class("NSMenuItem").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithTitle:action:keyEquivalent:"),
		objcrt.NSString(title), sel, objcrt.NSString(keyEquivalent(key.Key))).Send(objcrt.Sel("autorelease"))
	item.Send(objcrt.Sel("setKeyEquivalentModifierMask:"), modifierFlags(key.Modifiers))
	return item
}

// modifierFlags returns NSEventModifierFlags.
func modifierFlags(m platform.Modifiers) (flags uint) {
	for i, bit := range modifierBits {
		if m&bit != 0 {
			flags |= 1 << (17 + i)
		}
	}
	return flags
}

var keyEquivalents = map[string]string{
	"enter": "\r", "tab": "\t", "space": " ", "backspace": "\b", "escape": "\x1b", "delete": "\x7f",
	"up": "\uf700", "down": "\uf701", "left": "\uf702", "right": "\uf703",
	"home": "\uf729", "end": "\uf72b", "pageup": "\uf72c", "pagedown": "\uf72d",
	"f1": "\uf704", "f2": "\uf705", "f3": "\uf706", "f4": "\uf707", "f5": "\uf708", "f6": "\uf709",
	"f7": "\uf70a", "f8": "\uf70b", "f9": "\uf70c", "f10": "\uf70d", "f11": "\uf70e", "f12": "\uf70f",
}

func keyEquivalent(key string) string {
	if s := keyEquivalents[key]; s != "" {
		return s
	}
	return key
}

func appName() string {
	bundle := objcrt.Class("NSBundle").Send(objcrt.Sel("mainBundle"))
	if name := objcrt.GoString(bundle.Send(objcrt.Sel("objectForInfoDictionaryKey:"), objcrt.NSString("CFBundleName"))); name != "" {
		return name
	}
	return objcrt.GoString(objcrt.Class("NSProcessInfo").Send(objcrt.Sel("processInfo")).Send(objcrt.Sel("processName")))
}

var editSelectors = map[platform.EditItem]string{
	platform.EditUndo: "undo:", platform.EditRedo: "redo:", platform.EditCut: "cut:",
	platform.EditCopy: "copy:", platform.EditPaste: "paste:", platform.EditSelectAll: "selectAll:",
}

// nativeEdit returns the action for an entry while something of AppKit has the
// keyboard, such as an embedded text field or a panel, and 0 otherwise.
func nativeEdit(e platform.MenuEntry) objc.SEL {
	name := editSelectors[e.Edit]
	key := keyWindow()
	if name == "" || key == 0 {
		return 0
	}
	if windows[key.Send(objcrt.Sel("firstResponder"))] != nil {
		return 0
	}
	return objcrt.Sel(name)
}

// editTarget returns the object that runs an action, such as the focused field.
var editTarget = func(action objc.SEL, sender objc.ID) objc.ID {
	return sharedApp().Send(objcrt.Sel("targetForAction:to:from:"), action, objc.ID(0), sender)
}

// nativeEditEnabled asks the object that would run an action.
func nativeEditEnabled(action objc.SEL, sender objc.ID) bool {
	target := editTarget(action, sender)
	if target == 0 {
		return false
	}
	item := newItem("", "", platform.KeyEvent{})
	item.Send(objcrt.Sel("setAction:"), action)
	for _, ask := range []string{"validateMenuItem:", "validateUserInterfaceItem:"} {
		if objc.Send[bool](target, objcrt.Sel("respondsToSelector:"), objcrt.Sel(ask)) {
			return objc.Send[bool](target, objcrt.Sel(ask), item)
		}
	}
	return true
}

// offeredNow reports whether the event being handled is a key that a window has
// had before.
func offeredNow() bool {
	event := currentEvent()
	if event == 0 || objc.Send[uint](event, objcrt.Sel("type")) != keyDownType {
		return false
	}
	w := windows[keyWindow().Send(objcrt.Sel("delegate"))]
	return w != nil && w.offered == offerOf(event)
}

var keyWindow = func() objc.ID { return sharedApp().Send(objcrt.Sel("keyWindow")) }

func sharedApp() objc.ID {
	return objcrt.Class("NSApplication").Send(objcrt.Sel("sharedApplication"))
}

// menuTarget returns the object that receives the actions of the items.
func menuTarget() objc.ID {
	if menuBar.target != 0 {
		return menuBar.target
	}
	entry := func(item objc.ID) (e platform.MenuEntry, ok bool) {
		i := objc.Send[int](item, objcrt.Sel("tag")) - menuBar.first
		if i < 0 || i >= len(menuBar.entries) || menuBar.handler == nil {
			return e, false
		}
		return menuBar.entries[i], true
	}
	c, err := objc.RegisterClass("GoGPUIMenuTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("validateMenuItem:"), Fn: func(_ objc.ID, _ objc.SEL, item objc.ID) (enabled bool) {
			e, ok := entry(item)
			if !ok || e.Disabled {
				return false
			}
			objcrt.Pool(func() {
				if sel := nativeEdit(e); sel != 0 {
					enabled = nativeEditEnabled(sel, item)
				} else {
					enabled = menuBar.handler.MenuEnabled(e.ID)
				}
			})
			return enabled
		}},
		{Cmd: objcrt.Sel("gogpuiMenu:"), Fn: func(_ objc.ID, _ objc.SEL, item objc.ID) {
			e, ok := entry(item)
			if !ok {
				return
			}
			objcrt.Pool(func() {
				if sel := nativeEdit(e); sel != 0 {
					sharedApp().Send(objcrt.Sel("sendAction:to:from:"), sel, editTarget(sel, item), item)
				} else {
					menuBar.handler.MenuChosen(e.ID, offeredNow())
				}
			})
		}},
	})
	if err != nil {
		panic(err)
	}
	menuBar.class, menuBar.target = c, objc.ID(c).Send(objcrt.Sel("new"))
	return menuBar.target
}

// offer identifies an event.
type offer struct {
	event objc.ID
	time  float64
}

func offerOf(event objc.ID) offer {
	return offer{event, objc.Send[float64](event, objcrt.Sel("timestamp"))}
}

// keyEquivalent offers a key that can be a shortcut, such as one with Command or
// Control, an arrow, or F5, to an unfinished composition and to the window's
// handler, before the menu bar gets it.
func (w *Window) keyEquivalent(event objc.ID) (handled bool) {
	if w.closed || objc.Send[uint](event, objcrt.Sel("type")) != keyDownType ||
		w.window.Send(objcrt.Sel("firstResponder")) != w.view {
		return false
	}
	if w.composing() && w.inputMethodTakes(event) {
		return true
	}
	if w.deliver(key(event, true)) {
		return true
	}
	w.offered = offerOf(event) // which comes again as keyDown if the menu does not use it
	return false
}
