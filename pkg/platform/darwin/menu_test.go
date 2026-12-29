//go:build darwin

package darwin

import (
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestContextMenu(t *testing.T) {
	show := trackMenu
	defer func() { trackMenu = show }()
	items := []platform.MenuItem{{Label: "Cut", Disabled: true}, {}, {Label: "Dán"}}
	for _, choose := range []int{-1, 2} {
		hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
			opened, chosen := 0, []int(nil)
			closed := func(i int) { chosen = append(chosen, i) }
			trackMenu = func(menu, view objc.ID, at objcrt.CGPoint) {
				opened++
				item := func(i int) objc.ID { return menu.Send(objcrt.Sel("itemAtIndex:"), i) }
				if n := objc.Send[int](menu, objcrt.Sel("numberOfItems")); n != 3 || view != w.view || at != (objcrt.CGPoint{X: 5, Y: 6}) {
					t.Errorf("%d items at %v", n, at)
				}
				if s := objcrt.GoString(item(2).Send(objcrt.Sel("title"))); s != "Dán" || !objc.Send[bool](item(1), objcrt.Sel("isSeparatorItem")) {
					t.Errorf("the last item is %q", s)
				}
				if objc.Send[bool](item(0), objcrt.Sel("isEnabled")) || !objc.Send[bool](item(2), objcrt.Sel("isEnabled")) {
					t.Error("the wrong items are enabled")
				}
				if w.ShowContextMenu(items, scene.Point{}, closed) {
					t.Error("a second menu opens")
				}
				if choose >= 0 {
					menu.Send(objcrt.Sel("performActionForItemAtIndex:"), choose)
				}
			}
			if !w.ShowContextMenu(items, scene.Point{X: 5, Y: 6}, closed) || opened != 0 {
				t.Error("the menu does not open after the event")
			}
			turnRunLoop()
			if opened != 1 || len(chosen) != 1 || chosen[0] != choose {
				t.Errorf("opened %d times, chosen %v, want %d", opened, chosen, choose)
			}
			trackMenu = func(objc.ID, objc.ID, objcrt.CGPoint) { opened++; w.Close() }
			if !w.ShowContextMenu(items, scene.Point{}, closed) {
				t.Error("no menu after another one")
			}
			turnRunLoop()
			if opened != 2 || len(chosen) != 2 || w.ShowContextMenu(items, scene.Point{}, closed) {
				t.Errorf("a window that closes: opened %d, chosen %v", opened, chosen)
			}
		})
	}
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		trackMenu = func(objc.ID, objc.ID, objcrt.CGPoint) { t.Error("the menu of a closed window opens") }
		w.ShowContextMenu(items, scene.Point{}, func(int) {})
		w.Close()
		turnRunLoop()
	})
}

func TestContextMenuReleases(t *testing.T) {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	var initWeak func(slot *objc.ID, id objc.ID) objc.ID
	var loadWeak func(slot *objc.ID) objc.ID
	purego.RegisterLibFunc(&initWeak, lib, "objc_initWeak")
	purego.RegisterLibFunc(&loadWeak, lib, "objc_loadWeakRetained")
	show, cancel := trackMenu, cancelTracking
	defer func() { trackMenu, cancelTracking = show, cancel }()

	slots := make([]objc.ID, 5) // a menu, a menu and view of a window that closes, and the same before the menu opens
	alive := func(i int) bool {
		id := loadWeak(&slots[i])
		if id != 0 {
			id.Send(objcrt.Sel("release"))
		}
		return id != 0
	}
	items := []platform.MenuItem{{Label: "a"}}
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		trackMenu = func(menu, _ objc.ID, _ objcrt.CGPoint) { initWeak(&slots[0], menu) }
		w.ShowContextMenu(items, scene.Point{}, func(int) {})
		turnRunLoop()
		canceled := objc.ID(0)
		cancelTracking = func(menu objc.ID) { canceled = menu }
		trackMenu = func(menu, view objc.ID, _ objcrt.CGPoint) {
			initWeak(&slots[1], menu)
			initWeak(&slots[2], view)
			w.Close()
			turnRunLoop()
			if canceled != menu || !alive(2) {
				t.Errorf("closing the window: menu canceled %v, view alive %v", canceled == menu, alive(2))
			}
		}
		w.ShowContextMenu(items, scene.Point{}, func(int) {})
		turnRunLoop()
	})
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		w.ShowContextMenu(items, scene.Point{}, func(int) {})
		initWeak(&slots[3], w.menu.id)
		initWeak(&slots[4], w.view)
	})
	maintest.Run(t, func() {
		turnRunLoop()
		for i := range slots {
			if slots[i] = loadWeak(&slots[i]); slots[i] != 0 {
				t.Errorf("object %d is still alive", i)
			}
		}
	})
}

func TestMenuOpensWhileEventsAreTracked(t *testing.T) {
	show := trackMenu
	defer func() { trackMenu = show }()
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		opened := false
		trackMenu = func(objc.ID, objc.ID, objcrt.CGPoint) { opened = true }
		w.ShowContextMenu([]platform.MenuItem{{Label: "a"}}, scene.Point{}, func(int) {})
		for range 10 {
			until := objcrt.Class("NSDate").Send(objcrt.Sel("dateWithTimeIntervalSinceNow:"), 0.01)
			objcrt.Class("NSRunLoop").Send(objcrt.Sel("currentRunLoop")).
				Send(objcrt.Sel("runMode:beforeDate:"), objcrt.Constant("NSEventTrackingRunLoopMode"), until)
		}
		if !opened {
			t.Error("the menu does not open while the run loop tracks events")
		}
	})
}

func TestQuitWithAnOpenMenu(t *testing.T) {
	show, cancel := trackMenu, cancelTracking
	defer func() { trackMenu, cancelTracking = show, cancel }()
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		p, canceled, shown := w.platform, 0, 0
		cancelTracking = func(objc.ID) { canceled++ }
		quitEvent := func() bool {
			e := p.app.Send(objcrt.Sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), uint(1<<15), objc.ID(0), objcrt.Constant("NSDefaultRunLoopMode"), true)
			return e != 0
		}
		trackMenu = func(objc.ID, objc.ID, objcrt.CGPoint) {
			shown++
			p.Quit()
			if !quitEvent() {
				t.Error("Quit posts no event")
			}
		}
		items := []platform.MenuItem{{Label: "a"}}
		w.ShowContextMenu(items, scene.Point{}, func(int) {})
		turnRunLoop()
		if canceled != 1 || !quitEvent() {
			t.Errorf("%d menus canceled, and the main loop may not end", canceled)
		}
		w.ShowContextMenu(items, scene.Point{}, func(int) {})
		turnRunLoop()
		if quitEvent(); shown != 1 {
			t.Error("a menu opens while the application quits")
		}
	})
}
