//go:build darwin

package darwin

import (
	"math"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// hiddenWith runs f on the main thread with a window that never appears on screen.
func hiddenWith(t *testing.T, o platform.WindowOptions, f func(w *Window, r *fakeRenderer)) {
	t.Helper()
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			r := &fakeRenderer{}
			p := newPlatform(func(uintptr) (platform.SceneRenderer, error) { return r, nil })
			w, err := p.newWindow(o, &handler{})
			if err != nil {
				t.Error(err)
				return
			}
			defer w.Close()
			f(w, r)
		})
	})
}

func get[T any](id objc.ID, name string) T { return objc.Send[T](id, objcrt.Sel(name)) }

func TestWindowBounds(t *testing.T) {
	var displays []platform.Display
	maintest.Run(t, func() { displays = newPlatform(nil).Displays() })
	if len(displays) == 0 {
		t.Skip("no display")
	}
	d := displays[0]
	if d.ID == 0 || d.Name == "" || d.Scale < 1 || d.Bounds.X != 0 || d.Bounds.Y != 0 || d.Visible.Y <= 0 || d.Visible.H >= d.Bounds.H {
		t.Errorf("the display with the menu bar is %+v", d)
	}
	want := scene.Bounds{X: d.Visible.X + 50, Y: d.Visible.Y + 60, W: 320, H: 240}
	for name, o := range map[string]platform.WindowOptions{
		"normal":      {},
		"transparent": {Titlebar: platform.Titlebar{Transparent: true, TrafficLights: scene.Point{X: 20, Y: 18}}},
		"hidden":      {Titlebar: platform.Titlebar{Hidden: true}},
		"popup":       {Kind: platform.WindowPopup},
		"floating":    {Kind: platform.WindowFloating},
	} {
		o.Bounds = want
		hiddenWith(t, o, func(w *Window, _ *fakeRenderer) {
			if got := w.Bounds(); got != want {
				t.Errorf("%s: at %v, want %v", name, got, want)
			}
			if w.Size() != (scene.Size{W: 320, H: 240}) {
				t.Errorf("%s: size %v", name, w.Size())
			}
			if !get[bool](w.window, "canBecomeKeyWindow") {
				t.Errorf("%s: cannot take the keyboard", name)
			}
		})
	}
}

func TestWindowKinds(t *testing.T) {
	size := scene.Size{W: 300, H: 200}
	hiddenWith(t, platform.WindowOptions{Size: size, Kind: platform.WindowPopup, Background: platform.WindowTransparent}, func(w *Window, r *fakeRenderer) {
		if get[int](w.window, "level") != 101 || get[bool](w.window, "isOpaque") || get[bool](w.window, "hidesOnDeactivate") || !slices.Contains(r.calls, "opaque false") {
			t.Errorf("a popup has level %d; renderer %v", get[int](w.window, "level"), r.calls)
		}
		attach(t, w, 1, newButton())
		w.detach(1)
		if last := r.calls[len(r.calls)-1]; last != "opaque false" {
			t.Errorf("without native views the renderer got %q", last)
		}
	})
	hiddenWith(t, platform.WindowOptions{Size: size, Kind: platform.WindowFloating, FixedSize: true, NotMinimizable: true, NotMovable: true}, func(w *Window, _ *fakeRenderer) {
		if get[int](w.window, "level") != 3 || w.hasStyle(resizable) || w.hasStyle(miniaturizable) || !w.hasStyle(closable) || get[bool](w.window, "isMovable") {
			t.Errorf("a floating window has level %d and style %b", get[int](w.window, "level"), get[uint](w.window, "styleMask"))
		}
	})
	hiddenWith(t, platform.WindowOptions{Size: size, MinSize: scene.Size{W: 250, H: 150}, Background: platform.WindowBlurred}, func(w *Window, _ *fakeRenderer) {
		if got := get[objcrt.CGSize](w.window, "contentMinSize"); got != (objcrt.CGSize{W: 250, H: 150}) {
			t.Errorf("minimum size %v", got)
		}
		attach(t, w, 1, newButton())
		views := w.root.Send(objcrt.Sel("subviews"))
		if first := views.Send(objcrt.Sel("firstObject")); !objc.Send[bool](first, objcrt.Sel("isKindOfClass:"), objcrt.Class("NSVisualEffectView")) || views.Send(objcrt.Sel("lastObject")) != w.view {
			t.Error("the blur is not behind everything")
		}
	})
}

func TestTrafficLights(t *testing.T) {
	at := scene.Point{X: 20, Y: 18}
	o := platform.WindowOptions{Size: scene.Size{W: 500, H: 300}, Titlebar: platform.Titlebar{Transparent: true, TrafficLights: at}}
	hiddenWith(t, o, func(w *Window, _ *fakeRenderer) {
		check := func(when string) {
			t.Helper()
			b := w.trafficLights()[0]
			r := objc.Send[objcrt.CGRect](b, objcrt.Sel("convertRect:toView:"), get[objcrt.CGRect](b, "bounds"), w.root)
			if r.X != 20 || r.Y != 18 {
				t.Errorf("%s: the close button is at %v", when, r)
			}
		}
		check("at first")
		w.window.Send(objcrt.Sel("setContentSize:"), objcrt.CGSize{W: 700, H: 420})
		w.window.Send(objcrt.Sel("layoutIfNeeded"))
		check("after a resize")
		w.SetTitle("Tiếng Việt")
		w.window.Send(objcrt.Sel("layoutIfNeeded"))
		check("after a new title")
		for _, name := range []string{"NSAppearanceNameDarkAqua", "NSAppearanceNameAqua", "NSAppearanceNameDarkAqua"} {
			w.window.Send(objcrt.Sel("setAppearance:"), objcrt.Class("NSAppearance").Send(objcrt.Sel("appearanceNamed:"), objcrt.NSString(name)))
			w.window.Send(objcrt.Sel("layoutIfNeeded"))
			turnRunLoop()
			check(name)
		}
		if get[bool](w.view, "mouseDownCanMoveWindow") {
			t.Error("AppKit moves the window from any place of the content")
		}
		if got := objcrt.GoString(w.window.Send(objcrt.Sel("title"))); got != "Tiếng Việt" {
			t.Errorf("title %q", got)
		}
	})
	o.Titlebar = platform.Titlebar{Hidden: true}
	hiddenWith(t, o, func(w *Window, _ *fakeRenderer) {
		for i, b := range w.trafficLights() {
			if !get[bool](b, "isHidden") {
				t.Errorf("button %d shows", i)
			}
		}
	})
}

func TestTitlebarAction(t *testing.T) {
	if titlebarAction("None") != nil {
		t.Error("None does something")
	}
	for _, s := range []string{"", "Maximize", "Minimize", "Fill"} {
		if titlebarAction(s) == nil {
			t.Errorf("%q does nothing", s)
		}
	}
	hiddenWith(t, platform.WindowOptions{Size: scene.Size{W: 300, H: 200}, FixedSize: true, NotMinimizable: true}, func(w *Window, _ *fakeRenderer) {
		before := w.Bounds()
		w.Zoom()
		w.Minimize()
		if w.Bounds() != before || get[bool](w.window, "isMiniaturized") {
			t.Error("a window of fixed size was changed")
		}
		if w.StartMove() {
			t.Error("a window moves without a press")
		}
	})
}

func TestStartMove(t *testing.T) {
	realEvent, realMove, moves := currentEvent, moveWindow, 0
	defer func() { currentEvent, moveWindow = realEvent, realMove }()
	moveWindow = func(_, _ objc.ID) { moves++ }
	for _, c := range []struct {
		fixed bool
		kind  uint
		want  int
	}{{false, 1, 1}, {false, 6, 1}, {false, 2, 0}, {true, 1, 0}} {
		hiddenWith(t, platform.WindowOptions{Size: scene.Size{W: 100, H: 100}, NotMovable: c.fixed}, func(w *Window, _ *fakeRenderer) {
			moves = 0
			currentEvent = func() objc.ID { return mouseEvent(w, c.kind, 5, 5, 0) }
			if got := w.StartMove(); got != (c.want == 1) || moves != c.want {
				t.Errorf("%+v: %v after %d moves", c, got, moves)
			}
		})
	}
}

func TestFullscreenIsReported(t *testing.T) {
	h := &handler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		for _, name := range []string{"windowDidEnterFullScreen:", "windowDidExitFullScreen:"} {
			h.calls = nil
			if w.view.Send(objcrt.Sel(name), objc.ID(0)); len(h.calls) != 1 {
				t.Errorf("%s: calls %v", name, h.calls)
			}
		}
	})
}

// AppKit throws for sizes that are no numbers, which ends the process.
func TestImpossibleWindowSizes(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	good := scene.Size{W: 100, H: 100}
	for _, o := range []platform.WindowOptions{
		{Size: scene.Size{W: nan, H: 100}}, {Bounds: scene.Bounds{X: 1, Y: 1, W: inf, H: inf}}, {Size: good, Bounds: scene.Bounds{X: nan, Y: -inf, W: 10, H: 10}},
		{Size: good, MinSize: scene.Size{W: nan, H: nan}}, {Size: good, MinSize: scene.Size{W: inf, H: 10}}, {Size: scene.Size{W: 1e30, H: 1e30}},
	} {
		hiddenWith(t, o, func(w *Window, _ *fakeRenderer) {
			if s := w.Size(); !(s.W >= 0 && s.W < 1e6) {
				t.Errorf("%+v: size %v", o, s)
			}
			if s := get[objcrt.CGSize](w.window, "contentMinSize"); !(s.W < 1e6 && s.H < 1e6) {
				t.Errorf("%+v: least size %v", o, s)
			}
		})
	}
}

func TestPopupLeavesTheApplicationInactive(t *testing.T) {
	real, n := activate, 0
	defer func() { activate = real }()
	activate = func(objc.ID) { n++ }
	for kind, want := range map[platform.WindowKind]int{platform.WindowNormal: 1, platform.WindowPopup: 0} {
		hiddenWith(t, platform.WindowOptions{Size: scene.Size{W: 10, H: 10}, Kind: kind}, func(w *Window, _ *fakeRenderer) {
			n = 0
			if w.activateApp(); n != want {
				t.Errorf("kind %d activates the application %d times", kind, n)
			}
		})
	}
}
