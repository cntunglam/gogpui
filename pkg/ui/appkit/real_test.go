//go:build darwin

package appkit

import (
	"fmt"
	"math"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/platform/darwin"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

// drawnQuads are those of the last scene.
var drawnQuads []scene.Quad

// noRenderer accepts scenes without drawing them.
type noRenderer struct{}

func (noRenderer) Resize(uint32, uint32, float32) error { return nil }
func (noRenderer) Draw(s *scene.Scene) error            { drawnQuads = slices.Clone(s.Quads); return nil }
func (noRenderer) Destroy()                             {}

// hiddenPlatform is the platform of macOS with windows that never appear, and
// without the event loop.
type hiddenPlatform struct {
	platform.Platform
	handler platform.WindowHandler
	window  platform.PlatformWindow
	wake    func()
}

func (p *hiddenPlatform) Run(ready, wake func()) error { p.wake = wake; ready(); return nil }
func (p *hiddenPlatform) WakeUp()                      {}

func (p *hiddenPlatform) OpenWindow(o platform.WindowOptions, h platform.WindowHandler) (platform.PlatformWindow, error) {
	p.handler, o.Hidden = h, true
	w, err := p.Platform.OpenWindow(o, h)
	p.window = w
	return w, err
}

// realWindow is a window of AppKit that shows elements and controls.
type realWindow struct {
	t      *testing.T
	p      *hiddenPlatform
	app    *gpui.App
	w      *gpui.Window
	root   gpui.Entity[page]
	window objc.ID
	repeat bool // the next keys are held down
}

var keyWindows bool

func runReal(t *testing.T, f func(x *realWindow)) {
	t.Helper()
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			p := &hiddenPlatform{Platform: darwin.New(func(uintptr) (platform.SceneRenderer, error) { return noRenderer{}, nil })}
			x := &realWindow{t: t, p: p, app: gpui.NewApp(p)}
			x.app.UseBundledFonts()
			err := x.app.Run(func(cx *gpui.App) {
				var err error
				x.w, err = cx.OpenWindow(gpui.WindowOptions{Size: scene.Size{W: 800, H: 500}}, func(_ *gpui.Window, cx *gpui.Context[page]) page {
					x.root = cx.Entity()
					return page{}
				})
				if err != nil {
					onMain{t}.Fatal(err)
				}
			})
			if err != nil {
				onMain{t}.Fatal(err)
			}
			x.window = objc.ID(x.w.NativeHandle()).Send(objcrt.Sel("window"))
			if !keyWindows { // text fields want a window that has the keyboard
				keyWindows = true
				objc.Send[objc.Class](x.window, objcrt.Sel("class")).AddMethod(objcrt.Sel("isKeyWindow"),
					objc.NewIMP(func(objc.ID, objc.SEL) bool { return true }), "B@:")
			}
			// Text fields take keys only in a window that is on the screen. Nobody sees this one.
			x.window.Send(objcrt.Sel("setAlphaValue:"), float64(0))
			x.window.Send(objcrt.Sel("setIgnoresMouseEvents:"), true)
			x.window.Send(objcrt.Sel("orderBack:"), objc.ID(0))
			turnRunLoop()
			f(x)
			x.w.Close()
		})
		turnRunLoop()
	})
}

// runScales calls f for a common and for a Retina display.
func runScales(t *testing.T, f func(x *realWindow)) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			runReal(t, func(x *realWindow) {
				// The window asks AppKit through a field that other packages cannot reach.
				window := reflect.ValueOf(x.p.window).Elem()
				*(*func() float32)(window.FieldByName("backingScale").Addr().UnsafePointer()) = func() float32 { return scale }
				objc.ID(window.FieldByName("view").Uint()).Send(objcrt.Sel("viewDidChangeBackingProperties"))
				if x.w.ScaleFactor() != scale {
					onMain{t}.Fatal("the window has the scale", x.w.ScaleFactor())
				}
				f(x)
			})
		})
	}
}

// drawnRing returns the width of a ring in whole pixels.
func drawnRing(scale float32) float32 { return float32(math.Floor(ringWidth * float64(scale))) }

func (x *realWindow) frame() {
	x.p.wake()
	x.p.handler.Frame()
	x.p.wake()
}

func (x *realWindow) show(f ...func() gpui.Element) {
	x.root.Update(x.app, func(p *page, cx *gpui.Context[page]) { p.show = f; cx.Notify() })
	x.frame()
}

func (x *realWindow) focus(h gpui.FocusHandle) { h.Focus(x.w); x.frame() }

func (x *realWindow) first() objc.ID { return x.window.Send(objcrt.Sel("firstResponder")) }

// view returns the view that shows the elements.
func (x *realWindow) view() objc.ID {
	return objc.ID(x.w.NativeHandle()).Send(objcrt.Sel("subviews")).Send(objcrt.Sel("lastObject"))
}

func (x *realWindow) content() bool {
	return objcrt.GoString(x.first().Send(objcrt.Sel("className"))) == "GoGPUIView"
}

var lastKey float64

// key sends a key as the application does.
func (x *realWindow) key(code uint16, modifiers uint, chars string) {
	for _, kind := range []uint{10, 11} { // down and up
		lastKey++
		args := []any{kind, objcrt.CGPoint{}, modifiers, lastKey, objc.Send[int](x.window, objcrt.Sel("windowNumber")), objc.ID(0), objcrt.NSString(chars), objcrt.NSString(chars)}
		if runtime.GOARCH == "arm64" { // where the last two arguments share a word on the stack
			word := uint(code) << 16
			if x.repeat {
				word |= 1
			}
			args = append(args, word)
		} else {
			args = append(args, x.repeat, code)
		}
		event := objcrt.Class("NSEvent").Send(objcrt.Sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), args...)
		if kind == 10 && modifiers != 0 && objc.Send[bool](x.window, objcrt.Sel("performKeyEquivalent:"), event) {
			continue
		}
		x.window.Send(objcrt.Sel("sendEvent:"), event)
	}
	x.frame()
}

const (
	ctrl     uint = 1 << 18
	option   uint = 1 << 19
	command  uint = 1 << 20
	keyA          = 0
	keyK          = 40
	keyTab        = 48
	keyF6         = 97
	keyEnter      = 36
)

func compose(text objc.ID, s string) {
	text.Send(objcrt.Sel("setMarkedText:selectedRange:replacementRange:"), objcrt.NSString(s), objcrt.NSRange{Location: uint(len([]rune(s)))}, objcrt.NSRange{Location: objcrt.NSNotFound})
}

type jump struct{ To string }

func TestToolbarFieldTakesTheKeyboard(t *testing.T) {
	runReal(t, func(x *realWindow) {
		var got log
		input := ui.NewTextInput(x.app)
		handle := input.Read(x.app).FocusHandle()
		search := ToolbarSearch("Find", nil, func(s string, w *gpui.Window, _ *gpui.App) { got.add("go %s", s); handle.Focus(w) })
		bar := NewToolbar([]*ToolbarItem{search}, x.w, x.app)
		defer bar.Read(x.app).Close()
		x.app.BindKeys(gpui.Bind("cmd-k", jump{"cmd-k"}, ""), gpui.Bind("alt-cmd-k", jump{"alt-cmd-k"}, ""), gpui.Bind("ctrl-cmd-k", jump{"ctrl-cmd-k"}, ""), gpui.Bind("f6", jump{"f6"}, ""))
		x.app.OnAction(func(j jump, _ *gpui.App) { got.add("%s", j.To) })
		x.show(func() gpui.Element { return gpui.ViewOf(input) })
		search.Disabled(true).Focus()
		if x.focus(handle); !x.content() {
			t.Error("a disabled item takes the keyboard")
		}
		search.Disabled(false)
		compose(x.first(), "đươ")

		search.Focus()
		x.frame()
		if handle.IsFocused(x.w) || x.content() {
			t.Error("the text input keeps the focus")
		}
		if s := input.Read(x.app).Value(); s != "đươ" {
			t.Errorf("the unfinished word became %q", s)
		}
		if !objc.Send[bool](x.view(), objcrt.Sel("acceptsFirstResponder")) {
			t.Error("a click on the content leaves the keyboard in the toolbar")
		}
		x.key(keyA, 0, "a")
		for _, m := range []uint{command, command | option, command | ctrl} {
			x.key(keyK, m, "k")
		}
		x.key(keyF6, 1<<23, "\uf709")
		got.expect(t, "keys in the toolbar", "cmd-k", "alt-cmd-k", "ctrl-cmd-k", "f6")
		x.key(keyEnter, 0, "\r")
		got.expect(t, "Enter in the toolbar", "go a")
		if !handle.IsFocused(x.w) || !x.content() {
			t.Error("the submit handler cannot move the focus")
		}

		x.window.Send(objcrt.Sel("makeFirstResponder:"), search.view)
		x.window.Send(objcrt.Sel("makeFirstResponder:"), objc.ID(0))
		if x.frame(); !x.content() {
			t.Error("the window itself has the keyboard")
		}
	})
}

func TestKeysThatAFieldLeaves(t *testing.T) {
	runReal(t, func(x *realWindow) {
		var got log
		field := NewSearchField(x.w, x.app)
		f := field.Read(x.app)
		for _, key := range []string{"cmd-k", "alt-cmd-k", "ctrl-cmd-k", "f6"} {
			x.app.BindKeys(gpui.Bind(key, jump{key}, ""))
		}
		x.app.OnAction(func(j jump, _ *gpui.App) { got.add("%s", j.To) })
		x.show(func() gpui.Element { return gpui.ViewOf(field) })
		x.focus(f.FocusHandle())
		for _, m := range []uint{command, command | option, command | ctrl} {
			x.key(keyK, m, "k")
		}
		x.key(keyF6, 1<<23, "\uf709")
		got.expect(t, "keys in the field", "cmd-k", "alt-cmd-k", "ctrl-cmd-k", "f6")
		if f.Value() != "" {
			t.Errorf("the field has %q", f.Value())
		}
	})
}

func TestDisabledField(t *testing.T) {
	runReal(t, func(x *realWindow) {
		field, input := NewSearchField(x.w, x.app), ui.NewTextInput(x.app)
		f, handle := field.Read(x.app), input.Read(x.app).FocusHandle()
		x.show(func() gpui.Element { return gpui.ViewOf(field) }, func() gpui.Element { return gpui.ViewOf(input) })
		x.focus(f.FocusHandle())
		if x.content() {
			t.Error("the field does not get the keyboard")
		}
		f.Disabled(true)
		if x.frame(); !x.content() || f.FocusHandle().IsFocused(x.w) {
			t.Error("a disabled field keeps the keyboard")
		}
		for range 2 {
			if x.key(keyTab, 0, "\t"); !handle.IsFocused(x.w) || !x.content() {
				t.Error("Tab stops at a disabled field")
			}
		}
		x.focus(f.FocusHandle())
		if !x.content() {
			t.Errorf("%s has the keys", objcrt.GoString(x.first().Send(objcrt.Sel("className"))))
		}
		f.Disabled(false)
		if x.frame(); x.first() == 0 || x.first() != f.view.Send(objcrt.Sel("currentEditor")) {
			t.Error("the enabled field has the focus, but not the keyboard")
		}
	})
}

func TestDefaultButton(t *testing.T) {
	runReal(t, func(x *realWindow) {
		var got log
		ok, other := NewButton("OK", x.w, x.app), NewButton("Other", x.w, x.app)
		ok.Read(x.app).Default(true).OnClick(func(*gpui.Window, *gpui.App) { got.add("ok") })
		input, handle := ui.NewTextInput(x.app), x.app.FocusHandle()
		covered := false
		x.show(func() gpui.Element {
			d := gpui.Div().Relative().Child(gpui.ViewOf(ok))
			if covered {
				d.Child(gpui.Div().Absolute().Top(gpui.Px(0)).Left(gpui.Px(0)).SizeFull().Occlude())
			}
			return d
		}, func() gpui.Element { return gpui.ViewOf(other) }, func() gpui.Element { return gpui.ViewOf(input) }, func() gpui.Element {
			return gpui.Div().Size(10).TrackFocus(handle).OnClick(func(gpui.ClickEvent, *gpui.Window, *gpui.App) { got.add("element") })
		})
		enter := func(what string, want ...string) {
			t.Helper()
			x.key(keyEnter, 0, "\r")
			got.expect(t, what, want...)
		}
		enter("nothing has the focus", "ok")
		x.key(keyEnter, command, "\r")
		got.expect(t, "Command and Return")
		x.repeat = true
		enter("Return is held down")
		x.repeat = false
		x.focus(other.Read(x.app).FocusHandle())
		enter("another button has the focus", "ok")
		x.focus(input.Read(x.app).FocusHandle())
		enter("a text input has the focus")
		x.focus(handle)
		enter("an element has the focus", "element")
		x.w.Blur()
		covered = true
		x.w.Refresh()
		x.frame()
		enter("the button is covered")
		covered = false
		ok.Read(x.app).Disabled(true)
		x.frame()
		enter("the button is disabled")
	})
}

// A field that leaves the visible area for a moment continues as before.
func TestHiddenFieldKeepsItsSelection(t *testing.T) {
	runReal(t, func(x *realWindow) {
		field := NewSearchField(x.w, x.app)
		f, away := field.Read(x.app), false
		x.show(func() gpui.Element {
			if away {
				return gpui.Div()
			}
			return gpui.ViewOf(field)
		})
		x.focus(f.FocusHandle())
		compose(x.first(), "đươ")
		for _, away = range []bool{true, false} {
			x.w.Refresh()
			x.frame()
		}
		text := x.first()
		if text != f.view.Send(objcrt.Sel("currentEditor")) || f.Value() != "đươ" {
			t.Errorf("the field has %q", f.Value())
		} else if r := objc.Send[objcrt.NSRange](text, objcrt.Sel("selectedRange")); r != (objcrt.NSRange{Location: 3}) {
			t.Errorf("selected %v", r)
		}
	})
}

func TestScrollOverControls(t *testing.T) {
	runReal(t, func(x *realWindow) {
		button, handle := NewButton("OK", x.w, x.app), gpui.NewScrollHandle()
		x.show(func() gpui.Element {
			return gpui.Div().ID("area").H(gpui.Px(100)).OverflowYScroll().TrackScroll(handle).
				Child(gpui.ViewOf(button)).Child(gpui.Div().H(gpui.Px(1000)).ShrinkNone())
		})
		var create func(source uintptr, unit, wheels uint32, y, x, z int32) uintptr
		purego.RegisterLibFunc(&create, purego.RTLD_DEFAULT, "CGEventCreateScrollWheelEvent2")
		var place func(event uintptr, at objcrt.CGPoint)
		purego.RegisterLibFunc(&place, purego.RTLD_DEFAULT, "CGEventSetLocation")
		view := button.Read(x.app).view
		at := objc.Send[objcrt.CGPoint](view, objcrt.Sel("convertPoint:toView:"), objcrt.CGPoint{X: 15, Y: 12}, objc.ID(0))
		screen := objc.Send[objcrt.CGRect](objcrt.Class("NSScreen").Send(objcrt.Sel("screens")).Send(objcrt.Sel("firstObject")), objcrt.Sel("frame"))
		wheel := create(0, 0, 1, -30, 0, 0)
		place(wheel, objcrt.CGPoint{X: at.X, Y: screen.H - at.Y}) // an event without a window counts from the screen
		hit := objc.ID(x.w.NativeHandle()).Send(objcrt.Sel("hitTest:"), at)
		if hit != view {
			t.Errorf("the pointer is over %s", objcrt.GoString(hit.Send(objcrt.Sel("className"))))
		}
		hit.Send(objcrt.Sel("scrollWheel:"), objcrt.Class("NSEvent").Send(objcrt.Sel("eventWithCGEvent:"), wheel))
		if x.frame(); handle.Offset().Y >= 0 {
			t.Errorf("offset %v after scrolling over a button", handle.Offset())
		}
	})
}

func TestSidebarSeparatorStays(t *testing.T) {
	runReal(t, func(x *realWindow) {
		bar := NewToolbar([]*ToolbarItem{SidebarSeparator()}, x.w, x.app)
		b := bar.Read(x.app)
		first := b.split.Send(objcrt.Sel("subviews")).Send(objcrt.Sel("firstObject"))
		width := func() float64 { return objc.Send[objcrt.CGRect](first, objcrt.Sel("frame")).W }
		b.SidebarWidth(240)
		for _, w := range []float64{1200, 600, 200, 800} {
			x.window.Send(objcrt.Sel("setContentSize:"), objcrt.CGSize{W: w, H: 500})
			x.frame()
			if got := width(); w > 300 && got != 240 {
				t.Errorf("in a window of %v points: %v", w, got)
			}
		}
		nan := float32(0)
		b.SidebarWidth(nan / nan)
		if got := width(); got != 240 {
			t.Errorf("%v after a width that is no number", got)
		}
		b.Close()
		if len(sidebars) != 0 {
			t.Errorf("%d sidebars remain", len(sidebars))
		}
	})
}

//go:noinline
func dropToolbar(items []*ToolbarItem, x *realWindow) { NewToolbar(items, x.w, x.app) }

func TestItemsOutliveTheirToolbar(t *testing.T) {
	runReal(t, func(x *realWindow) {
		search, parts := ToolbarSearch("Find", nil, nil), ToolbarSegments([]Segment{{Label: "A"}, {Label: "B"}}, nil)
		button := ToolbarButton("New", "plus", nil)
		items := []*ToolbarItem{search, parts, button}
		dropToolbar(items, x)
		for range 200 {
			if len(toolbars) == 0 {
				break
			}
			runtime.GC()
			time.Sleep(2 * time.Millisecond)
			x.frame()
			turnRunLoop()
		}
		if len(toolbars) != 0 {
			t.Error("the toolbar is not released")
			return
		}
		search.SetText("việt")
		parts.Select(1)
		button.Disabled(true)
		bar := NewToolbar(items, x.w, x.app)
		if search.string("stringValue") != "việt" || parts.number("selectedSegment") != 1 || objc.Send[bool](button.view, objcrt.Sel("isEnabled")) {
			t.Error("the second toolbar does not have the values")
		}
		if n := len(shown(x.window)); n != 3 {
			t.Errorf("the second toolbar shows %d items", n)
		}
		bar.Read(x.app).Close()
	})
}

func TestToolbarAfterClose(t *testing.T) {
	runReal(t, func(x *realWindow) {
		if x.w.Close(); x.w.NativeHandle() != 0 {
			t.Error("a closed window has a view")
		}
		bar := NewToolbar([]*ToolbarItem{SidebarSeparator(), ToolbarButton("New", "plus", nil)}, x.w, x.app).Read(x.app)
		bar.SidebarWidth(100)
		if bar.Height() != 0 {
			t.Error("the toolbar of a closed window has a height")
		}
		bar.Close()
	})
}

func TestNoHandlers(t *testing.T) {
	runReal(t, func(x *realWindow) {
		b := NewButton("A", x.w, x.app)
		p := NewPopUpButton([]string{"a"}, x.w, x.app)
		s := NewSegmentedControl([]Segment{{Label: "A"}}, x.w, x.app)
		f := NewSearchField(x.w, x.app)
		w := NewSwitch(x.w, x.app)
		b.Read(x.app).OnClick(nil)
		p.Read(x.app).OnChange(nil)
		s.Read(x.app).OnChange(nil)
		f.Read(x.app).OnChange(nil).OnSubmit(nil)
		w.Read(x.app).OnChange(nil)
		items := []*ToolbarItem{ToolbarButton("New", "plus", nil), SidebarToggle(nil), ToolbarSegments([]Segment{{Label: "A"}}, nil), ToolbarSearch("", nil, nil)}
		bar := NewToolbar(items, x.w, x.app)
		views := []objc.ID{b.Read(x.app).view, p.Read(x.app).view, s.Read(x.app).view, f.Read(x.app).view, w.Read(x.app).view}
		for _, i := range items {
			views = append(views, i.view)
		}
		for _, v := range views {
			target().Send(objcrt.Sel("gogpuiAct:"), v)
		}
		bar.Read(x.app).Close()
	})
}

// Setting what a control has already does not draw again.
func TestSameValues(t *testing.T) {
	runReal(t, func(x *realWindow) {
		popup := NewPopUpButton([]string{"a", "b"}, x.w, x.app)
		parts := NewSegmentedControl([]Segment{{Label: "A"}, {Label: "B"}}, x.w, x.app)
		p, s := popup.Read(x.app), parts.Read(x.app)
		n := 0
		watcher := gpui.NewEntity(x.app, func(cx *gpui.Context[int]) int {
			gpui.Observe(cx, popup, func(*int, gpui.Entity[PopUpButton], *gpui.Context[int]) { n++ })
			gpui.Observe(cx, parts, func(*int, gpui.Entity[SegmentedControl], *gpui.Context[int]) { n++ })
			return 0
		})
		defer runtime.KeepAlive(watcher)
		p.Select(1)
		s.Select(1)
		if n != 2 {
			t.Errorf("%d changes", n)
		}
		for _, i := range []int{1, 2, -2, 9} {
			p.Select(i).Items([]string{"a", "b"})
			s.Select(i)
		}
		if n != 2 || p.Selected() != 1 || s.Selected() != 1 {
			t.Errorf("%d changes, items %d and %d", n, p.Selected(), s.Selected())
		}
		if p.Items([]string{"b"}); p.Selected() != 0 {
			t.Error("other items do not begin with the first one")
		}
	})
}

func TestLooks(t *testing.T) {
	runReal(t, func(x *realWindow) {
		field, glass := NewSearchField(x.w, x.app), NewGlass(x.w, x.app)
		f, g := field.Read(x.app), glass.Read(x.app)
		x.show(func() gpui.Element { return gpui.ViewOf(field) }, func() gpui.Element { return gpui.Div().Size(20).Child(gpui.ViewOf(glass)) })
		layer := f.wrapper.Send(objcrt.Sel("superview")).Send(objcrt.Sel("layer"))
		if layer.Send(objcrt.Sel("backgroundColor")) != 0 && objc.Send[float64](color(layer), objcrt.Sel("alphaComponent")) != 0 {
			t.Error("a field has a background at first")
		}
		for _, c := range []gpui.Color{gpui.Red, gpui.Blue} {
			f.On(c)
			x.frame()
			red := objc.Send[float64](color(layer), objcrt.Sel("redComponent"))
			if (red > 0.5) != (c == gpui.Red) {
				t.Errorf("the background has %v of red", red)
			}
		}
		if g.Rounded(9); g.modern && objc.Send[float64](g.view, objcrt.Sel("cornerRadius")) != 9 {
			t.Error("the glass has no round corners")
		}
		n := 0
		watcher := gpui.NewEntity(x.app, func(cx *gpui.Context[int]) int {
			gpui.Observe(cx, field, func(*int, gpui.Entity[SearchField], *gpui.Context[int]) { n++ })
			return 0
		})
		if f.Close(); n != 1 {
			t.Errorf("%d changes when a control is closed", n)
		}
		runtime.KeepAlive(watcher)

		bar := NewToolbar([]*ToolbarItem{SidebarSeparator(), ToolbarButton("New", "plus", nil)}, x.w, x.app).Read(x.app)
		native, split, button := bar.native, bar.split, bar.items[0].view
		if objc.Send[bool](button, objcrt.Sel("autovalidates")) {
			t.Error("AppKit decides whether a button works")
		}
		if objc.Send[float64](split, objcrt.Sel("alphaValue")) != 0 {
			t.Error("the split view can be seen")
		}
		native.Send(objcrt.Sel("retain"))
		if bar.Close(); native.Send(objcrt.Sel("delegate")) != 0 {
			t.Error("a closed toolbar still asks for items")
		}
		native.Send(objcrt.Sel("release"))
	})
}

func color(layer objc.ID) objc.ID {
	return objcrt.Class("NSColor").Send(objcrt.Sel("colorWithCGColor:"), layer.Send(objcrt.Sel("backgroundColor")))
}

var progressCalls []string

func TestProgressStops(t *testing.T) {
	runReal(t, func(x *realWindow) {
		lib, _ := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW)
		var setClass func(object objc.ID, class objc.Class) objc.Class
		purego.RegisterLibFunc(&setClass, lib, "object_setClass")
		record := func(name string) objc.MethodDef {
			return objc.MethodDef{Cmd: objcrt.Sel(name), Fn: func(objc.ID, objc.SEL, objc.ID) { progressCalls = append(progressCalls, name) }}
		}
		class, err := objc.RegisterClass("GoTestProgress", objc.GetClass("NSProgressIndicator"), nil, nil, []objc.MethodDef{record("startAnimation:"), record("stopAnimation:")})
		if err != nil {
			t.Error(err)
			return
		}
		p := NewProgressIndicator(Spinner, x.w, x.app).Read(x.app)
		real := setClass(p.view, class)
		p.Running(false).Running(false).Running(true)
		setClass(p.view, real)
		if len(progressCalls) != 2 || progressCalls[0] != "stopAnimation:" || progressCalls[1] != "startAnimation:" {
			t.Errorf("calls %v", progressCalls)
		}
	})
}

func TestTextCursorOverFields(t *testing.T) {
	run(t, func(x *gpuitest.Test[page]) {
		field := NewSearchField(x.Window(), x.App())
		x.Update(func(p *page, cx *gpui.Context[page]) {
			p.show = []func() gpui.Element{func() gpui.Element { return gpui.Div().W(gpui.Px(100)).Child(gpui.ViewOf(field)) }}
			cx.Notify()
		})
		x.Step()
		b := x.Bounds("c/0")
		x.Move(scene.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		if c := x.Platform().Cursor(); c != platform.CursorText {
			t.Errorf("pointer %v", c)
		}
	})
}

// Each of two pages has its own default button.
func TestDefaultButtonsOfPages(t *testing.T) {
	runReal(t, func(x *realWindow) {
		var got log
		var buttons []gpui.Entity[Button]
		for i := range 2 {
			b := NewButton("OK", x.w, x.app)
			b.Read(x.app).Default(true).OnClick(func(*gpui.Window, *gpui.App) { got.add("%d", i) })
			buttons = append(buttons, b)
		}
		for _, i := range []int{0, 1, 0} {
			x.show(func() gpui.Element { return gpui.ViewOf(buttons[i]) })
			x.key(keyEnter, 0, "\r")
		}
		got.expect(t, "Return on three pages", "0", "1", "0")

		got = nil
		x.show(func() gpui.Element {
			top := gpui.Div().Absolute().Left(gpui.Px(20)).Top(gpui.Px(20))
			return gpui.Div().Relative().Size(gpui.Px(200)).Child(gpui.Div().Absolute().Left(gpui.Px(20)).Top(gpui.Px(20)).Child(gpui.ViewOf(buttons[0]))).Child(top.Child(gpui.ViewOf(buttons[1])))
		})
		x.key(keyEnter, 0, "\r")
		got.expect(t, "one button over the other", "1")

		got = nil
		x.show(func() gpui.Element { return gpui.ViewOf(buttons[0]) }, func() gpui.Element { return gpui.ViewOf(buttons[1]) })
		buttons[0].Read(x.app).Disabled(true)
		x.frame()
		x.key(keyEnter, 0, "\r")
		got.expect(t, "beside a disabled button", "1")
	})
}

// A field that the user enters selects its text, whatever was selected before.
func TestFieldEnteredAnew(t *testing.T) {
	runReal(t, func(x *realWindow) {
		field, input := NewSearchField(x.w, x.app), ui.NewTextInput(x.app)
		f, away := field.Read(x.app), false
		x.show(func() gpui.Element {
			if away {
				return gpui.Div()
			}
			return gpui.ViewOf(field)
		}, func() gpui.Element { return gpui.ViewOf(input) })
		f.SetValue("abcdef")
		selected := func() objcrt.NSRange { return objc.Send[objcrt.NSRange](x.first(), objcrt.Sel("selectedRange")) }
		x.focus(f.FocusHandle())
		x.first().Send(objcrt.Sel("setSelectedRange:"), objcrt.NSRange{Location: 2, Length: 1})
		turn := func(on bool) { away = on; x.w.Refresh(); x.frame() }
		turn(true)
		f.Disabled(true)
		if f.Disabled(false); !x.content() {
			t.Error("a field that nobody sees takes the keyboard")
		}
		turn(false)
		if r := selected(); r != (objcrt.NSRange{Location: 2, Length: 1}) {
			t.Errorf("back in view: selected %v", r)
		}
		turn(true)
		x.focus(input.Read(x.app).FocusHandle())
		turn(false)
		x.focus(f.FocusHandle())
		if r := selected(); r != (objcrt.NSRange{Length: 6}) {
			t.Errorf("entered anew: selected %v", r)
		}
	})
}

// Tab leads from the toolbar to the first tab stop, and Shift-Tab to the last one.
func TestTabOutOfTheToolbar(t *testing.T) {
	runReal(t, func(x *realWindow) {
		first, last := ui.NewTextInput(x.app), ui.NewTextInput(x.app)
		button, field := NewButton("OK", x.w, x.app), NewSearchField(x.w, x.app)
		search := ToolbarSearch("Find", nil, nil)
		bar := NewToolbar([]*ToolbarItem{search}, x.w, x.app)
		defer bar.Read(x.app).Close()
		x.show(func() gpui.Element { return gpui.ViewOf(first) }, func() gpui.Element { return gpui.ViewOf(field) },
			func() gpui.Element { return gpui.ViewOf(last) }, func() gpui.Element { return gpui.ViewOf(button) })
		tab := func(modifiers uint, chars string, want gpui.Entity[ui.TextInput]) {
			t.Helper()
			if search.Focus(); x.content() {
				t.Error("the toolbar does not take the keyboard")
			}
			if x.key(keyTab, modifiers, chars); !want.Read(x.app).FocusHandle().IsFocused(x.w) || !x.content() {
				t.Errorf("Tab with modifiers %#x leads to %s", modifiers, objcrt.GoString(x.first().Send(objcrt.Sel("className"))))
			}
		}
		tab(0, "\t", first)
		tab(1<<17, "\x19", last)
	})
}

// The focus ring belongs to the elements, so that those above the control cover it.
func TestFocusRing(t *testing.T) {
	runScales(t, func(x *realWindow) {
		field, toggle, button := NewSearchField(x.w, x.app), NewSwitch(x.w, x.app), NewButton("OK", x.w, x.app)
		segments := NewSegmentedControl([]Segment{{Label: "Chat"}, {Label: "Plan"}}, x.w, x.app)
		x.show(func() gpui.Element {
			return gpui.Div().W(gpui.Px(200)).Relative().Children(gpui.ViewOf(field), gpui.ViewOf(toggle), gpui.ViewOf(button), gpui.ViewOf(segments)).
				Child(gpui.Deferred(gpui.Div().Absolute().Left(gpui.Px(20)).Top(gpui.Px(0)).W(gpui.Px(20)).H(gpui.Px(400)).Bg(gpui.Red)))
		})
		scale := x.w.ScaleFactor()
		ring := func() (at int, width float32) {
			at = slices.IndexFunc(drawnQuads, func(q scene.Quad) bool { return q.BorderWidths[0] == drawnRing(scale) })
			if at >= 0 {
				width = drawnQuads[at].Bounds[2] / scale
			}
			return at, width
		}
		for _, c := range []*control{field.Read(x.app).control, toggle.Read(x.app).control, button.Read(x.app).control, segments.Read(x.app).control} {
			name := objcrt.GoString(c.view.Send(objcrt.Sel("className")))
			if kind := objc.Send[uint](c.view, objcrt.Sel("focusRingType")); kind != 1 {
				t.Errorf("%s: AppKit draws a ring of type %d", name, kind)
			}
			x.p.handler.HandleEvent(platform.FocusEvent{Focused: true})
			x.focus(c.FocusHandle())
			at, width := ring()
			visible := objc.Send[objcrt.CGRect](c.view, objcrt.Sel("alignmentRectForFrame:"), objc.Send[objcrt.CGRect](c.view, objcrt.Sel("frame")))
			full := float32(visible.W) + 2*ringOutside
			if at < 0 || !c.segments && width != full || c.segments && !(width > full/3 && width < full*2/3) {
				t.Errorf("%s: a ring of width %v, the control with its ring has %v", name, width, full)
				continue
			}
			q := drawnQuads[at]
			radius := float32(corner)
			if c.radius == 0 {
				radius = c.size.H / 2
			}
			if q.Bounds[3] != (c.size.H+2*ringOutside)*scale || q.CornerRadii[0] != (radius+ringOutside)*scale {
				t.Errorf("%s: a ring of height %v with corners of %v", name, q.Bounds[3]/scale, q.CornerRadii[0]/scale)
			}
			if cover := slices.IndexFunc(drawnQuads, func(q scene.Quad) bool { return q.Bounds[2] == 20*scale }); cover < 0 || drawnQuads[cover].Order <= drawnQuads[at].Order {
				t.Errorf("%s: the ring is above the element that covers it", name)
			}
			x.p.handler.HandleEvent(platform.FocusEvent{Focused: false})
			x.frame()
			if at, _ := ring(); at >= 0 {
				t.Errorf("%s: a ring in a window without the keyboard", name)
			}
		}
		x.p.handler.HandleEvent(platform.FocusEvent{Focused: true})
		x.w.Blur()
		x.frame()
		if at, _ := ring(); at >= 0 {
			t.Error("a ring while nothing has the focus")
		}
	})
}

// focusRingQuad returns the ring in the last scene.
func (x *realWindow) focusRingQuad() (q scene.Quad, ok bool) {
	i := slices.IndexFunc(drawnQuads, func(q scene.Quad) bool { return q.BorderWidths[0] == drawnRing(x.w.ScaleFactor()) })
	if i < 0 {
		return q, false
	}
	return drawnQuads[i], true
}

func TestRingOfSegments(t *testing.T) {
	runScales(t, func(x *realWindow) {
		x.p.handler.HandleEvent(platform.FocusEvent{Focused: true})
		segments := NewSegmentedControl([]Segment{{Label: "a"}, {Label: "A long label"}, {Label: "b"}}, x.w, x.app)
		c := segments.Read(x.app)
		c.Select(1)
		c.FocusHandle().Focus(x.w)
		x.show(func() gpui.Element { return gpui.Div().Flex().Child(gpui.ViewOf(segments)) })
		first, _ := x.focusRingQuad()
		x.w.Refresh()
		x.frame()
		if later, ok := x.focusRingQuad(); !ok || first.Bounds != later.Bounds {
			t.Errorf("the first ring is at %v, a later one at %v", first.Bounds, later.Bounds)
		}
		c.view.Send(objcrt.Sel("setSelectedSegment:"), 0)
		c.view.Send(objcrt.Sel("sendAction:to:"), objcrt.Sel("gogpuiAct:"), target()) // as a click does
		x.frame()
		if q, ok := x.focusRingQuad(); !ok || q.Bounds[2] >= first.Bounds[2] || q.Bounds[0] >= first.Bounds[0] {
			t.Errorf("after a click on a small part the ring is at %v, before at %v", q.Bounds, first.Bounds)
		}
		small, _ := x.focusRingQuad()
		c.Select(1)
		x.frame()
		if q, ok := x.focusRingQuad(); !ok || q.Bounds != first.Bounds {
			t.Errorf("after Select the ring is at %v, want %v, before %v", q.Bounds, first.Bounds, small.Bounds)
		}
		c.insets = &[2]float32{1, 1}
		if x.key(124, 1<<21|1<<23, "\uf703"); c.insets == nil || *c.insets == [2]float32{1, 1} {
			t.Error("a key does not measure the ring again")
		}
		if l, r := focusedSegment(c.view, scene.Size{}); l != 0 || r != 0 {
			t.Errorf("without size: %v, %v", l, r)
		}

		item := ToolbarSegments([]Segment{{Label: "a"}, {Label: "b"}}, nil)
		bar := NewToolbar([]*ToolbarItem{item}, x.w, x.app)
		defer bar.Read(x.app).Close()
		x.window.Send(objcrt.Sel("makeFirstResponder:"), item.view)
		x.key(124, 1<<21|1<<23, "\uf703") // it has no ring of ours
	})
}

func TestRingColor(t *testing.T) {
	runScales(t, func(x *realWindow) {
		x.p.handler.HandleEvent(platform.FocusEvent{Focused: true})
		field := NewSearchField(x.w, x.app)
		f := field.Read(x.app)
		x.show(func() gpui.Element { return gpui.ViewOf(field) })
		x.focus(f.FocusHandle())
		var colors [][4]float32
		for _, name := range []string{"NSAppearanceNameAqua", "NSAppearanceNameDarkAqua"} {
			x.window.Send(objcrt.Sel("setAppearance:"), objcrt.Class("NSAppearance").Send(objcrt.Sel("appearanceNamed:"), objcrt.Constant(name)))
			x.w.Refresh()
			x.frame()
			q, _ := x.focusRingQuad()
			colors = append(colors, q.BorderColor)
		}
		if colors[0] == colors[1] || colors[0][3] == 0 {
			t.Errorf("light and dark rings have the colors %v", colors)
		}
		f.Disabled(true)
		f.FocusHandle().Focus(x.w)
		x.frame()
		if _, ok := x.focusRingQuad(); ok {
			t.Error("a disabled field has a ring")
		}
	})
}

// Drawing the ring restores what it changes.
func TestSegmentIsMeasuredAside(t *testing.T) {
	runReal(t, func(x *realWindow) {
		view := newSegments([]Segment{{Label: "a"}, {Label: "b"}})
		defer view.Send(objcrt.Sel("release"))
		context := objcrt.Class("NSGraphicsContext")
		before := context.Send(objcrt.Sel("currentContext"))
		focusedSegment(view, scene.Size{W: 100, H: 24})
		if context.Send(objcrt.Sel("currentContext")) != before {
			t.Error("another graphics context remains")
		}
	})
}

// A titlebar moves or zooms the window for a press that a control in it passes on.
func TestSegmentsTakePresses(t *testing.T) {
	runReal(t, func(x *realWindow) {
		parts := []Segment{{Label: "Aaaa"}, {Label: "Bbbb"}}
		bar, in := -1, -1
		inBar := ToolbarSegments(parts, func(i int, _ *gpui.Window, _ *gpui.App) { bar = i })
		toolbar := NewToolbar([]*ToolbarItem{FlexibleSpace(), inBar}, x.w, x.app)
		content := NewSegmentedControl(parts, x.w, x.app)
		content.Read(x.app).OnChange(func(i int, _ *gpui.Window, _ *gpui.App) { in = i })
		x.show(func() gpui.Element { return gpui.Div().P(gpui.Px(100)).Child(gpui.ViewOf(content)) })
		x.frame()
		app := objcrt.Class("NSApplication").Send(objcrt.Sel("sharedApplication"))
		click := func(v objc.ID) {
			b := objc.Send[objcrt.CGRect](v, objcrt.Sel("bounds"))
			at := objc.Send[objcrt.CGPoint](v, objcrt.Sel("convertPoint:toView:"), objcrt.CGPoint{X: b.W * 3 / 4, Y: b.H / 2}, objc.ID(0))
			event := func(kind int) objc.ID {
				return objcrt.Class("NSEvent").Send(objcrt.Sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
					kind, at, uint(0), float64(1), objc.Send[int](x.window, objcrt.Sel("windowNumber")), objc.ID(0), 1, 1, float32(1))
			}
			app.Send(objcrt.Sel("postEvent:atStart:"), event(2), false) // for the loop that follows the mouse
			v.Send(objcrt.Sel("mouseDown:"), event(1))
			turnRunLoop()
			x.frame()
		}
		click(inBar.view)
		if click(content.Read(x.app).view); bar != 1 || in != 1 {
			t.Errorf("a click on the second part chooses %d in the toolbar and %d in the content", bar, in)
		}
		// The elements around a disabled control in the content get its presses.
		reached := 0
		class := objc.GetClass("GoTestBehind")
		if class == 0 {
			var err error
			if class, err = objc.RegisterClass("GoTestBehind", objc.GetClass("NSView"), nil, nil, []objc.MethodDef{
				{Cmd: objcrt.Sel("mouseDown:"), Fn: func(objc.ID, objc.SEL, objc.ID) { reached++ }}}); err != nil {
				t.Fatal(err)
			}
		}
		behind := objc.ID(class).Send(objcrt.Sel("new"))
		defer behind.Send(objcrt.Sel("release"))
		content.Read(x.app).Disabled(true)
		v := content.Read(x.app).view
		next := v.Send(objcrt.Sel("nextResponder"))
		v.Send(objcrt.Sel("setNextResponder:"), behind)
		click(v)
		v.Send(objcrt.Sel("setNextResponder:"), next)
		if reached != 1 {
			t.Errorf("a press on a disabled control in the content arrives %d times", reached)
		}
		toolbar.Read(x.app).Close()
	})
}

func TestToolbarClosesMenus(t *testing.T) {
	runReal(t, func(x *realWindow) {
		acted := 0
		button := ToolbarButton("Sidebar", "sidebar.leading", func(*gpui.Window, *gpui.App) { acted++ })
		toolbar := NewToolbar([]*ToolbarItem{button}, x.w, x.app)
		x.show(func() gpui.Element {
			return gpui.Div().P(gpui.Px(100)).Child(ui.Menu("menu", ui.Button("open", "Open"), gpui.ActionItem("One", gpui.FocusNext{})))
		})
		isOpen := func() bool {
			x.frame()
			x.frame()
			_, err := x.w.FindElement(gpui.ElementID{Name: "popover"})
			return err == nil
		}
		b, err := x.w.FindElement(gpui.ElementID{Name: "open"})
		if err != nil {
			t.Fatal(err)
		}
		at := scene.Point{X: b.X + 5, Y: b.Y + 5}
		for _, k := range []platform.MouseKind{platform.MouseDown, platform.MouseUp} {
			x.p.handler.HandleEvent(platform.MouseEvent{Kind: k, Position: at, ClickCount: 1})
		}
		if !isOpen() {
			t.Fatal("the menu does not open")
		}
		target().Send(objcrt.Sel("gogpuiAct:"), button.view)
		if isOpen() || acted != 1 {
			t.Errorf("a press in the toolbar leaves the menu open, and acts %d times", acted)
		}
		toolbar.Read(x.app).Close()
	})
}

func TestDisabledToolbarItemsKeepPresses(t *testing.T) {
	runReal(t, func(x *realWindow) {
		reached := 0
		press := []string{"mouseDown:", "mouseDragged:", "mouseUp:"}
		var methods []objc.MethodDef
		for _, name := range press {
			methods = append(methods, objc.MethodDef{Cmd: objcrt.Sel(name), Fn: func(objc.ID, objc.SEL, objc.ID) { reached++ }})
		}
		class := objc.GetClass("GoTestTitlebar")
		if class == 0 {
			var err error
			if class, err = objc.RegisterClass("GoTestTitlebar", objc.GetClass("NSView"), nil, nil, methods); err != nil {
				t.Fatal(err)
			}
		}
		titlebar := objc.ID(class).Send(objcrt.Sel("new"))
		defer titlebar.Send(objcrt.Sel("release"))
		segments, search := ToolbarSegments([]Segment{{Label: "A"}, {Label: "B"}}, nil), ToolbarSearch("Find", nil, nil)
		bar := NewToolbar([]*ToolbarItem{search, FlexibleSpace(), segments}, x.w, x.app)
		x.show(func() gpui.Element { return gpui.Div() })
		for name, i := range map[string]*ToolbarItem{"segments": segments, "search": search} {
			i.Disabled(true)
			x.frame()
			if objc.Send[bool](i.view, objcrt.Sel("mouseDownCanMoveWindow")) {
				t.Errorf("%s: a press moves the window", name)
			}
			next := i.view.Send(objcrt.Sel("nextResponder"))
			i.view.Send(objcrt.Sel("setNextResponder:"), titlebar)
			for n, event := range press {
				e := objcrt.Class("NSEvent").Send(objcrt.Sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
					[]int{1, 6, 2}[n], objcrt.CGPoint{}, uint(0), float64(0), objc.Send[int](x.window, objcrt.Sel("windowNumber")), objc.ID(0), 0, 2, float32(1))
				if i.view.Send(objcrt.Sel(event), e); reached != 0 {
					t.Errorf("%s: %s reaches the titlebar", name, event)
				}
				reached = 0
			}
			i.view.Send(objcrt.Sel("setNextResponder:"), next)
		}
		bar.Read(x.app).Close()
	})
}
