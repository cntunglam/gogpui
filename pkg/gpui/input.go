// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's window.rs and changed.

package gpui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type (
	MouseEvent  = platform.MouseEvent
	ScrollEvent = platform.ScrollEvent
)

// MouseEventType lists the events that OnMouse accepts.
type MouseEventType interface{ MouseEvent | ScrollEvent }

// Phase is a pass of an event through the listeners of a window.
type Phase uint8

const (
	Capture Phase = iota // from the back to the front
	Bubble               // from the front to the back
)

// listener receives the mouse and scroll events of a window.
type listener interface {
	mouse(e platform.Event, phase Phase, w *Window, cx *App)
}

type listenerFunc[E MouseEventType] func(E, Phase, *Window, *App)

func (f listenerFunc[E]) mouse(e platform.Event, phase Phase, w *Window, cx *App) {
	if e, ok := e.(E); ok {
		f(e, phase, w, cx)
	}
}

// OnMouse calls f for every event of type E until the next frame, wherever the
// mouse is, also when it leaves the window. Call it in Paint; Hitbox.Hovered tells
// whether the event is over the element.
func (w *Window) OnMouse[E MouseEventType](f func(e E, phase Phase, w *Window, cx *App)) {
	w.mustDraw()
	w.next.listeners = append(w.next.listeners, listenerFunc[E](f))
}

// StopPropagation keeps the event being handled from the remaining elements.
func (a *App) StopPropagation() { a.check(); a.propagate = false }

// Propagate passes the event being handled on to the remaining elements.
func (a *App) Propagate() { a.check(); a.propagate = true }

// PreventDefault keeps the window from its own reaction to the event being
// handled, such as moving the focus to a clicked element.
func (w *Window) PreventDefault() { w.app.check(); w.defaultPrevented = true }

// live reports whether a frame still receives events.
func (w *Window) live(frame uint64) bool { return !w.closed && w.shown.id == frame }

func (h handler) HandleEvent(e platform.Event) bool {
	w := h.w
	if w.closed || w.app.drawing == w {
		return false
	}
	switch e := e.(type) {
	case MouseEvent:
		return w.mouseEvent(e)
	case ScrollEvent:
		w.mouse, w.mouseInside, w.scrolled = e.Position, true, false
		w.mouseMoved()
		w.hideTooltip()
		return w.dispatchMouse(e)
	case platform.FileDropEvent:
		return w.fileDrop(e)
	case KeyEvent:
		if e.Down && e.Key == "escape" && w.drag != nil && !w.drag.files {
			w.CancelDrag()
			return true
		}
		if e.Down && !w.typing {
			w.typing = true
			w.hideTooltip()
			w.mouseMoved()
		}
		return w.keyEvent(e)
	case platform.EditEvent:
		return w.editEvent(e)
	case platform.FocusEvent:
		if w.active = e.Focused; !w.active {
			w.endComposition()
			w.pressedKey = ""
		}
		w.Refresh()
	case platform.AppearanceChanged:
		w.app.appearance = appearance{true, e.PlatformAppearance}
		w.Refresh()
	}
	return false
}

func (w *Window) mouseEvent(e MouseEvent) bool {
	frame := w.shown.id
	w.mouse, w.mouseInside = e.Position, e.Kind != platform.MouseExit
	if e.Kind != platform.MouseUp && e.Kind != platform.MouseExit {
		w.typing = false
	}
	w.released, w.claimed, w.moves = w.released[:0], false, false
	switch {
	case e.Kind == platform.MouseDown && e.Button == 0:
		w.CancelDrag()
		w.buttonDown = true
	case e.Kind == platform.MouseUp && e.Button == 0,
		e.Kind == platform.MouseMove: // follows a release that was not reported
		w.buttonDown, w.press = false, press{}
		if e.Kind == platform.MouseMove {
			w.CancelDrag()
		}
		w.pressed, w.released = w.released, w.pressed
		if len(w.released) > 0 {
			w.Refresh()
		}
	}
	if e.Kind == platform.MouseDrag && e.Button == 0 && w.drag == nil {
		w.startDrag(e)
	}
	w.mouseMoved()
	if e.Kind == platform.MouseDown {
		w.hideTooltip()
	}
	if e.Kind == platform.MouseExit {
		if w.notifyHover(); w.live(frame) {
			w.dispatchMouse(e)
		}
		return false
	}
	dropped := false
	if w.drag != nil && e.Button == 0 {
		switch e.Kind {
		case platform.MouseDrag:
			w.dragMoved(e)
		case platform.MouseUp:
			dropped = w.drop()
		}
		if !w.live(frame) {
			return true
		}
	}
	handled := w.dispatchMouse(e) || dropped
	if w.live(frame) {
		w.notifyHover()
	}
	return handled
}

// mouseMoved applies the mouse's place to the shown frame.
func (w *Window) mouseMoved() {
	f := w.shown
	f.hitTest(w.mouse, w.mouseInside)
	w.updateCursor()
	w.updateTooltip()
	for _, d := range f.styled {
		if d.looks(w) != d.act.painted {
			w.Refresh()
			return
		}
	}
}

func (w *Window) updateCursor() {
	if w.drag != nil { // it keeps the one that it began with
		return
	}
	cursor := platform.CursorArrow
	for _, c := range slices.Backward(w.shown.cursors) {
		if c.hitbox.underMouse(w) {
			cursor = c.cursor
			break
		}
	}
	if cursor != w.cursor {
		w.cursor = cursor
		w.window.SetCursor(cursor)
	}
}

// dispatchMouse sends an event to the listeners of the shown frame. It stops
// when a handler closes the window or causes another frame to be drawn.
func (w *Window) dispatchMouse(e platform.Event) (handled bool) {
	a, f, id := w.app, w.shown, w.shown.id
	outer := a.propagate
	a.propagate, w.defaultPrevented = true, false
	defer func() { a.propagate = outer }()
	for i := 0; i < len(f.listeners) && a.propagate; i++ {
		if f.listeners[i].mouse(e, Capture, w, a); !w.live(id) {
			return true
		}
	}
	for i := len(f.listeners) - 1; i >= 0 && a.propagate; i-- {
		if f.listeners[i].mouse(e, Bubble, w, a); !w.live(id) {
			return true
		}
	}
	return !a.propagate
}

// notifyHover calls the OnHover handlers of elements that the mouse entered or
// left. Elements keep their state while a button is down.
func (w *Window) notifyHover() {
	if w.buttonDown || w.drag != nil {
		return
	}
	f, id := w.shown, w.shown.id
	for _, entering := range [...]bool{false, true} {
		for i := 0; w.live(id) && i < len(f.hoverers); i++ {
			d := f.hoverers[i]
			at := slices.Index(w.hovering, d.scope.seal)
			if on := d.hitbox.underMouse(w); on != entering || on == (at >= 0) {
				continue
			}
			if entering {
				w.hovering = append(w.hovering, d.scope.seal)
			} else {
				w.hovering = slices.Delete(w.hovering, at, at+1)
			}
			d.act.onHover(entering, w, w.app)
		}
	}
}

// frameShown updates what depends on elements under a mouse that did not move.
func (w *Window) frameShown() {
	w.updateCursor()
	w.updateTooltip()
	if len(w.hovering) > 0 {
		w.hovering = slices.DeleteFunc(w.hovering, func(key uint64) bool {
			return !slices.ContainsFunc(w.shown.hoverers, func(d *DivElement) bool { return d.scope.seal == key })
		})
	}
	w.notifyHover()
	if !w.closed {
		w.scrollEdges()
	}
}

// MousePosition returns where the mouse was last seen, in points.
func (w *Window) MousePosition() scene.Point { w.app.check(); return w.mouse }
