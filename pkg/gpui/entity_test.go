package gpui_test

import (
	"runtime"
	"sync"
	"testing"
	"time"
	"weak"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type counter struct{ n, renders int }

func (c *counter) Render(w *gpui.Window, cx *gpui.Context[counter]) gpui.Element {
	c.renders++
	return nil
}

type parent struct {
	child   gpui.Entity[counter]
	model   gpui.Entity[int]
	show    bool
	renders int
}

func (p *parent) Render(w *gpui.Window, cx *gpui.Context[parent]) gpui.Element {
	p.renders++
	if !p.show {
		return nil
	}
	p.model.Read(cx.App)
	return gpui.ViewOf(p.child)
}

var size = scene.Size{W: 400, H: 300}

func newParent(t *testing.T) *gpuitest.Test[parent] {
	return gpuitest.New(t, size, func(w *gpui.Window, cx *gpui.Context[parent]) parent {
		return parent{
			child: gpui.NewEntity(cx.App, func(*gpui.Context[counter]) counter { return counter{} }),
			model: gpui.NewEntity(cx.App, func(*gpui.Context[int]) int { return 7 }),
			show:  true,
		}
	})
}

func TestNotifyRedrawsWindowsShowingTheEntity(t *testing.T) {
	x := newParent(t)
	p := x.Root()
	if p.renders != 1 || p.child.Read(x.App()).renders != 1 {
		t.Fatalf("%d renders after opening", p.renders)
	}
	x.Step()
	if p.renders != 1 {
		t.Error("a frame was drawn although nothing changed")
	}
	add := func() {
		p.child.Update(x.App(), func(c *counter, cx *gpui.Context[counter]) { c.n++; cx.Notify(); cx.Notify() })
	}
	add()
	add()
	x.Step()
	x.Step()
	if p.renders != 2 {
		t.Errorf("%d renders after several notifications, want 2", p.renders)
	}
	p.model.Update(x.App(), func(n *int, cx *gpui.Context[int]) { *n++; cx.Notify() })
	x.Step()
	if p.renders != 3 {
		t.Error("an entity that was only read did not cause a frame")
	}
	x.Update(func(p *parent, cx *gpui.Context[parent]) { p.show = false; cx.Notify() })
	x.Step()
	add()
	x.Step()
	if p.renders != 4 {
		t.Errorf("%d renders, want 4: the entity is no longer shown", p.renders)
	}
}

func TestDispatchFromManyGoroutines(t *testing.T) {
	x := newParent(t)
	n := 0 // without a lock: the race detector checks that all functions run on this goroutine
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() { x.App().Dispatch(func(*gpui.App) { n++ }) })
	}
	wg.Wait()
	x.App().Dispatch(func(cx *gpui.App) { cx.Dispatch(func(*gpui.App) { n += 1000 }) })
	x.RunUntilParked()
	if n != 1100 {
		t.Errorf("n = %d, want 1100", n)
	}
}

func TestAfter(t *testing.T) {
	x := newParent(t)
	var fired []string
	add := func(s string) func(*gpui.Window, *gpui.App) {
		return func(*gpui.Window, *gpui.App) { fired = append(fired, s) }
	}
	x.Window().After(200*time.Millisecond, add("late"))
	x.Window().After(100*time.Millisecond, add("early"))
	x.Window().After(100*time.Millisecond, add("cancelled"))()
	x.Advance(99 * time.Millisecond)
	if len(fired) != 0 {
		t.Errorf("fired too early: %v", fired)
	}
	x.Advance(time.Millisecond)
	if len(fired) != 1 || fired[0] != "early" {
		t.Errorf("fired %v, want early", fired)
	}
	x.Window().Close()
	if n := x.Platform().Timers(); n != 0 {
		t.Errorf("the closed window keeps %d timers", n)
	}
	x.Window().After(time.Millisecond, add("closed"))()
	x.Window().After(time.Millisecond, add("closed"))
	x.Advance(time.Second)
	if len(fired) != 1 {
		t.Errorf("fired after the window closed: %v", fired)
	}
}

func TestUnusedEntitiesAreFreed(t *testing.T) {
	a := gpui.NewApp(platform.NewTestPlatform())
	freed := func() weak.Pointer[int] {
		e := gpui.NewEntity(a, func(*gpui.Context[int]) int { return 1 })
		return weak.Make(e.Read(a))
	}()
	runtime.GC()
	if freed.Value() != nil {
		t.Error("the app keeps an entity that nothing refers to")
	}
}

func TestWindowsClose(t *testing.T) {
	x := newParent(t)
	closed := 0
	x.App().OnWindowClosed(func(cx *gpui.App) { closed = 1 + len(cx.Windows()) })
	x.Platform().RequestClose()
	if closed != 1 || len(x.App().Windows()) != 0 {
		t.Errorf("closed = %d, %d windows left", closed, len(x.App().Windows()))
	}
	x.Window().Close()
	x.Window().Refresh()
	x.Step()
}
