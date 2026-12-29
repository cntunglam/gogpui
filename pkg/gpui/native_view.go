package gpui

import (
	"errors"
	"log/slog"
	"reflect"
	"slices"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// ErrNativeViewsUnsupported is the error of NewNativeView in a window that cannot
// show views of the platform.
var ErrNativeViewsUnsupported = errors.New("gpui: the window does not support native views")

// NativeView shows a view of the platform in a window, beneath what the window
// draws: elements painted before it are erased in its area, and elements painted
// after it cover it. It ignores opacity. AppKit draws the focus ring of a view above
// everything: set its focusRingType to none if elements can cover it.
//
// The view receives the clicks where no element that blocks the mouse is above it, and
// passes on the scrolling that it does not use. The elements around it are hovered
// together with it, and take what is dropped on it.
//
// While it has the focus it receives the keys first, except those of reserved
// actions; the elements around it get the keys that it does not use. Out of view, for
// example in a list, it keeps the focus but receives no keys until it is back.
type NativeView struct {
	id         uint64
	window     *Window
	detach     func()
	focus      FocusHandle
	reserved   []Action
	background Color
	display    bool   // it takes no input
	painted    uint64 // the last frame that shows it
	reported   bool
}

// NewNativeView attaches a view that is in no window yet: an NSView pointer on
// macOS. The window keeps the view until Close, or until the window closes. Keep
// the result in the state of a view and place its Element in every frame.
func NewNativeView(view uintptr, w *Window) (*NativeView, error) {
	w.app.check()
	host, ok := w.window.(platform.NativeViewHost)
	if !ok {
		return nil, ErrNativeViewsUnsupported
	}
	if w.closed {
		return nil, errors.New("gpui: the window is closed")
	}
	n := &NativeView{window: w, focus: w.app.FocusHandle().TabStop(true), reserved: []Action{FocusNext{}, FocusPrev{}}}
	n.id = n.focus.id
	detach, err := host.AttachNativeView(n.id, view)
	if err != nil {
		return nil, err
	}
	n.detach = detach
	w.natives = append(w.natives, n)
	return n, nil
}

// FocusHandle returns the handle that has the focus while the view has the keyboard.
func (n *NativeView) FocusHandle() FocusHandle { return n.focus }

// ReserveAction makes the keys of an action run it before the view sees them, except
// while the view holds unfinished text of an input method. FocusNext and FocusPrev
// are reserved from the start.
func (n *NativeView) ReserveAction(a Action) {
	n.window.app.check()
	if !n.reserves(a) {
		n.reserved = append(n.reserved, a)
	}
}

// ReleaseAction leaves the keys of an action to the view, such as Tab to an editor.
func (n *NativeView) ReleaseAction(a Action) {
	n.window.app.check()
	n.reserved = slices.DeleteFunc(n.reserved, func(o Action) bool { return reflect.DeepEqual(o, a) })
}

func (n *NativeView) reserves(a Action) bool {
	return slices.ContainsFunc(n.reserved, func(o Action) bool { return reflect.DeepEqual(o, a) })
}

// SetTabStop tells whether Tab stops at the view, as it does at first.
func (n *NativeView) SetTabStop(on bool) {
	n.window.app.check()
	n.focus.tabStop = on
}

// SetBackground sets the color behind the view. It is transparent at first, which
// shows the window's own background, not the elements painted before the view.
func (n *NativeView) SetBackground(c Color) {
	n.window.app.check()
	if n.background != c {
		n.background = c
		n.window.Refresh()
	}
}

// SetInteractive tells whether the view takes the mouse and the keyboard. Elements
// over a view that does not work as if it were painted.
func (n *NativeView) SetInteractive(on bool) {
	w := n.window
	w.app.check()
	if n.display == !on {
		return
	}
	n.display = !on
	if n.display && n.focus.IsFocused(w) {
		w.Blur()
	}
	w.Refresh()
}

// Close removes the view from the window and releases it.
func (n *NativeView) Close() {
	w := n.window
	w.app.check()
	if n.detach == nil {
		return
	}
	detach := n.detach
	n.detach = nil
	w.natives = slices.DeleteFunc(w.natives, func(o *NativeView) bool { return o == n })
	if n.focus.IsFocused(w) {
		w.Blur()
	}
	detach()
	w.Refresh()
}

// Element returns an element that shows the view and fills its parent. A frame can
// hold one of them.
func (n *NativeView) Element() Element {
	d := Div().SizeFull()
	if n.detach == nil {
		return d
	}
	if !n.display {
		d.TrackFocus(n.focus)
	}
	e := NewElement[nativeElement]()
	e.view = n
	return d.Child(e)
}

type nativeElement struct {
	view   *NativeView
	hitbox Hitbox
}

// RequestLayout implements Element.
func (e *nativeElement) RequestLayout(w *Window, _ *App) layout.LayoutID {
	s := layout.DefaultStyle()
	s.Size = [2]Length{Rel(1), Rel(1)}
	return w.Layout(&s, nil)
}

// Prepaint implements Element.
func (e *nativeElement) Prepaint(w *Window, _ *App, b scene.Bounds) {
	if !e.view.display {
		e.hitbox = w.InsertHitbox(b, HitboxBlockExceptScroll)
		w.next.hitboxes[e.hitbox.index].native = true
	}
}

// Paint implements Element.
func (e *nativeElement) Paint(w *Window, _ *App, b scene.Bounds) {
	n := e.view
	switch {
	case n.detach == nil:
		return
	case n.window != w:
		n.report("gpui: a native view is painted in another window")
		return
	case n.painted == w.next.id:
		n.report("gpui: a native view is painted twice in a frame")
		return
	}
	if visible := b.Intersect(w.mask); !(visible.W > 0 && visible.H > 0) {
		return
	}
	n.painted = w.next.id
	if !n.display {
		w.next.natives = append(w.next.natives, nativeArea{e.hitbox, n})
	}
	w.scene.AddNativeView(scene.NativeView{
		ID: n.id, Bounds: w.pixels(b), ContentMask: w.pixels(w.mask), Background: n.background.premultiply(1),
	})
}

func (n *NativeView) report(problem string) {
	if !n.reported {
		n.reported = true
		slog.Error(problem)
	}
}

// nativeArea is where a view takes the mouse.
type nativeArea struct {
	hitbox Hitbox
	view   *NativeView
}

func (w *Window) nativeByFocus(focus uint64) *NativeView {
	if i := slices.IndexFunc(w.natives, func(n *NativeView) bool { return n.focus.id == focus }); focus != 0 && i >= 0 {
		return w.natives[i]
	}
	return nil
}

// syncNativeFocus gives the keyboard to the native view that has the focus and is
// shown, or to the window's own content.
func (w *Window) syncNativeFocus() {
	if len(w.natives) == 0 && w.nativeFocus == 0 || w.closed {
		return
	}
	if w.nativeFocus == platform.OutsideContent && w.focus == 0 { // which keeps the keyboard
		return
	}
	id := uint64(0)
	if n := w.nativeByFocus(w.focus); n != nil && !n.display && n.painted == w.shown.id {
		id = n.id
	}
	if id == w.nativeFocus {
		return
	}
	again := id != 0 && w.nativeAway == id
	w.nativeAway = 0
	if id == 0 && w.focus == w.nativeFocus { // it is out of sight
		w.nativeAway = w.focus
	}
	w.nativeFocus = id
	w.window.(platform.NativeViewHost).SetFocusedNativeView(id, again)
}

// HitTestNativeView implements platform.NativeViewHandler.
func (h handler) HitTestNativeView(p scene.Point) (id uint64, ok bool) {
	w := h.w
	if w.closed || len(w.shown.natives) == 0 {
		return 0, false
	}
	top, ok := w.shown.blocker(p)
	if !ok {
		return 0, false
	}
	for _, a := range w.shown.natives {
		if a.hitbox.index == top && a.view.detach != nil && !a.view.display {
			return a.view.id, true
		}
	}
	return 0, false
}

// NativeViewFocused implements platform.NativeViewHandler.
func (h handler) NativeViewFocused(id uint64) {
	w := h.w
	if w.closed || id == w.nativeFocus {
		return
	}
	was := w.nativeByFocus(w.nativeFocus)
	w.nativeFocus = id
	switch n := w.nativeByFocus(id); {
	case id == platform.OutsideContent:
		w.Blur()
	case n != nil:
		w.setFocus(n.focus.id)
	case was != nil && was.focus.IsFocused(w):
		w.Blur()
	}
}

// MouseDownElsewhere implements platform.NativeViewHandler.
func (h handler) MouseDownElsewhere(e MouseEvent) {
	w := h.w
	if w.closed || w.app.drawing == w {
		return
	}
	w.hideTooltip()
	a, f, id := w.app, w.shown, w.shown.id
	outer := a.propagate
	a.propagate = true
	defer func() { a.propagate = outer }()
	for i := 0; i < len(f.listeners) && a.propagate; i++ {
		if d, ok := f.listeners[i].(*DivElement); ok {
			if d.mouse(e, Capture, w, a); !w.live(id) {
				return
			}
		}
	}
}

// TabIntoContent implements platform.NativeViewHandler.
func (h handler) TabIntoContent(back bool) {
	w := h.w
	if w.closed || w.app.drawing == w {
		return
	}
	w.Blur()
	if back {
		w.FocusPrev()
	} else {
		w.FocusNext()
	}
}

// KeyBeforeNativeView implements platform.NativeViewHandler.
func (h handler) KeyBeforeNativeView(e KeyEvent) (handled bool) {
	w := h.w
	if w.closed || w.app.drawing == w || !e.Down {
		return false
	}
	if e.Key == "escape" && w.drag != nil && !w.drag.files {
		w.CancelDrag()
		return true
	}
	n := w.nativeByFocus(w.focus)
	if n == nil {
		return false
	}
	a, outer, path := w.app, w.app.propagate, w.focusPath()
	a.propagate, w.defaultPrevented = true, false
	defer func() { w.path, a.propagate = path[:0], outer }()
	w.reservedRan, a.passedOn = false, nil
	for _, action := range a.actionsFor(e, contextsOf(path)) {
		if !n.reserves(action) {
			continue
		}
		w.reservedRan = true
		if w.runForKey(path, action) {
			return true
		}
	}
	return false
}
