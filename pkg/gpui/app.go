// Package gpui is a GPU-accelerated UI framework for Go, modeled on Zed's GPUI.
//
// Views rebuild their element tree on every frame. Everything except
// [App.Dispatch] runs on the UI thread.
package gpui

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/text"
)

// App is a running application. Its methods must be called on the UI thread,
// except for Dispatch.
type App struct {
	propagate      bool // the event being handled goes on to further elements
	platform       platform.Platform
	clock          platform.Clock
	text           *text.System
	windows        []*Window
	drawing        *Window // the window that is building a frame
	lastEntity     EntityID
	entities       int // that are not freed
	globals        map[reflect.Type]*global
	effects        []effect
	lastEffect     uint64 // number of the newest effect or subscription
	chain          int    // see effect.chain, of the one that runs now
	updating       int    // the number of nested calls of update
	flushing       bool
	spawned        atomic.Int64
	lastFocus      uint64
	bindings       []KeyBinding
	defaultKeys    []KeyBinding // of components, by lowest rank
	keyOwners      map[string]bool
	lastFrame      uint64 // number of the newest frame of any window
	onWindowClosed []*closedFunc
	goroutine      uint64
	fontsChosen    bool
	assets         assets
	appearance     appearance
	pictures       pictures
	menus          []Menu
	passedOn       []Action // of the key being handled, which no handler kept
	menuActions    []Action // by the ID of their entry, from 1
	menusLate      bool     // the menus will be shown again
	actions        []*appAction

	mu    sync.Mutex
	queue []func(*App)
	freed []*entityRecord
	quit  bool
	ran   bool // Run has returned
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func (systemClock) AfterFunc(d time.Duration, f func()) func() {
	t := time.AfterFunc(d, f)
	return func() { t.Stop() }
}

// NewApp returns an application for a platform. Call it on the main goroutine.
func NewApp(p platform.Platform) *App {
	a := &App{platform: p, clock: systemClock{}, text: text.NewSystem(), goroutine: goroutineID()}
	if c, ok := p.(platform.Clock); ok {
		a.clock = c
	}
	return a
}

// Run calls onReady once the application has started, and blocks until Quit.
func (a *App) Run(onReady func(cx *App)) error {
	a.check()
	if !a.fontsChosen {
		dir, err := os.UserCacheDir()
		if err == nil {
			dir = filepath.Join(dir, "gogpui")
		}
		a.UseInstalledFonts(dir)
	}
	if a.menus == nil {
		a.SetMenus(AppMenu(), EditMenu(), WindowMenu())
	}
	err := a.platform.Run(func() { onReady(a) }, a.drain)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ran, a.quit = true, a.quit || err != nil
	a.dropIfEnded()
	return err
}

// dropIfEnded forgets what waits for the UI thread once nothing will run it.
func (a *App) dropIfEnded() (ended bool) {
	if a.quit && a.ran {
		a.queue, a.freed = nil, nil
		return true
	}
	return false
}

// UseInstalledFonts lets text use the fonts of the operating system for families
// and for characters that Inter lacks. The index of the fonts is kept in dir. Run
// calls it with a folder in the user's cache unless the app has chosen before.
func (a *App) UseInstalledFonts(dir string) {
	a.check()
	a.fontsChosen = true
	a.text.UseInstalledFonts(dir, func() { a.Dispatch(refreshAll) })
	refreshAll(a)
}

// UseBundledFonts limits text to Inter, which makes it look the same on every
// machine.
func (a *App) UseBundledFonts() {
	a.check()
	a.fontsChosen = true
	a.text.UseBundledFonts()
	refreshAll(a)
}

func refreshAll(a *App) {
	for _, w := range a.windows {
		w.Refresh()
	}
}

// Quit ends Run.
func (a *App) Quit() {
	a.check()
	a.mu.Lock()
	a.quit = true
	a.dropIfEnded()
	a.mu.Unlock()
	a.platform.Quit()
}

// Dispatch runs f on the UI thread soon. It is safe to call from any goroutine.
// Once the application has ended, it does nothing.
func (a *App) Dispatch(f func(cx *App)) {
	a.mu.Lock()
	a.queue = append(a.queue, f)
	ended := a.dropIfEnded()
	a.mu.Unlock()
	if !ended {
		a.platform.WakeUp()
	}
}

// Spawn runs f in a new goroutine, which gpuitest waits for. f passes its results
// to Dispatch.
func (a *App) Spawn(f func()) {
	a.check()
	a.spawned.Add(1)
	go func() {
		defer a.spawned.Add(-1)
		f()
	}()
}

// SpawnCount returns how many functions started with Spawn have not returned.
func (a *App) SpawnCount() int { return int(a.spawned.Load()) }

func (a *App) drain() {
	a.mu.Lock()
	queue, freed := a.queue, a.freed
	a.queue, a.freed = nil, nil
	a.mu.Unlock()
	for _, r := range freed {
		a.release(r)
	}
	for _, f := range queue {
		f(a)
	}
}

// Windows returns the open windows.
func (a *App) Windows() []*Window { a.check(); return slices.Clone(a.windows) }

// closedFunc is a function given to OnWindowClosed.
type closedFunc struct{ call func(*App) } // nil once it has ended

// OnWindowClosed calls f after any window has closed. The function and what it uses stay
// in memory until Cancel is called on the result. Call it once, such as in the function
// given to Run.
func (a *App) OnWindowClosed(f func(cx *App)) *Subscription {
	a.check()
	c := &closedFunc{f}
	a.onWindowClosed = append(a.onWindowClosed, c)
	return &Subscription{app: weak.Make(a), remove: func(a *App) {
		c.call = nil
		a.onWindowClosed = slices.DeleteFunc(a.onWindowClosed, func(o *closedFunc) bool { return o == c })
	}}
}

// Appearance returns the user's display settings.
func (a *App) Appearance() platform.PlatformAppearance {
	a.check()
	if !a.appearance.known {
		// Without a window, nothing reports a change.
		a.appearance = appearance{len(a.windows) > 0, a.platform.Appearance()}
	}
	return a.appearance.PlatformAppearance
}

// appearance remembers the user's display settings while a window reports changes.
type appearance struct {
	known bool
	platform.PlatformAppearance
}

// ReadClipboard returns the text on the clipboard.
func (a *App) ReadClipboard() string { a.check(); return a.platform.ReadClipboard() }

// WriteClipboard replaces the text on the clipboard.
func (a *App) WriteClipboard(s string) { a.check(); a.platform.WriteClipboard(s) }

// Now returns the time of the application's clock, which tests control.
func (a *App) Now() time.Time { a.check(); return a.clock.Now() }

// ShowCharacterPalette opens the system's window for choosing emoji and symbols.
func (a *App) ShowCharacterPalette() {
	a.check()
	if p, ok := a.platform.(platform.CharacterPalette); ok {
		p.ShowCharacterPalette()
	}
}

// check panics in debug builds when it does not run on the UI thread.
func (a *App) check() {
	if Debug && goroutineID() != a.goroutine {
		panic("gpui: called from another goroutine; use App.Dispatch")
	}
}
