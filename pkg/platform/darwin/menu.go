//go:build darwin

package darwin

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type contextMenu struct {
	id     objc.ID // NSMenu
	at     scene.Point
	open   bool
	chosen int
	closed func(chosen int)
}

// ShowContextMenu implements platform.ContextMenus.
func (w *Window) ShowContextMenu(items []platform.MenuItem, at scene.Point, closed func(chosen int)) bool {
	if w.closing || w.menu != nil {
		return false
	}
	objcrt.Pool(func() {
		w.menu = &contextMenu{id: w.nativeMenu(items), at: at, chosen: -1, closed: closed}
		// AppKit runs its own event loop until the menu closes. A timer starts it,
		// because blocks of the main queue, such as those of WakeUp, do not run while
		// another one is waiting.
		modes := objcrt.Class("NSArray").Send(objcrt.Sel("arrayWithObject:"), commonModes)
		w.view.Send(objcrt.Sel("performSelector:withObject:afterDelay:inModes:"), objcrt.Sel("gogpuiOpenMenu:"), objc.ID(0), float64(0), modes)
	})
	return true
}

// nativeMenu returns an NSMenu that the caller owns.
func (w *Window) nativeMenu(items []platform.MenuItem) objc.ID {
	menu := objcrt.Class("NSMenu").Send(objcrt.Sel("new"))
	menu.Send(objcrt.Sel("setAutoenablesItems:"), false)
	for i, item := range items {
		if item.Label == "" {
			menu.Send(objcrt.Sel("addItem:"), objcrt.Class("NSMenuItem").Send(objcrt.Sel("separatorItem")))
			continue
		}
		m := menu.Send(objcrt.Sel("addItemWithTitle:action:keyEquivalent:"), objcrt.NSString(item.Label), objcrt.Sel("gogpuiChooseItem:"), objcrt.NSString(""))
		m.Send(objcrt.Sel("setTarget:"), w.view)
		m.Send(objcrt.Sel("setTag:"), i)
		m.Send(objcrt.Sel("setEnabled:"), !item.Disabled)
	}
	return menu
}

// trackMenu shows a menu and returns when it is closed.
var trackMenu = func(menu, view objc.ID, at objcrt.CGPoint) {
	menu.Send(objcrt.Sel("popUpMenuPositioningItem:atLocation:inView:"), objc.ID(0), at, view)
}

var cancelTracking = func(menu objc.ID) { menu.Send(objcrt.Sel("cancelTrackingWithoutAnimation")) }

func (w *Window) openMenu() {
	m, view := w.menu, w.view
	if m == nil {
		return
	}
	m.open = true
	view.Send(objcrt.Sel("retain")) // the window can close in the meantime
	if !w.platform.quitting {
		trackMenu(m.id, view, objcrt.CGPoint{X: float64(m.at.X), Y: float64(m.at.Y)})
	}
	if w.platform.quitting {
		w.platform.stop() // the menu's loop can have taken the event that ends the main loop
	}
	view.Send(objcrt.Sel("release"))
	m.id.Send(objcrt.Sel("release"))
	w.menu = nil
	m.closed(m.chosen)
}

// cancelMenu takes the menu away from a window that closes.
func (w *Window) cancelMenu() {
	switch m := w.menu; {
	case m == nil:
	case m.open:
		cancelTracking(m.id)
	default:
		m.id.Send(objcrt.Sel("release"))
		w.menu = nil
	}
}
