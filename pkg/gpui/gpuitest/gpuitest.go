// Package gpuitest runs views without a display.
package gpuitest

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Test is a window with a root view of type T, at 2 pixels per point.
type Test[T any] struct {
	t        testing.TB
	platform *platform.TestPlatform
	app      *gpui.App
	window   *gpui.Window
	root     gpui.Entity[T]
}

// New opens a window and draws its first frame. Text uses only Inter until
// UseInstalledFonts is called.
func New[T any, V gpui.View[T]](t testing.TB, size scene.Size, build func(*gpui.Window, *gpui.Context[T]) T) *Test[T] {
	t.Helper()
	x := &Test[T]{t: t, platform: platform.NewTestPlatform()}
	x.app = gpui.NewApp(x.platform)
	x.app.UseBundledFonts()
	err := x.app.Run(func(cx *gpui.App) {
		var err error
		x.window, err = cx.OpenWindow[T, V](gpui.WindowOptions{Size: size}, func(w *gpui.Window, cx *gpui.Context[T]) T {
			x.root = cx.Entity()
			return build(w, cx)
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	x.Step()
	return x
}

// App returns the application.
func (x *Test[T]) App() *gpui.App { return x.app }

// Window returns the window under test.
func (x *Test[T]) Window() *gpui.Window { return x.window }

// Platform returns the platform, which injects events.
func (x *Test[T]) Platform() *platform.TestPlatform { return x.platform }

// Root returns the root view.
func (x *Test[T]) Root() *T { return x.root.Read(x.app) }

// UseInstalledFonts draws again with the fonts of this machine, once text has
// asked for one that Inter lacks.
func (x *Test[T]) UseInstalledFonts() {
	x.t.Helper()
	x.app.UseInstalledFonts(x.t.TempDir())
	x.Step()
	for deadline := time.Now().Add(time.Minute); x.window.TextSystem().Searching(); time.Sleep(time.Millisecond) {
		x.Step()
		if time.Now().After(deadline) {
			x.t.Fatal("the search for fonts does not end")
		}
	}
	x.RunUntilParked()
}

// Update changes the root view.
func (x *Test[T]) Update(f func(v *T, cx *gpui.Context[T])) { x.root.Update(x.app, f) }

// Scene returns the scene drawn last.
func (x *Test[T]) Scene() *scene.Scene { return x.platform.LastScene() }

// Step runs dispatched functions, then draws a frame if one was requested.
func (x *Test[T]) Step() { x.platform.Step() }

// RunUntilParked steps until nothing is left to run or draw, and every function
// started with App.Spawn has returned.
func (x *Test[T]) RunUntilParked() {
	x.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for steps := 0; ; {
		spawned := x.app.SpawnCount()
		switch {
		case x.platform.Pending():
			x.Step()
			if steps++; spawned == 0 && steps >= 1000 {
				x.t.Fatal("still busy after 1000 frames")
			}
		case spawned == 0:
			return
		default:
			time.Sleep(50 * time.Microsecond)
		}
		if time.Now().After(deadline) {
			x.t.Fatalf("%d functions started with Spawn are still running", spawned)
		}
	}
}

// Advance moves time forward and runs what became due.
func (x *Test[T]) Advance(d time.Duration) {
	x.platform.Advance(d)
	x.Step()
}

// Resize changes the window's size and scale, and draws.
func (x *Test[T]) Resize(size scene.Size, scale float32) {
	x.platform.Resize(size, scale)
	x.Step()
}

func parse(name string) gpui.ElementID {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		if n, err := strconv.Atoi(name[i+1:]); err == nil {
			return gpui.ElementID{Name: name[:i], Index: n}
		}
	}
	return gpui.ElementID{Name: name}
}

// Bounds returns where an element is. The path names its ID and any of its
// ancestors' IDs, outermost first; "row/3" is the ID with name "row" and index 3.
func (x *Test[T]) Bounds(path ...string) scene.Bounds {
	x.t.Helper()
	ids := make([]gpui.ElementID, len(path))
	for i, p := range path {
		ids[i] = parse(p)
	}
	b, err := x.window.FindElement(ids...)
	if err != nil {
		x.t.Fatal(err)
	}
	return b
}

func (x *Test[T]) center(path []string) scene.Point {
	x.t.Helper()
	b := x.Bounds(path...)
	return scene.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

// Click presses and releases the left button at an element's center, and draws.
func (x *Test[T]) Click(path ...string) {
	x.t.Helper()
	p := x.center(path)
	x.Move(p)
	x.Down(p)
	x.Up(p)
}

// Hover moves the mouse to an element's center, and draws.
func (x *Test[T]) Hover(path ...string) {
	x.t.Helper()
	x.Move(x.center(path))
}

// ChooseMenuItem chooses an item of the open context menu.
func (x *Test[T]) ChooseMenuItem(label string) {
	x.t.Helper()
	items, _ := x.platform.ContextMenu()
	i := slices.IndexFunc(items, func(m platform.MenuItem) bool { return m.Label == label && !m.Disabled })
	if i < 0 {
		x.t.Fatalf("gpuitest: no enabled item %q in the context menu %v", label, items)
	}
	x.platform.CloseContextMenu(i)
	x.RunUntilParked()
}

// Send delivers an event, draws if needed, and reports whether it was handled.
func (x *Test[T]) Send(e platform.Event) (handled bool) {
	handled = x.platform.Send(e)
	x.Step()
	return handled
}

// Move moves the mouse, and draws if needed.
func (x *Test[T]) Move(p scene.Point) {
	x.Send(platform.MouseEvent{Kind: platform.MouseMove, Position: p})
}

// Down presses the left button, and draws if needed.
func (x *Test[T]) Down(p scene.Point) {
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: p, ClickCount: 1})
}

// Drag moves the mouse with the left button down, and draws if needed.
func (x *Test[T]) Drag(p scene.Point) {
	x.Send(platform.MouseEvent{Kind: platform.MouseDrag, Position: p})
}

// Up releases the left button, and draws if needed.
func (x *Test[T]) Up(p scene.Point) {
	x.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: p, ClickCount: 1})
}

// Scroll turns the wheel at p, and draws if needed.
func (x *Test[T]) Scroll(p, delta scene.Point) {
	x.Send(platform.ScrollEvent{Position: p, Delta: delta, Precise: true})
}

// Key presses and releases a key such as "a", "enter", or "cmd-shift-p". It
// reports whether the press was handled.
func (x *Test[T]) Key(key string) (handled bool) {
	x.t.Helper()
	e, err := gpui.ParseKey(key)
	if err != nil {
		x.t.Fatal(err)
	}
	e.Down = true
	handled = x.Send(e)
	e.Down = false
	x.Send(e)
	return handled
}

// Edit sends an editing command to the focused text field, as the system does for
// keys such as the arrows. It reports whether the field handled it.
func (x *Test[T]) Edit(c gpui.EditCommand) (handled bool) {
	return x.Send(platform.EditEvent{Command: c})
}

var keyNames = map[rune]string{' ': "space", '\n': "enter", '\t': "tab"}

// Type enters text the way a keyboard does: a key that nothing handles goes to
// the focused text field.
func (x *Test[T]) Type(s string) {
	x.t.Helper()
	for _, r := range s {
		e := platform.KeyEvent{Key: string(unicode.ToLower(r)), Down: true}
		if e.Key != string(r) {
			e.Modifiers = platform.ModShift
		}
		if name, ok := keyNames[r]; ok {
			e.Key = name
		}
		if x.Send(e) {
			continue
		}
		if in := x.platform.InputHandler(); in != nil {
			in.Replace(nil, string(r))
			x.Step()
		}
	}
}
