// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/div.rs and changed.

package gpui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// DivElement is a box with a style, children, and event handlers.
type DivElement struct {
	Styled[*DivElement]
	id       ElementID
	hasID    bool
	role     Role
	label    string
	children []child
	scope    scope
	hitbox   Hitbox
	layoutID layout.LayoutID
	act      *interactivity // nil until it is needed
}

// interactivity holds how an element responds to the user.
type interactivity struct {
	hover, active, groupHover                             func(*StyleBuilder)
	focusStyle, focusVisible                              func(*StyleBuilder)
	group, hoverGroup                                     string
	groupBox                                              Hitbox // of hoverGroup
	behavior                                              HitboxBehavior
	painted                                               looks
	focus                                                 FocusHandle
	focusable, setTabIndex, setTabStop, tabStop, tabGroup bool
	windowDrag                                            bool
	tabIndex                                              int
	keyContext                                            keyContext
	actions                                               []actionHandler
	onHover                                               func(bool, *Window, *App)
	tooltip                                               func(*Window, *App) Element
	scroll                                                [2]bool // the axes that scroll
	scrollState                                           *scrollState
	lineHeight                                            float32 // of text, the distance of one step of a wheel
	handlers                                              []handlerEntry
	bounds                                                scene.Bounds
	drag                                                  dragSource
	drags                                                 []dragHandler
}

// looks tells which styles apply because of the mouse and the focus.
type looks struct{ hover, groupHover, focus, focusVisible, dragOver bool }

type handlerKind uint8

const (
	onClick handlerKind = iota
	onMouseDown
	onMouseUp
	onMouseMove
	onMouseDownOut
	onScroll
	onKeyDown
	onKeyUp
)

type handlerEntry struct {
	kind   handlerKind
	button int
	f      any // a function whose type depends on kind
}

// ClickEvent is a press and release of the mouse on one element, or a press of
// Enter or Space while it has the focus.
type ClickEvent struct {
	Position  scene.Point // of the release, in the window
	Count     int         // 2 for a double click
	Button    int         // 0 left, 1 right, 2 middle
	Modifiers platform.Modifiers
	Keyboard  bool
}

// Div returns a box that stacks its children from top to bottom.
func Div() *DivElement {
	d := NewElement[DivElement]()
	tracks := d.style.layout.Tracks
	d.self = d
	d.style = defaultStyle
	d.style.layout.Tracks = tracks
	return d
}

func clearDiv(d *DivElement) {
	children, tracks := d.children, d.style.layout.Tracks
	clear(children)
	*d = DivElement{}
	d.children = children[:0]
	for i := range tracks {
		d.style.layout.Tracks[i] = tracks[i][:0]
	}
}

func clearInteractivity(a *interactivity) {
	handlers, actions, drags := a.handlers, a.actions, a.drags
	clear(handlers)
	clear(actions)
	clear(drags)
	*a = interactivity{handlers: handlers[:0], actions: actions[:0], drags: drags[:0]}
}

func (d *DivElement) interactive() *interactivity {
	if d.act == nil {
		d.act = NewElement[interactivity]()
	}
	return d.act
}

// Child adds a child. It ignores nil.
func (d *DivElement) Child(e Element) *DivElement {
	if e != nil {
		d.children = append(d.children, child{element: e})
	}
	return d
}

// Children adds several children.
func (d *DivElement) Children(es ...Element) *DivElement {
	for _, e := range es {
		d.Child(e)
	}
	return d
}

// When calls f with the element if on is true.
func (d *DivElement) When(on bool, f func(d *DivElement)) *DivElement {
	if on {
		f(d)
	}
	return d
}

// ID names the element among its siblings. State stays with the ID when siblings
// come, go, or change their order. An element without an ID is known by its
// position: its scroll position goes to the element that takes its place, and a
// press or the focus ends when the number of siblings changes. In a loop, index is
// the number of the element; more than one panics.
func (d *DivElement) ID(name string, index ...int) *DivElement {
	if len(index) > 1 {
		panic("gpui: ID takes one index")
	}
	d.id, d.hasID = ElementID{Name: name}, true
	if len(index) > 0 {
		d.id.Index = index[0]
	}
	return d
}

// Role says what the element is, for assistive technology.
func (d *DivElement) Role(r Role) *DivElement { d.role = r; return d }

// Label describes the element, for assistive technology.
func (d *DivElement) Label(s string) *DivElement { d.label = s; return d }

// Hover changes the style while the mouse is over the element. The change
// affects its look, not its layout.
func (d *DivElement) Hover(f func(s *StyleBuilder)) *DivElement {
	d.interactive().hover = f
	return d
}

// OnClick calls f when the element is clicked.
func (d *DivElement) OnClick(f func(e ClickEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onClick, 0, f)
}

func (d *DivElement) handle(kind handlerKind, button int, f any) *DivElement {
	a := d.interactive()
	a.handlers = append(a.handlers, handlerEntry{kind, button, f})
	return d
}

// OnMouseDown calls f when a button is pressed over the element: 0 left, 1
// right, 2 middle.
func (d *DivElement) OnMouseDown(button int, f func(e MouseEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onMouseDown, button, f)
}

// OnMouseUp calls f when a button is released over the element.
func (d *DivElement) OnMouseUp(button int, f func(e MouseEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onMouseUp, button, f)
}

// OnMouseMove calls f when the mouse moves over the element, with or without a
// button down.
func (d *DivElement) OnMouseMove(f func(e MouseEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onMouseMove, 0, f)
}

// OnMouseDownOut calls f when a button is pressed in the window outside the element,
// also on a native view or in the titlebar.
func (d *DivElement) OnMouseDownOut(f func(e MouseEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onMouseDownOut, 0, f)
}

// OnScroll calls f when the user scrolls over the element.
func (d *DivElement) OnScroll(f func(e ScrollEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onScroll, 0, f)
}

// OnHover calls f when the mouse enters and leaves the element.
func (d *DivElement) OnHover(f func(hovered bool, w *Window, cx *App)) *DivElement {
	d.interactive().onHover = f
	return d
}

// Active changes the look while the left button is held down on the element.
func (d *DivElement) Active(f func(s *StyleBuilder)) *DivElement {
	d.interactive().active = f
	return d
}

// Group names the element for the GroupHover styles of its descendants.
func (d *DivElement) Group(name string) *DivElement {
	d.interactive().group = name
	return d
}

// GroupHover changes the look while the mouse is over the nearest enclosing
// element with the given Group name.
func (d *DivElement) GroupHover(name string, f func(s *StyleBuilder)) *DivElement {
	a := d.interactive()
	a.hoverGroup, a.groupHover = name, f
	return d
}

// Occlude hides the mouse from everything beneath the element.
func (d *DivElement) Occlude() *DivElement {
	d.interactive().behavior = HitboxOcclude
	return d
}

// BlockMouseExceptScroll lets only scrolling reach what is beneath the element.
func (d *DivElement) BlockMouseExceptScroll() *DivElement {
	d.interactive().behavior = HitboxBlockExceptScroll
	return d
}

// RequestLayout implements Element.
func (d *DivElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	w.mustDraw()
	if d.style.layout.Display == layout.None {
		if !d.hasID {
			w.scope.count++
		}
		return w.tree.Node(&d.style.layout, nil)
	}
	outerScope, outerText := w.scope, w.text
	if d.hasID {
		w.enter(d.id)
		n := &w.next.named[w.scope.in]
		n.role, n.label = d.role, d.label
	} else {
		w.enterPosition()
		outerScope.count++
	}
	d.scope = w.scope
	d.style.text.apply(&w.text)
	w.scope.seal = mix(w.scope.seal, positions(d.children))
	first := len(w.ids)
	for i := range d.children {
		id := d.children[i].requestLayout(w, cx)
		w.ids = append(w.ids, id)
	}
	id := w.tree.Node(&d.style.layout, w.ids[first:])
	d.layoutID, w.ids = id, w.ids[:first]
	w.scope, w.text = outerScope, outerText
	return id
}

// Prepaint implements Element.
func (d *DivElement) Prepaint(w *Window, cx *App, b scene.Bounds) {
	if d.style.layout.Display == layout.None {
		return
	}
	if d.hasID {
		w.next.named[d.scope.in].bounds = b
	}
	groups := len(w.groups)
	hasHitbox := d.act != nil || d.style.hasCursor
	if hasHitbox {
		d.prepaintHitbox(w, b)
	}
	outerNode, tabGroups := w.node, len(w.tabGroups)
	w.node = d.prepaintFocus(w)
	outerScope, outerMask, outerOrigin, outerText := w.scope, w.mask, w.origin, w.text
	w.scope = d.scope
	d.style.text.apply(&w.text) // for LayoutSubtree
	if d.movable() != [2]bool{} {
		offset := d.prepaintScroll(w, b)
		w.origin = scene.Point{X: w.origin.X + offset.X, Y: w.origin.Y + offset.Y}
	}
	w.mask = d.style.mask(outerMask, b)
	for i := range d.children {
		d.children[i].prepaint(w, cx)
	}
	w.scope, w.mask, w.origin, w.text = outerScope, outerMask, outerOrigin, outerText
	w.groups, w.tabGroups, w.node = w.groups[:groups], w.tabGroups[:tabGroups], outerNode
	if hasHitbox {
		w.closeHitbox(d.hitbox)
	}
}

func (d *DivElement) prepaintHitbox(w *Window, b scene.Bounds) {
	a := d.act
	if a == nil {
		d.hitbox = w.InsertHitbox(b, HitboxNormal)
		return
	}
	d.hitbox = w.InsertHitbox(b, a.behavior)
	if a.tooltip != nil {
		w.next.tooltips = append(w.next.tooltips, d)
	}
	if len(a.drags) > 0 {
		w.next.targets = append(w.next.targets, d)
	}
	if a.groupHover != nil {
		for i := len(w.groups) - 1; i >= 0; i-- {
			if w.groups[i].name == a.hoverGroup {
				a.groupBox = w.groups[i].hitbox
				break
			}
		}
	}
	if a.group != "" {
		w.groups = append(w.groups, groupArea{a.group, d.hitbox})
	}
}

// Paint implements Element.
func (d *DivElement) Paint(w *Window, cx *App, b scene.Bounds) {
	if d.style.layout.Display == layout.None {
		return
	}
	outerScope, outerOpacity := w.scope, w.opacity
	w.scope = d.scope
	style := &d.style
	if d.act != nil {
		style = d.paintInteractive(w, b)
	}
	if style.hasCursor {
		w.next.cursors = append(w.next.cursors, cursorArea{d.hitbox, style.cursor})
	}
	w.opacity *= clampOpacity(style.opacity)
	style.paint(w, b, func() {
		for i := range d.children {
			d.children[i].paint(w, cx)
		}
	})
	w.scope, w.opacity = outerScope, outerOpacity
}

func (d *DivElement) looks(w *Window) looks {
	a := d.act
	return looks{
		hover:        a.hover != nil && w.drag == nil && d.hitbox.Hovered(w),
		groupHover:   a.groupHover != nil && w.drag == nil && a.groupBox.Hovered(w),
		focus:        a.focusStyle != nil && a.focus.IsFocused(w),
		focusVisible: a.focusVisible != nil && w.typing && a.focus.IsFocused(w),
		dragOver:     len(a.drags) > 0 && d.draggedOver(w),
	}
}

func (d *DivElement) has(kind handlerKind) bool {
	return d.act != nil && slices.ContainsFunc(d.act.handlers, func(h handlerEntry) bool { return h.kind == kind })
}

// paintInteractive registers the element's handlers and returns its style in its
// present state.
func (d *DivElement) paintInteractive(w *Window, b scene.Bounds) *style {
	a, f := d.act, w.next
	a.bounds = b
	if a.scroll != [2]bool{} {
		text := w.text
		d.style.text.apply(&text)
		a.lineHeight = text.linePoints()
	}
	if len(a.handlers) > 0 || a.active != nil || a.focus.id != 0 || a.scroll != [2]bool{} || a.drag.typ != nil || a.windowDrag {
		f.listeners = append(f.listeners, d)
	}
	if a.onHover != nil {
		f.hoverers = append(f.hoverers, d)
	}
	if a.drag.typ != nil {
		f.sources = append(f.sources, d)
	}
	if a.hover != nil || a.groupHover != nil || a.focusVisible != nil || slices.ContainsFunc(a.drags, func(h dragHandler) bool { return isOver(&h) }) {
		f.styled = append(f.styled, d)
	}
	dragged := w.drag // which a style can cancel
	a.painted = d.looks(w)
	active := a.active != nil && slices.Contains(w.pressed, d.scope.seal)
	if a.painted == (looks{}) && !active {
		return &d.style
	}
	s := NewElement[StyleBuilder]()
	s.self, s.style = s, d.style
	if t := d.style.text; t != nil {
		s.style.text = nil
		*s.style.texts() = *t
	}
	if a.painted.focus {
		a.focusStyle(s)
	}
	if a.painted.focusVisible {
		a.focusVisible(s)
	}
	if a.painted.groupHover {
		a.groupHover(s)
	}
	if a.painted.hover {
		a.hover(s)
	}
	if active {
		a.active(s)
	}
	for i := range a.drags {
		if h := &a.drags[i]; a.painted.dragOver && h.over != nil && h.typ == dragged.typ {
			h.over(s)
		}
	}
	return &s.style
}

// mouse implements listener.
func (d *DivElement) mouse(e platform.Event, phase Phase, w *Window, cx *App) {
	a := d.act
	if e, ok := e.(ScrollEvent); ok {
		if phase == Bubble && d.hitbox.scrolls(w) {
			if !w.scrolled && a.scroll != [2]bool{} && d.scrollBy(e) { // the innermost element that can move
				w.scrolled = true
				w.Refresh()
			}
			call(d, onScroll, 0, e, w, cx)
		}
		return
	}
	m := e.(MouseEvent)
	if phase == Capture {
		if m.Kind == platform.MouseDown && !d.hitbox.contains(w, m.Position) {
			call(d, onMouseDownOut, 0, m, w, cx)
		}
		return
	}
	if !d.hitbox.underMouse(w) {
		return
	}
	switch m.Kind {
	case platform.MouseDown:
		if m.Button == 0 && !w.moves {
			w.pressed = append(w.pressed, d.scope.seal)
			if a.active != nil {
				w.Refresh()
			}
			// A press that an element inside has used, for instance to select text, starts
			// no drag.
			if a.drag.typ != nil && w.press.element == 0 && !w.defaultPrevented {
				w.press = press{d.scope.seal, m.Position, scene.Point{X: m.Position.X - a.bounds.X, Y: m.Position.Y - a.bounds.Y}}
			}
		}
		inner := w.claimed
		w.claimed = inner || a.drag.typ != nil || d.has(onMouseDown) || d.has(onClick)
		if !call(d, onMouseDown, m.Button, m, w, cx) || w.defaultPrevented {
			return
		}
		if a.windowDrag && m.Button == 0 && !inner {
			w.titlebarPress(m)
		}
		if a.focus.id != 0 && m.Button <= 1 {
			a.focus.Focus(w)
		}
	case platform.MouseUp:
		clicked := m.Button == 0 && slices.Contains(w.released, d.scope.seal)
		if call(d, onMouseUp, m.Button, m, w, cx) && clicked {
			call(d, onClick, 0, ClickEvent{Position: m.Position, Count: m.ClickCount, Button: m.Button, Modifiers: m.Modifiers}, w, cx)
		}
	case platform.MouseMove, platform.MouseDrag:
		call(d, onMouseMove, 0, m, w, cx)
	}
}

// call runs an element's handlers of one kind. It reports whether the element is
// still there afterwards.
func call[E any](d *DivElement, kind handlerKind, button int, e E, w *Window, cx *App) bool {
	id := w.shown.id
	for i := 0; i < len(d.act.handlers); i++ {
		h := &d.act.handlers[i]
		if h.kind != kind || h.button != button {
			continue
		}
		if h.f.(func(E, *Window, *App))(e, w, cx); !w.live(id) {
			return false
		}
	}
	return true
}
