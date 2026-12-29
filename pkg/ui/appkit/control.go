//go:build darwin

// Package appkit has controls of macOS that stand between the elements of a window.
//
// A control belongs to one window. Create it with the window, keep it in the state of
// a view, and show it with gpui.ViewOf. Its handlers run when the user changes it, not
// when the application does. Close releases a control; one that nothing refers to is
// released by itself some time later.
//
// A control takes clicks up to 4 points around it, where its focus ring appears. Leave
// that much room beside it.
package appkit

import (
	"log/slog"
	"weak"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func init() { objcrt.Load("AppKit") }

// ring is the room for the focus ring around a control, in points.
const ring = 4

// corner is the radius of the corners of most controls, in points.
const corner = 6

// control is the common part of the controls that stand between elements.
type control struct{ part }

// part is what they have in common with the items of a toolbar.
type part struct {
	native   *gpui.NativeView // nil if the window has no native views
	window   *gpui.Window
	cx       *gpui.App
	refresh  func()  // draws the views that show the control again
	view     objc.ID // the control itself, until it is closed
	wrapper  objc.ID
	size     scene.Size  // the natural size; 0 is what the parent gives
	margin   float32     // around the control, inside of wrapper
	radius   float32     // of its corners; 0 for round ends
	segments bool        // the ring is around one part
	insets   *[2]float32 // of that part from the left and right end, once measured
	typing   bool        // it takes text, so Tab always stops at it
	display  bool        // it takes no input
	act      func()      // the user used it
	submit   func()      // the user pressed Enter in it
}

// controls finds the control of a view that sends an action. It is used on the UI
// thread only.
var controls = map[objc.ID]weak.Pointer[part]{}

func find(view objc.ID) *part {
	c := controls[view].Value()
	if c == nil || c.view == 0 {
		return nil
	}
	return c
}

// attach puts a new view into the window and returns c. It takes over the caller's
// reference to the view.
func attach[T any](c *control, view objc.ID, w *gpui.Window, cx *gpui.Context[T]) *control {
	c.window, c.cx, c.view = w, cx.App, view
	self := cx.Entity().Downgrade()
	c.refresh = func() {
		if e, ok := self.Upgrade(); ok {
			e.Update(cx.App, func(_ *T, cx *gpui.Context[T]) { cx.Notify() })
		}
	}
	objcrt.Pool(func() {
		wrapperClass, _ := classes()
		c.wrapper = objc.ID(wrapperClass).Send(objcrt.Sel("new"))
		c.wrapper.Send(objcrt.Sel("addSubview:"), view)
		if objc.Send[bool](view, objcrt.Sel("respondsToSelector:"), objcrt.Sel("setTarget:")) {
			view.Send(objcrt.Sel("setTarget:"), target())
			view.Send(objcrt.Sel("setAction:"), objcrt.Sel("gogpuiAct:"))
		}
		if !c.display {
			noRing(view)
		}
		c.measure()
	})
	native, err := gpui.NewNativeView(uintptr(c.wrapper), w)
	if err != nil {
		slog.Error("appkit: cannot show a control", "error", err)
	} else {
		c.native = native
		native.SetInteractive(!c.display)
	}
	controls[view], controls[c.wrapper] = weak.Make(&c.part), weak.Make(&c.part)
	wrapper := c.wrapper
	gpui.OnRelease(cx, func(*gpui.App) { free(native, view, wrapper) })
	return c
}

// free gives up the references to a control's views, once.
func free(native *gpui.NativeView, view, wrapper objc.ID) {
	if _, ok := controls[wrapper]; !ok {
		return
	}
	delete(controls, view)
	delete(controls, wrapper)
	if native != nil {
		native.Close()
	}
	releaseLater(view, wrapper)
}

// releaseLater gives up references once AppKit has handled the present event, which
// can be a click on one of them.
func releaseLater(ids ...objc.ID) {
	for _, id := range ids {
		id.Send(objcrt.Sel("performSelectorOnMainThread:withObject:waitUntilDone:"), objcrt.Sel("release"), objc.ID(0), false)
	}
}

// Close removes the control from its window and releases it. It can be called from
// a handler of the control.
func (c *control) Close() {
	if c.view != 0 {
		view := c.view
		c.view = 0
		free(c.native, view, c.wrapper)
		c.refresh()
	}
}

// FocusHandle returns the handle that has the focus while the control has the
// keyboard.
func (c *control) FocusHandle() gpui.FocusHandle {
	if c.native == nil {
		return gpui.FocusHandle{}
	}
	return c.native.FocusHandle()
}

// change calls f with the control's view, unless it is closed, and draws it again.
func (c *part) change(f func(view objc.ID)) {
	if c.view == 0 {
		return
	}
	objcrt.Pool(func() {
		f(c.view)
		c.measure()
	})
	c.refresh()
}

// number returns a whole number that the control has, or 0 if it is closed.
func (c *part) number(name string) int {
	if c.view == 0 {
		return 0
	}
	return objc.Send[int](c.view, objcrt.Sel(name))
}

func (c *part) string(name string) (s string) {
	if c.view != 0 {
		objcrt.Pool(func() { s = objcrt.GoString(c.view.Send(objcrt.Sel(name))) })
	}
	return s
}

// measure asks the control for its natural size.
func (c *part) measure() {
	size := objc.Send[objcrt.CGSize](c.view, objcrt.Sel("intrinsicContentSize"))
	c.insets = nil
	c.size = scene.Size{W: max(float32(size.W), 0), H: max(float32(size.H), 0)}
}

func (c *part) enable(on bool) {
	if c.enabled() == on {
		return
	}
	c.change(func(v objc.ID) {
		v.Send(objcrt.Sel("setEnabled:"), on)
		if on && c.native != nil && c.native.FocusHandle().IsFocused(c.window) && !objc.Send[bool](c.wrapper, objcrt.Sel("isHiddenOrHasHiddenAncestor")) {
			c.wrapper.Send(objcrt.Sel("window")).Send(objcrt.Sel("makeFirstResponder:"), c.wrapper)
		}
	})
}

func (c *part) enabled() bool {
	return c.view != 0 && objc.Send[bool](c.view, objcrt.Sel("isEnabled"))
}

func (c *part) on(color gpui.Color) {
	if c.native != nil {
		c.native.SetBackground(color)
	}
}

// element shows the control in its natural size, with room around it that does not
// count in the layout.
func (c *control) element() gpui.Element {
	d := gpui.Div().Relative().ShrinkNone()
	if c.size.W > 0 {
		d.W(gpui.Px(c.size.W))
	} else {
		d.WFull()
	}
	if c.size.H > 0 {
		d.H(gpui.Px(c.size.H))
	} else {
		d.HFull()
	}
	if c.native == nil || c.view == 0 {
		return d
	}
	if !c.display {
		c.native.SetTabStop(c.enabled() && (c.typing || keyboardForAll()))
	}
	m := gpui.Px(-c.margin)
	d.Child(gpui.Div().Absolute().Left(m).Right(m).Top(m).Bottom(m).Child(c.native.Element()))
	if c.typing { // the pointer over text
		d.Child(gpui.Div().Absolute().Left(gpui.Px(0)).Right(gpui.Px(0)).Top(gpui.Px(0)).Bottom(gpui.Px(0)).CursorText())
	}
	if r := c.focusRing(); r != nil {
		d.Child(r)
	}
	return d
}

// keyboardForAll reports whether the user has chosen that Tab goes to all controls.
var keyboardForAll = func() bool {
	app := objcrt.Class("NSApplication").Send(objcrt.Sel("sharedApplication"))
	return objc.Send[bool](app, objcrt.Sel("isFullKeyboardAccessEnabled"))
}

var (
	wrapperClass, targetClass objc.Class
	targetObject              objc.ID
)

func target() objc.ID {
	if targetObject == 0 {
		_, c := classes()
		targetObject = objc.ID(c).Send(objcrt.Sel("new"))
	}
	return targetObject
}

func classes() (wrapper, target objc.Class) {
	if wrapperClass != 0 {
		return wrapperClass, targetClass
	}
	yes := func(objc.ID, objc.SEL) bool { return true }
	nsView := objc.GetClass("NSView")
	// used calls one of the control's functions in the course of an event.
	used := func(view objc.ID, f func(c *part) func()) {
		c := find(view)
		if c == nil {
			return
		}
		c.segmentMoved()
		if g := f(c); g != nil {
			objcrt.Pool(g)
		}
	}
	act := func(c *part) func() { return c.act }
	var err error
	wrapperClass, err = objc.RegisterClass("GoGPUIControl", nsView, nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("isFlipped"), Fn: yes},
		{Cmd: objcrt.Sel("acceptsFirstResponder"), Fn: yes},
		{Cmd: objcrt.Sel("canBecomeKeyView"), Fn: func(objc.ID, objc.SEL) bool { return false }}, // only its control
		{Cmd: objcrt.Sel("becomeFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
			c := find(self)
			if c == nil || !objc.Send[bool](c.view, objcrt.Sel("acceptsFirstResponder")) {
				return false
			}
			self.Send(objcrt.Sel("window")).Send(objcrt.Sel("makeFirstResponder:"), c.view)
			return true
		}},
		{Cmd: objcrt.Sel("setFrameSize:"), Fn: func(self objc.ID, cmd objc.SEL, size objcrt.CGSize) {
			objcrt.SendSuper[objc.ID](self, nsView, cmd, size)
			if c := find(self); c != nil {
				c.place(size)
			}
		}},
	})
	if err != nil {
		panic(err)
	}
	targetClass, err = objc.RegisterClass("GoGPUIControlTarget", objc.GetClass("NSObject"), nil, nil, append(toolbarMethods(), []objc.MethodDef{
		{Cmd: objcrt.Sel("gogpuiAct:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) { used(sender, act) }},
		{Cmd: objcrt.Sel("controlTextDidChange:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
			used(note.Send(objcrt.Sel("object")), act)
		}},
		{Cmd: objcrt.Sel("control:textView:doCommandBySelector:"), Fn: func(_ objc.ID, _ objc.SEL, sender, _ objc.ID, command objc.SEL) (done bool) {
			if command == objcrt.Sel("insertNewline:") {
				used(sender, func(c *part) func() { done = c.submit != nil; return c.submit })
			}
			return done
		}},
	}...))
	if err != nil {
		panic(err)
	}
	return wrapperClass, targetClass
}

// place puts the control inside of its margin.
func (c *part) place(size objcrt.CGSize) {
	m := float64(c.margin)
	inside := objcrt.CGRect{X: m, Y: m, W: max(size.W-2*m, 0), H: max(size.H-2*m, 0)}
	c.view.Send(objcrt.Sel("setFrame:"), objc.Send[objcrt.CGRect](c.view, objcrt.Sel("frameForAlignmentRect:"), inside))
}

func alloc(class string) objc.ID { return objcrt.Class(class).Send(objcrt.Sel("alloc")) }

func initFrame(class string) objc.ID {
	return alloc(class).Send(objcrt.Sel("initWithFrame:"), objcrt.CGRect{W: 100, H: 24})
}

// image returns a picture from Apple's SF Symbols, or 0 if there is none.
func image(symbol string) objc.ID {
	if symbol == "" {
		return 0
	}
	return objcrt.Class("NSImage").Send(objcrt.Sel("imageWithSystemSymbolName:accessibilityDescription:"), objcrt.NSString(symbol), objc.ID(0))
}
