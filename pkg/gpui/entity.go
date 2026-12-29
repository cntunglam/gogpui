package gpui

import (
	"runtime"
	"slices"
	"weak"
)

// EntityID identifies an entity in its application.
type EntityID uint64

// Entity is a reference to application state of type T, which lives as long as
// something refers to it.
type Entity[T any] struct{ box *entityBox[T] }

type entityBox[T any] struct {
	*entityRecord
	value T
	cx    Context[T]
	seen  uint64          // the frame that last recorded this entity
	owned []*Subscription // whose functions receive this entity
}

// entityRecord is the part of an entity that outlives it, until its OnRelease
// functions have run. It does not refer to the entity.
type entityRecord struct {
	app       weak.Pointer[App]
	id        EntityID
	listeners listeners
	release   []*Subscription
}

// Context is an App together with the entity being updated or rendered.
type Context[T any] struct {
	*App
	box *entityBox[T]
}

// NewEntity creates application state.
func NewEntity[T any](cx *App, build func(cx *Context[T]) T) Entity[T] {
	cx.check()
	cx.lastEntity++
	cx.entities++
	b := &entityBox[T]{entityRecord: &entityRecord{app: weak.Make(cx), id: cx.lastEntity}}
	b.cx = Context[T]{cx, b}
	runtime.AddCleanup(b, freeEntity, b.entityRecord)
	done := cx.begin()
	defer cx.end(&done)
	b.value = build(&b.cx)
	done = true
	return Entity[T]{b}
}

// ID returns the entity's identifier.
func (e Entity[T]) ID() EntityID { return e.box.id }

// Read returns the state. A view that reads an entity while it renders is drawn
// again when the entity notifies. Do not change fields through the pointer, which
// draws nothing and calls no observer; use Update. Methods of components, such as
// SetValue of a text input, can be called on it.
func (e Entity[T]) Read(cx *App) *T {
	cx.check()
	e.box.recordIn(cx.drawing)
	return &e.box.value
}

// Update calls f to change the state. Call Notify in f to redraw. Functions given
// to Observe, Subscribe, and ObserveGlobal run once the outermost Update has ended.
func (e Entity[T]) Update(cx *App, f func(v *T, cx *Context[T])) {
	cx.check()
	done := cx.begin()
	defer cx.end(&done)
	f(&e.box.value, &e.box.cx)
	done = true
}

func (b *entityBox[T]) recordIn(w *Window) {
	if w != nil && b.seen != w.next.id {
		b.seen = w.next.id
		w.next.entities = append(w.next.entities, b.id)
	}
}

// Entity returns the entity being updated or rendered.
func (c *Context[T]) Entity() Entity[T] { return Entity[T]{c.box} }

// Notify redraws the windows that show the entity, and calls the functions that
// observe it.
func (c *Context[T]) Notify() {
	c.check()
	c.refresh(c.box.id)
	c.notify(&c.box.listeners, c.box)
}

// refresh redraws the windows that show an entity.
func (a *App) refresh(id EntityID) {
	for _, w := range a.windows {
		if slices.Contains(w.shown.entities, id) || a.drawing == w && slices.Contains(w.next.entities, id) {
			w.notified++
			w.Refresh()
		}
	}
}

// Listener returns an event handler that calls f with the entity's state.
func Listener[T, E any](cx *Context[T], f func(v *T, ev E, w *Window, cx *Context[T])) func(E, *Window, *App) {
	b := cx.box
	return func(ev E, w *Window, cx *App) {
		done := cx.begin()
		defer cx.end(&done)
		f(&b.value, ev, w, &b.cx)
		done = true
	}
}
