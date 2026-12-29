//go:build darwin

package darwin

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestMain(m *testing.M) { maintest.Main(m) }

type fakeRenderer struct {
	calls []string
	err   error // Draw's answer

	failed func()
}

func (r *fakeRenderer) log(format string, args ...any) {
	r.calls = append(r.calls, fmt.Sprintf(format, args...))
}
func (r *fakeRenderer) Resize(w, h uint32, s float32) error {
	r.log("resize %d %d %v", w, h, s)
	return nil
}
func (r *fakeRenderer) Draw(*scene.Scene) error           { r.log("draw"); return r.err }
func (r *fakeRenderer) Destroy()                          { r.log("destroy") }
func (r *fakeRenderer) SetOpaque(v bool)                  { r.log("opaque %v", v) }
func (r *fakeRenderer) SetPresentsWithTransaction(v bool) { r.log("transaction %v", v) }

func (r *fakeRenderer) OnFailure(f func()) { r.failed = f }

type handler struct {
	events  []platform.Event
	calls   []string
	handled bool
	input   platform.PlatformInputHandler
	refuse  bool // CloseRequested's answer
}

func (h *handler) HandleEvent(e platform.Event) bool {
	h.events = append(h.events, e)
	return h.handled
}
func (h *handler) Frame() { h.calls = append(h.calls, "frame") }
func (h *handler) Resized(s scene.Size, f float32) {
	h.calls = append(h.calls, fmt.Sprintf("resized %v %v %v", s.W, s.H, f))
}
func (h *handler) InputHandler() platform.PlatformInputHandler { return h.input }
func (h *handler) CloseRequested() bool                        { return !h.refuse }

// hidden runs f on the main thread with a window that never appears on screen.
func hidden(t *testing.T, h platform.WindowHandler, f func(w *Window, r *fakeRenderer)) {
	t.Helper()
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			r := &fakeRenderer{}
			p := newPlatform(func(uintptr) (platform.SceneRenderer, error) { return r, nil })
			w, err := p.newWindow(platform.WindowOptions{Title: "test", Size: scene.Size{W: 300, H: 200}}, h)
			if err != nil {
				t.Error(err)
				return
			}
			defer w.Close()
			f(w, r)
		})
	})
}

func mouseEvent(w *Window, kind uint, x, y float64, flags uint) objc.ID {
	return objcrt.Class("NSEvent").Send(objcrt.Sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		kind, objcrt.CGPoint{X: x, Y: y}, flags, float64(0), w.window.Send(objcrt.Sel("windowNumber")), objc.ID(0), 0, 2, float32(1))
}

func TestEventCoordinates(t *testing.T) {
	h := &handler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		w.view.Send(objcrt.Sel("mouseDown:"), mouseEvent(w, 1, 30, 180, 1<<17|1<<20))
		w.view.Send(objcrt.Sel("rightMouseUp:"), mouseEvent(w, 4, 0, 0, 0))
		want := []platform.Event{
			platform.MouseEvent{Kind: platform.MouseDown, Position: scene.Point{X: 30, Y: 20}, ClickCount: 2, Modifiers: platform.ModShift | platform.ModCommand},
			platform.MouseEvent{Kind: platform.MouseUp, Position: scene.Point{X: 0, Y: 200}, Button: 1, ClickCount: 2},
		}
		if !slices.Equal(h.events, want) {
			t.Errorf("events = %+v, want %+v", h.events, want)
		}
	})
}

var (
	createKeyEvent func(source uintptr, code uint16, down bool) uintptr
	setEventFlags  func(event uintptr, flags uint64)
)

func init() {
	purego.RegisterLibFunc(&createKeyEvent, purego.RTLD_DEFAULT, "CGEventCreateKeyboardEvent")
	purego.RegisterLibFunc(&setEventFlags, purego.RTLD_DEFAULT, "CGEventSetFlags")
}

// keyEvent builds an event for a virtual key code. It is not posted to the system.
func keyEvent(code uint16, down bool, flags uint64) objc.ID {
	e := createKeyEvent(0, code, down)
	setEventFlags(e, flags)
	return objcrt.Class("NSEvent").Send(objcrt.Sel("eventWithCGEvent:"), e)
}

func TestKeyEvents(t *testing.T) {
	h := &handler{handled: true}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		w.view.Send(objcrt.Sel("keyDown:"), keyEvent(36, true, 1<<20))
		w.view.Send(objcrt.Sel("keyUp:"), keyEvent(123, false, 0))
		want := []platform.Event{
			platform.KeyEvent{Key: "enter", Down: true, Modifiers: platform.ModCommand},
			platform.KeyEvent{Key: "left"},
		}
		if !slices.Equal(h.events, want) {
			t.Errorf("events = %+v, want %+v", h.events, want)
		}
	})
}

func TestScaleChange(t *testing.T) {
	h := &handler{}
	hidden(t, h, func(w *Window, r *fakeRenderer) {
		r.calls = nil
		w.backingScale = func() float32 { return 3 }
		w.view.Send(objcrt.Sel("viewDidChangeBackingProperties"))
		if !slices.Equal(r.calls, []string{"resize 900 600 3"}) {
			t.Errorf("renderer calls = %v", r.calls)
		}
		if !slices.Equal(h.calls, []string{"resized 300 200 3"}) || w.ScaleFactor() != 3 {
			t.Errorf("handler calls = %v, scale %v", h.calls, w.ScaleFactor())
		}
		w.view.Send(objcrt.Sel("viewDidChangeBackingProperties"))
		if len(h.calls) != 1 {
			t.Error("an unchanged size was reported again")
		}
	})
}

func TestLiveResize(t *testing.T) {
	h := &handler{}
	hidden(t, h, func(w *Window, r *fakeRenderer) {
		w.backingScale = func() float32 { return 2 }
		w.sizeChanged()
		r.calls, h.calls = nil, nil
		w.view.Send(objcrt.Sel("windowWillStartLiveResize:"), objc.ID(0))
		w.window.Send(objcrt.Sel("setContentSize:"), objcrt.CGSize{W: 400, H: 250})
		w.view.Send(objcrt.Sel("windowDidEndLiveResize:"), objc.ID(0))
		if !slices.Equal(r.calls, []string{"transaction true", "resize 800 500 2", "transaction false"}) {
			t.Errorf("renderer calls = %v", r.calls)
		}
		if !slices.Equal(h.calls, []string{"resized 400 250 2", "frame"}) {
			t.Errorf("handler calls = %v", h.calls)
		}
	})
}

// turnRunLoop lets AppKit release objects that it still holds.
func turnRunLoop() {
	for range 20 {
		objcrt.Pool(func() {
			until := objcrt.Class("NSDate").Send(objcrt.Sel("dateWithTimeIntervalSinceNow:"), 0.01)
			objcrt.Class("NSRunLoop").Send(objcrt.Sel("currentRunLoop")).Send(objcrt.Sel("runUntilDate:"), until)
		})
	}
}

func TestCloseReleases(t *testing.T) {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	var initWeak func(slot *objc.ID, id objc.ID) objc.ID
	var loadWeak func(slot *objc.ID) objc.ID
	purego.RegisterLibFunc(&initWeak, lib, "objc_initWeak")
	purego.RegisterLibFunc(&loadWeak, lib, "objc_loadWeakRetained")

	const count = 100
	slots := make([]objc.ID, 2*count)
	var renderers []*fakeRenderer
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			p := newPlatform(func(uintptr) (platform.SceneRenderer, error) {
				renderers = append(renderers, &fakeRenderer{})
				return renderers[len(renderers)-1], nil
			})
			for i := range count {
				w, err := p.newWindow(platform.WindowOptions{Size: scene.Size{W: 100, H: 100}}, &handler{})
				if err != nil {
					t.Error(err)
					return
				}
				initWeak(&slots[2*i], w.view)
				initWeak(&slots[2*i+1], w.window)
				if loadWeak(&slots[2*i]).Send(objcrt.Sel("release")); slots[2*i] == 0 {
					t.Error("the weak reference is empty while the window is open")
				}
				w.Close()
				w.Close()
				w.RequestFrame()
				if err := w.Draw(&scene.Scene{}); !errors.Is(err, errClosed) {
					t.Errorf("Draw after Close = %v", err)
				}
			}
			if len(windows) != 0 {
				t.Errorf("%d windows are still registered", len(windows))
			}
		})
		turnRunLoop()
		views, wins := 0, 0
		for i := range slots {
			if id := loadWeak(&slots[i]); id != 0 {
				id.Send(objcrt.Sel("release"))
				if i%2 == 0 {
					views++
				} else {
					wins++
				}
			}
		}
		if views != 0 || wins != 0 {
			t.Errorf("%d views and %d windows are still alive", views, wins)
		}
	})
	for i, r := range renderers {
		if n := len(slices.DeleteFunc(slices.Clone(r.calls), func(c string) bool { return c != "destroy" })); n != 1 {
			t.Fatalf("renderer %d destroyed %d times", i, n)
		}
	}
	if len(renderers) != count {
		t.Errorf("%d renderers", len(renderers))
	}
}

func TestUserClose(t *testing.T) {
	h := &handler{refuse: true}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		w.window.Send(objcrt.Sel("performClose:"), objc.ID(0))
		if w.closed {
			t.Error("the window closed although its handler refused")
		}
		h.refuse = false
		w.window.Send(objcrt.Sel("performClose:"), objc.ID(0))
		if !w.closed {
			t.Error("the window did not close")
		}
	})
}

func paused(w *Window) bool { return objc.Send[bool](w.link, objcrt.Sel("isPaused")) }

func TestOcclusion(t *testing.T) {
	h := &handler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		if w.link == 0 {
			t.Error("no display link")
			return
		}
		w.occlusionChanged(true)
		if paused(w) {
			t.Error("paused although a visible window needs a frame")
		}
		w.tick()
		if !slices.Equal(h.calls, []string{"frame"}) || !paused(w) {
			t.Errorf("calls = %v, paused %v, want one frame and a pause", h.calls, paused(w))
		}
		w.occlusionChanged(false)
		w.RequestFrame()
		if !paused(w) {
			t.Error("a hidden window keeps its display link running")
		}
		w.tick()
		if len(h.calls) != 1 {
			t.Error("a hidden window drew a frame")
		}
		w.occlusionChanged(true)
		if paused(w) {
			t.Error("still paused after becoming visible")
		}
		w.tick()
		w.tick()
		if len(h.calls) != 2 {
			t.Errorf("%d frames, want 2", len(h.calls))
		}
	})
}

func TestRunLoopMode(t *testing.T) {
	const want = "kCFRunLoopCommonModes"
	if got := objcrt.GoString(commonModes); got != want {
		t.Errorf("run loop mode = %q, want %q", got, want)
	}
	if commonModes == 0 || commonModes != objcrt.Constant("NSRunLoopCommonModes") {
		t.Error("the display link must use AppKit's own constant")
	}
}

func TestNoDisplay(t *testing.T) {
	h := &handler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		real, tries := w.newDisplayLink, 0
		w.releaseLink()
		w.newDisplayLink = func() objc.ID { tries++; return 0 }
		w.view.Send(objcrt.Sel("windowDidChangeScreen:"), objc.ID(0))
		w.occlusionChanged(true)
		w.RequestFrame()
		if tries == 0 || w.link != 0 {
			t.Errorf("tries = %d, link = %v", tries, w.link)
		}
		w.newDisplayLink = real
		w.view.Send(objcrt.Sel("windowDidChangeScreen:"), objc.ID(0))
		if w.link == 0 || paused(w) {
			t.Error("drawing did not resume with the new display")
		}
	})
}

func TestNativeHandle(t *testing.T) {
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		if objc.ID(w.NativeHandle()) != w.window.Send(objcrt.Sel("contentView")) {
			t.Error("NativeHandle is not the content view")
		}
		layer := w.view.Send(objcrt.Sel("layer"))
		if !objc.Send[bool](layer, objcrt.Sel("isKindOfClass:"), objcrt.Class("CAMetalLayer")) {
			t.Error("the drawing view has no Metal layer")
		}
		if w.window.Send(objcrt.Sel("firstResponder")) != w.view {
			t.Error("the drawing view is not first responder")
		}
	})
}

func TestClipboard(t *testing.T) {
	maintest.Run(t, func() {
		p := newPlatform(nil)
		// A private pasteboard leaves the user's clipboard alone.
		p.pasteboard = objcrt.Class("NSPasteboard").Send(objcrt.Sel("pasteboardWithUniqueName"))
		defer p.pasteboard.Send(objcrt.Sel("releaseGlobally"))
		if got := p.ReadClipboard(); got != "" {
			t.Errorf("empty clipboard = %q", got)
		}
		p.WriteClipboard("ok\xff")
		if got := p.ReadClipboard(); got != "ok\uFFFD" {
			t.Errorf("clipboard after invalid text = %q", got)
		}
		p.WriteClipboard("việt đường 👍")
		if got := p.ReadClipboard(); got != "việt đường 👍" {
			t.Errorf("clipboard = %q", got)
		}
	})
}

func TestAppearance(t *testing.T) {
	maintest.Run(t, func() {
		a := newPlatform(nil).Appearance()
		if a.Accent[3] != 1 || a.SystemFontPath == "" {
			t.Errorf("appearance = %+v", a)
		}
	})
}

func TestSystemQuit(t *testing.T) {
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			descriptor := objcrt.Class("NSAppleEventDescriptor")
			event := descriptor.Send(objcrt.Sel("appleEventWithEventClass:eventID:targetDescriptor:returnID:transactionID:"),
				fourCC("aevt"), fourCC("quit"), objc.ID(0), int16(-1), int32(0))
			if systemQuit(0) || systemQuit(event) {
				t.Error("an ordinary quit looks like a shutdown")
			}
			reason := descriptor.Send(objcrt.Sel("descriptorWithEnumCode:"), fourCC("logo"))
			event.Send(objcrt.Sel("setAttributeDescriptor:forKeyword:"), reason, fourCC("why?"))
			if !systemQuit(event) {
				t.Error("logging out looks like an ordinary quit")
			}
		})
	})
}

func TestFailedDrawIsRetried(t *testing.T) {
	hidden(t, &handler{}, func(w *Window, r *fakeRenderer) {
		w.wantsFrame = false
		r.err = errors.New("lost")
		if err := w.Draw(&scene.Scene{}); err == nil || !w.wantsFrame {
			t.Errorf("error %v, frame requested %v", err, w.wantsFrame)
		}
	})
}

func TestInvalidTitle(t *testing.T) {
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			p := newPlatform(func(uintptr) (platform.SceneRenderer, error) { return &fakeRenderer{}, nil })
			w, err := p.newWindow(platform.WindowOptions{Title: "caf\xe9", Size: scene.Size{W: 50, H: 50}}, &handler{})
			if err != nil {
				t.Error(err)
				return
			}
			w.Close()
		})
	})
}

func TestFailedFrameOnGPU(t *testing.T) {
	hidden(t, &handler{}, func(w *Window, r *fakeRenderer) {
		w.wantsFrame = false
		done := make(chan struct{})
		go func() { r.failed(); close(done) }() // Metal reports failures on its own thread
		<-done
		turnRunLoop()
		if !w.wantsFrame {
			t.Error("the window does not draw again")
		}
	})
}

type drawingHandler struct {
	handler
	draw func()
}

func (h *drawingHandler) Frame() { h.handler.Frame(); h.draw() }

func TestLastingFailure(t *testing.T) {
	h := &drawingHandler{}
	hidden(t, h, func(w *Window, r *fakeRenderer) {
		h.draw = func() { _ = w.Draw(&scene.Scene{}) }
		r.err = errors.New("lost")
		w.occlusionChanged(true)
		for range 1000 {
			w.tick()
		}
		if n := len(h.calls); n != 2 {
			t.Errorf("%d frames without a pause, want the first and one retry", n)
		}
		for range 10 { // the timer runs on the run loop
			if turnRunLoop(); w.wantsFrame {
				break
			}
		}
		if !w.wantsFrame {
			t.Error("the window gave up")
		}
		r.err = nil
		w.tick()
		if w.failures != 0 || w.wantsFrame {
			t.Errorf("after a good frame: %d failures, frame requested %v", w.failures, w.wantsFrame)
		}
	})
}

func TestCursors(t *testing.T) {
	hidden(t, &handler{}, func(*Window, *fakeRenderer) {
		seen := map[objc.ID]bool{}
		for c := platform.CursorArrow; c <= platform.CursorContextMenu; c++ {
			id := nativeCursor(c)
			if id == 0 || !objc.Send[bool](id, objcrt.Sel("isKindOfClass:"), objc.Class(objcrt.Class("NSCursor"))) {
				t.Errorf("cursor %d has no NSCursor", c)
			}
			seen[id] = true
		}
		if want := int(platform.CursorContextMenu) - 1; len(seen) != want { // columns and rows share the cursors of edges
			t.Errorf("%d different cursors, want %d", len(seen), want)
		}
	})
}

func TestLayerOfClosedWindow(t *testing.T) {
	hidden(t, &handler{}, func(w *Window, _ *fakeRenderer) {
		w.Close()
		w.view.Send(objcrt.Sel("setWantsLayer:"), false)
		w.view.Send(objcrt.Sel("setWantsLayer:"), true)
		if w.view.Send(objcrt.Sel("layer")) == 0 {
			t.Error("the view has no layer")
		}
	})
}
