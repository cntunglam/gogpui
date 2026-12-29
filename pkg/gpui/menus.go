package gpui

import (
	"errors"
	"reflect"
	"slices"
	"weak"

	"github.com/cntunglam/gogpui/pkg/platform"
)

// Editing actions, which the standard Edit menu runs. They work in the text fields
// of pkg/ui and in those of the system.
type (
	Undo      struct{}
	Redo      struct{}
	Cut       struct{}
	Copy      struct{}
	Paste     struct{}
	SelectAll struct{}
)

// Menu is a menu of the menu bar, or a submenu.
type Menu struct {
	Title    string
	Items    []MenuEntry
	Disabled bool // as a submenu
}

// MenuEntry is a line of a Menu. ActionItem, SubMenu, SystemItem, and Separator
// return one.
type MenuEntry struct {
	label             string
	action            Action
	system            platform.SystemItem
	submenu           *Menu
	disabled, checked bool
}

// ActionItem returns an entry that runs an action like a key does: from the focused
// element outwards, and then in the application. It shows the action's shortcut,
// and is gray while nothing handles the action.
func ActionItem(label string, a Action) MenuEntry { return MenuEntry{label: label, action: a} }

// SubMenu returns an entry that opens another menu.
func SubMenu(m Menu) MenuEntry { return MenuEntry{submenu: &m} }

// Separator returns a line between groups of entries.
func Separator() MenuEntry { return MenuEntry{} }

// SystemItem returns an entry that the system runs, under its usual label and
// shortcut.
func SystemItem(i platform.SystemItem) MenuEntry { return MenuEntry{system: i} }

// The entries for SystemItem.
const (
	AboutItem           = platform.AboutItem
	ServicesItem        = platform.ServicesItem
	HideAppItem         = platform.HideAppItem
	HideOthersItem      = platform.HideOthersItem
	ShowAllItem         = platform.ShowAllItem
	QuitItem            = platform.QuitItem
	CloseWindowItem     = platform.CloseWindowItem
	MinimizeItem        = platform.MinimizeItem
	ZoomItem            = platform.ZoomItem
	FullscreenItem      = platform.FullscreenItem
	BringAllToFrontItem = platform.BringAllToFrontItem // its menu also lists the windows
)

// Label returns the text of an entry, or that of its submenu.
func (e MenuEntry) Label() string {
	if e.submenu != nil {
		return e.submenu.Title
	}
	return e.label
}

// Action returns what an ActionItem runs, or nil.
func (e MenuEntry) Action() Action { return e.action }

// Submenu returns the menu of a SubMenu, or nil.
func (e MenuEntry) Submenu() *Menu { return e.submenu }

// IsSeparator reports whether the entry is a line between groups.
func (e MenuEntry) IsSeparator() bool {
	return e.action == nil && e.submenu == nil && e.system == 0 && e.label == ""
}

// IsChecked reports whether the entry has a check mark.
func (e MenuEntry) IsChecked() bool { return e.checked }

// IsDisabled reports whether the entry is always gray.
func (e MenuEntry) IsDisabled() bool { return e.disabled || e.submenu != nil && e.submenu.Disabled }

// Checked returns the entry with or without a check mark.
func (e MenuEntry) Checked(on bool) MenuEntry { e.checked = on; return e }

// Disabled returns the entry, always gray if on is set.
func (e MenuEntry) Disabled(on bool) MenuEntry { e.disabled = on; return e }

// AppMenu returns the first menu that applications usually have.
func AppMenu() Menu {
	return Menu{Items: []MenuEntry{
		SystemItem(AboutItem), Separator(),
		SystemItem(ServicesItem), Separator(),
		SystemItem(HideAppItem), SystemItem(HideOthersItem), SystemItem(ShowAllItem), Separator(),
		SystemItem(QuitItem),
	}}
}

// EditMenu returns the usual menu for editing text.
func EditMenu() Menu {
	return Menu{Title: "Edit", Items: []MenuEntry{
		ActionItem("Undo", Undo{}), ActionItem("Redo", Redo{}), Separator(),
		ActionItem("Cut", Cut{}), ActionItem("Copy", Copy{}), ActionItem("Paste", Paste{}), ActionItem("Select All", SelectAll{}),
	}}
}

// WindowMenu returns the usual menu for windows.
func WindowMenu() Menu {
	return Menu{Title: "Window", Items: []MenuEntry{
		SystemItem(CloseWindowItem), SystemItem(MinimizeItem), SystemItem(ZoomItem), SystemItem(FullscreenItem), Separator(),
		SystemItem(BringAllToFrontItem),
	}}
}

// SetMenus replaces the menu bar. The first menu is the one with the application's
// name. An application that does not call it has AppMenu, EditMenu, and WindowMenu.
// Call it again to change labels or check marks.
func (a *App) SetMenus(menus ...Menu) {
	a.check()
	a.menus = append([]Menu{}, menus...) // not nil, which stands for the usual menus
	a.showMenus()
}

type menuHandler struct{ a *App }

func (h menuHandler) MenuEnabled(id int) bool {
	return id > 0 && id <= len(h.a.menuActions) && h.a.CanRun(h.a.menuActions[id-1])
}

func (h menuHandler) MenuChosen(id int, offered bool) {
	if id < 1 || id > len(h.a.menuActions) {
		return
	}
	action := h.a.menuActions[id-1]
	if offered && slices.ContainsFunc(h.a.passedOn, func(a Action) bool { return reflect.DeepEqual(a, action) }) {
		return // the key ran it, and its handlers let it go on
	}
	h.a.DispatchAction(action)
}

// showMenus gives the menus to the platform, with the present shortcuts.
func (a *App) showMenus() {
	bar, ok := a.platform.(platform.MenuBar)
	if !ok {
		return
	}
	a.menuActions = nil
	menus := make([]platform.Menu, len(a.menus))
	for i, m := range a.menus {
		menus[i] = a.nativeMenu(m)
	}
	bar.SetMenus(menus, menuHandler{a})
}

func (a *App) nativeMenu(m Menu) platform.Menu {
	menu := platform.Menu{Title: m.Title, Disabled: m.Disabled}
	for _, e := range m.Items {
		n := platform.MenuEntry{Label: e.label, Disabled: e.disabled, Checked: e.checked, System: e.system}
		switch {
		case e.action != nil:
			a.menuActions = append(a.menuActions, e.action)
			n.ID, n.Shortcut, n.Edit = len(a.menuActions), a.shortcut(e.action), editItems[reflect.TypeOf(e.action)]
		case e.submenu != nil:
			sub := a.nativeMenu(*e.submenu)
			n.Submenu = &sub
		}
		menu.Entries = append(menu.Entries, n)
	}
	return menu
}

var editItems = map[reflect.Type]platform.EditItem{
	reflect.TypeFor[Undo](): platform.EditUndo, reflect.TypeFor[Redo](): platform.EditRedo, reflect.TypeFor[Cut](): platform.EditCut,
	reflect.TypeFor[Copy](): platform.EditCopy, reflect.TypeFor[Paste](): platform.EditPaste, reflect.TypeFor[SelectAll](): platform.EditSelectAll,
}

// menuBindings are shortcuts that hold in menus, where no element has the focus.
var menuBindings = []KeyBinding{
	Bind("secondary-z", Undo{}, ""), Bind("secondary-shift-z", Redo{}, ""), Bind("secondary-x", Cut{}, ""),
	Bind("secondary-c", Copy{}, ""), Bind("secondary-v", Paste{}, ""), Bind("secondary-a", SelectAll{}, ""),
	Bind("secondary-q", Quit{}, ""),
}

// Shortcut returns the key that menus show for an action. Its Key is empty if there is
// none.
func (a *App) Shortcut(action Action) KeyEvent { a.check(); return a.shortcut(action) }

// shortcut returns the key that a menu shows for an action: the one bound last.
func (a *App) shortcut(action Action) KeyEvent {
	for _, bindings := range [...][]KeyBinding{a.bindings, a.defaultKeys, menuBindings, defaultBindings} {
		for _, b := range slices.Backward(bindings) {
			if reflect.DeepEqual(b.action, action) {
				return KeyEvent{Key: b.key, Modifiers: b.mods}
			}
		}
	}
	return KeyEvent{}
}

// keysChanged shows new shortcuts in the menus, once for all calls in a row.
func (a *App) keysChanged() {
	if a.menus == nil || a.menusLate {
		return
	}
	a.menusLate = true
	a.Dispatch(func(a *App) {
		a.menusLate = false
		a.showMenus()
	})
}

// OnAction calls f for actions of type A that no element handles, also while no
// window is open. The function added last runs first; the action goes no further
// unless it calls Propagate.
//
// The function belongs to the application, not to a window or view. It and what it uses
// stay in memory until Cancel is called on the result. Call OnAction once, such as in the
// function given to Run; for a view, use the method of its elements.
func (a *App) OnAction[A any](f func(action A, cx *App)) *Subscription {
	a.check()
	h := &appAction{actionHandler: actionFunc[A](func(action A, _ *Window, cx *App) { f(action, cx) })}
	a.actions = append(a.actions, h)
	return &Subscription{app: weak.Make(a), remove: func(a *App) {
		h.ended = true
		i := slices.Index(a.actions, h)
		a.actions = slices.Concat(a.actions[:i], a.actions[i+1:]) // a copy, for a runAction in progress
	}}
}

// ActiveWindow returns the window that receives the keyboard, or nil.
func (a *App) ActiveWindow() *Window {
	a.check()
	for _, w := range a.windows {
		if w.active {
			return w
		}
	}
	return nil
}

// DispatchAction runs an action in the active window, or without one in the
// application.
func (a *App) DispatchAction(action Action) {
	if w := a.ActiveWindow(); w != nil {
		w.DispatchAction(action)
		return
	}
	outer := a.propagate
	a.propagate = true
	a.runAction(action)
	a.propagate = outer
}

// CanRun reports whether something handles an action now, in the active window or in
// the application.
func (a *App) CanRun(action Action) bool {
	if w := a.ActiveWindow(); w != nil {
		return w.CanRun(action)
	}
	_, quit := action.(Quit)
	return quit || a.handles(action)
}

// CanRun reports whether DispatchAction finds a handler for an action.
func (w *Window) CanRun(action Action) bool {
	w.app.check()
	switch action.(type) {
	case Quit, FocusNext, FocusPrev:
		return true
	}
	handles := func(h actionHandler) bool { return h.handles(action) }
	path := w.focusPath()
	defer func() { w.path = path[:0] }()
	return slices.ContainsFunc(path, func(d *DivElement) bool { return d.act != nil && slices.ContainsFunc(d.act.actions, handles) }) ||
		w.app.handles(action)
}

func (a *App) handles(action Action) bool {
	return slices.ContainsFunc(a.actions, func(h *appAction) bool { return h.handles(action) })
}

// runAction calls the application's handlers. It reports whether one keeps the
// action.
func (a *App) runAction(action Action) bool {
	for _, h := range slices.Backward(a.actions) {
		if !h.ended && h.run(action, nil, a) && !a.propagate {
			return true
		}
	}
	if _, ok := action.(Quit); ok {
		a.Quit()
		a.propagate = false
		return true
	}
	return false
}

// ErrUnsupported is the error of functions that the system does not offer.
var ErrUnsupported = errors.New("gpui: the system does not support this")

// Options for panels and questions.
type (
	OpenOptions = platform.OpenOptions
	SaveOptions = platform.SaveOptions
	PromptLevel = platform.PromptLevel
)

const (
	PromptInfo     = platform.PromptInfo
	PromptWarning  = platform.PromptWarning
	PromptCritical = platform.PromptCritical
)

// OpenPanel lets the user choose files or folders. The panel belongs to the active
// window; Window.OpenPanel names one. done receives no paths if the user cancels, and
// is not called if the window closes first.
func (a *App) OpenPanel(o OpenOptions, done func(paths []string, err error)) {
	a.check()
	a.openPanel(a.ActiveWindow(), o, done)
}

// SavePanel lets the user choose where to save a file. The system asks before a
// file is replaced. The panel belongs to the active window; Window.SavePanel names
// one. done receives an empty path if the user cancels, and is not called if the
// window closes first.
func (a *App) SavePanel(o SaveOptions, done func(path string, err error)) {
	a.check()
	a.savePanel(a.ActiveWindow(), o, done)
}

// OpenPanel is App.OpenPanel for this window.
func (w *Window) OpenPanel(o OpenOptions, done func(paths []string, err error)) {
	w.app.check()
	w.app.openPanel(w, o, done)
}

// SavePanel is App.SavePanel for this window, such as one that asks where to save
// before it closes.
func (w *Window) SavePanel(o SaveOptions, done func(path string, err error)) {
	w.app.check()
	w.app.savePanel(w, o, done)
}

func (a *App) openPanel(w *Window, o OpenOptions, done func(paths []string, err error)) {
	a.panel(w, func(p platform.Panels, on platform.PlatformWindow) {
		p.OpenPanel(o, on, func(paths []string) {
			if w == nil || !w.closed {
				done(paths, nil)
			}
		})
	}, func(err error) { done(nil, err) })
}

func (a *App) savePanel(w *Window, o SaveOptions, done func(path string, err error)) {
	a.panel(w, func(p platform.Panels, on platform.PlatformWindow) {
		p.SavePanel(o, on, func(path string) {
			if w == nil || !w.closed {
				done(path, nil)
			}
		})
	}, func(err error) { done("", err) })
}

func (a *App) panel(w *Window, show func(p platform.Panels, on platform.PlatformWindow), fail func(error)) {
	p, ok := a.platform.(platform.Panels)
	switch {
	case !ok:
		fail(ErrUnsupported)
	case w == nil:
		show(p, nil)
	case !w.closed:
		show(p, w.window)
	}
}

// Prompt asks the user a question on the window. Return chooses the first button
// and Escape the last one; without buttons there is one named OK. done receives the
// index of the chosen button, and is not called if the window closes first.
func (w *Window) Prompt(level PromptLevel, message, detail string, buttons []string, done func(button int)) {
	w.app.check()
	p, ok := w.window.(platform.Prompter)
	if !ok || w.closed {
		return
	}
	p.Prompt(platform.Prompt{Level: level, Message: message, Detail: detail, Buttons: slices.Clone(buttons)}, func(button int) {
		if !w.closed && button >= 0 {
			done(button)
		}
	})
}

// OpenURL opens an address in the application that the user has chosen for it, such
// as a browser. An address can start any application: check those that come from
// elsewhere.
func (a *App) OpenURL(address string) error {
	return a.links(func(l platform.Links) error { return l.OpenURL(address) })
}

// RevealInFinder shows a file in the system's file browser.
func (a *App) RevealInFinder(path string) error {
	return a.links(func(l platform.Links) error { return l.Reveal(path) })
}

func (a *App) links(f func(platform.Links) error) error {
	a.check()
	if l, ok := a.platform.(platform.Links); ok {
		return f(l)
	}
	return ErrUnsupported
}
