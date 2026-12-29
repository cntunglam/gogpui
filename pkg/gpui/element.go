package gpui

import (
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Element is a node of the tree that a window rebuilds for every frame. A window
// runs one phase on the whole tree before the next. An element keeps what its
// phases share in its own fields.
type Element interface {
	// RequestLayout adds the element and its children to the window's layout.
	RequestLayout(w *Window, cx *App) layout.LayoutID
	// Prepaint receives the element's place in the window, in points, and
	// registers hitboxes.
	Prepaint(w *Window, cx *App, bounds scene.Bounds)
	// Paint draws the element.
	Paint(w *Window, cx *App, bounds scene.Bounds)
}

// View is a *T that renders its state.
type View[T any] interface {
	*T
	Render(w *Window, cx *Context[T]) Element
}

// Component is a value without state that renders once.
type Component interface {
	Render(w *Window, cx *App) Element
}

// child is an element inside another one, with its place.
type child struct {
	element Element
	id      layout.LayoutID
	bounds  scene.Bounds
}

func (c *child) requestLayout(w *Window, cx *App) layout.LayoutID {
	if c.element != nil {
		c.id = c.element.RequestLayout(w, cx)
	} else {
		c.id = w.Layout(&emptyStyle, nil)
	}
	return c.id
}

func (c *child) prepaint(w *Window, cx *App) {
	c.bounds = w.LayoutBounds(c.id)
	if c.element != nil {
		c.element.Prepaint(w, cx, c.bounds)
	}
}

func (c *child) paint(w *Window, cx *App) {
	if c.element != nil {
		c.element.Paint(w, cx, c.bounds)
	}
}

var emptyStyle = func() layout.Style {
	s := layout.DefaultStyle()
	s.Display = layout.None
	return s
}()

// viewElement places a view in the tree.
type viewElement[T any, V View[T]] struct {
	box     *entityBox[T]
	content child
	scope   scope
}

// ViewOf returns an element that shows a view.
func ViewOf[T any, V View[T]](e Entity[T]) Element {
	v := NewElement[viewElement[T, V]]()
	v.box = e.box
	return v
}

func (v *viewElement[T, V]) RequestLayout(w *Window, cx *App) layout.LayoutID {
	outer := w.scope
	named := mix(w.scope.named, uint64(v.box.id)*viewMark)
	w.scope = scope{named: named, auto: named, seal: named, in: w.scope.in}
	v.scope = w.scope
	v.box.recordIn(w)
	v.content.element = V(&v.box.value).Render(w, &v.box.cx)
	id := v.content.requestLayout(w, cx)
	w.scope = outer
	return id
}

func (v *viewElement[T, V]) Prepaint(w *Window, cx *App, bounds scene.Bounds) {
	outer := w.scope
	w.scope = v.scope
	if v.content.bounds = bounds; v.content.element != nil {
		v.content.element.Prepaint(w, cx, bounds)
	}
	w.scope = outer
}

func (v *viewElement[T, V]) Paint(w *Window, cx *App, bounds scene.Bounds) {
	outer := w.scope
	w.scope = v.scope
	v.content.paint(w, cx)
	w.scope = outer
}

// componentElement places a Component in the tree.
type componentElement struct {
	component Component
	content   child
}

// Once returns an element that shows a component.
func Once(c Component) Element {
	e := NewElement[componentElement]()
	e.component = c
	return e
}

func (e *componentElement) RequestLayout(w *Window, cx *App) layout.LayoutID {
	e.content.element = e.component.Render(w, cx)
	return e.content.requestLayout(w, cx)
}

func (e *componentElement) Prepaint(w *Window, cx *App, bounds scene.Bounds) {
	if e.content.bounds = bounds; e.content.element != nil {
		e.content.element.Prepaint(w, cx, bounds)
	}
}

func (e *componentElement) Paint(w *Window, cx *App, _ scene.Bounds) { e.content.paint(w, cx) }

// Role says what an element is, for assistive technology.
type Role uint8

const (
	RoleNone Role = iota
	RoleGroup
	RoleButton
	RoleLink
	RoleCheckBox
	RoleTextField
	RoleText
	RoleHeading
	RoleImage
	RoleList
	RoleListItem
	RoleTabList
	RoleTab
	RoleMenu
	RoleMenuItem
	RoleDialog
)
