package ui

import (
	"strings"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Menu shows a trigger that opens a menu, like Popover. Its entries are those of the
// menu bar: a chosen one runs its action from the element that had the focus, and is
// gray if nothing handles the action. The entries of gpui.SystemItem are left out.
func Menu(id string, trigger gpui.Element, entries ...gpui.MenuEntry) gpui.Element {
	p := gpui.NewElement[popoverElement]()
	p.id, p.trigger, p.entries = id, trigger, entries
	return p
}

// menuState is the open menu and its open submenus.
type menuState struct{ levels []*menuLevel }

type menuLevel struct {
	entries []gpui.MenuEntry
	enabled []bool // when the menu opened, before it took the focus
	submenu []*menuLevel
	at      int // the entry that Enter chooses, or -1
	scroll  gpui.ScrollHandle
}

func newLevel(entries []gpui.MenuEntry, w *gpui.Window) *menuLevel {
	l := &menuLevel{at: -1, scroll: gpui.NewScrollHandle()}
	line := -1 // the separator before the next entry
	for i, e := range entries {
		if e.IsSeparator() {
			line = i
			continue
		}
		if e.Action() == nil && e.Submenu() == nil {
			continue
		}
		if line >= 0 && len(l.entries) > 0 {
			l.add(entries[line], false, nil)
		}
		line = -1
		if m := e.Submenu(); m != nil {
			l.add(e, !e.IsDisabled(), newLevel(m.Items, w))
		} else {
			l.add(e, !e.IsDisabled() && w.CanRun(e.Action()), nil)
		}
	}
	return l
}

func (l *menuLevel) add(e gpui.MenuEntry, enabled bool, submenu *menuLevel) {
	l.entries, l.enabled, l.submenu = append(l.entries, e), append(l.enabled, enabled), append(l.submenu, submenu)
}

// move goes to the next entry that can be chosen, around the ends of the menu.
func (l *menuLevel) move(step int) {
	n, at := len(l.entries), l.at
	if at < 0 && step < 0 {
		at = n
	}
	for i := 1; i <= n; i++ {
		if k := ((at+i*step)%n + n) % n; l.enabled[k] {
			l.at = k
			l.scroll.ScrollToItem(k)
			return
		}
	}
}

func (s *popoverState) menuKey(e gpui.KeyEvent, w *gpui.Window) (used bool) {
	m := &s.menu
	l := m.levels[len(m.levels)-1]
	switch e.Key {
	case "down":
		l.move(1)
	case "up":
		l.move(-1)
	case "home":
		l.at = -1
		l.move(1)
	case "end":
		l.at = -1
		l.move(-1)
	case "left":
		if n := len(m.levels); n > 1 {
			m.levels = m.levels[:n-1]
		}
	case "right":
		if l.at >= 0 && l.submenu[l.at] != nil {
			s.openSubmenu(len(m.levels)-1, l.at)
			l.submenu[l.at].move(1)
		}
	case "enter", "space":
		if l.at >= 0 && !e.Repeat {
			s.choose(len(m.levels)-1, l.at, l, w)
			if s.open {
				m.levels[len(m.levels)-1].move(1)
			}
		}
	default:
		return false
	}
	w.Refresh()
	return true
}

func (s *popoverState) openSubmenu(level, i int) {
	m := &s.menu
	sub := m.levels[level].submenu[i]
	sub.at = -1
	m.levels = append(m.levels[:level+1], sub)
}

// shows reports whether a level is still open. The mouse can reach an entry in the
// time before a frame hides it.
func (s *popoverState) shows(level int, l *menuLevel) bool {
	return s.open && level < len(s.menu.levels) && s.menu.levels[level] == l
}

// point follows the mouse to an entry, and opens its submenu.
func (s *popoverState) point(level, i int, l *menuLevel, w *gpui.Window) {
	m := &s.menu
	if !s.shows(level, l) || !l.enabled[i] || l.at == i && len(m.levels) > level+1 == (l.submenu[i] != nil) {
		return
	}
	l.at, m.levels = i, m.levels[:level+1]
	if l.submenu[i] != nil {
		s.openSubmenu(level, i)
	}
	w.Refresh()
}

func (s *popoverState) choose(level, i int, l *menuLevel, w *gpui.Window) {
	if !s.shows(level, l) || !l.enabled[i] {
		return
	}
	if l.submenu[i] != nil {
		s.openSubmenu(level, i)
		w.Refresh()
		return
	}
	s.close(w)
	w.DispatchAction(l.entries[i].Action())
}

var (
	chevronIcon = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><path d="M3.5 1.5L7 5L3.5 8.5" fill="none" stroke="black" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
	checkIcon   = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><path d="M1.5 5.5L4 8L8.5 2" fill="none" stroke="black" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
	closeIcon   = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><path d="M2 2L8 8M8 2L2 8" fill="none" stroke="black" stroke-width="1.3" stroke-linecap="round"/></svg>`)
)

// menuPanel returns the entries of a level. Its submenu is a panel of its own.
func (s *popoverState) menuPanel(level int, w *gpui.Window, cx *gpui.App) gpui.Element {
	t, l := ThemeOf(cx), s.menu.levels[level]
	list := gpui.Div().ID("menu").Role(gpui.RoleMenu).MinW(gpui.Px(160)).P(gpui.Px(5)).MaxH(gpui.Px(max(w.Size().H-2*windowMargin-2, 0))).
		OverflowYScroll().TrackScroll(l.scroll)
	checks := false
	for _, e := range l.entries {
		checks = checks || e.IsChecked()
	}
	for i, e := range l.entries {
		if e.IsSeparator() {
			list.Child(gpui.Div().H(gpui.Px(1)).ShrinkNone().My(gpui.Px(5)).Mx(gpui.Px(8)).Bg(t.Border))
			continue
		}
		row := gpui.Div().ID("item", i).Role(gpui.RoleMenuItem).Label(e.Label()).Flex().ItemsCenter().H(gpui.Px(24)).ShrinkNone().
			Px(gpui.Px(8)).Rounded(t.Radius - 1).NoWrap().
			OnMouseMove(func(_ gpui.MouseEvent, w *gpui.Window, _ *gpui.App) { s.point(level, i, l, w) }).
			OnClick(func(_ gpui.ClickEvent, w *gpui.Window, _ *gpui.App) { s.choose(level, i, l, w) })
		side := t.Muted
		switch {
		case !l.enabled[i]:
			row.Opacity(0.45)
		case l.at == i:
			row.Bg(t.Accent).TextColor(t.OnAccent)
			side = t.OnAccent
		}
		if checks {
			mark := gpui.Div().W(gpui.Px(16)).ShrinkNone()
			if e.IsChecked() {
				mark.Child(gpui.SVGBytes(checkIcon).Size(gpui.Px(10)))
			}
			row.Child(mark)
		}
		row.Child(gpui.Div().Flex1().Child(gpui.Text(e.Label())))
		if e.Submenu() != nil {
			row.Child(gpui.SVGBytes(chevronIcon).Size(gpui.Px(10)).Ml(gpui.Px(20)))
			if l.at == i && len(s.menu.levels) > level+1 {
				list.Child(newSubmenu(row, newPanel(s, panelBox(cx).Child(s.menuPanel(level+1, w, cx)))))
				continue
			}
		} else if key := shortcutText(cx.Shortcut(e.Action())); key != "" {
			row.Child(gpui.Div().Ml(gpui.Px(24)).TextColor(side).Child(gpui.Text(key)))
		}
		list.Child(row)
	}
	return list
}

// submenu places an open menu beside its entry.
type submenu struct {
	gpui.Element
	anchored *gpui.AnchoredElement
}

func newSubmenu(row *gpui.DivElement, menu gpui.Element) gpui.Element {
	s := gpui.NewElement[submenu]()
	s.anchored = gpui.Anchored().Offset(scene.Point{X: 2, Y: -6}).SnapToWindow(windowMargin).Child(menu)
	s.Element = row.Child(gpui.Deferred(s.anchored).Priority(2))
	return s
}

// Prepaint implements gpui.Element.
func (s *submenu) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	s.anchored.Attach(b, gpui.TopRight)
	s.Element.Prepaint(w, cx, b)
}

var keySigns = map[string]string{
	"enter": "↩", "tab": "⇥", "space": "Space", "backspace": "⌫", "delete": "⌦", "escape": "⎋", "left": "←", "right": "→",
	"up": "↑", "down": "↓", "home": "↖", "end": "↘", "pageup": "⇞", "pagedown": "⇟",
}

// shortcutText returns a key the way the menus of macOS write it, such as ⇧⌘P.
func shortcutText(e gpui.KeyEvent) string {
	if e.Key == "" {
		return ""
	}
	var s strings.Builder
	for _, m := range []struct {
		mod  gpui.Modifiers
		sign string
	}{{gpui.ModControl, "⌃"}, {gpui.ModOption, "⌥"}, {gpui.ModShift, "⇧"}, {gpui.ModCommand, "⌘"}} {
		if e.Modifiers&m.mod != 0 {
			s.WriteString(m.sign)
		}
	}
	if sign, ok := keySigns[e.Key]; ok {
		s.WriteString(sign)
	} else {
		s.WriteString(strings.ToUpper(e.Key))
	}
	return s.String()
}
