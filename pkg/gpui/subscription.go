package gpui

import (
	"fmt"
	"reflect"
	"slices"
	"weak"
)

// Subscription connects a function to an entity, an event, or a global. It lasts
// until Cancel, or until the garbage collector frees one of its entities. There is
// no need to keep it. One from App.OnAction, App.BindKeys, or App.OnWindowClosed
// lasts until Cancel or the end of the application.
type Subscription struct {
	app    weak.Pointer[App]
	number uint64              // see App.lastEffect
	event  reflect.Type        // or nil for Observe and ObserveGlobal
	call   func(*App, *effect) // nil once the subscription has ended
	remove func(*App)          // or nil; for what the application itself keeps
}

// Cancel ends the subscription. Its function is not called again, not even for
// what has already happened.
func (s *Subscription) Cancel() {
	if a := s.app.Value(); a != nil {
		a.check()
		if s.remove != nil {
			s.remove(a)
		}
	}
	s.remove = nil
	s.end()
}

func (s *Subscription) end() { s.call = nil }

// listeners are the subscriptions to one entity or global. The subscribing
// entities own them, so that a function may refer to either side without keeping
// it alive forever.
type listeners struct {
	subs     []weak.Pointer[Subscription]
	limit    int    // the length at which to look for ended subscriptions
	busy     bool   // subs is being read
	notified uint64 // number of the newest call of Notify still to be delivered, or 0
}

func (l *listeners) add(s *Subscription) {
	if len(l.subs) >= l.limit && !l.busy {
		l.compact()
	}
	l.subs = append(l.subs, weak.Make(s))
}

func (l *listeners) compact() {
	l.subs = slices.DeleteFunc(l.subs, func(p weak.Pointer[Subscription]) bool {
		s := p.Value()
		return s == nil || s.call == nil
	})
	l.limit = 2*len(l.subs) + 8
}

// makeRoom removes ended subscriptions from a full slice.
func makeRoom(subs []*Subscription) []*Subscription {
	if len(subs) < cap(subs) {
		return subs
	}
	return slices.DeleteFunc(subs, func(s *Subscription) bool { return s.call == nil })
}

// effect is a call of Emit, Notify, or SetGlobal that listeners have yet to hear
// of.
type effect struct {
	to     *listeners
	from   any // the *entityBox of an entity
	event  any
	typ    reflect.Type // of the event, or nil
	number uint64
	chain  int // the number of effects that led to this one, each from the one before
}

// maxChain is far above what programs need, and is reached in a moment by
// functions that trigger each other forever.
const maxChain = 100_000

// begin starts an update. Pass it to end in a defer statement, and set done when
// the update has not panicked.
func (a *App) begin() (done bool) {
	a.updating++
	return false
}

// end delivers the effects of the outermost update.
func (a *App) end(done *bool) {
	if a.updating--; *done {
		a.flush()
	}
}

func (a *App) notify(l *listeners, from any) {
	if len(l.subs) == 0 {
		return
	}
	a.lastEffect++
	queued := l.notified != 0
	l.notified = a.lastEffect
	if !queued {
		a.queueEffect(effect{to: l, from: from, number: a.lastEffect})
	}
	a.flush()
}

func (a *App) queueEffect(e effect) {
	e.chain = a.chain + 1
	if e.chain > maxChain {
		panic(fmt.Sprintf("gpui: functions of Observe or Subscribe trigger each other without end (from %T, event %v)", e.from, e.typ))
	}
	a.effects = append(a.effects, e)
}

// flush delivers effects in the order in which they happened, including those that
// arise on the way.
func (a *App) flush() {
	if a.updating > 0 || a.flushing || a.drawing != nil || len(a.effects) == 0 {
		return
	}
	a.flushing = true
	next := 0
	defer func() {
		a.flushing, a.chain = false, 0
		a.effects = slices.Delete(a.effects, 0, next)
	}()
	for next < len(a.effects) {
		e := a.effects[next]
		a.effects[next] = effect{}
		next++
		if next >= 1024 && 2*next >= len(a.effects) {
			a.effects = slices.Delete(a.effects, 0, next)
			next = 0
		}
		a.chain = e.chain
		e.deliver(a)
	}
}

func (e *effect) deliver(a *App) {
	l := e.to
	if e.typ == nil {
		e.number, l.notified = l.notified, 0
	}
	l.busy = true
	defer func() {
		l.busy = false
		l.compact()
	}()
	for _, p := range l.subs {
		if s := p.Value(); s != nil && s.call != nil && s.event == e.typ && s.number < e.number {
			s.call(a, e)
		}
	}
}

func subscribe[T any](cx *Context[T], l *listeners, event reflect.Type, f func(b *entityBox[T], e *effect)) *Subscription {
	cx.lastEffect++
	owner := weak.Make(cx.box)
	s := &Subscription{app: weak.Make(cx.App), number: cx.lastEffect, event: event}
	s.call = func(_ *App, e *effect) {
		if b := owner.Value(); b != nil {
			f(b, e)
		}
	}
	cx.box.owned = append(makeRoom(cx.box.owned), s)
	l.add(s)
	return s
}

// Observe calls f after e has called Notify. Several calls in one Update count as
// one.
func Observe[T, O any](cx *Context[T], e Entity[O], f func(v *T, from Entity[O], cx *Context[T])) *Subscription {
	cx.check()
	return subscribe(cx, &e.box.listeners, nil, func(b *entityBox[T], ef *effect) {
		f(&b.value, Entity[O]{ef.from.(*entityBox[O])}, &b.cx)
	})
}

// Subscribe calls f with every event of type E that e emits from now on.
func Subscribe[T, O, E any](cx *Context[T], e Entity[O], f func(v *T, from Entity[O], ev E, cx *Context[T])) *Subscription {
	cx.check()
	return subscribe(cx, &e.box.listeners, reflect.TypeFor[E](), func(b *entityBox[T], ef *effect) {
		ev, _ := ef.event.(E)
		f(&b.value, Entity[O]{ef.from.(*entityBox[O])}, ev, &b.cx)
	})
}

// Emit sends an event to the functions that subscribe to the type E on the entity.
func Emit[T, E any](cx *Context[T], ev E) {
	cx.check()
	if len(cx.box.listeners.subs) == 0 {
		return
	}
	cx.lastEffect++
	cx.queueEffect(effect{to: &cx.box.listeners, from: cx.box, event: ev, typ: reflect.TypeFor[E](), number: cx.lastEffect})
	cx.flush()
}
