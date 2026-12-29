// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's tab_stop.rs and window.rs and changed.

package gpui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// KeyEvent reports a key.
type KeyEvent = platform.KeyEvent

// FocusHandle identifies something that can have the keyboard focus. Keep it in
// the view and give it to an element with TrackFocus.
type FocusHandle struct {
	id       uint64
	tabIndex int
	tabStop  bool
}

// FocusHandle returns a new handle.
func (a *App) FocusHandle() FocusHandle {
	a.check()
	a.lastFocus++
	return FocusHandle{id: a.lastFocus}
}

// TabIndex returns the handle with a place in the order of Tab. Equal places
// follow the order of the elements.
func (h FocusHandle) TabIndex(n int) FocusHandle { h.tabIndex = n; return h }

// TabStop returns the handle with Tab stopping at it or not.
func (h FocusHandle) TabStop(on bool) FocusHandle { h.tabStop = on; return h }

// Focus gives the keyboard focus of a window to the handle.
func (h FocusHandle) Focus(w *Window) { w.setFocus(h.id) }

// Restore gives the focus back to an element that had it before, such as when a menu
// closes. A text field keeps its selection.
func (h FocusHandle) Restore(w *Window) {
	if h.id != w.focus {
		w.restoring = true
		h.Focus(w)
		w.restoring = false
	}
}

// FocusNext moves the focus to the next tab stop inside the handle's element, or from
// the last to the first.
func (h FocusHandle) FocusNext(w *Window) { w.moveFocus(1, h.id) }

// FocusPrev moves the focus to the previous tab stop inside the handle's element, or
// from the first to the last.
func (h FocusHandle) FocusPrev(w *Window) { w.moveFocus(-1, h.id) }

// FocusInput moves the focus to the first text field inside the handle's element, in
// the last drawn frame.
func (h FocusHandle) FocusInput(w *Window) {
	w.app.check()
	for _, in := range w.shown.inputs {
		if w.shown.contains(h.id, in.focus) {
			w.setFocus(in.focus)
			return
		}
	}
}

// IsFocused reports whether the handle has the focus.
func (h FocusHandle) IsFocused(w *Window) bool { return h.id != 0 && w.focus == h.id }

// ContainsFocused reports whether the focus is on the handle's element or inside
// it, in the last drawn frame.
func (h FocusHandle) ContainsFocused(w *Window) bool {
	if h.IsFocused(w) {
		return true
	}
	return w.shown.contains(h.id, w.focus)
}

// contains reports whether an element is another one or inside it.
func (f *frame) contains(outer, focus uint64) bool {
	if outer == 0 || focus == 0 {
		return false
	}
	for at := f.nodeOf(focus); at >= 0; at = f.nodes[at].parent {
		if f.nodes[at].focus == outer {
			return true
		}
	}
	return false
}

func (w *Window) setFocus(id uint64) {
	w.app.check()
	w.defaultPrevented = true // the click being handled does not move the focus again
	if w.closed || w.focus == id {
		return
	}
	w.endComposition()
	w.focusRestored = w.restoring
	w.focus, w.pressedKey, w.nativeAway = id, "", 0
	w.app.lastFocus++
	w.focusMoves = w.app.lastFocus
	w.window.InvalidateCaret()
	w.Refresh()
	w.syncNativeFocus()
	w.reportFocus()
}

// Focused returns the handle that has the focus. Its Focus gives the focus back later,
// or takes it from every element if none has it now.
func (w *Window) Focused() FocusHandle { w.app.check(); return FocusHandle{id: w.focus} }

// FocusSerial returns a number that changes when the focus moves. It stays when
// the element with the focus is missing from a frame and comes back.
func (w *Window) FocusSerial() uint64 { w.app.check(); return w.focusMoves }

// FocusRestored reports whether Restore moved the focus to where it is.
func (w *Window) FocusRestored() bool { w.app.check(); return w.focusRestored }

// FocusMissing reports whether the element with the focus is missing from the last
// drawn frame, so that keys reach nothing.
func (w *Window) FocusMissing() bool {
	w.app.check()
	return w.focus != 0 && w.shown.nodeOf(w.focus) < 0
}

// endComposition keeps the unfinished text of an input method as it is.
func (w *Window) endComposition() {
	if in := w.InputHandler(); in != nil {
		w.unmark(in)
	}
}

func (w *Window) unmark(in platform.PlatformInputHandler) {
	if _, ok := in.MarkedRange(); ok {
		in.Unmark()
	}
}

// Blur takes the focus from the element that has it.
func (w *Window) Blur() { w.setFocus(0) }

// FocusNext moves the focus to the next tab stop, or from the last to the first.
func (w *Window) FocusNext() { w.moveFocus(1, 0) }

// FocusPrev moves the focus to the previous tab stop, or from the first to the
// last.
func (w *Window) FocusPrev() { w.moveFocus(-1, 0) }

// tabEntry is a focusable element. Its place is a path of tab indexes: those of
// the groups around it, and its own.
type tabEntry struct {
	focus       uint64
	stop        bool
	first, last int32 // in frame.tabPaths
}

func (f *frame) addTab(h FocusHandle, group []int) {
	first := int32(len(f.tabPaths))
	f.tabPaths = append(append(f.tabPaths, group...), h.tabIndex)
	f.tabs = append(f.tabs, tabEntry{h.id, h.tabStop, first, int32(len(f.tabPaths))})
	f.tabsSorted = false
}

// moveFocus goes to a tab stop, inside an element if within is not 0.
func (w *Window) moveFocus(step int, within uint64) {
	w.app.check()
	f := w.shown
	if !f.tabsSorted {
		slices.SortStableFunc(f.tabs, func(a, b tabEntry) int {
			return slices.Compare(f.tabPaths[a.first:a.last], f.tabPaths[b.first:b.last])
		})
		f.tabsSorted = true
	}
	n := len(f.tabs)
	at := slices.IndexFunc(f.tabs, func(t tabEntry) bool { return t.focus == w.focus })
	if at < 0 && step < 0 {
		at = n
	}
	for i := 1; i <= n; i++ {
		if t := f.tabs[((at+i*step)%n+n)%n]; t.stop && (within == 0 || t.focus != within && f.contains(within, t.focus)) {
			w.setFocus(t.focus)
			return
		}
	}
}

// TrackFocus connects a handle to the element. A click on the element gives it
// the focus.
func (d *DivElement) TrackFocus(h FocusHandle) *DivElement {
	d.interactive().focus = h
	return d
}

// TabIndex makes the element a tab stop with a place in the order of Tab.
func (d *DivElement) TabIndex(n int) *DivElement {
	a := d.interactive()
	a.focusable, a.setTabIndex, a.tabIndex, a.tabStop = true, true, n, true
	return d
}

// TabStop makes the element focusable, with Tab stopping at it or not.
func (d *DivElement) TabStop(on bool) *DivElement {
	a := d.interactive()
	a.focusable, a.setTabStop, a.tabStop = true, true, on
	return d
}

// TabGroup gives the tab indexes in the element an order of their own, at the
// place of the element's TabIndex.
func (d *DivElement) TabGroup() *DivElement { d.interactive().tabGroup = true; return d }

// Focus changes the look while the element has the focus.
func (d *DivElement) Focus(f func(s *StyleBuilder)) *DivElement {
	d.interactive().focusStyle = f
	return d
}

// FocusVisible changes the look while the element has the focus and the user
// works with the keyboard.
func (d *DivElement) FocusVisible(f func(s *StyleBuilder)) *DivElement {
	d.interactive().focusVisible = f
	return d
}

type elementFocus struct{ id uint64 }

// prepaintFocus gives the element its place in the order of Tab and in the path
// of keys. It returns the node for the elements inside.
func (d *DivElement) prepaintFocus(w *Window) (node int32) {
	a, f := d.act, w.next
	if a != nil && a.focusable && a.focus.id == 0 {
		s, isNew := stateAt[elementFocus](w, d.scope.seal)
		if isNew {
			s.id = w.app.FocusHandle().id
		}
		a.focus.id = s.id
	}
	var focus uint64
	if a != nil {
		if a.setTabIndex {
			a.focus.tabIndex = a.tabIndex
		}
		if a.setTabIndex || a.setTabStop {
			a.focus.tabStop = a.tabStop
		}
		if a.tabGroup {
			w.tabGroups = append(w.tabGroups, a.tabIndex)
		}
		if focus = a.focus.id; focus != 0 {
			f.addTab(a.focus, w.tabGroups)
		}
	}
	if len(f.nodes) > 0 && (a == nil || focus == 0 && len(a.keyContext) == 0 && len(a.actions) == 0 && !d.has(onKeyDown) && !d.has(onKeyUp)) {
		return w.node
	}
	f.nodes = append(f.nodes, dispatchNode{parent: w.node, focus: focus, div: d})
	return int32(len(f.nodes) - 1)
}

type focusWatch struct {
	focus uint64
	f     func(focused bool, w *Window, cx *App)
}

// WatchFocus calls f when a handle gets or loses the focus. Call it in Paint in
// every frame: an element that is missing from a frame loses the focus, as it
// does when the window closes. The element that loses the focus is told first.
func (w *Window) WatchFocus(h FocusHandle, f func(focused bool, w *Window, cx *App)) {
	w.mustDraw()
	if h.id != 0 {
		w.next.watches = append(w.next.watches, focusWatch{h.id, f})
	}
}

// reportFocus tells watchers what changed since the last report.
func (w *Window) reportFocus() {
	for {
		var now focusWatch
		if w.focus != 0 && !w.closed {
			if i := slices.IndexFunc(w.shown.watches, func(o focusWatch) bool { return o.focus == w.focus }); i >= 0 {
				now = w.shown.watches[i]
			}
		}
		was := w.watched
		switch {
		case was.focus == now.focus:
			w.watched = now
			return
		case was.focus != 0:
			w.watched = focusWatch{}
			was.f(false, w, w.app)
		default:
			w.watched = now
			now.f(true, w, w.app)
		}
	}
}

type inputArea struct {
	focus   uint64
	handler platform.PlatformInputHandler
}

// EditHandler is implemented by text fields that run editing commands, such as
// deleting a character.
type EditHandler interface {
	Edit(c platform.EditCommand) (handled bool)
}

// HandleInput sends text from the keyboard and from input methods to a text field
// while a handle has the focus. Call it in Paint. A text field that implements
// EditHandler receives editing commands as well.
func (w *Window) HandleInput(h FocusHandle, in platform.PlatformInputHandler) {
	w.mustDraw()
	if h.id != 0 {
		w.next.inputs = append(w.next.inputs, inputArea{h.id, in})
	}
}

// InputHandler returns the text field that has the focus, or nil.
func (w *Window) InputHandler() platform.PlatformInputHandler {
	w.app.check()
	if w.focus != 0 && !w.closed {
		for _, in := range w.shown.inputs {
			if in.focus == w.focus {
				return in.handler
			}
		}
	}
	return nil
}

// InputHandler implements platform.WindowHandler. The platform can change the text
// through the result, and requests a frame by itself.
func (h handler) InputHandler() platform.PlatformInputHandler {
	h.w.stale, h.w.idle = true, false
	return h.w.InputHandler()
}

// IsActive reports whether the window receives the keyboard.
func (w *Window) IsActive() bool { w.app.check(); return w.active }

func (w *Window) editEvent(e platform.EditEvent) bool {
	in, ok := w.InputHandler().(EditHandler)
	if !ok || !in.Edit(e.Command) {
		return false
	}
	if !w.closed {
		w.window.InvalidateCaret()
		w.Refresh()
	}
	return true
}

func center(b scene.Bounds) scene.Point { return scene.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }
