//go:build darwin

// Package darwin implements platform.Platform with AppKit.
package darwin

import (
	"errors"
	"runtime"
	"sync/atomic"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
)

var (
	mainQueue       uintptr
	dispatchAsync   func(queue, context, work uintptr)
	wakeCallback    uintptr
	dispatchAfter   func(when uint64, queue, context, work uintptr)
	dispatchTime    func(when uint64, nanoseconds int64) uint64
	failureCallback uintptr // a frame failed after Draw returned
	retryCallback   uintptr // the delay after a failed Draw is over
	woken           atomic.Bool
	running         *Platform // main thread only

	// commonModes is recognized by identity: a string with the same text names a
	// different mode, in which display links never fire.
	commonModes objc.ID
)

func init() {
	// AppKit works only on the main thread, where init functions run.
	runtime.LockOSThread()
	objcrt.Load("AppKit", "QuartzCore", "UniformTypeIdentifiers")
	commonModes = objcrt.Constant("NSRunLoopCommonModes")
	var err error
	if mainQueue, err = purego.Dlsym(purego.RTLD_DEFAULT, "_dispatch_main_q"); err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&dispatchAsync, purego.RTLD_DEFAULT, "dispatch_async_f")
	purego.RegisterLibFunc(&dispatchAfter, purego.RTLD_DEFAULT, "dispatch_after_f")
	purego.RegisterLibFunc(&dispatchTime, purego.RTLD_DEFAULT, "dispatch_time")
	wakeCallback = purego.NewCallback(func(uintptr) {
		woken.Store(false)
		if running != nil && running.onWake != nil {
			objcrt.Pool(running.onWake)
		}
	})
	// Both receive a window's view.
	failureCallback = purego.NewCallback(func(view uintptr) {
		if w := windows[objc.ID(view)]; w != nil && w.failures == 0 {
			objcrt.Pool(w.RequestFrame)
		}
	})
	retryCallback = purego.NewCallback(func(view uintptr) {
		if w := windows[objc.ID(view)]; w != nil {
			w.retrying = false
			objcrt.Pool(w.RequestFrame)
		}
	})
}

// Platform is the macOS platform.
type Platform struct {
	newRenderer     platform.RendererFactory
	app             objc.ID
	pasteboard      objc.ID
	onReady, onWake func()
	quitting        bool
	reopen          func()
	menus           bool // SetMenus was called
}

// New returns the macOS platform. The factory receives each window's CAMetalLayer.
func New(f platform.RendererFactory) platform.Platform { return newPlatform(f) }

func newPlatform(f platform.RendererFactory) *Platform {
	p := &Platform{newRenderer: f}
	objcrt.Pool(func() {
		p.app = objcrt.Class("NSApplication").Send(objcrt.Sel("sharedApplication"))
		p.pasteboard = objcrt.Class("NSPasteboard").Send(objcrt.Sel("generalPasteboard"))
	})
	return p
}

// Run implements platform.Platform.
func (p *Platform) Run(onReady, onWake func()) error {
	if !objc.Send[bool](objcrt.Class("NSThread"), objcrt.Sel("isMainThread")) {
		return errors.New("darwin: Run must be called from the main goroutine")
	}
	if running != nil {
		return errors.New("darwin: the application is already running")
	}
	running, p.onReady, p.onWake, p.quitting = p, onReady, onWake, false
	defer func() { running = nil }()
	objcrt.Pool(func() {
		p.app.Send(objcrt.Sel("setActivationPolicy:"), 0) // a regular app with a Dock icon
		delegate := objc.ID(appDelegate()).Send(objcrt.Sel("new"))
		p.app.Send(objcrt.Sel("setDelegate:"), delegate)
		if !p.menus {
			quit := platform.Menu{Entries: []platform.MenuEntry{{System: platform.HideAppItem}, {System: platform.QuitItem}}}
			p.SetMenus([]platform.Menu{quit}, nil)
		}
	})
	p.app.Send(objcrt.Sel("run"))
	return nil
}

// Quit implements platform.Platform.
func (p *Platform) Quit() {
	p.quitting = true
	for _, w := range windows {
		if w.menu != nil && w.menu.open {
			cancelTracking(w.menu.id)
		}
	}
	p.stop()
}

func (p *Platform) stop() {
	p.app.Send(objcrt.Sel("stop:"), objc.ID(0))
	// The run loop notices the stop after its next event.
	event := objcrt.Class("NSEvent").Send(objcrt.Sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		uint(15), objcrt.CGPoint{}, uint(0), float64(0), 0, objc.ID(0), int16(0), 0, 0)
	p.app.Send(objcrt.Sel("postEvent:atStart:"), event, true)
}

// WakeUp implements platform.Platform.
func (p *Platform) WakeUp() {
	if woken.CompareAndSwap(false, true) {
		dispatchAsync(mainQueue, 0, wakeCallback)
	}
}

// systemQuit reports whether an Apple event asks the app to quit because the
// user logs out, restarts, or shuts down.
func systemQuit(event objc.ID) bool {
	return event != 0 && event.Send(objcrt.Sel("attributeDescriptorForKeyword:"), fourCC("why?")) != 0
}

func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

var delegateClass objc.Class

func appDelegate() objc.Class {
	if delegateClass != 0 {
		return delegateClass
	}
	c, err := objc.RegisterClass("GoGPUIAppDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("applicationDidFinishLaunching:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
			if running != nil && running.onReady != nil {
				objcrt.Pool(running.onReady)
			}
		}},
		// AppKit restores a minimized window by itself.
		{Cmd: objcrt.Sel("applicationShouldHandleReopen:hasVisibleWindows:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, _ bool) bool {
			if running != nil && running.reopen != nil && len(windows) == 0 {
				objcrt.Pool(running.reopen)
			}
			return true
		}},
		// Quitting ends Run, so that the program can clean up and exit by itself. A
		// logout or shutdown would be canceled by that answer, so it ends the process.
		{Cmd: objcrt.Sel("applicationShouldTerminate:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) uint {
			const cancel, now = 0, 1
			manager := objcrt.Class("NSAppleEventManager").Send(objcrt.Sel("sharedAppleEventManager"))
			if systemQuit(manager.Send(objcrt.Sel("currentAppleEvent"))) {
				return now
			}
			if running != nil {
				running.Quit()
			}
			return cancel
		}},
	})
	if err != nil {
		panic(err)
	}
	delegateClass = c
	return c
}
