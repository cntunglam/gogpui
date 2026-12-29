package platform

import (
	"slices"
	"sync/atomic"
	"time"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// TestPlatform is a Platform without a display. Its Run returns as soon as
// onReady has run; the test then moves time forward with Step.
type TestPlatform struct {
	onWake         func()
	woken          atomic.Bool
	windows        []*testWindow
	clipboard      string
	last           *scene.Scene
	renderer       func(*scene.Scene) error
	now            time.Time
	timers         []*testTimer
	quits          int
	palettes       int
	appearance     PlatformAppearance
	clipboardReads int
	displays       []Display
	appCalls       []string
	reopen         func()
	shell          testShell
}

type testTimer struct {
	at time.Time
	f  func()
}

// NewTestPlatform returns a TestPlatform with no windows.
func NewTestPlatform() *TestPlatform {
	screen := Display{ID: 1, Name: "Test", Bounds: scene.Bounds{W: 1440, H: 900}, Visible: scene.Bounds{Y: 25, W: 1440, H: 875}, Scale: 2}
	return &TestPlatform{now: time.Unix(0, 0), displays: []Display{screen}}
}

func (p *TestPlatform) Run(onReady, onWake func()) error {
	p.onWake = onWake
	if onReady != nil {
		onReady()
	}
	return nil
}

func (p *TestPlatform) Quit()                          { p.quits++ }
func (p *TestPlatform) WakeUp()                        { p.woken.Store(true) }
func (p *TestPlatform) Appearance() PlatformAppearance { return p.appearance }
func (p *TestPlatform) ReadClipboard() string          { p.clipboardReads++; return p.clipboard }
func (p *TestPlatform) WriteClipboard(s string)        { p.clipboard = s }

func (p *TestPlatform) OpenWindow(o WindowOptions, h WindowHandler) (PlatformWindow, error) {
	b := o.Place(p.displays)
	w := &testWindow{platform: p, handler: h, options: o, bounds: b, size: scene.Size{W: b.W, H: b.H}, scale: 2}
	for _, d := range p.displays {
		if part := b.Intersect(d.Bounds); part.W > 0 && part.H > 0 {
			w.scale = d.Scale
			break
		}
	}
	p.windows = append(p.windows, w)
	return w, nil
}

// Step delivers pending wakes, then draws one frame in every window that
// requested one.
func (p *TestPlatform) Step() {
	if p.woken.Swap(false) && p.onWake != nil {
		p.onWake()
	}
	for _, w := range slices.Clone(p.windows) {
		if w.wantsFrame && !w.closed {
			w.wantsFrame = false
			w.handler.Frame()
		}
	}
}

// Pending reports whether the next Step has something to do.
func (p *TestPlatform) Pending() bool {
	return p.woken.Load() || slices.ContainsFunc(p.windows, func(w *testWindow) bool { return w.wantsFrame })
}

// Now implements Clock. Time passes only in Advance.
func (p *TestPlatform) Now() time.Time { return p.now }

// AfterFunc implements Clock. Call it on the goroutine that runs the test.
func (p *TestPlatform) AfterFunc(d time.Duration, f func()) (stop func()) {
	t := &testTimer{p.now.Add(d), f}
	p.timers = append(p.timers, t)
	return func() {
		p.timers = slices.DeleteFunc(p.timers, func(o *testTimer) bool { return o == t })
	}
}

// Advance moves time forward and calls the timers that expire on the way, the
// earliest first.
func (p *TestPlatform) Advance(d time.Duration) {
	end := p.now.Add(d)
	for {
		next := -1
		for i, t := range p.timers {
			if !t.at.After(end) && (next < 0 || t.at.Before(p.timers[next].at)) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		t := p.timers[next]
		p.timers = slices.Delete(p.timers, next, next+1)
		if t.at.After(p.now) {
			p.now = t.at
		}
		t.f()
	}
	p.now = end
}

// Timers returns the number of timers that have not expired.
func (p *TestPlatform) Timers() int { return len(p.timers) }

// ShowCharacterPalette implements CharacterPalette.
func (p *TestPlatform) ShowCharacterPalette() { p.palettes++ }

// ContextMenu returns the open menu of the newest window and its place. Without a
// menu there are no items.
func (p *TestPlatform) ContextMenu() ([]MenuItem, scene.Point) {
	if w := p.newest(); w != nil && w.menu != nil {
		return w.menu.items, w.menu.at
	}
	return nil, scene.Point{}
}

// CloseContextMenu closes the newest window's menu as if the user chose the item
// with an index, or none if it is -1.
func (p *TestPlatform) CloseContextMenu(chosen int) {
	if w := p.newest(); w != nil && w.menu != nil {
		m := w.menu
		w.menu = nil
		m.closed(chosen)
	}
}

// CharacterPalettes returns how often ShowCharacterPalette was called.
func (p *TestPlatform) CharacterPalettes() int { return p.palettes }

// ClipboardReads returns how often the clipboard was read.
func (p *TestPlatform) ClipboardReads() int { return p.clipboardReads }

// SetAppearance changes the display settings and tells the newest window.
func (p *TestPlatform) SetAppearance(a PlatformAppearance) {
	p.appearance = a
	p.Send(AppearanceChanged{a})
}

// SetDisplays replaces the displays. The first one has the menu bar.
func (p *TestPlatform) SetDisplays(d ...Display) { p.displays = d }

// Displays implements Desktop.
func (p *TestPlatform) Displays() []Display { return slices.Clone(p.displays) }

// HideApp implements Desktop.
func (p *TestPlatform) HideApp() { p.appCalls = append(p.appCalls, "hide") }

// ActivateApp implements Desktop.
func (p *TestPlatform) ActivateApp() { p.appCalls = append(p.appCalls, "activate") }

// OnReopen implements Desktop.
func (p *TestPlatform) OnReopen(f func()) { p.reopen = f }

// Reopen acts as if the user opened the running application again.
func (p *TestPlatform) Reopen() {
	if p.reopen != nil && len(p.windows) == 0 {
		p.reopen()
	}
}

// AppCalls returns "hide" and "activate" for each call of HideApp and ActivateApp.
func (p *TestPlatform) AppCalls() []string { return p.appCalls }

// Front makes a window the newest one, which the methods for tests act on.
func (p *TestPlatform) Front(w PlatformWindow) {
	if i := slices.IndexFunc(p.windows, func(o *testWindow) bool { return o == w }); i >= 0 {
		p.windows = append(slices.Delete(p.windows, i, i+1), w.(*testWindow))
	}
}

// Options returns the options of the newest window.
func (p *TestPlatform) Options() WindowOptions {
	if w := p.newest(); w != nil {
		return w.options
	}
	return WindowOptions{}
}

// WindowCalls returns what was asked of the newest window: "minimize", "zoom",
// "fullscreen", "activate", "move", "double-click", and "title " with a title.
func (p *TestPlatform) WindowCalls() []string {
	if w := p.newest(); w != nil {
		return w.calls
	}
	return nil
}

// Quits returns how often Quit was called.
func (p *TestPlatform) Quits() int { return p.quits }

// CaretMoves returns how often the newest window reported a moved caret.
func (p *TestPlatform) CaretMoves() int {
	if w := p.newest(); w != nil {
		return w.caretMoves
	}
	return 0
}

// Cursor returns the newest window's mouse pointer.
func (p *TestPlatform) Cursor() Cursor {
	if w := p.newest(); w != nil {
		return w.cursor
	}
	return CursorArrow
}

// RequestClose acts as if the user closed the newest window.
func (p *TestPlatform) RequestClose() {
	if w := p.newest(); w != nil && w.handler.CloseRequested() {
		w.Close()
	}
}

// InputHandler returns the newest window's focused text field.
func (p *TestPlatform) InputHandler() PlatformInputHandler {
	if w := p.newest(); w != nil {
		return w.handler.InputHandler()
	}
	return nil
}

// Send delivers an event to the newest window, and a key that it does not use to the
// menu bar. It reports whether the event was handled.
func (p *TestPlatform) Send(e Event) bool {
	if w := p.newest(); w != nil && (w.nativeEvent(e) || w.handler.HandleEvent(e)) {
		return true
	}
	key, ok := e.(KeyEvent)
	return ok && p.menuKey(key)
}

// Resize changes the newest window's size in points and its scale.
func (p *TestPlatform) Resize(size scene.Size, scale float32) {
	if w := p.newest(); w != nil {
		w.size, w.scale, w.wantsFrame = size, scale, true
		w.handler.Resized(size, scale)
	}
}

// SetRenderer calls draw with every scene, such as the Draw method of an offscreen
// renderer.
func (p *TestPlatform) SetRenderer(draw func(*scene.Scene) error) { p.renderer = draw }

// SceneOf returns the scene that a window has drawn, or nil.
func (p *TestPlatform) SceneOf(w PlatformWindow) *scene.Scene { return w.(*testWindow).last }

// LastScene returns the scene drawn most recently in any window, or nil. Its
// contents change when the window reuses it for its next frame.
func (p *TestPlatform) LastScene() *scene.Scene { return p.last }

func (p *TestPlatform) newest() *testWindow {
	if len(p.windows) == 0 {
		return nil
	}
	return p.windows[len(p.windows)-1]
}

type testWindow struct {
	platform   *TestPlatform
	handler    WindowHandler
	options    WindowOptions
	bounds     scene.Bounds
	size       scene.Size
	scale      float32
	last       *scene.Scene
	calls      []string
	fullscreen bool
	wantsFrame bool
	cursor     Cursor
	caretMoves int
	menu       *testMenu
	natives    testNatives
	closed     bool
}

func (w *testWindow) Size() scene.Size     { return w.size }
func (w *testWindow) ScaleFactor() float32 { return w.scale }
func (w *testWindow) RequestFrame()        { w.wantsFrame = true }

func (w *testWindow) Draw(sc *scene.Scene) error {
	w.platform.last, w.last = sc, sc
	if w.platform.renderer != nil {
		return w.platform.renderer(sc)
	}
	sc.Drawn = true
	return nil
}

func (w *testWindow) SetCursor(c Cursor)    { w.cursor = c }
func (w *testWindow) NativeHandle() uintptr { return 0 }
func (w *testWindow) InvalidateCaret()      { w.caretMoves++ }

func (w *testWindow) call(name string) { w.calls = append(w.calls, name) }

func (w *testWindow) SetTitle(s string)    { w.call("title " + s) }
func (w *testWindow) Bounds() scene.Bounds { return w.bounds }
func (w *testWindow) Minimize()            { w.call("minimize") }
func (w *testWindow) Zoom()                { w.call("zoom") }
func (w *testWindow) Fullscreen() bool     { return w.fullscreen }
func (w *testWindow) Activate()            { w.call("activate") }
func (w *testWindow) DoubleClickTitlebar() { w.call("double-click") }

func (w *testWindow) ToggleFullscreen() {
	w.call("fullscreen")
	w.fullscreen = !w.fullscreen
}

func (w *testWindow) StartMove() bool {
	if w.options.NotMovable {
		return false
	}
	w.call("move")
	return true
}

// ShowContextMenu implements ContextMenus.
func (w *testWindow) ShowContextMenu(items []MenuItem, at scene.Point, closed func(int)) bool {
	if w.menu != nil {
		return false
	}
	w.menu = &testMenu{items, at, closed}
	return true
}

type testMenu struct {
	items  []MenuItem
	at     scene.Point
	closed func(int)
}

func (w *testWindow) Close() {
	w.closed = true
	w.platform.closePanels(w)
	w.platform.windows = slices.DeleteFunc(w.platform.windows, func(o *testWindow) bool { return o == w })
}
