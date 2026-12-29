//go:build darwin

package darwin

import (
	"errors"
	"log/slog"
	"math"
	"os"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

var errClosed = errors.New("darwin: the window is closed")

// windows finds the window for a drawing view. It is used on the main thread only.
var windows = map[objc.ID]*Window{}

// Window is an NSWindow whose content is drawn by a scene renderer.
type Window struct {
	platform *Platform
	handler  platform.WindowHandler
	renderer platform.SceneRenderer
	options  platform.WindowOptions

	window objc.ID
	root   objc.ID // content view, which also holds embedded views
	view   objc.ID // topmost child of root: draws, and receives input and window events
	layer  objc.ID // the view's CAMetalLayer
	link   objc.ID // display link, zero without a display

	size       scene.Size
	scale      float32
	cursor     platform.Cursor
	visible    bool
	wantsFrame bool
	resizing   bool
	closing    bool // Close has begun
	closed     bool
	failures   int    // consecutive errors from Draw
	retrying   bool   // a delayed frame is scheduled
	draws      uint64 // calls to Draw

	natives     map[uint64]*nativeView
	focused     uint64 // the native view that has the keyboard
	mouseNative uint64 // the native view that gets the mouse event being handled
	movingFocus bool   // SetFocusedNativeView is running
	focusDepth  int    // a text field moves the focus again, to its editor

	menu *contextMenu // open, or about to open

	newDisplayLink func() objc.ID
	backingScale   func() float32
	interpretKeys  func(event objc.ID)
	discardMarked  func() // the input method forgets its unfinished text
	marking        bool   // the input method holds unfinished text

	inputMethodTakes func(event objc.ID) bool // offers a key to the input method
	nativeKey        objc.ID                  // the key that a native view may pass on
	offered          offer                    // the key that keyEquivalent has seen

	tracePath string // from GOGPUI_TRACE_INPUT
	traceFile *os.File
}

// OpenWindow implements platform.Platform.
func (p *Platform) OpenWindow(o platform.WindowOptions, h platform.WindowHandler) (_ platform.PlatformWindow, err error) {
	var w *Window
	objcrt.Pool(func() {
		if w, err = p.newWindow(o, h); err != nil {
			return
		}
		switch {
		case o.Hidden:
		case o.ShowInactive:
			w.window.Send(objcrt.Sel("orderFrontRegardless"))
		default:
			w.Activate()
		}
	})
	if err != nil {
		return nil, err
	}
	return w, nil
}

// newWindow creates a window without showing it.
func (p *Platform) newWindow(o platform.WindowOptions, h platform.WindowHandler) (*Window, error) {
	o = o.Clean()
	place := o.Place(p.Displays())
	content := objcrt.CGRect{W: float64(place.W), H: float64(place.H)}
	w := &Window{platform: p, handler: h, options: o, natives: map[uint64]*nativeView{}, tracePath: os.Getenv("GOGPUI_TRACE_INPUT")}
	w.backingScale = func() float32 { return float32(objc.Send[float64](w.window, objcrt.Sel("backingScaleFactor"))) }
	w.newDisplayLink = func() objc.ID {
		return w.view.Send(objcrt.Sel("displayLinkWithTarget:selector:"), w.view, objcrt.Sel("gogpuiTick:"))
	}
	w.discardMarked = func() { w.view.Send(objcrt.Sel("inputContext")).Send(objcrt.Sel("discardMarkedText")) }
	w.inputMethodTakes = func(event objc.ID) bool {
		return objc.Send[bool](w.view.Send(objcrt.Sel("inputContext")), objcrt.Sel("handleEvent:"), event)
	}
	w.interpretKeys = func(event objc.ID) {
		events := objcrt.Class("NSArray").Send(objcrt.Sel("arrayWithObject:"), event)
		w.view.Send(objcrt.Sel("interpretKeyEvents:"), events)
	}

	w.makeWindow(place)

	root, drawing := viewClasses()
	w.root = objc.ID(root).Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithFrame:"), content)
	w.view = objc.ID(drawing).Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithFrame:"), content)
	w.layer = objcrt.Class("CAMetalLayer").Send(objcrt.Sel("new"))
	windows[w.view] = w
	w.view.Send(objcrt.Sel("setAutoresizingMask:"), uint(2|16)) // width and height
	w.view.Send(objcrt.Sel("setWantsLayer:"), true)
	w.view.Send(objcrt.Sel("setLayerContentsRedrawPolicy:"), 0) // the renderer alone fills the layer
	if o.Background == platform.WindowBlurred {
		behind := blur(content)
		behind.Send(objcrt.Sel("setWantsLayer:"), true)
		behind.Send(objcrt.Sel("layer")).Send(objcrt.Sel("setZPosition:"), float64(-1e6)) // below native views
		w.root.Send(objcrt.Sel("addSubview:"), behind)
	}
	w.root.Send(objcrt.Sel("addSubview:"), w.view)
	w.window.Send(objcrt.Sel("setContentView:"), w.root)

	renderer, err := p.newRenderer(uintptr(w.layer))
	if err != nil {
		w.Close()
		return nil, err
	}
	w.renderer = renderer
	if o.Background != platform.WindowOpaque {
		w.setOpaque(false)
	}
	if n, ok := renderer.(platform.FailureNotifier); ok {
		n.OnFailure(func() {
			dispatchAsync(mainQueue, uintptr(w.view), failureCallback)
		})
	}
	w.size, w.scale = w.measure()
	if err := w.resizeRenderer(); err != nil {
		w.Close()
		return nil, err
	}

	const enterExit, moved, activeAlways, visibleRect = 1, 2, 0x80, 0x200
	area := objcrt.Class("NSTrackingArea").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithRect:options:owner:userInfo:"),
		objcrt.CGRect{}, uint(enterExit|moved|activeAlways|visibleRect), w.view, objc.ID(0))
	w.view.Send(objcrt.Sel("addTrackingArea:"), area)
	area.Send(objcrt.Sel("release"))
	w.window.Send(objcrt.Sel("makeFirstResponder:"), w.view)
	w.window.Send(objcrt.Sel("setDelegate:"), w.view)
	w.observeDisplayOptions()
	w.acceptFiles()
	w.placeTrafficLights()
	w.makeLink()
	return w, nil
}

func (w *Window) measure() (scene.Size, float32) {
	b := objc.Send[objcrt.CGRect](w.view, objcrt.Sel("bounds"))
	return scene.Size{W: float32(b.W), H: float32(b.H)}, w.backingScale()
}

func (w *Window) resizeRenderer() error {
	px := func(v float32) uint32 { return uint32(math.Round(float64(v * w.scale))) }
	return w.renderer.Resize(px(w.size.W), px(w.size.H), w.scale)
}

// sizeChanged reports a new size or scale to the renderer and the handler.
func (w *Window) sizeChanged() {
	size, scale := w.measure()
	if w.closed || w.renderer == nil || size == w.size && scale == w.scale {
		return
	}
	w.size, w.scale = size, scale
	if err := w.resizeRenderer(); err != nil {
		slog.Error("darwin: cannot resize a window", "error", err)
	}
	w.handler.Resized(size, scale)
	if w.resizing && !w.closed {
		w.wantsFrame = false
		w.handler.Frame()
		return
	}
	w.RequestFrame()
}

func (w *Window) setResizing(on bool) {
	w.resizing = on
	if s, ok := w.renderer.(platform.SurfaceOptions); ok {
		s.SetPresentsWithTransaction(on)
	}
}

func (w *Window) makeLink() {
	if w.link != 0 || w.closed {
		return
	}
	if w.link = w.newDisplayLink(); w.link == 0 {
		return
	}
	w.link.Send(objcrt.Sel("retain"))
	w.link.Send(objcrt.Sel("setPaused:"), true)
	loop := objcrt.Class("NSRunLoop").Send(objcrt.Sel("mainRunLoop"))
	w.link.Send(objcrt.Sel("addToRunLoop:forMode:"), loop, commonModes)
	w.updateLink()
}

func (w *Window) releaseLink() {
	if w.link != 0 {
		w.link.Send(objcrt.Sel("invalidate"))
		w.link.Send(objcrt.Sel("release"))
		w.link = 0
	}
}

// updateLink runs the display link only while there is something to draw.
func (w *Window) updateLink() {
	if w.link != 0 {
		w.link.Send(objcrt.Sel("setPaused:"), !(w.wantsFrame && w.visible))
	}
}

func (w *Window) tick() {
	if w.wantsFrame && w.visible && !w.closed {
		w.wantsFrame = false
		w.handler.Frame()
	}
	w.updateLink()
}

func (w *Window) occlusionChanged(visible bool) {
	w.visible = visible
	if visible {
		w.makeLink()
		w.wantsFrame = true
	}
	w.updateLink()
}

// Size implements platform.PlatformWindow.
func (w *Window) Size() scene.Size { return w.size }

// ScaleFactor implements platform.PlatformWindow.
func (w *Window) ScaleFactor() float32 { return w.scale }

// NativeHandle implements platform.PlatformWindow.
func (w *Window) NativeHandle() uintptr {
	if w.closed {
		return 0
	}
	return uintptr(w.root)
}

// RequestFrame implements platform.PlatformWindow.
func (w *Window) RequestFrame() {
	if !w.closed && !w.wantsFrame {
		w.wantsFrame = true
		w.updateLink()
	}
}

// Draw implements platform.PlatformWindow.
func (w *Window) Draw(s *scene.Scene) error {
	if w.closed {
		return errClosed
	}
	w.draws++
	draw := w.draws
	w.placeNatives(s)
	// Code that ran because a native view lost the keyboard may have closed the
	// window or drawn a newer scene.
	if w.closed {
		return errClosed
	}
	if w.draws != draw {
		return nil
	}
	err := w.renderer.Draw(s)
	if err != nil {
		w.retry()
	} else {
		w.failures = 0
	}
	return err
}

// retry requests a frame after Draw failed: at once, then after 1/8 s, doubling
// up to a second.
func (w *Window) retry() {
	w.failures++
	if w.failures == 1 {
		w.RequestFrame()
	} else if !w.retrying {
		w.retrying = true
		delay := time.Second >> max(5-w.failures, 0)
		dispatchAfter(dispatchTime(0, int64(delay)), mainQueue, uintptr(w.view), retryCallback)
	}
}

// GPUTimes implements platform.FrameTimer.
func (w *Window) GPUTimes(dst []float64) []float64 {
	if t, ok := w.renderer.(platform.FrameTimer); ok && !w.closed {
		return t.GPUTimes(dst)
	}
	return dst
}

// SetCursor implements platform.PlatformWindow.
func (w *Window) SetCursor(c platform.Cursor) {
	if c != w.cursor && !w.closed {
		w.cursor = c
		w.window.Send(objcrt.Sel("invalidateCursorRectsForView:"), w.view)
	}
}

// InvalidateCaret implements platform.PlatformWindow.
func (w *Window) InvalidateCaret() {
	if !w.closed {
		w.syncComposition()
		w.view.Send(objcrt.Sel("inputContext")).Send(objcrt.Sel("invalidateCharacterCoordinates"))
	}
}

// Close implements platform.PlatformWindow.
func (w *Window) Close() {
	if w.closing {
		return
	}
	w.closing = true
	// A native view that loses the keyboard can call back into the application,
	// so the window stays usable until all of them are gone.
	for id := range w.natives {
		w.detach(id)
	}
	w.closed = true
	objcrt.Pool(func() {
		w.cancelMenu()
		w.endSheets()
		w.releaseLink()
		w.ignoreDisplayOptions()
		w.window.Send(objcrt.Sel("setDelegate:"), objc.ID(0))
		w.window.Send(objcrt.Sel("close"))
		if w.renderer != nil {
			w.renderer.Destroy()
		}
		if w.traceFile != nil {
			w.traceFile.Close()
		}
		delete(windows, w.view)
		releaseLater(w.view, w.root, w.layer, w.window)
	})
}

// releaseLater releases objects on the next turn of the run loop, because AppKit
// may be in the middle of a call to them.
func releaseLater(ids ...objc.ID) {
	for _, id := range ids {
		id.Send(objcrt.Sel("performSelectorOnMainThread:withObject:waitUntilDone:"), objcrt.Sel("release"), objc.ID(0), false)
	}
}
