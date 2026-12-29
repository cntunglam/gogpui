//go:build darwin

package darwin

import (
	"strings"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

var (
	rootClass, drawingClass objc.Class
	windowClasses           = map[string]objc.Class{} // by the name of the class that they extend
)

// windowClass registers a kind of NSWindow that reports where the keyboard focus
// goes, and that takes the keyboard even without a frame.
func windowClass(extends string) objc.Class {
	if c := windowClasses[extends]; c != 0 {
		return c
	}
	nsWindow := objc.GetClass(extends)
	c, err := objc.RegisterClass("GoGPUI"+extends, nsWindow, nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: objcrt.Sel("makeFirstResponder:"), Fn: func(self objc.ID, cmd objc.SEL, target objc.ID) bool {
			w := windows[self.Send(objcrt.Sel("delegate"))]
			if w == nil {
				return objcrt.SendSuper[bool](self, nsWindow, cmd, target)
			}
			w.focusDepth++
			ok := objcrt.SendSuper[bool](self, nsWindow, cmd, target)
			w.focusDepth--
			if w.focusDepth == 0 && !w.closed {
				objcrt.Pool(w.focusMoved)
			}
			return ok
		}},
		{Cmd: objcrt.Sel("performKeyEquivalent:"), Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) bool {
			w := windows[self.Send(objcrt.Sel("delegate"))]
			if w != nil && w.keyBeforeNative(event) {
				return true
			}
			return objcrt.SendSuper[bool](self, nsWindow, cmd, event)
		}},
		{Cmd: objcrt.Sel("sendEvent:"), Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
			w := windows[self.Send(objcrt.Sel("delegate"))]
			if w == nil || objc.Send[uint](event, objcrt.Sel("type")) != keyDownType {
				if w != nil {
					if w.pressElsewhere(event); w.closed {
						return
					}
				}
				objcrt.SendSuper[objc.ID](self, nsWindow, cmd, event)
				return
			}
			if w.keyBeforeNative(event) {
				return
			}
			outer := w.nativeKey
			w.nativeKey = event
			var before textState
			var silent, outside bool
			objcrt.Pool(func() {
				outside = w.focusedNative() == platform.OutsideContent
				if silent = w.silentKey(event); silent {
					before = w.textState()
				}
			})
			objcrt.SendSuper[objc.ID](self, nsWindow, cmd, event)
			objcrt.Pool(func() {
				if silent && !w.closed && w.textState() == before {
					w.unusedKey()
				}
				if outside {
					w.tabbed(event)
				}
			})
			w.nativeKey = outer
		}},
		// These arrive from a control outside of the content that does not use a key.
		{Cmd: objcrt.Sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) { windows[self.Send(objcrt.Sel("delegate"))].unusedKey() }},
		{Cmd: objcrt.Sel("doCommandBySelector:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.SEL) {
			windows[self.Send(objcrt.Sel("delegate"))].unusedKey()
		}},
	})
	if err != nil {
		panic(err)
	}
	windowClasses[extends] = c
	return c
}

// viewClasses registers the classes of a window's content view and drawing view.
func viewClasses() (root, drawing objc.Class) {
	if rootClass != 0 {
		return rootClass, drawingClass
	}
	nsView := objc.GetClass("NSView")
	yes := func(objc.ID, objc.SEL) bool { return true }

	// on handles a message that carries one object, such as an event.
	on := func(name string, f func(w *Window, arg objc.ID)) objc.MethodDef {
		return objc.MethodDef{Cmd: objcrt.Sel(name), Fn: func(self objc.ID, _ objc.SEL, arg objc.ID) {
			if w := windows[self]; w != nil {
				objcrt.Pool(func() { f(w, arg) })
			}
		}}
	}
	// after runs f once NSView has handled a message without arguments.
	after := func(name string, f func(w *Window)) objc.MethodDef {
		return objc.MethodDef{Cmd: objcrt.Sel(name), Fn: func(self objc.ID, cmd objc.SEL) {
			objcrt.SendSuper[objc.ID](self, nsView, cmd)
			if w := windows[self]; w != nil {
				objcrt.Pool(func() { f(w) })
			}
		}}
	}
	mouse := func(name string, kind platform.MouseKind) objc.MethodDef {
		return on(name, func(w *Window, e objc.ID) {
			button := 0
			if strings.HasPrefix(name, "right") {
				button = 1
			} else if strings.HasPrefix(name, "other") {
				button = objc.Send[int](e, objcrt.Sel("buttonNumber"))
			}
			w.mouse(kind, button, e)
		})
	}
	focus := func(focused bool) func(*Window, objc.ID) {
		return func(w *Window, _ objc.ID) { w.deliver(platform.FocusEvent{Focused: focused}) }
	}

	methods := []objc.MethodDef{
		{Cmd: objcrt.Sel("isFlipped"), Fn: yes},
		{Cmd: objcrt.Sel("acceptsFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
			// A click on the window's content leaves the keyboard with a native view until
			// the handler moves the focus.
			w := windows[self]
			return w == nil || w.closed || w.movingFocus || w.natives[w.focusedNative()] == nil
		}},
		{Cmd: objcrt.Sel("mouseDownCanMoveWindow"), Fn: func(objc.ID, objc.SEL) bool { return false }}, // see StartMove
		{Cmd: objcrt.Sel("makeBackingLayer"), Fn: func(self objc.ID, cmd objc.SEL) objc.ID {
			if w := windows[self]; w != nil {
				return w.layer
			}
			return objcrt.SendSuper[objc.ID](self, nsView, cmd)
		}},
		{Cmd: objcrt.Sel("hitTest:"), Fn: func(self objc.ID, cmd objc.SEL, p objcrt.CGPoint) objc.ID {
			// The root view is flipped and this view fills it, so p is a window position.
			if w := windows[self]; w != nil && w.nativeAt(p) {
				return 0
			}
			return objcrt.SendSuper[objc.ID](self, nsView, cmd, p)
		}},
		{Cmd: objcrt.Sel("setFrameSize:"), Fn: func(self objc.ID, cmd objc.SEL, size objcrt.CGSize) {
			objcrt.SendSuper[objc.ID](self, nsView, cmd, size)
			if w := windows[self]; w != nil {
				objcrt.Pool(w.sizeChanged)
			}
		}},
		after("viewDidChangeBackingProperties", (*Window).sizeChanged),
		after("viewDidChangeEffectiveAppearance", (*Window).appearanceChanged),
		on("gogpuiDisplayOptionsChanged:", func(w *Window, _ objc.ID) { w.appearanceChanged() }),
		{Cmd: objcrt.Sel("resetCursorRects"), Fn: func(self objc.ID, _ objc.SEL) {
			if w := windows[self]; w != nil {
				self.Send(objcrt.Sel("addCursorRect:cursor:"), objc.Send[objcrt.CGRect](self, objcrt.Sel("bounds")), nativeCursor(w.cursor))
			}
		}},
		on("gogpuiOpenMenu:", func(w *Window, _ objc.ID) { w.openMenu() }),
		on("gogpuiChooseItem:", func(w *Window, item objc.ID) {
			if w.menu != nil {
				w.menu.chosen = objc.Send[int](item, objcrt.Sel("tag"))
			}
		}),
		on("gogpuiTick:", func(w *Window, _ objc.ID) { w.tick() }),

		mouse("mouseDown:", platform.MouseDown),
		mouse("rightMouseDown:", platform.MouseDown),
		mouse("otherMouseDown:", platform.MouseDown),
		mouse("mouseUp:", platform.MouseUp),
		mouse("rightMouseUp:", platform.MouseUp),
		mouse("otherMouseUp:", platform.MouseUp),
		mouse("mouseMoved:", platform.MouseMove),
		mouse("mouseDragged:", platform.MouseDrag),
		mouse("rightMouseDragged:", platform.MouseDrag),
		mouse("otherMouseDragged:", platform.MouseDrag),
		mouse("mouseExited:", platform.MouseExit),
		on("mouseEntered:", func(*Window, objc.ID) {}),
		on("scrollWheel:", (*Window).scroll),
		on("keyDown:", (*Window).keyDown),
		{Cmd: objcrt.Sel("performKeyEquivalent:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) (handled bool) {
			if w := windows[self]; w != nil {
				objcrt.Pool(func() { handled = w.keyEquivalent(event) })
			}
			return handled
		}},
		on("keyUp:", func(w *Window, e objc.ID) { w.deliver(key(e, false)) }),

		// The drawing view is also the window's delegate.
		{Cmd: objcrt.Sel("windowShouldClose:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
			// Close releases the renderer and views, so AppKit must not close the window itself.
			if w := windows[self]; w != nil && w.handler.CloseRequested() {
				w.Close()
			}
			return false
		}},
		on("windowDidChangeOcclusionState:", func(w *Window, _ objc.ID) {
			const visible = 1 << 1
			w.occlusionChanged(objc.Send[uint](w.window, objcrt.Sel("occlusionState"))&visible != 0)
		}),
		on("windowDidChangeScreen:", func(w *Window, _ objc.ID) { w.makeLink() }),
		on("windowWillStartLiveResize:", func(w *Window, _ objc.ID) { w.setResizing(true) }),
		on("windowDidEndLiveResize:", func(w *Window, _ objc.ID) { w.setResizing(false) }),
		on("windowDidResize:", func(w *Window, _ objc.ID) { w.placeTrafficLights() }),
		on("windowDidEnterFullScreen:", (*Window).fullscreenChanged),
		on("windowDidExitFullScreen:", (*Window).fullscreenChanged),
		on("windowDidBecomeKey:", focus(true)),
		on("windowDidResignKey:", focus(false)),
	}

	methods = append(methods, textInputMethods()...)
	methods = append(methods, dragMethods()...)
	// AppKit gives an input context only to views that declare this protocol.
	client := []*objc.Protocol{objc.GetProtocol("NSTextInputClient")}

	var err error
	if rootClass, err = objc.RegisterClass("GoGPUIRootView", nsView, nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("isFlipped"), Fn: yes},
		{Cmd: objcrt.Sel("hitTest:"), Fn: func(self objc.ID, cmd objc.SEL, p objcrt.CGPoint) objc.ID {
			// Native views can lie over each other.
			if w := windowOf(self); w != nil && self != w.root {
				if n := w.natives[w.mouseNative]; n == nil || n.container != self {
					return 0
				}
			}
			return objcrt.SendSuper[objc.ID](self, nsView, cmd, p)
		}},
		// These arrive from a native view that does not use a key.
		{Cmd: objcrt.Sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) { windowOf(self).unusedKey() }},
		{Cmd: objcrt.Sel("doCommandBySelector:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.SEL) { windowOf(self).unusedKey() }},
		{Cmd: objcrt.Sel("scrollWheel:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			if w := windowOf(self); w != nil {
				objcrt.Pool(func() { w.scroll(event) })
			}
		}},
		{Cmd: objcrt.Sel("keyUp:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			if w := windowOf(self); w != nil {
				objcrt.Pool(func() { w.deliver(key(event, false)) })
			}
		}},
	}); err != nil {
		panic(err)
	}
	if drawingClass, err = objc.RegisterClass("GoGPUIView", nsView, client, nil, methods); err != nil {
		panic(err)
	}
	return rootClass, drawingClass
}

// position returns where something is in the view. method names its method that
// tells the place in the window.
func (w *Window) position(event objc.ID, method string) scene.Point {
	p := objc.Send[objcrt.CGPoint](event, objcrt.Sel(method))
	p = objc.Send[objcrt.CGPoint](w.view, objcrt.Sel("convertPoint:fromView:"), p, objc.ID(0))
	return scene.Point{X: float32(p.X), Y: float32(p.Y)}
}

// modifierBits follows the order of NSEventModifierFlags, from bit 17.
var modifierBits = [...]platform.Modifiers{platform.ModShift, platform.ModControl, platform.ModOption, platform.ModCommand}

func modifiers(event objc.ID) (m platform.Modifiers) {
	flags := objc.Send[uint](event, objcrt.Sel("modifierFlags"))
	for i, bit := range modifierBits {
		if flags&(1<<(17+i)) != 0 {
			m |= bit
		}
	}
	return m
}

func (w *Window) mouse(kind platform.MouseKind, button int, event objc.ID) {
	w.deliver(w.mouseEvent(kind, button, event))
}

func (w *Window) mouseEvent(kind platform.MouseKind, button int, event objc.ID) platform.MouseEvent {
	e := platform.MouseEvent{Kind: kind, Button: button, Position: w.position(event, "locationInWindow"), Modifiers: modifiers(event)}
	if kind == platform.MouseDown || kind == platform.MouseUp {
		e.ClickCount = objc.Send[int](event, objcrt.Sel("clickCount"))
	}
	return e
}

func (w *Window) scroll(event objc.ID) {
	w.handler.HandleEvent(platform.ScrollEvent{
		Position: w.position(event, "locationInWindow"),
		Delta: scene.Point{
			X: float32(objc.Send[float64](event, objcrt.Sel("scrollingDeltaX"))),
			Y: float32(objc.Send[float64](event, objcrt.Sel("scrollingDeltaY"))),
		},
		Precise:   objc.Send[bool](event, objcrt.Sel("hasPreciseScrollingDeltas")),
		Modifiers: modifiers(event),
	})
}

// keyNames maps macOS virtual key codes of keys that do not type a character.
var keyNames = map[uint16]string{
	36: "enter", 76: "enter", 48: "tab", 49: "space", 51: "backspace", 53: "escape", 117: "delete",
	123: "left", 124: "right", 125: "down", 126: "up", 115: "home", 119: "end", 116: "pageup", 121: "pagedown",
	122: "f1", 120: "f2", 99: "f3", 118: "f4", 96: "f5", 97: "f6", 98: "f7", 100: "f8", 101: "f9", 109: "f10", 103: "f11", 111: "f12",
}

func key(event objc.ID, down bool) platform.KeyEvent {
	name := keyNames[objc.Send[uint16](event, objcrt.Sel("keyCode"))]
	if name == "" {
		name = objcrt.GoString(event.Send(objcrt.Sel("charactersByApplyingModifiers:"), uint(0)))
	}
	return platform.KeyEvent{
		Key: name, Down: down, Repeat: objc.Send[bool](event, objcrt.Sel("isARepeat")), Modifiers: modifiers(event),
	}
}
