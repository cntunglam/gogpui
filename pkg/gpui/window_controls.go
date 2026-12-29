package gpui

import (
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Options of a new window.
type (
	WindowOptions    = platform.WindowOptions
	WindowKind       = platform.WindowKind
	WindowBackground = platform.WindowBackground
	Titlebar         = platform.Titlebar
	Display          = platform.Display
	DisplayID        = platform.DisplayID
)

const (
	WindowNormal      = platform.WindowNormal
	WindowPopup       = platform.WindowPopup
	WindowFloating    = platform.WindowFloating
	WindowOpaque      = platform.WindowOpaque
	WindowTransparent = platform.WindowTransparent
	WindowBlurred     = platform.WindowBlurred
)

// Displays returns the connected displays. The first is the one with the menu bar.
func (a *App) Displays() (displays []Display) {
	a.desktop(func(d platform.Desktop) { displays = d.Displays() })
	return displays
}

// Hide hides all windows, until the user or Activate brings them back.
func (a *App) Hide() { a.desktop(platform.Desktop.HideApp) }

// Activate brings the application to the front.
func (a *App) Activate() { a.desktop(platform.Desktop.ActivateApp) }

// OnReopen sets the function that runs when the user opens the running application
// again, for instance from the Dock, and it has no window.
func (a *App) OnReopen(f func(cx *App)) {
	a.desktop(func(d platform.Desktop) { d.OnReopen(func() { f(a) }) })
}

func (a *App) desktop(f func(platform.Desktop)) {
	a.check()
	if d, ok := a.platform.(platform.Desktop); ok {
		f(d)
	}
}

func (w *Window) controls(f func(platform.WindowControls)) {
	w.app.check()
	if c, ok := w.window.(platform.WindowControls); ok && !w.closed {
		f(c)
	}
}

// SetTitle changes the title.
func (w *Window) SetTitle(title string) {
	w.controls(func(c platform.WindowControls) { c.SetTitle(title) })
}

// Bounds returns where the content is on the screen. WindowOptions.Bounds opens
// another window in the same place.
func (w *Window) Bounds() (b scene.Bounds) {
	w.controls(func(c platform.WindowControls) { b = c.Bounds() })
	return b
}

// Minimize puts the window into the Dock.
func (w *Window) Minimize() { w.controls(platform.WindowControls.Minimize) }

// Zoom gives the window the best size for its display, or its former one.
func (w *Window) Zoom() { w.controls(platform.WindowControls.Zoom) }

// ToggleFullscreen lets the window fill the display, or ends that.
func (w *Window) ToggleFullscreen() { w.controls(platform.WindowControls.ToggleFullscreen) }

// IsFullscreen reports whether the window fills the display. It has no buttons at
// its top then. The window is drawn again when this changes.
func (w *Window) IsFullscreen() (is bool) {
	w.controls(func(c platform.WindowControls) { is = c.Fullscreen() })
	return is
}

// Activate shows the window in front of the others and gives it the keyboard.
func (w *Window) Activate() { w.controls(platform.WindowControls.Activate) }

// StartMove moves the window with the mouse until its button is released. Call it
// while a press is handled, which then is no click. See Div.WindowDrag.
func (w *Window) StartMove() {
	w.controls(func(c platform.WindowControls) {
		if c.StartMove() { // which hides the release
			w.buttonDown, w.press, w.pressed, w.moves = false, press{}, w.pressed[:0], true
			w.Refresh()
		}
	})
}

// OnShouldClose sets the function that decides whether the window closes when the
// user asks for it. Close always closes it.
func (w *Window) OnShouldClose(f func(w *Window, cx *App) bool) {
	w.app.check()
	w.shouldClose = f
}

// WindowDrag makes the element a titlebar: dragging it moves the window, and a
// double click does what the user has chosen in the system's settings. Elements
// inside that handle presses or clicks work as usual.
func (d *DivElement) WindowDrag() *DivElement {
	d.interactive().windowDrag = true
	return d
}

func (w *Window) titlebarPress(m MouseEvent) {
	w.claimed = true
	switch m.ClickCount {
	case 0, 1:
		w.StartMove()
	case 2:
		w.controls(platform.WindowControls.DoubleClickTitlebar)
	}
}
