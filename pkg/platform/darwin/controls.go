//go:build darwin

package darwin

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Bits of NSWindowStyleMask.
const (
	titled         = 1 << 0
	closable       = 1 << 1
	miniaturizable = 1 << 2
	resizable      = 1 << 3
	nonactivating  = 1 << 7
	fullscreen     = 1 << 14
	fullContent    = 1 << 15
)

func styleMask(o platform.WindowOptions) (mask uint) {
	if o.Kind == platform.WindowPopup {
		return nonactivating
	}
	mask = titled | closable
	if !o.NotMinimizable {
		mask |= miniaturizable
	}
	if !o.FixedSize {
		mask |= resizable
	}
	if o.Titlebar.Transparent || o.Titlebar.Hidden {
		mask |= fullContent
	}
	return mask
}

// makeWindow creates the NSWindow for the options, with its content at a place.
func (w *Window) makeWindow(place scene.Bounds) {
	o, class := w.options, "NSWindow"
	if o.Kind != platform.WindowNormal {
		class = "NSPanel"
	}
	w.window = objc.ID(windowClass(class)).Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithContentRect:styleMask:backing:defer:"),
		flip(place), styleMask(o), uint(2), false)
	set := func(method string, v any) { w.window.Send(objcrt.Sel(method), v) }
	set("setReleasedWhenClosed:", false)
	set("setTitle:", objcrt.NSString(o.Title))
	set("setMovable:", !o.NotMovable)
	if o.MinSize != (scene.Size{}) {
		set("setContentMinSize:", objcrt.CGSize{W: float64(o.MinSize.W), H: float64(o.MinSize.H)})
	}
	if o.Background != platform.WindowOpaque {
		set("setOpaque:", false)
		set("setBackgroundColor:", objcrt.Class("NSColor").Send(objcrt.Sel("clearColor")))
	}
	switch o.Kind {
	case platform.WindowPopup:
		const popupLevel, allSpaces, besideFullscreen = 101, 1 << 0, 1 << 8
		set("setLevel:", popupLevel)
		set("setCollectionBehavior:", uint(allSpaces|besideFullscreen))
		set("setHidesOnDeactivate:", false)
		set("setHasShadow:", true)
	case platform.WindowFloating:
		const floatingLevel = 3
		set("setLevel:", floatingLevel)
		set("setHidesOnDeactivate:", false)
	}
	if styleMask(o)&fullContent != 0 {
		const hidden = 1
		set("setTitlebarAppearsTransparent:", true)
		set("setTitleVisibility:", hidden)
	}
	if o.Titlebar.Hidden {
		for _, b := range w.trafficLights() {
			b.Send(objcrt.Sel("setHidden:"), true)
		}
	}
}

// blur returns a view that shows what is behind the window.
func blur(frame objcrt.CGRect) objc.ID {
	const underWindow, widthAndHeight = 21, 2 | 16
	v := objcrt.Class("NSVisualEffectView").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithFrame:"), frame)
	v.Send(objcrt.Sel("setMaterial:"), underWindow)
	v.Send(objcrt.Sel("setAutoresizingMask:"), uint(widthAndHeight))
	return v.Send(objcrt.Sel("autorelease"))
}

// trafficLights returns the close, minimize, and zoom buttons that exist.
func (w *Window) trafficLights() (buttons []objc.ID) {
	for i := range uint(3) {
		if b := w.window.Send(objcrt.Sel("standardWindowButton:"), i); b != 0 {
			buttons = append(buttons, b)
		}
	}
	return buttons
}

// placeTrafficLights moves the buttons to the place that the options ask for.
// AppKit moves them back when it lays out the titlebar.
func (w *Window) placeTrafficLights() {
	at := w.options.Titlebar.TrafficLights
	buttons := w.trafficLights()
	if at == (scene.Point{}) || !w.options.Titlebar.Transparent || len(buttons) < 3 || w.Fullscreen() {
		return
	}
	frame := func(v objc.ID) objcrt.CGRect { return objc.Send[objcrt.CGRect](v, objcrt.Sel("frame")) }
	bar := buttons[0].Send(objcrt.Sel("superview")).Send(objcrt.Sel("superview"))
	size, distance := frame(buttons[0]), frame(buttons[1]).X-frame(buttons[0]).X
	r := frame(bar)
	r.H = size.H + 2*float64(at.Y)
	r.Y = frame(w.window).H - r.H
	bar.Send(objcrt.Sel("setFrame:"), r)
	for i, b := range buttons {
		b.Send(objcrt.Sel("setFrameOrigin:"), objcrt.CGPoint{X: float64(at.X) + float64(i)*distance, Y: float64(at.Y)})
	}
}

func (w *Window) fullscreenChanged(objc.ID) {
	w.placeTrafficLights()
	if !w.closed {
		w.handler.Resized(w.size, w.scale)
	}
}

// flip converts between bounds from the top left of the first display and AppKit's
// from its bottom left.
func flip(b scene.Bounds) objcrt.CGRect {
	r := rect(b)
	r.Y = firstHeight() - r.Y - r.H
	return r
}

func unflip(r objcrt.CGRect) scene.Bounds {
	return scene.Bounds{X: float32(r.X), Y: float32(firstHeight() - r.Y - r.H), W: float32(r.W), H: float32(r.H)}
}

func firstHeight() float64 {
	first := objcrt.Class("NSScreen").Send(objcrt.Sel("screens")).Send(objcrt.Sel("firstObject"))
	if first == 0 {
		return 0
	}
	return objc.Send[objcrt.CGRect](first, objcrt.Sel("frame")).H
}

// Displays implements platform.Desktop.
func (p *Platform) Displays() (displays []platform.Display) {
	objcrt.Pool(func() {
		screens := objcrt.Class("NSScreen").Send(objcrt.Sel("screens"))
		for i := range objc.Send[uint](screens, objcrt.Sel("count")) {
			s := screens.Send(objcrt.Sel("objectAtIndex:"), i)
			id := s.Send(objcrt.Sel("deviceDescription")).Send(objcrt.Sel("objectForKey:"), objcrt.NSString("NSScreenNumber"))
			displays = append(displays, platform.Display{
				ID:      platform.DisplayID(objc.Send[uint32](id, objcrt.Sel("unsignedIntValue"))),
				Name:    objcrt.GoString(s.Send(objcrt.Sel("localizedName"))),
				Bounds:  unflip(objc.Send[objcrt.CGRect](s, objcrt.Sel("frame"))),
				Visible: unflip(objc.Send[objcrt.CGRect](s, objcrt.Sel("visibleFrame"))),
				Scale:   float32(objc.Send[float64](s, objcrt.Sel("backingScaleFactor"))),
			})
		}
	})
	return displays
}

// HideApp implements platform.Desktop.
func (p *Platform) HideApp() { p.app.Send(objcrt.Sel("hide:"), objc.ID(0)) }

// ActivateApp implements platform.Desktop.
func (p *Platform) ActivateApp() { activate(p.app) }

var activate = func(app objc.ID) { app.Send(objcrt.Sel("activateIgnoringOtherApps:"), true) }

// OnReopen implements platform.Desktop.
func (p *Platform) OnReopen(f func()) { p.reopen = f }

// SetTitle implements platform.WindowControls.
func (w *Window) SetTitle(title string) {
	w.control(func() {
		w.window.Send(objcrt.Sel("setTitle:"), objcrt.NSString(title))
		w.placeTrafficLights()
	})
}

// control runs f unless the window is closed.
func (w *Window) control(f func()) {
	if !w.closed {
		objcrt.Pool(f)
	}
}

// Bounds implements platform.WindowControls.
func (w *Window) Bounds() (b scene.Bounds) {
	w.control(func() {
		r := objc.Send[objcrt.CGRect](w.root, objcrt.Sel("bounds"))
		r = objc.Send[objcrt.CGRect](w.root, objcrt.Sel("convertRect:toView:"), r, objc.ID(0))
		b = unflip(objc.Send[objcrt.CGRect](w.window, objcrt.Sel("convertRectToScreen:"), r))
	})
	return b
}

func (w *Window) hasStyle(bit uint) bool {
	return objc.Send[uint](w.window, objcrt.Sel("styleMask"))&bit != 0
}

// Minimize implements platform.WindowControls.
func (w *Window) Minimize() {
	w.control(func() {
		if w.hasStyle(miniaturizable) {
			w.window.Send(objcrt.Sel("miniaturize:"), objc.ID(0))
		}
	})
}

// Zoom implements platform.WindowControls.
func (w *Window) Zoom() {
	w.control(func() {
		if w.hasStyle(resizable) {
			w.window.Send(objcrt.Sel("zoom:"), objc.ID(0))
		}
	})
}

// ToggleFullscreen implements platform.WindowControls.
func (w *Window) ToggleFullscreen() {
	w.control(func() { w.window.Send(objcrt.Sel("toggleFullScreen:"), objc.ID(0)) })
}

// Fullscreen implements platform.WindowControls.
func (w *Window) Fullscreen() bool { return !w.closed && w.hasStyle(fullscreen) }

// Activate implements platform.WindowControls.
func (w *Window) Activate() {
	w.control(func() {
		if objc.Send[bool](w.window, objcrt.Sel("isMiniaturized")) {
			w.window.Send(objcrt.Sel("deminiaturize:"), objc.ID(0))
		}
		w.window.Send(objcrt.Sel("makeKeyAndOrderFront:"), objc.ID(0))
		w.activateApp()
	})
}

func (w *Window) activateApp() {
	if w.options.Kind != platform.WindowPopup {
		w.platform.ActivateApp()
	}
}

var (
	currentEvent = func() objc.ID { return sharedApp().Send(objcrt.Sel("currentEvent")) }
	moveWindow   = func(window, event objc.ID) { window.Send(objcrt.Sel("performWindowDragWithEvent:"), event) }
)

// StartMove implements platform.WindowControls.
func (w *Window) StartMove() (moves bool) {
	w.control(func() {
		const leftDown, leftDragged = 1, 6
		event := currentEvent()
		if event == 0 || w.options.NotMovable || w.Fullscreen() {
			return
		}
		if kind := objc.Send[uint](event, objcrt.Sel("type")); kind == leftDown || kind == leftDragged {
			moveWindow(w.window, event)
			moves = true
		}
	})
	return moves
}

// DoubleClickTitlebar implements platform.WindowControls.
func (w *Window) DoubleClickTitlebar() {
	var chosen string
	objcrt.Pool(func() {
		defaults := objcrt.Class("NSUserDefaults").Send(objcrt.Sel("standardUserDefaults"))
		chosen = objcrt.GoString(defaults.Send(objcrt.Sel("stringForKey:"), objcrt.NSString("AppleActionOnDoubleClick")))
	})
	if do := titlebarAction(chosen); do != nil {
		do(w)
	}
}

// titlebarAction returns what a value of the user's setting stands for. AppKit has
// no call for "Fill", which is close to a zoom.
func titlebarAction(setting string) func(*Window) {
	switch setting {
	case "None":
		return nil
	case "Minimize":
		return (*Window).Minimize
	}
	return (*Window).Zoom
}
