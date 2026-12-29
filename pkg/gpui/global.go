package gpui

import "reflect"

// global holds the application's one value of a type.
type global struct {
	id        EntityID
	value     any // a pointer, or nil until SetGlobal
	seen      uint64
	listeners listeners
}

func (a *App) global(t reflect.Type) *global {
	g := a.globals[t]
	if g == nil {
		a.lastEntity++
		g = &global{id: a.lastEntity}
		if a.globals == nil {
			a.globals = map[reflect.Type]*global{}
		}
		a.globals[t] = g
	}
	return g
}

// SetGlobal sets the application's value of type G. It redraws the windows that
// show the value, and calls the functions that observe it.
func SetGlobal[G any](cx *App, v G) {
	cx.check()
	g := cx.global(reflect.TypeFor[G]())
	if p, ok := g.value.(*G); ok {
		*p = v
	} else {
		g.value = &v
	}
	cx.refresh(g.id)
	cx.notify(&g.listeners, nil)
}

// Global returns the value from SetGlobal, or nil if there is none. A view that
// calls it while it renders is drawn again when the value is set. Change the value
// only with SetGlobal.
func Global[G any](cx *App) *G {
	cx.check()
	g := cx.global(reflect.TypeFor[G]())
	if w := cx.drawing; w != nil && g.seen != w.next.id {
		g.seen = w.next.id
		w.next.entities = append(w.next.entities, g.id)
	}
	p, _ := g.value.(*G)
	return p
}

// ObserveGlobal calls f after SetGlobal has set the value of type G. Several calls
// of SetGlobal in one Update count as one.
func ObserveGlobal[G, T any](cx *Context[T], f func(v *T, cx *Context[T])) *Subscription {
	cx.check()
	return subscribe(cx, &cx.global(reflect.TypeFor[G]()).listeners, nil, func(b *entityBox[T], _ *effect) {
		f(&b.value, &b.cx)
	})
}
