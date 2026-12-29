package gpui

import "weak"

// WeakEntity refers to an entity without keeping it alive. Goroutines and
// functions that may outlive the entity hold one.
type WeakEntity[T any] struct{ box weak.Pointer[entityBox[T]] }

// Downgrade returns a weak reference to the entity.
func (e Entity[T]) Downgrade() WeakEntity[T] { return WeakEntity[T]{weak.Make(e.box)} }

// Upgrade returns the entity, unless it has been freed.
func (w WeakEntity[T]) Upgrade() (Entity[T], bool) {
	b := w.box.Value()
	return Entity[T]{b}, b != nil
}

// EntityCount returns how many entities have not been freed. A number that keeps
// growing points to a reference that is never dropped.
func (a *App) EntityCount() int { a.check(); return a.entities }

// OnRelease calls f on the UI thread some time after the garbage collector has
// freed the entity. It is not called for entities that exist when the application
// ends. f must not refer to the entity, which would keep it alive forever. Files,
// processes, and connections need a Close method of their own.
func OnRelease[T any](cx *Context[T], f func(cx *App)) *Subscription {
	cx.check()
	r := cx.box.entityRecord
	s := &Subscription{app: r.app, call: func(a *App, _ *effect) { f(a) }}
	r.release = append(makeRoom(r.release), s)
	return s
}

// freeEntity runs in a goroutine of the runtime.
func freeEntity(r *entityRecord) {
	a := r.app.Value()
	if a == nil {
		return
	}
	a.mu.Lock()
	a.freed = append(a.freed, r)
	first, ended := len(a.freed) == 1, a.dropIfEnded()
	a.mu.Unlock()
	if first && !ended {
		a.platform.WakeUp()
	}
}

func (a *App) release(r *entityRecord) {
	a.entities--
	for _, p := range r.listeners.subs {
		if s := p.Value(); s != nil {
			s.end()
		}
	}
	for _, s := range r.release {
		if s.call != nil {
			s.call(a, nil)
			s.end()
		}
	}
}
