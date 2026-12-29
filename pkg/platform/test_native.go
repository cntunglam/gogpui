package platform

import (
	"errors"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// testNatives holds the native views of a window. Their handles are only numbers.
type testNatives struct {
	views     map[uint64]*testNative
	focused   uint64
	composing bool
}

type testNative struct {
	handle uintptr
	uses   func(KeyEvent) bool
	keys   []KeyEvent
	clicks int
}

// AttachNativeView implements NativeViewHost.
func (w *testWindow) AttachNativeView(id uint64, view uintptr) (detach func(), err error) {
	if w.closed || id == 0 || view == 0 || w.natives.views[id] != nil {
		return nil, errors.New("the native view cannot be attached")
	}
	if w.natives.views == nil {
		w.natives.views = map[uint64]*testNative{}
	}
	n := &testNative{handle: view}
	w.natives.views[id] = n
	return func() {
		if w.natives.views[id] == n {
			delete(w.natives.views, id)
			if w.natives.focused == id {
				w.natives.focused = 0
			}
		}
	}, nil
}

// SetFocusedNativeView implements NativeViewHost.
func (w *testWindow) SetFocusedNativeView(id uint64, _ bool) {
	w.natives.composing = false
	if w.natives.views[id] == nil {
		id = 0
	}
	w.natives.focused = id
}

func (w *testWindow) native(handle uintptr) (id uint64, n *testNative) {
	for id, n := range w.natives.views {
		if n.handle == handle {
			return id, n
		}
	}
	return 0, nil
}

// nativeEvent gives an event to a native view, as the system does before the window
// sees it. It reports whether the view keeps the event.
func (w *testWindow) nativeEvent(e Event) bool {
	h, ok := w.handler.(NativeViewHandler)
	if !ok {
		return false
	}
	switch e := e.(type) {
	case MouseEvent:
		if e.Kind != MouseDown {
			return false
		}
		id, ok := h.HitTestNativeView(e.Position)
		n := w.natives.views[id]
		if !ok || n == nil {
			return false
		}
		h.MouseDownElsewhere(e)
		if w.closed || w.natives.views[id] != n {
			return true
		}
		n.clicks++
		w.moveNativeFocus(id)
		return true
	case KeyEvent:
		n := w.natives.views[w.natives.focused]
		if n == nil {
			return false
		}
		if !w.natives.composing && h.KeyBeforeNativeView(e) {
			return true
		}
		if n = w.natives.views[w.natives.focused]; n == nil {
			return false
		}
		n.keys = append(n.keys, e)
		return w.natives.composing || n.uses != nil && n.uses(e)
	}
	return false
}

func (w *testWindow) moveNativeFocus(id uint64) {
	if w.natives.focused != id {
		w.natives.focused, w.natives.composing = id, false
		w.handler.(NativeViewHandler).NativeViewFocused(id)
	}
}

// FocusNative acts as if a native view of the newest window took the keyboard by
// itself, or with 0 gave it up.
func (p *TestPlatform) FocusNative(view uintptr) {
	if w := p.newest(); w != nil {
		id, _ := w.native(view)
		w.moveNativeFocus(id)
	}
}

// FocusOutside acts as if a control outside of the content of the newest window took
// the keyboard, such as a field in a toolbar.
func (p *TestPlatform) FocusOutside() {
	if w := p.newest(); w != nil {
		w.moveNativeFocus(OutsideContent)
	}
}

// FocusedNative returns the native view of the newest window that has the keyboard,
// or 0.
func (p *TestPlatform) FocusedNative() uintptr {
	if w := p.newest(); w != nil {
		if n := w.natives.views[w.natives.focused]; n != nil {
			return n.handle
		}
	}
	return 0
}

// ComposeInNative makes the focused native view hold unfinished text of an input
// method, or not.
func (p *TestPlatform) ComposeInNative(on bool) {
	if w := p.newest(); w != nil {
		w.natives.composing = on
	}
}

// NativeUses sets which keys a native view uses. At first it uses none.
func (p *TestPlatform) NativeUses(view uintptr, uses func(KeyEvent) bool) {
	if w := p.newest(); w != nil {
		if _, n := w.native(view); n != nil {
			n.uses = uses
		}
	}
}

// NativeInput returns the keys and the number of clicks that a native view received.
func (p *TestPlatform) NativeInput(view uintptr) (keys []KeyEvent, clicks int) {
	if w := p.newest(); w != nil {
		if _, n := w.native(view); n != nil {
			return n.keys, n.clicks
		}
	}
	return nil, 0
}

// NativePlace returns what the newest window's last scene has for a native view. A
// view that is attached but in no scene is hidden.
func (p *TestPlatform) NativePlace(view uintptr) (place scene.NativeView, attached, shown bool) {
	w := p.newest()
	if w == nil {
		return place, false, false
	}
	id, n := w.native(view)
	if n == nil {
		return place, false, false
	}
	if w.last != nil {
		for _, v := range w.last.NativeViews {
			if v.ID == id {
				return v, true, true
			}
		}
	}
	return place, true, false
}
