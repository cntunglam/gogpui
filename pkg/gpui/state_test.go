package gpui_test

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type (
	added   struct{ n int }
	cleared struct{}
	journal struct{ lines []string }
)

func newTestApp() (*App, *platform.TestPlatform) {
	p := platform.NewTestPlatform()
	a := NewApp(p)
	a.UseBundledFonts()
	a.Run(func(*App) {})
	return a, p
}

func newJournal(a *App) Entity[journal] {
	return NewEntity(a, func(*Context[journal]) journal { return journal{} })
}

func newInt(a *App) Entity[int] { return NewEntity(a, func(*Context[int]) int { return 0 }) }

func (j *journal) add(format string, args ...any) {
	j.lines = append(j.lines, fmt.Sprintf(format, args...))
}

func (j *journal) take() (lines []string) {
	lines, j.lines = j.lines, nil
	return lines
}

func expectLines(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func TestEffectsRunAfterTheOutermostUpdate(t *testing.T) {
	a, _ := newTestApp()
	n, j := newInt(a), newJournal(a)
	v := j.Read(a)
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		Subscribe(cx, n, func(v *journal, from Entity[int], ev added, cx *Context[journal]) {
			v.add("added %d of %d", ev.n, *from.Read(cx.App))
		})
		Subscribe(cx, n, func(v *journal, _ Entity[int], _ cleared, _ *Context[journal]) { v.add("cleared") })
		Observe(cx, n, func(v *journal, from Entity[int], cx *Context[journal]) { v.add("now %d", *from.Read(cx.App)) })
	})
	j.Update(a, func(v *journal, _ *Context[journal]) {
		n.Update(a, func(n *int, cx *Context[int]) {
			*n = 1
			Emit(cx, added{1})
			cx.Notify()
			Emit(cx, "nobody listens to strings")
			*n = 3
			Emit(cx, added{2})
			cx.Notify()
			Emit(cx, cleared{})
		})
		v.add("inner update is over")
	})
	expectLines(t, "one update", v.take(), "inner update is over", "added 1 of 3", "now 3", "added 2 of 3", "cleared")

	var kept *Context[int]
	n.Update(a, func(_ *int, cx *Context[int]) { kept = cx })
	kept.Notify()
	expectLines(t, "outside of an update", v.take(), "now 3")
	Emit(kept, cleared{})
	expectLines(t, "outside of an update", v.take(), "cleared")
}

func TestEventsOfInterfaceType(t *testing.T) {
	a, _ := newTestApp()
	n, j := newInt(a), newJournal(a)
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		Subscribe(cx, n, func(v *journal, _ Entity[int], ev error, _ *Context[journal]) { v.add("%v", ev) })
	})
	n.Update(a, func(_ *int, cx *Context[int]) {
		Emit[int, error](cx, nil)
		Emit[int, error](cx, fmt.Errorf("broken"))
	})
	expectLines(t, "errors", j.Read(a).lines, "<nil>", "broken")
}

func TestSubscribersHearOnlyLaterEffects(t *testing.T) {
	a, _ := newTestApp()
	n, j := newInt(a), newJournal(a)
	subscribe := func(name string) {
		j.Update(a, func(_ *journal, cx *Context[journal]) {
			Subscribe(cx, n, func(v *journal, _ Entity[int], ev added, cx *Context[journal]) { v.add("%s %d", name, ev.n) })
			Observe(cx, n, func(v *journal, _ Entity[int], _ *Context[journal]) { v.add("%s notified", name) })
		})
	}
	subscribe("a")
	n.Update(a, func(_ *int, cx *Context[int]) {
		Emit(cx, added{1})
		cx.Notify()
		subscribe("b")
		Emit(cx, added{2})
	})
	expectLines(t, "a late subscriber", j.Read(a).take(), "a 1", "a notified", "a 2", "b 2")
	n.Update(a, func(_ *int, cx *Context[int]) {
		cx.Notify()
		subscribe("c")
		cx.Notify()
	})
	expectLines(t, "notified before and after", j.Read(a).take(), "a notified", "b notified", "c notified")
}

func TestCancel(t *testing.T) {
	a, _ := newTestApp()
	n, j := newInt(a), newJournal(a)
	v := j.Read(a)
	var once, other *Subscription
	emit := func() { n.Update(a, func(_ *int, cx *Context[int]) { Emit(cx, added{1}) }) }
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		once = Subscribe(cx, n, func(v *journal, _ Entity[int], _ added, cx *Context[journal]) {
			v.add("once")
			once.Cancel()
			other.Cancel()
			Subscribe(cx, n, func(v *journal, _ Entity[int], _ added, _ *Context[journal]) { v.add("replaced") })
		})
		other = Subscribe(cx, n, func(v *journal, _ Entity[int], _ added, _ *Context[journal]) { v.add("other") })
		Subscribe(cx, n, func(v *journal, _ Entity[int], _ added, _ *Context[journal]) { v.add("last") })
	})
	emit()
	expectLines(t, "canceled in its own function", v.take(), "once", "last")
	emit()
	expectLines(t, "afterwards", v.take(), "last", "replaced")
	once.Cancel()
	n.Update(a, func(_ *int, cx *Context[int]) {
		Emit(cx, added{1})
		j.Update(a, func(_ *journal, cx *Context[journal]) {
			s := Subscribe(cx, n, func(v *journal, _ Entity[int], _ added, _ *Context[journal]) { v.add("canceled") })
			Emit(cx, added{1})
			s.Cancel()
		})
	})
	expectLines(t, "canceled before delivery", v.take(), "last", "replaced")
}

func TestSubscribeInACallback(t *testing.T) {
	a, _ := newTestApp()
	n, j := newInt(a), newJournal(a)
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		var subs [5]*Subscription
		for i := range subs {
			subs[i] = Subscribe(cx, n, func(v *journal, _ Entity[int], ev added, cx *Context[journal]) {
				if v.add("%d", i); i == 2 && ev.n == 0 {
					subs[0].Cancel()
					subs[1].Cancel()
					for range 100 {
						Subscribe(cx, n, func(*journal, Entity[int], added, *Context[journal]) {})
					}
				}
			})
		}
	})
	for i := range 2 {
		n.Update(a, func(_ *int, cx *Context[int]) { Emit(cx, added{i}) })
	}
	expectLines(t, "the table changes while it is read", j.Read(a).lines, "0", "1", "2", "3", "4", "2", "3", "4")
}

func TestEffectsLeadToEffects(t *testing.T) {
	a, _ := newTestApp()
	n, j := newInt(a), newJournal(a)
	n.Update(a, func(_ *int, cx *Context[int]) {
		Subscribe(cx, n, func(n *int, _ Entity[int], ev added, cx *Context[int]) {
			if *n++; ev.n > 0 {
				Emit(cx, added{ev.n - 1})
			}
		})
	})
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		Subscribe(cx, n, func(v *journal, _ Entity[int], ev added, _ *Context[journal]) {
			if ev.n%10_000 == 0 {
				v.add("%d", ev.n)
			}
		})
	})
	n.Update(a, func(_ *int, cx *Context[int]) { Emit(cx, added{50_000}) })
	if *n.Read(a) != 50_001 {
		t.Errorf("%d events, want 50001", *n.Read(a))
	}
	expectLines(t, "in order", j.Read(a).take(), "50000", "40000", "30000", "20000", "10000", "0")

	func() {
		defer func() {
			if r := fmt.Sprint(recover()); !strings.Contains(r, "without end") {
				t.Errorf("recovered %q", r)
			}
		}()
		n.Update(a, func(_ *int, cx *Context[int]) { Emit(cx, added{1 << 40}) })
		t.Error("an endless chain of events ended")
	}()
	*n.Read(a) = 0
	n.Update(a, func(_ *int, cx *Context[int]) { Emit(cx, added{2}) })
	if *n.Read(a) != 3 {
		t.Errorf("%d events after a panic, want 3", *n.Read(a))
	}
}

func TestPanicInAnUpdate(t *testing.T) {
	a, _ := newTestApp()
	n, j := newInt(a), newJournal(a)
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		Observe(cx, n, func(v *journal, _ Entity[int], _ *Context[journal]) { v.add("notified") })
	})
	func() {
		defer func() { recover() }()
		n.Update(a, func(_ *int, cx *Context[int]) {
			cx.Notify()
			panic("broken")
		})
	}()
	expectLines(t, "while it panics", j.Read(a).lines)
	n.Update(a, func(_ *int, cx *Context[int]) { cx.Notify() })
	expectLines(t, "after a panic", j.Read(a).lines, "notified")
}

type themed struct {
	child   Entity[int]
	renders int
	noisy   bool
	drawing bool
}

type theme struct{ name string }

func (v *themed) Render(_ *Window, cx *Context[themed]) Element {
	v.renders++
	name := "none"
	if t := Global[theme](cx.App); t != nil {
		name = t.name
	}
	if v.noisy {
		v.drawing = true
		defer func() { v.drawing = false }()
		v.child.Update(cx.App, func(n *int, cx *Context[int]) { *n++; Emit(cx, added{*n}) })
	}
	return Text(name)
}

func openThemed(t *testing.T) *gpuitest.Test[themed] {
	return gpuitest.New(t, scene.Size{W: 100, H: 100}, func(_ *Window, cx *Context[themed]) themed {
		return themed{child: newInt(cx.App)}
	})
}

func TestGlobals(t *testing.T) {
	x := openThemed(t)
	a, v := x.App(), x.Root()
	j := newJournal(a)
	var s *Subscription
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		s = ObserveGlobal[theme](cx, func(v *journal, cx *Context[journal]) { v.add("%s", Global[theme](cx.App).name) })
	})
	if Global[theme](a) != nil {
		t.Error("a global that nobody set has a value")
	}
	SetGlobal(a, theme{"light"})
	x.RunUntilParked()
	if v.renders != 2 {
		t.Errorf("%d renders, want 2: the view shows the global", v.renders)
	}
	SetGlobal(a, 7)
	x.RunUntilParked()
	if v.renders != 2 || *Global[int](a) != 7 {
		t.Errorf("%d renders after setting another global, which is %d", v.renders, *Global[int](a))
	}
	j.Update(a, func(v *journal, cx *Context[journal]) {
		SetGlobal(cx.App, theme{"dim"})
		SetGlobal(cx.App, theme{"dark"})
	})
	s.Cancel()
	SetGlobal(a, theme{"light"})
	expectLines(t, "observed", j.Read(a).lines, "light", "dark")
}

func TestEffectsOfRenderRunAfterTheFrame(t *testing.T) {
	x := openThemed(t)
	v, j := x.Root(), newJournal(x.App())
	j.Update(x.App(), func(_ *journal, cx *Context[journal]) {
		Subscribe(cx, v.child, func(j *journal, _ Entity[int], ev added, cx *Context[journal]) {
			j.add("%d, while drawing: %v", ev.n, v.drawing)
			v.noisy = false
			x.Window().Refresh()
		})
	})
	v.noisy = true
	x.Window().Refresh()
	x.RunUntilParked()
	expectLines(t, "from Render", j.Read(x.App()).lines, "1, while drawing: false")
	if v.renders != 3 {
		t.Errorf("%d renders, want 3", v.renders)
	}
}

// collect frees what nothing refers to, and delivers the releases until done.
func collect(t *testing.T, p *platform.TestPlatform, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); {
		runtime.GC()
		time.Sleep(time.Millisecond)
		p.Step()
		if time.Now().After(deadline) {
			t.Fatal("not everything is freed")
		}
	}
}

func TestEntitiesAreFreed(t *testing.T) {
	a, p := newTestApp()
	model := newInt(a)
	before := a.EntityCount()
	const n = 10_000
	released := make([]int, n) // without a lock: the race detector checks the thread
	func() {
		all := make([]Entity[journal], n)
		for i := range all {
			all[i] = newJournal(a)
		}
		for i, e := range all {
			next := all[(i+1)%n]
			e.Update(a, func(_ *journal, cx *Context[journal]) {
				// The functions refer to both sides, as closures easily do.
				Observe(cx, next, func(*journal, Entity[journal], *Context[journal]) { e.Read(a); next.Read(a) })
				Subscribe(cx, model, func(*journal, Entity[int], added, *Context[journal]) { e.Read(a) })
				ObserveGlobal[theme](cx, func(*journal, *Context[journal]) { e.Read(a) })
				OnRelease(cx, func(*App) { released[i]++ })
				OnRelease(cx, func(*App) { released[i] += 100 }).Cancel()
			})
			next.Update(a, func(_ *journal, cx *Context[journal]) {
				Observe(cx, e, func(*journal, Entity[journal], *Context[journal]) {})
			})
		}
		if got := a.EntityCount(); got != before+n {
			t.Fatalf("%d entities, want %d", got, before+n)
		}
	}()
	collect(t, p, func() bool { return a.EntityCount() == before })
	for i, times := range released {
		if times != 1 {
			t.Fatalf("OnRelease of entity %d ran %d times", i, times)
		}
	}
	model.Update(a, func(_ *int, cx *Context[int]) { Emit(cx, added{}) })
	SetGlobal(a, theme{})
	if m, g := Listeners(model), GlobalListeners[theme](a); m != 0 || g != 0 {
		t.Errorf("%d and %d subscriptions left", m, g)
	}
}

func TestSubscriptionsDoNotPileUp(t *testing.T) {
	a, p := newTestApp()
	keep, j := newInt(a), newJournal(a)
	before := a.EntityCount()
	most := 0
	for i := range 20_000 {
		j.Update(a, func(_ *journal, cx *Context[journal]) {
			Observe(cx, keep, func(*journal, Entity[int], *Context[journal]) {}).Cancel()
			if i%10 == 0 { // an entity that is freed long before the one that observes it
				Observe(cx, newInt(a), func(*journal, Entity[int], *Context[journal]) {})
			}
		})
		if most = max(most, Listeners(keep)); i%1000 == 0 {
			collect(t, p, func() bool { return a.EntityCount() == before })
		}
	}
	if owned := Owned(j); most > 100 || owned > 2000 {
		t.Errorf("up to %d listeners, %d subscriptions owned", most, owned)
	}
}

func TestSubscriptionsEndWithEitherEntity(t *testing.T) {
	a, p := newTestApp()
	model, j := newInt(a), newJournal(a)
	before := a.EntityCount()
	type payload struct{ data [100]byte }
	attach := func(from Entity[int], to Entity[journal]) weak.Pointer[payload] {
		d := new(payload)
		to.Update(a, func(_ *journal, cx *Context[journal]) {
			Observe(cx, from, func(*journal, Entity[int], *Context[journal]) { d.data[0]++ })
		})
		return weak.Make(d)
	}
	source := attach(newInt(a), j)
	target := attach(model, newJournal(a))
	var handle *Subscription
	newJournal(a).Update(a, func(_ *journal, cx *Context[journal]) {
		handle = Observe(cx, model, func(*journal, Entity[int], *Context[journal]) { t.Error("called without its entity") })
	})
	collect(t, p, func() bool { return a.EntityCount() == before && source.Value() == nil && target.Value() == nil })
	model.Update(a, func(_ *int, cx *Context[int]) { cx.Notify() })
	handle.Cancel()
	runtime.KeepAlive(j)
}

func TestLastReferenceDroppedInACallback(t *testing.T) {
	a, p := newTestApp()
	n := newInt(a)
	before := a.EntityCount()
	var j *Entity[journal]
	calls := 0
	func() {
		e := newJournal(a)
		j = &e
		e.Update(a, func(_ *journal, cx *Context[journal]) {
			Observe(cx, n, func(v *journal, _ Entity[int], cx *Context[journal]) {
				j = nil
				for range 3 {
					runtime.GC()
					p.Step()
				}
				v.add("still here")
				calls += len(v.lines)
				cx.Notify()
			})
		})
	}()
	n.Update(a, func(_ *int, cx *Context[int]) { cx.Notify() })
	if calls != 1 {
		t.Errorf("%d calls, want 1", calls)
	}
	collect(t, p, func() bool { return a.EntityCount() == before })
	n.Update(a, func(_ *int, cx *Context[int]) { cx.Notify() })
	if calls != 1 || j != nil {
		t.Errorf("%d calls after the entity was freed, want 1", calls)
	}
}

func TestOnReleaseMayUseTheApp(t *testing.T) {
	a, p := newTestApp()
	j := newJournal(a)
	n := newInt(a)
	j.Update(a, func(_ *journal, cx *Context[journal]) {
		Subscribe(cx, n, func(v *journal, _ Entity[int], ev added, _ *Context[journal]) { v.add("released %d", ev.n) })
	})
	before := a.EntityCount()
	func() {
		newInt(a).Update(a, func(_ *int, cx *Context[int]) {
			OnRelease(cx, func(cx *App) { n.Update(cx, func(_ *int, cx *Context[int]) { Emit(cx, added{1}) }) })
		})
	}()
	collect(t, p, func() bool { return a.EntityCount() == before })
	expectLines(t, "an event from OnRelease", j.Read(a).lines, "released 1")
}

func TestWeakEntity(t *testing.T) {
	a, p := newTestApp()
	before := a.EntityCount()
	e := newInt(a)
	w := e.Downgrade()
	if got, ok := w.Upgrade(); !ok || got != e || w != e.Downgrade() {
		t.Error("a weak reference does not lead to its entity")
	}
	runtime.KeepAlive(e)
	collect(t, p, func() bool { return a.EntityCount() == before })
	if _, ok := w.Upgrade(); ok {
		t.Error("a freed entity was upgraded")
	}
	if _, ok := (WeakEntity[int]{}).Upgrade(); ok {
		t.Error("an empty weak reference was upgraded")
	}
}

func TestSpawn(t *testing.T) {
	x := openThemed(t)
	n := x.Root().child
	w := n.Downgrade()
	x.Update(func(_ *themed, cx *Context[themed]) {
		for range 8 {
			cx.Spawn(func() {
				for range 100 {
					cx.Dispatch(func(cx *App) {
						if n, ok := w.Upgrade(); ok {
							n.Update(cx, func(n *int, cx *Context[int]) { *n++; cx.Notify() })
						}
					})
				}
				time.Sleep(5 * time.Millisecond)
				cx.Dispatch(func(cx *App) { n.Update(cx, func(n *int, _ *Context[int]) { *n += 1000 }) })
			})
		}
	})
	x.RunUntilParked()
	if got := *n.Read(x.App()); got != 8800 || x.App().SpawnCount() != 0 {
		t.Errorf("counted to %d, %d functions left", got, x.App().SpawnCount())
	}
}

func TestSpawnAfterQuit(t *testing.T) {
	x := openThemed(t)
	a := x.App()
	var data *[1000]byte
	late := func() weak.Pointer[[1000]byte] {
		d := new([1000]byte)
		data = d
		return weak.Make(d)
	}()
	start, ran := make(chan bool), false
	var wg sync.WaitGroup
	wg.Add(2)
	background := func() {
		defer wg.Done()
		<-start
		d := data
		a.Dispatch(func(*App) { ran = true; d[0]++ })
	}
	a.Spawn(background)
	a.Dispatch(func(*App) { ran = true })
	a.Quit()
	a.Spawn(background)
	close(start)
	wg.Wait()
	data = nil
	x.RunUntilParked()
	x.Window().Close()
	runtime.GC()
	if ran || late.Value() != nil {
		t.Errorf("after Quit: ran %v, its data is kept: %v", ran, late.Value() != nil)
	}
}

func TestQuitDropsWhatWaits(t *testing.T) {
	a, _ := newTestApp()
	waiting := func() weak.Pointer[[1000]byte] {
		d := new([1000]byte)
		a.Dispatch(func(*App) { d[0]++ })
		return weak.Make(d)
	}()
	a.Quit()
	runtime.GC()
	if waiting.Value() != nil {
		t.Error("a function that will not run is kept")
	}
	runtime.KeepAlive(a)
}

func TestUpdateDoesNotAllocate(t *testing.T) {
	if Debug {
		t.Skip("the checks of debug builds allocate")
	}
	a, _ := newTestApp()
	n := newInt(a)
	listener := Listener(contextOf(a, n), func(n *int, _ added, _ *Window, cx *Context[int]) { *n++; cx.Notify() })
	if got := testing.AllocsPerRun(100, func() {
		n.Update(a, func(n *int, cx *Context[int]) { *n++; cx.Notify(); Emit(cx, cleared{}) })
		listener(added{}, nil, a)
	}); got != 0 {
		t.Errorf("%v allocations", got)
	}
}

func contextOf[T any](a *App, e Entity[T]) (c *Context[T]) {
	e.Update(a, func(_ *T, cx *Context[T]) { c = cx })
	return c
}
