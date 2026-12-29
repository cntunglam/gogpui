//go:build darwin

package appkit

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestMain(m *testing.M) { maintest.Main(m) }

// page shows what a test puts into it.
type page struct{ show []func() gpui.Element }

func (p *page) Render(*gpui.Window, *gpui.Context[page]) gpui.Element {
	d := gpui.Div().FlexCol().ItemsStart().P(gpui.Px(20))
	for i, f := range p.show {
		d.Child(gpui.Div().ID("c", i).Child(f()))
	}
	return d
}

type log []string

func (l *log) add(format string, args ...any) { *l = append(*l, fmt.Sprintf(format, args...)) }

func (l *log) expect(t *testing.T, what string, want ...string) {
	t.Helper()
	if !slices.Equal(*l, want) {
		t.Errorf("%s: got %q, want %q", what, *l, want)
	}
	*l = nil
}

// onMain ends a test that runs on the main thread, where Fatal cannot.
type onMain struct{ testing.TB }

func (t onMain) Fatal(args ...any) {
	t.Helper()
	t.Error(args...)
	panic("the test cannot go on")
}

func run(t *testing.T, f func(x *gpuitest.Test[page])) {
	t.Helper()
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			x := gpuitest.New(onMain{t}, scene.Size{W: 400, H: 400}, func(*gpui.Window, *gpui.Context[page]) page { return page{} })
			x.Send(platform.FocusEvent{Focused: true})
			f(x)
		})
	})
}

// place shows an entity in the window.
func place[T any, V gpui.View[T]](x *gpuitest.Test[page], e gpui.Entity[T]) {
	x.Update(func(p *page, cx *gpui.Context[page]) {
		p.show = append(p.show, func() gpui.Element { return gpui.ViewOf[T, V](e) })
		cx.Notify()
	})
	x.Step()
}

func click(c *control) { c.view.Send(objcrt.Sel("performClick:"), objc.ID(0)) }

func TestControls(t *testing.T) {
	run(t, func(x *gpuitest.Test[page]) {
		w, cx := x.Window(), x.App()
		var got log
		button, toggle := NewButton("Lưu", w, cx), NewSwitch(w, cx)
		popup := NewPopUpButton([]string{"một", "hai", "hai"}, w, cx)
		parts := NewSegmentedControl([]Segment{{Label: "A"}, {Icon: "star"}, {Label: "C"}}, w, cx)
		search := NewSearchField(w, cx)
		b, s, p, g, f := button.Read(cx), toggle.Read(cx), popup.Read(cx), parts.Read(cx), search.Read(cx)
		b.OnClick(func(at *gpui.Window, _ *gpui.App) { got.add("click %v", at == w) })
		s.OnChange(func(on bool, _ *gpui.Window, _ *gpui.App) { got.add("switch %v", on) })
		p.OnChange(func(i int, _ *gpui.Window, _ *gpui.App) { got.add("popup %d", i) })
		g.OnChange(func(i int, _ *gpui.Window, _ *gpui.App) { got.add("part %d", i) })
		f.OnChange(func(s string, _ *gpui.Window, _ *gpui.App) { got.add("text %s", s) }).
			OnSubmit(func(s string, _ *gpui.Window, _ *gpui.App) { got.add("submit %s", s) })
		place(x, button)
		place(x, toggle)
		place(x, popup)
		place(x, parts)
		place(x, search)

		for i, c := range []*control{b.control, s.control, p.control, g.control} {
			size := x.Bounds(fmt.Sprintf("c/%d", i))
			if size.W < 20 || size.H < 10 || size.W > 200 || size.W != c.size.W || size.H != c.size.H {
				t.Errorf("control %d has the size %v, want its own %v", i, size, c.size)
			}
			place, _, shown := x.Platform().NativePlace(uintptr(c.wrapper))
			if !shown || place.Bounds[2] != 2*(size.W+2*ring) || place.Bounds[0] != 2*(size.X-ring) {
				t.Errorf("control %d is at %v in the window: %v", i, place.Bounds, size)
			}
		}

		s.SetValue(true)
		p.Select(2).Select(9)
		g.Select(1).Select(-5)
		f.SetValue("xin")
		if !s.Value() || p.Selected() != 2 || g.Selected() != 1 || f.Value() != "xin" {
			t.Errorf("values %v, %d, %d, %q", s.Value(), p.Selected(), g.Selected(), f.Value())
		}
		got.expect(t, "values from Go")

		click(b.control)
		click(s.control)
		g.view.Send(objcrt.Sel("setSelectedSegment:"), 2)
		g.view.Send(objcrt.Sel("sendAction:to:"), objcrt.Sel("gogpuiAct:"), target())
		menu := p.view.Send(objcrt.Sel("menu"))
		menu.Send(objcrt.Sel("performActionForItemAtIndex:"), 1)
		got.expect(t, "the user", "click true", "switch false", "part 2", "popup 1")

		note := func() objc.ID {
			return objcrt.Class("NSNotification").Send(objcrt.Sel("notificationWithName:object:"), objcrt.NSString("x"), f.view)
		}
		f.view.Send(objcrt.Sel("setStringValue:"), objcrt.NSString("xin chào"))
		target().Send(objcrt.Sel("controlTextDidChange:"), note())
		f.view.Send(objcrt.Sel("sendAction:to:"), objcrt.Sel("gogpuiAct:"), target())
		done := objc.Send[bool](target(), objcrt.Sel("control:textView:doCommandBySelector:"), f.view, objc.ID(0), objcrt.Sel("insertNewline:"))
		other := objc.Send[bool](target(), objcrt.Sel("control:textView:doCommandBySelector:"), f.view, objc.ID(0), objcrt.Sel("moveUp:"))
		if !done || other {
			t.Errorf("Enter is used: %v, the arrow: %v", done, other)
		}
		f.SetValue("b")
		target().Send(objcrt.Sel("controlTextDidChange:"), note())
		got.expect(t, "typing", "text xin chào", "submit xin chào")

		b.Disabled(true)
		click(b.control)
		got.expect(t, "a disabled button")
	})
}

func TestControlSize(t *testing.T) {
	run(t, func(x *gpuitest.Test[page]) {
		button := NewButton("A", x.Window(), x.App())
		place(x, button)
		before := x.Bounds("c/0").W
		b := button.Read(x.App())
		b.Label("A much longer label")
		x.Step()
		after := x.Bounds("c/0").W
		if after < before+50 {
			t.Errorf("the width went from %v to %v", before, after)
		}
		if b.Icon("star"); b.size.W <= after {
			t.Errorf("an icon needs no room: %v", b.size)
		}
		x.Step()
		b.Label("A much longer label").Icon("star").Disabled(false).Default(false)
		if x.Platform().Pending() {
			t.Error("setting what is there draws a frame")
		}
		field := NewSearchField(x.Window(), x.App())
		x.Update(func(p *page, cx *gpui.Context[page]) {
			p.show = []func() gpui.Element{func() gpui.Element {
				return gpui.Div().W(gpui.Px(250)).Child(gpui.ViewOf(field))
			}}
			cx.Notify()
		})
		x.Step()
		c := field.Read(x.App()).control
		if v, _, _ := x.Platform().NativePlace(uintptr(c.wrapper)); v.Bounds[2] != 2*(250+2*ring) {
			t.Errorf("the search field is %v pixels wide", v.Bounds[2])
		}
		c.wrapper.Send(objcrt.Sel("setFrame:"), objcrt.CGRect{W: 258, H: 40})
		in := objc.Send[objcrt.CGRect](c.view, objcrt.Sel("alignmentRectForFrame:"), objc.Send[objcrt.CGRect](c.view, objcrt.Sel("frame")))
		if in != (objcrt.CGRect{X: ring, Y: ring, W: 250, H: 32}) {
			t.Errorf("the field lies at %+v in its wrapper", in)
		}
	})
}

func TestHandlerClosesItsControl(t *testing.T) {
	run(t, func(x *gpuitest.Test[page]) {
		clicks := 0
		button := NewButton("A", x.Window(), x.App())
		b := button.Read(x.App())
		b.OnClick(func(*gpui.Window, *gpui.App) { clicks++; b.Close(); b.Close() })
		place(x, button)
		view, wrapper := b.view, b.wrapper
		click(b.control)
		x.Step()
		if _, attached, _ := x.Platform().NativePlace(uintptr(wrapper)); clicks != 1 || attached || find(view) != nil {
			t.Errorf("%d clicks, attached %v", clicks, attached)
		}
		b.Label("B").Disabled(true).OnClick(nil).On(gpui.White)
		b.FocusHandle().Focus(x.Window())
		x.Step()
	})
}

func TestDisplayOnly(t *testing.T) {
	run(t, func(x *gpuitest.Test[page]) {
		w, cx := x.Window(), x.App()
		glass, bar, wheel := NewGlass(w, cx), NewProgressIndicator(Bar, w, cx), NewProgressIndicator(Spinner, w, cx)
		x.Update(func(p *page, cx *gpui.Context[page]) {
			p.show = []func() gpui.Element{
				func() gpui.Element { return gpui.Div().W(gpui.Px(100)).H(gpui.Px(50)).Child(gpui.ViewOf(glass)) },
				func() gpui.Element { return gpui.Div().W(gpui.Px(100)).Child(gpui.ViewOf(bar)) },
				func() gpui.Element { return gpui.ViewOf(wheel) },
			}
			cx.Notify()
		})
		x.Step()
		if v, _, shown := x.Platform().NativePlace(uintptr(glass.Read(cx).wrapper)); !shown || v.Bounds[2] != 200 || v.Bounds[3] != 100 {
			t.Errorf("the glass covers %v", v.Bounds)
		}
		x.Down(scene.Point{X: 40, Y: 40})
		x.Up(scene.Point{X: 40, Y: 40})
		if _, clicks := x.Platform().NativeInput(uintptr(glass.Read(cx).wrapper)); clicks != 0 {
			t.Error("the glass takes clicks")
		}
		if size := x.Bounds("c/2"); size.W != 16 || size.H != 16 {
			t.Errorf("the wheel is %v", size)
		}
		b := bar.Read(cx)
		b.Value(0.25)
		if objc.Send[bool](b.view, objcrt.Sel("isIndeterminate")) || objc.Send[float64](b.view, objcrt.Sel("doubleValue")) != 0.25 {
			t.Error("the bar does not show the value")
		}
		b.Value(float32(math.NaN()))
		if objc.Send[float64](b.view, objcrt.Sel("doubleValue")) != 0.25 {
			t.Error("the bar shows what is no number")
		}
		b.Value(7).Running(true)
		if !objc.Send[bool](b.view, objcrt.Sel("isIndeterminate")) {
			t.Error("the bar still shows a value")
		}
	})
}

func TestGlassOnOlderSystems(t *testing.T) {
	name := func(v objc.ID) string {
		return objcrt.GoString(v.Send(objcrt.Sel("className")))
	}
	run(t, func(x *gpuitest.Test[page]) {
		if objc.GetClass(glassClass) != 0 {
			if g := NewGlass(x.Window(), x.App()).Read(x.App()); name(g.view) != glassClass {
				t.Errorf("the glass is a %s", name(g.view))
			}
		}
		real := glassClass
		glassClass = "NoSuchView"
		defer func() { glassClass = real }()
		g := NewGlass(x.Window(), x.App()).Read(x.App())
		if g.Rounded(9); name(g.view) != "NSVisualEffectView" || objc.Send[float64](g.view.Send(objcrt.Sel("layer")), objcrt.Sel("cornerRadius")) != 9 {
			t.Errorf("the glass is a %s", name(g.view))
		}
	})
}

// Tab stops at fields, and at the other controls if the user has chosen that.
func TestTabStops(t *testing.T) {
	real := keyboardForAll
	defer func() { keyboardForAll = real }()
	for _, all := range []bool{false, true} {
		keyboardForAll = func() bool { return all }
		run(t, func(x *gpuitest.Test[page]) {
			w, cx := x.Window(), x.App()
			button, field := NewButton("A", w, cx), NewSearchField(w, cx)
			place(x, button)
			place(x, field)
			b, f := uintptr(button.Read(cx).wrapper), uintptr(field.Read(cx).wrapper)
			want := []uintptr{f, f}
			if all {
				want = []uintptr{b, f}
			}
			for i, v := range want {
				x.Key("tab")
				if x.Step(); x.Platform().FocusedNative() != v {
					t.Errorf("all controls %v: tab %d leads to the wrong control", all, i+1)
				}
			}
		})
	}
}

// The view that a window knows passes the keyboard on to the control inside.
func TestControlGetsTheKeyboard(t *testing.T) {
	runToolbar(t, func(x *gpuitest.Test[page], window objc.ID) {
		c := NewSearchField(x.Window(), x.App()).Read(x.App()).control
		window.Send(objcrt.Sel("contentView")).Send(objcrt.Sel("addSubview:"), c.wrapper)
		window.Send(objcrt.Sel("makeFirstResponder:"), c.wrapper)
		editor := c.view.Send(objcrt.Sel("currentEditor"))
		if editor == 0 || window.Send(objcrt.Sel("firstResponder")) != editor {
			t.Error("the field does not get the keyboard")
		}
	})
}

// alive counts the objects of slots that still exist.
func alive(slots []weakRef) (n int) {
	for i := range slots {
		if slots[i].alive() {
			n++
		}
	}
	return n
}

func TestDroppedControls(t *testing.T) {
	const each = 125
	var slots []weakRef
	run(t, func(x *gpuitest.Test[page]) {
		w, cx := x.Window(), x.App()
		before, entries := cx.EntityCount(), len(controls)
		objcrt.Pool(func() {
			for i := range each {
				toggle := NewSwitch(w, cx)
				toggle.Read(cx).OnChange(func(bool, *gpui.Window, *gpui.App) { _ = toggle.Read(cx) }) // refers to itself
				for _, c := range []*control{
					NewButton(fmt.Sprint(i), w, cx).Read(cx).control, toggle.Read(cx).control, NewSearchField(w, cx).Read(cx).control,
					NewPopUpButton([]string{"a"}, w, cx).Read(cx).control, NewSegmentedControl([]Segment{{Label: "a"}}, w, cx).Read(cx).control,
					NewProgressIndicator(Bar, w, cx).Read(cx).control, NewProgressIndicator(Spinner, w, cx).Read(cx).control, NewGlass(w, cx).Read(cx).control,
				} {
					slots = append(slots, newWeakRef(c.wrapper), newWeakRef(c.view))
					if i%5 == 0 {
						c.Close()
					}
				}
			}
		})
		if len(slots) != 2000 || alive(slots) != len(slots) {
			t.Errorf("%d of %d views exist at first", alive(slots), len(slots))
		}
		for range 50 {
			runtime.GC()
			time.Sleep(2 * time.Millisecond)
			x.Step()
			turnRunLoop()
			if alive(slots) == 0 {
				break
			}
		}
		if n := alive(slots); n != 0 || len(controls) != entries || cx.EntityCount() != before {
			t.Errorf("%d views, %d entries, and %d entities remain", n, len(controls)-entries, cx.EntityCount()-before)
		}
	})
}
