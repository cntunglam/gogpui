//go:build darwin

package darwin

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// nativeView is an embedded NSView. Its container sits beneath the drawing view
// and shows the part of it that the scene leaves visible.
type nativeView struct {
	view, container objc.ID
	drawn           scene.NativeView // as placed by the latest scene
	shown           bool
	painted         bool            // by the scene being applied
	depth           int             // the number of views at it and above it
	selected        *objcrt.NSRange // in its text, when it was hidden with the keyboard
}

// AttachNativeView implements platform.NativeViewHost. The view stays hidden
// until a scene contains its id.
func (w *Window) AttachNativeView(id uint64, handle uintptr) (detach func(), err error) {
	view := objc.ID(handle)
	switch {
	case w.closing:
		return nil, errClosed
	case id == 0 || view == 0:
		return nil, errors.New("darwin: a native view needs an id and a view")
	case w.natives[id] != nil:
		return nil, fmt.Errorf("darwin: native view %d is already attached", id)
	case view.Send(objcrt.Sel("superview")) != 0:
		return nil, errors.New("darwin: the native view already has a superview")
	}
	objcrt.Pool(func() {
		root, _ := viewClasses()
		n := &nativeView{view: view, container: objc.ID(root).Send(objcrt.Sel("new"))}
		view.Send(objcrt.Sel("retain"))
		n.container.Send(objcrt.Sel("setWantsLayer:"), true)
		n.container.Send(objcrt.Sel("setClipsToBounds:"), true)
		n.container.Send(objcrt.Sel("setHidden:"), true)
		n.container.Send(objcrt.Sel("addSubview:"), view)
		const below = -1
		w.root.Send(objcrt.Sel("addSubview:positioned:relativeTo:"), n.container, below, w.view)
		w.natives[id] = n
		if len(w.natives) == 1 {
			w.setOpaque(false)
		}
	})
	n := w.natives[id]
	return func() {
		if w.natives[id] == n {
			w.detach(id)
		}
	}, nil
}

func (w *Window) detach(id uint64) {
	n := w.natives[id]
	if n == nil {
		return
	}
	objcrt.Pool(func() {
		// Moving the keyboard can call back into the application, which may detach
		// the view or close the window, so the view leaves the map first.
		focused := w.focusedNative() == id
		delete(w.natives, id)
		if focused {
			w.SetFocusedNativeView(0, false)
		}
		n.view.Send(objcrt.Sel("removeFromSuperview"))
		n.container.Send(objcrt.Sel("removeFromSuperview"))
		releaseLater(n.view, n.container)
		if len(w.natives) == 0 && !w.closed {
			w.setOpaque(w.options.Background == platform.WindowOpaque)
		}
	})
}

func (w *Window) setOpaque(on bool) {
	if s, ok := w.renderer.(platform.SurfaceOptions); ok {
		s.SetOpaque(on)
	}
}

// placeNatives moves, shows, and hides the attached views to match s.
func (w *Window) placeNatives(s *scene.Scene) {
	if len(w.natives) == 0 {
		return
	}
	for i, p := range s.NativeViews {
		n := w.natives[p.ID]
		if n == nil {
			continue
		}
		n.painted = true
		depth := 1
		for k, o := range s.NativeViews {
			if o.Order > p.Order || o.Order == p.Order && k > i {
				depth++
			}
		}
		if n.depth != depth { // the layers move, because a view that moves loses the keyboard
			n.depth = depth
			n.container.Send(objcrt.Sel("layer")).Send(objcrt.Sel("setZPosition:"), float64(-depth))
		}
		p.Order = 0
		if n.shown && n.drawn == p {
			continue
		}
		points := func(b [4]float32) scene.Bounds {
			return scene.Bounds{X: b[0] / w.scale, Y: b[1] / w.scale, W: b[2] / w.scale, H: b[3] / w.scale}
		}
		full := points(p.Bounds)
		visible := full.Intersect(points(p.ContentMask))
		n.container.Send(objcrt.Sel("setFrame:"), rect(visible))
		full.X -= visible.X
		full.Y -= visible.Y
		n.view.Send(objcrt.Sel("setFrame:"), rect(full))
		if !n.shown || n.drawn.Background != p.Background {
			n.container.Send(objcrt.Sel("layer")).Send(objcrt.Sel("setBackgroundColor:"), cgColor(p.Background))
		}
		if !n.shown {
			n.container.Send(objcrt.Sel("setHidden:"), false)
		}
		n.drawn, n.shown = p, true
	}
	var editing *nativeView // to be hidden, but it has the keyboard
	focused := w.focusedNative()
	for id, n := range w.natives {
		if n.shown && !n.painted {
			n.shown = false
			if id == focused {
				editing = n
			} else {
				n.container.Send(objcrt.Sel("setHidden:"), true)
			}
		}
		n.painted = false
	}
	if editing != nil {
		// This can call back into the application, which may draw a newer scene or
		// detach the view.
		if text := w.nativeText(); text != 0 {
			r := objc.Send[objcrt.NSRange](text, objcrt.Sel("selectedRange"))
			editing.selected = &r
		}
		w.SetFocusedNativeView(0, false)
		if w.natives[focused] == editing && !editing.shown {
			editing.container.Send(objcrt.Sel("setHidden:"), true)
		}
	}
}

func rect(b scene.Bounds) objcrt.CGRect {
	return objcrt.CGRect{X: float64(b.X), Y: float64(b.Y), W: float64(b.W), H: float64(b.H)}
}

// cgColor converts premultiplied sRGB.
func cgColor(c [4]float32) objc.ID {
	a := float64(c[3])
	straight := func(v float32) float64 {
		if a == 0 {
			return 0
		}
		return float64(v) / a
	}
	return objcrt.Class("NSColor").Send(objcrt.Sel("colorWithSRGBRed:green:blue:alpha:"), straight(c[0]), straight(c[1]), straight(c[2]), a).
		Send(objcrt.Sel("CGColor"))
}

// nativeAt reports whether the handler gives a point to a view that is showing.
func (w *Window) nativeAt(p objcrt.CGPoint) bool {
	h, ok := w.handler.(platform.NativeViewHandler)
	if !ok || len(w.natives) == 0 {
		return false
	}
	id, ok := h.HitTestNativeView(scene.Point{X: float32(p.X), Y: float32(p.Y)})
	w.mouseNative = id
	return ok && w.natives[id] != nil && w.natives[id].shown
}

// SetFocusedNativeView implements platform.NativeViewHost.
func (w *Window) SetFocusedNativeView(id uint64, again bool) {
	if w.closed {
		return
	}
	was := w.movingFocus
	w.movingFocus = true
	defer func() { w.movingFocus = was }()
	target := w.view
	n := w.natives[id]
	if n != nil {
		target = n.view
	}
	w.window.Send(objcrt.Sel("makeFirstResponder:"), target)
	if w.window.Send(objcrt.Sel("firstResponder")) == w.window { // the view does not want it
		w.window.Send(objcrt.Sel("makeFirstResponder:"), w.view)
	}
	if n == nil || n.selected == nil {
		return
	}
	if text := w.nativeText(); again && text != 0 && w.focusedNative() == id {
		length := objc.Send[uint](text.Send(objcrt.Sel("string")), objcrt.Sel("length"))
		start := min(n.selected.Location, length)
		text.Send(objcrt.Sel("setSelectedRange:"), objcrt.NSRange{Location: start, Length: min(n.selected.Length, length-start)})
	}
	n.selected = nil
}

// nativeText returns the text view of AppKit that has the keyboard, or 0.
func (w *Window) nativeText() objc.ID {
	owner := w.window.Send(objcrt.Sel("firstResponder"))
	if owner != 0 && objc.Send[bool](owner, objcrt.Sel("isKindOfClass:"), objcrt.Class("NSTextView")) {
		return owner
	}
	return 0
}

// focusedNative returns the id of the embedded view that has the keyboard,
// platform.OutsideContent for another view of AppKit, and 0 for the content.
func (w *Window) focusedNative() uint64 {
	isView := func(id objc.ID) bool {
		return id != 0 && objc.Send[bool](id, objcrt.Sel("isKindOfClass:"), objcrt.Class("NSView"))
	}
	owner := w.window.Send(objcrt.Sel("firstResponder"))
	if owner == w.view || !isView(owner) {
		return 0
	}
	// A text field edits through an editor that all fields of a window share.
	if objc.Send[bool](owner, objcrt.Sel("isKindOfClass:"), objcrt.Class("NSText")) && objc.Send[bool](owner, objcrt.Sel("isFieldEditor")) {
		if owner = owner.Send(objcrt.Sel("delegate")); !isView(owner) {
			return platform.OutsideContent
		}
	}
	for id, n := range w.natives {
		if objc.Send[bool](owner, objcrt.Sel("isDescendantOf:"), n.view) {
			return id
		}
	}
	return platform.OutsideContent
}

// focusMoved tells the handler when a view of AppKit takes the keyboard, or gives it
// up, by itself.
func (w *Window) focusMoved() {
	if !w.movingFocus && w.window.Send(objcrt.Sel("firstResponder")) == w.window { // nothing would get the keys
		w.window.Send(objcrt.Sel("makeFirstResponder:"), w.view)
		return
	}
	id := w.focusedNative()
	if id == w.focused {
		return
	}
	w.focused = id
	if h, ok := w.handler.(platform.NativeViewHandler); ok && !w.movingFocus {
		h.NativeViewFocused(id)
	}
}

const keyDownType = 10 // NSEventTypeKeyDown

// keyBeforeNative offers a key to the handler before the native view that has the
// keyboard gets it.
func (w *Window) keyBeforeNative(event objc.ID) (handled bool) {
	h, ok := w.handler.(platform.NativeViewHandler)
	if !ok || w.closed || len(w.natives) == 0 || objc.Send[uint](event, objcrt.Sel("type")) != keyDownType {
		return false
	}
	objcrt.Pool(func() {
		if id := w.focusedNative(); w.offered == offerOf(event) || id == 0 || id == platform.OutsideContent {
			return
		}
		owner := w.window.Send(objcrt.Sel("firstResponder"))
		if objc.Send[bool](owner, objcrt.Sel("respondsToSelector:"), objcrt.Sel("hasMarkedText")) && objc.Send[bool](owner, objcrt.Sel("hasMarkedText")) {
			return
		}
		w.offered = offerOf(event)
		handled = h.KeyBeforeNativeView(key(event, true))
	})
	return handled
}

// windowOf returns the window that shows a view, or nil.
func windowOf(view objc.ID) *Window {
	if w := windows[view.Send(objcrt.Sel("window")).Send(objcrt.Sel("delegate"))]; w != nil && !w.closed {
		return w
	}
	return nil
}

// unusedKey gives the handler the key that a native view passes on.
func (w *Window) unusedKey() {
	if w == nil || w.closed || w.nativeKey == 0 {
		return
	}
	event := w.nativeKey
	w.nativeKey = 0 // a view can pass one key on more than once
	objcrt.Pool(func() {
		if !w.deliver(key(event, true)) {
			w.pressDefault(event)
		}
	})
}

// textState is what a key can change in a native text.
type textState struct {
	view     objc.ID
	hash     uint
	selected objcrt.NSRange
}

func (w *Window) textState() textState {
	text := w.nativeText()
	if text == 0 {
		return textState{}
	}
	return textState{text, objc.Send[uint](text.Send(objcrt.Sel("string")), objcrt.Sel("hash")), objc.Send[objcrt.NSRange](text, objcrt.Sel("selectedRange"))}
}

// silentKey reports whether a native text drops a key without passing it on when it
// has no use for it: a character with Command and Option, or Command and Control.
func (w *Window) silentKey(event objc.ID) bool {
	k := key(event, true)
	return w.nativeText() != 0 && k.Modifiers&platform.ModCommand != 0 && k.Modifiers&(platform.ModOption|platform.ModControl) != 0 &&
		utf8.RuneCountInString(k.Key) == 1
}

// pressDefault presses a default button with the Return key: the first one that can
// be clicked.
func (w *Window) pressDefault(event objc.ID) {
	if k := key(event, true); w.closed || k.Key != "enter" || k.Modifiers != 0 || k.Repeat {
		return
	}
	h, ok := w.handler.(platform.NativeViewHandler)
	if !ok {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(w.natives)) {
		for _, button := range defaultButtons(w.natives[id].view, nil) {
			b := objc.Send[objcrt.CGRect](button, objcrt.Sel("bounds"))
			center := objc.Send[objcrt.CGPoint](button, objcrt.Sel("convertPoint:toView:"), objcrt.CGPoint{X: b.X + b.W/2, Y: b.Y + b.H/2}, w.view)
			if at, ok := h.HitTestNativeView(scene.Point{X: float32(center.X), Y: float32(center.Y)}); ok && at == id {
				button.Send(objcrt.Sel("performClick:"), objc.ID(0))
				return
			}
		}
	}
}

// defaultButtons appends the enabled buttons in a view that Return presses.
func defaultButtons(view objc.ID, found []objc.ID) []objc.ID {
	if objc.Send[bool](view, objcrt.Sel("isKindOfClass:"), objcrt.Class("NSButton")) &&
		objcrt.GoString(view.Send(objcrt.Sel("keyEquivalent"))) == "\r" &&
		objc.Send[bool](view, objcrt.Sel("isEnabled")) && !objc.Send[bool](view, objcrt.Sel("isHiddenOrHasHiddenAncestor")) {
		return append(found, view)
	}
	views := view.Send(objcrt.Sel("subviews"))
	for i := range objc.Send[uint](views, objcrt.Sel("count")) {
		found = defaultButtons(views.Send(objcrt.Sel("objectAtIndex:"), i), found)
	}
	return found
}

// pressElsewhere tells the handler about a press that the content does not get.
func (w *Window) pressElsewhere(event objc.ID) {
	button := 0
	switch objc.Send[uint](event, objcrt.Sel("type")) {
	case 1: // NSEventTypeLeftMouseDown
	case 3, 25: // right and other
		button = objc.Send[int](event, objcrt.Sel("buttonNumber"))
	default:
		return
	}
	h, ok := w.handler.(platform.NativeViewHandler)
	if !ok || w.closed || w.window.Send(objcrt.Sel("attachedSheet")) != 0 { // a question takes the press
		return
	}
	objcrt.Pool(func() {
		all := w.root.Send(objcrt.Sel("superview"))
		if all.Send(objcrt.Sel("hitTest:"), objc.Send[objcrt.CGPoint](event, objcrt.Sel("locationInWindow"))) != w.view {
			h.MouseDownElsewhere(w.mouseEvent(platform.MouseDown, button, event))
		}
	})
}

// tabbed corrects where Tab leads from a control outside of the content: AppKit does
// not know the elements.
func (w *Window) tabbed(event objc.ID) {
	k := key(event, true)
	if h, ok := w.handler.(platform.NativeViewHandler); ok && !w.closed && k.Key == "tab" && k.Modifiers&^platform.ModShift == 0 &&
		w.focusedNative() != platform.OutsideContent {
		h.TabIntoContent(k.Modifiers != 0)
	}
}
