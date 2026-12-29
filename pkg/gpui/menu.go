package gpui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// MenuItem is an entry of a context menu. One without a label is a line between
// groups.
type MenuItem struct {
	Label    string
	Disabled bool
	OnSelect func(w *Window, cx *App)
}

// ShowContextMenu opens a menu of the system at a point of the window, such as the
// position of a right click. The application keeps running while it is open. A
// window has one menu at a time: the call does nothing while another one is open, or
// on a system without such menus. The release of the button that opened the menu may
// not be reported.
func (w *Window) ShowContextMenu(at scene.Point, items ...MenuItem) {
	w.app.check()
	menus, ok := w.window.(platform.ContextMenus)
	if !ok || w.closed || len(items) == 0 {
		return
	}
	items = slices.Clone(items) // the caller can change its slice while the menu is open
	shown := make([]platform.MenuItem, len(items))
	for i, item := range items {
		shown[i] = platform.MenuItem{Label: item.Label, Disabled: item.Disabled}
	}
	menus.ShowContextMenu(shown, at, func(chosen int) {
		if w.closed {
			return
		}
		w.buttonDown, w.pressed = false, w.pressed[:0]
		w.Refresh()
		if chosen >= 0 && items[chosen].OnSelect != nil {
			items[chosen].OnSelect(w, w.app)
		}
	})
}
