package platform

import (
	"errors"
	"slices"
)

// testShell holds what the application asked of the system.
type testShell struct {
	menus    []Menu
	handler  MenuHandler
	panels   []testPanel
	urls     []string
	revealed []string
}

type testPanel struct {
	open   *OpenOptions
	save   *SaveOptions
	prompt *Prompt
	window PlatformWindow
	done   func(paths []string, button int)
}

// SetMenus implements MenuBar.
func (p *TestPlatform) SetMenus(m []Menu, h MenuHandler) { p.shell.menus, p.shell.handler = m, h }

// Menus returns the menu bar.
func (p *TestPlatform) Menus() []Menu { return p.shell.menus }

// MenuItem returns the entry that the labels lead to from the menu bar, and whether
// the user can choose it.
func (p *TestPlatform) MenuItem(path ...string) (e MenuEntry, enabled bool) {
	menus := p.shell.menus
	for i, label := range path {
		at := slices.IndexFunc(menus, func(m Menu) bool { return m.Title == label })
		if at < 0 {
			return MenuEntry{}, false
		}
		m := menus[at]
		menus = nil
		for _, e := range m.Entries {
			if i == len(path)-2 && e.Label == path[i+1] && e.Submenu == nil {
				return e, (i == 0 || !m.Disabled) && !e.Disabled && e.ID > 0 && p.shell.handler.MenuEnabled(e.ID)
			}
			if e.Submenu != nil {
				sub := *e.Submenu
				sub.Disabled = sub.Disabled || e.Disabled || i > 0 && m.Disabled
				menus = append(menus, sub)
			}
		}
	}
	return MenuEntry{}, false
}

// ChooseMenuItem acts as if the user chose an entry, and reports whether that was
// possible.
func (p *TestPlatform) ChooseMenuItem(path ...string) bool {
	e, enabled := p.MenuItem(path...)
	if enabled {
		p.shell.handler.MenuChosen(e.ID, false)
	}
	return enabled
}

// menuKey gives a key to the menu bar, which sees those that the window did not use.
func (p *TestPlatform) menuKey(key KeyEvent) bool {
	var find func(m []Menu) bool
	find = func(menus []Menu) bool {
		for _, m := range menus {
			for _, e := range m.Entries {
				if e.Submenu != nil && !e.Disabled && !e.Submenu.Disabled && find([]Menu{*e.Submenu}) {
					return true
				}
				if e.ID > 0 && !e.Disabled && e.Shortcut.Key == key.Key && e.Shortcut.Modifiers == key.Modifiers && p.shell.handler.MenuEnabled(e.ID) {
					p.shell.handler.MenuChosen(e.ID, p.newest() != nil)
					return true
				}
			}
		}
		return false
	}
	return key.Down && key.Key != "" && find(p.shell.menus)
}

// OpenPanel implements Panels.
func (p *TestPlatform) OpenPanel(o OpenOptions, w PlatformWindow, done func([]string)) {
	p.shell.panels = append(p.shell.panels, testPanel{open: &o, window: w, done: func(paths []string, _ int) { done(paths) }})
}

// SavePanel implements Panels.
func (p *TestPlatform) SavePanel(o SaveOptions, w PlatformWindow, done func(string)) {
	p.shell.panels = append(p.shell.panels, testPanel{save: &o, window: w, done: func(paths []string, _ int) {
		done(append(paths, "")[0])
	}})
}

// Prompt implements Prompter.
func (w *testWindow) Prompt(o Prompt, done func(int)) {
	w.platform.shell.panels = append(w.platform.shell.panels, testPanel{prompt: &o, window: w, done: func(_ []string, button int) { done(button) }})
}

// Panel returns the options of the oldest open panel or question: an OpenOptions, a
// SaveOptions, a Prompt, or nil.
func (p *TestPlatform) Panel() any {
	if len(p.shell.panels) == 0 {
		return nil
	}
	switch o := p.shell.panels[0]; {
	case o.open != nil:
		return *o.open
	case o.save != nil:
		return *o.save
	default:
		return *o.prompt
	}
}

// ChoosePaths closes the oldest panel with the paths that the user chose. Without
// any the user canceled.
func (p *TestPlatform) ChoosePaths(paths ...string) { p.closePanel(0, paths, -1) }

// ChooseButton closes the oldest question.
func (p *TestPlatform) ChooseButton(i int) { p.closePanel(0, nil, i) }

func (p *TestPlatform) closePanel(i int, paths []string, button int) {
	if i < len(p.shell.panels) {
		o := p.shell.panels[i]
		p.shell.panels = slices.Delete(p.shell.panels, i, i+1)
		o.done(paths, button)
	}
}

// closePanels closes what belongs to a window.
func (p *TestPlatform) closePanels(w PlatformWindow) {
	for {
		i := slices.IndexFunc(p.shell.panels, func(o testPanel) bool { return o.window == w })
		if i < 0 {
			return
		}
		p.closePanel(i, nil, -1)
	}
}

// OpenURL implements Links.
func (p *TestPlatform) OpenURL(address string) error {
	if err := CheckURL(address); err != nil {
		return err
	}
	p.shell.urls = append(p.shell.urls, address)
	return nil
}

// Reveal implements Links.
func (p *TestPlatform) Reveal(path string) error {
	if path == "" {
		return errors.New("no path")
	}
	p.shell.revealed = append(p.shell.revealed, path)
	return nil
}

// OpenedURLs returns the addresses that OpenURL opened.
func (p *TestPlatform) OpenedURLs() []string { return p.shell.urls }

// Revealed returns the paths given to Reveal.
func (p *TestPlatform) Revealed() []string { return p.shell.revealed }
