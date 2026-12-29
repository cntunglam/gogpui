//go:build darwin

package darwin

import (
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// nativeHandler shows native view 7 in the left half of its area.
type nativeHandler struct {
	handler
	hit     scene.Bounds
	focused []uint64
	before  []string // the keys offered before the view
	takes   string   // the one that it takes
	pressed []scene.Point
	tabs    []bool
}

func (h *nativeHandler) MouseDownElsewhere(e platform.MouseEvent) {
	h.pressed = append(h.pressed, e.Position)
}
func (h *nativeHandler) TabIntoContent(back bool) { h.tabs = append(h.tabs, back) }

func (h *nativeHandler) HitTestNativeView(p scene.Point) (uint64, bool) { return 7, h.hit.Contains(p) }
func (h *nativeHandler) NativeViewFocused(id uint64)                    { h.focused = append(h.focused, id) }
func (h *nativeHandler) KeyBeforeNativeView(e platform.KeyEvent) bool {
	h.before = append(h.before, e.Key)
	return e.Key == h.takes
}

var _ platform.NativeViewHost = (*Window)(nil)

func newButton() objc.ID {
	return objcrt.Class("NSButton").Send(objcrt.Sel("buttonWithTitle:target:action:"), objcrt.NSString("Gửi"), objc.ID(0), objc.SEL(0))
}

func attach(t *testing.T, w *Window, id uint64, view objc.ID) (detach func()) {
	t.Helper()
	detach, err := w.AttachNativeView(id, uintptr(view))
	if err != nil {
		t.Error(err)
		return func() {}
	}
	return detach
}

// sceneWith places native view 7 at points 40, 30 with size 100, 24 on a 2x display.
func sceneWith(background [4]float32) *scene.Scene {
	s := &scene.Scene{}
	s.AddNativeView(scene.NativeView{ID: 7, Bounds: [4]float32{80, 60, 200, 48}, ContentMask: [4]float32{0, 0, 600, 400}, Background: background})
	return s
}

func hiddenOnScreen(v objc.ID) bool {
	return objc.Send[bool](v, objcrt.Sel("isHiddenOrHasHiddenAncestor"))
}

func frameInWindow(w *Window, v objc.ID) objcrt.CGRect {
	b := objc.Send[objcrt.CGRect](v, objcrt.Sel("bounds"))
	return objc.Send[objcrt.CGRect](v, objcrt.Sel("convertRect:toView:"), b, w.root)
}

func TestNativeViewPlacement(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, r *fakeRenderer) {
		w.scale = 2
		button := newButton()
		attach(t, w, 7, button)
		if !hiddenOnScreen(button) {
			t.Error("visible before it was drawn")
		}
		if err := w.Draw(sceneWith([4]float32{0.25, 0, 0, 0.5})); err != nil {
			t.Error(err)
		}
		if hiddenOnScreen(button) {
			t.Error("hidden after it was drawn")
		}
		if got := frameInWindow(w, button); got != (objcrt.CGRect{X: 40, Y: 30, W: 100, H: 24}) {
			t.Errorf("frame = %+v", got)
		}
		container := button.Send(objcrt.Sel("superview"))
		color := objcrt.Class("NSColor").Send(objcrt.Sel("colorWithCGColor:"), container.Send(objcrt.Sel("layer")).Send(objcrt.Sel("backgroundColor")))
		red, alpha := objc.Send[float64](color, objcrt.Sel("redComponent")), objc.Send[float64](color, objcrt.Sel("alphaComponent"))
		if math.Abs(red-0.5) > 0.01 || math.Abs(alpha-0.5) > 0.01 {
			t.Errorf("container background has red %v and alpha %v, want 0.5 and 0.5", red, alpha)
		}
		subviews := w.root.Send(objcrt.Sel("subviews"))
		if subviews.Send(objcrt.Sel("firstObject")) != container || subviews.Send(objcrt.Sel("lastObject")) != w.view {
			t.Error("the container is not beneath the drawing view")
		}

		// Clipping shows part of the view without squeezing it.
		s := &scene.Scene{}
		s.AddNativeView(scene.NativeView{ID: 7, Bounds: [4]float32{80, 60, 200, 48}, ContentMask: [4]float32{100, 0, 60, 80}})
		_ = w.Draw(s)
		if got := frameInWindow(w, button); got != (objcrt.CGRect{X: 40, Y: 30, W: 100, H: 24}) {
			t.Errorf("clipped view has frame %+v", got)
		}
		if got := frameInWindow(w, container); got != (objcrt.CGRect{X: 50, Y: 30, W: 30, H: 10}) {
			t.Errorf("visible part = %+v", got)
		}

		_ = w.Draw(&scene.Scene{})
		if !hiddenOnScreen(button) {
			t.Error("visible although the scene leaves it out")
		}
	})
}

func TestNativeViewErrors(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, _ *fakeRenderer) {
		button := newButton()
		attach(t, w, 7, button)
		for name, c := range map[string]struct {
			id   uint64
			view objc.ID
		}{"zero id": {0, newButton()}, "no view": {8, 0}, "used id": {7, newButton()}, "view with a parent": {9, button}} {
			if _, err := w.AttachNativeView(c.id, uintptr(c.view)); err == nil {
				t.Errorf("%s was accepted", name)
			}
		}
	})
}

func TestNativeViewOpacity(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, r *fakeRenderer) {
		r.calls = nil
		a, b := attach(t, w, 1, newButton()), attach(t, w, 2, newButton())
		a()
		a()
		if !slices.Equal(r.calls, []string{"opaque false"}) {
			t.Errorf("calls with one view left = %v", r.calls)
		}
		b()
		if !slices.Equal(r.calls, []string{"opaque false", "opaque true"}) {
			t.Errorf("calls = %v", r.calls)
		}
	})
}

func TestNativeHitTest(t *testing.T) {
	h := &nativeHandler{hit: scene.Bounds{X: 40, Y: 30, W: 50, H: 24}}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		w.scale = 2
		button := newButton()
		attach(t, w, 7, button)
		// The root's superview is not flipped, so convert from the top left origin.
		point := func(x, y float64) objc.ID {
			p := objc.Send[objcrt.CGPoint](w.root, objcrt.Sel("convertPoint:toView:"), objcrt.CGPoint{X: x, Y: y}, w.root.Send(objcrt.Sel("superview")))
			return w.root.Send(objcrt.Sel("hitTest:"), p)
		}
		w.natives[7].container.Send(objcrt.Sel("setHidden:"), false) // only the window's own record says so
		if w.nativeAt(objcrt.CGPoint{X: 60, Y: 42}) || point(60, 42) != w.view {
			t.Error("a view that is not shown takes the mouse")
		}
		_ = w.Draw(sceneWith([4]float32{}))
		if got := point(60, 42); got != button {
			t.Errorf("the uncovered half goes to %#x, want the button %#x", got, button)
		}
		for _, p := range [][2]float64{{120, 42}, {60, 100}, {5, 5}} {
			if got := point(p[0], p[1]); got != w.view {
				t.Errorf("point %v goes to %#x, want the drawing view", p, got)
			}
		}
	})
}

var clicks int

// clickTarget registers a class that counts clicks. A name can be registered once.
var clickTarget = sync.OnceValues(func() (objc.Class, error) {
	return objc.RegisterClass("GoTestButtonTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("clicked:"), Fn: func(objc.ID, objc.SEL, objc.ID) { clicks++ }},
	})
})

// Of native views over each other, the one painted last is in front, whatever the
// order in which they were attached, and the handler chooses who gets the mouse.
func TestNativeViewOrder(t *testing.T) {
	h := &nativeHandler{hit: scene.Bounds{W: 300, H: 200}}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		front, back := newButton(), newButton()
		attach(t, w, 7, front)
		attach(t, w, 8, back)
		at := func(order7, order8 uint32) (z7, z8 float64) {
			s := &scene.Scene{}
			for i, order := range []uint32{order7, order8} {
				s.NativeViews = append(s.NativeViews, scene.NativeView{ID: uint64(7 + i), Order: order, Bounds: [4]float32{0, 0, 100, 40}, ContentMask: [4]float32{0, 0, 600, 400}})
			}
			_ = w.Draw(s)
			z := func(id uint64) float64 {
				return objc.Send[float64](w.natives[id].container.Send(objcrt.Sel("layer")), objcrt.Sel("zPosition"))
			}
			return z(7), z(8)
		}
		if a, b := at(2, 1); !(b < a && a < 0) {
			t.Errorf("depths %v and %v", a, b)
		}
		p := objc.Send[objcrt.CGPoint](w.root, objcrt.Sel("convertPoint:toView:"), objcrt.CGPoint{X: 20, Y: 12}, w.root.Send(objcrt.Sel("superview")))
		if got := w.root.Send(objcrt.Sel("hitTest:"), p); got != front {
			t.Errorf("the mouse goes to %#x, want %#x", got, front)
		}
		if a, b := at(1, 1); !(a < b && b < 0) {
			t.Errorf("depths %v and %v with equal orders", a, b)
		}
		at(2, 1)
		if a, b := at(1, 2); !(a < b && b < 0) {
			t.Errorf("depths %v and %v after a change", a, b)
		}
	})
}

func TestButtonAction(t *testing.T) {
	clicks = 0
	target, err := clickTarget()
	if err != nil {
		t.Fatal(err)
	}
	hidden(t, &nativeHandler{}, func(w *Window, _ *fakeRenderer) {
		o := objc.ID(target).Send(objcrt.Sel("new"))
		button := newButton()
		button.Send(objcrt.Sel("setTarget:"), o)
		button.Send(objcrt.Sel("setAction:"), objcrt.Sel("clicked:"))
		attach(t, w, 7, button)
		_ = w.Draw(sceneWith([4]float32{}))
		button.Send(objcrt.Sel("performClick:"), objc.ID(0))
		if clicks != 1 {
			t.Errorf("%d clicks", clicks)
		}
	})
}

func TestNativeFocus(t *testing.T) {
	h := &nativeHandler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		first := func() objc.ID { return w.window.Send(objcrt.Sel("firstResponder")) }
		field := objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x"))
		detach := attach(t, w, 7, field)
		_ = w.Draw(sceneWith([4]float32{}))

		w.SetFocusedNativeView(7, false)
		if editor := field.Send(objcrt.Sel("currentEditor")); editor == 0 || first() != editor {
			t.Error("the text field did not get the keyboard")
		}
		if len(h.focused) != 0 {
			t.Errorf("the handler was told about its own request: %v", h.focused)
		}
		w.SetFocusedNativeView(0, false)
		if first() != w.view {
			t.Error("the keyboard did not return to the drawing view")
		}
		w.window.Send(objcrt.Sel("makeFirstResponder:"), field) // as a click does
		if !slices.Equal(h.focused, []uint64{7}) {
			t.Errorf("focus reports = %v, want one for view 7", h.focused)
		}
		detach()
		if first() != w.view {
			t.Error("detaching a focused view leaves the keyboard elsewhere")
		}
	})
}

func TestNativeViewRelease(t *testing.T) {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	var initWeak, loadWeak func(slot *objc.ID, id objc.ID) objc.ID
	purego.RegisterLibFunc(&initWeak, lib, "objc_initWeak")
	purego.RegisterLibFunc(&loadWeak, lib, "objc_loadWeakRetained")
	slots := make([]objc.ID, 1000)
	hidden(t, &nativeHandler{}, func(w *Window, _ *fakeRenderer) {
		for i := range slots {
			button := newButton()
			initWeak(&slots[i], button)
			detach := attach(t, w, uint64(i+1), button)
			if i < 10 {
				_ = w.Draw(&scene.Scene{NativeViews: []scene.NativeView{{ID: uint64(i + 1), Bounds: [4]float32{0, 0, 9, 9}, ContentMask: [4]float32{0, 0, 9, 9}}}})
			}
			if i%2 == 0 {
				detach()
			}
		}
	}) // closing the window releases the others
	maintest.Run(t, func() {
		turnRunLoop()
		for i := range slots {
			if id := loadWeak(&slots[i], 0); id != 0 {
				id.Send(objcrt.Sel("release"))
				t.Errorf("button %d is still alive", i)
			}
		}
	})
}

var editEnded func()

// editDelegate registers a class that calls editEnded when a text field loses the keyboard.
var editDelegate = sync.OnceValues(func() (objc.Class, error) {
	return objc.RegisterClass("GoTestEditDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("controlTextDidEndEditing:"), Fn: func(objc.ID, objc.SEL, objc.ID) { editEnded() }},
	})
})

func TestRemovalWhileEditingEnds(t *testing.T) {
	class, err := editDelegate()
	if err != nil {
		t.Fatal(err)
	}
	for _, outer := range []string{"detach", "close", "hide"} {
		for _, inner := range []string{"detach", "close", "draw"} {
			ended := 0
			hidden(t, &nativeHandler{}, func(w *Window, r *fakeRenderer) {
				field := objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x"))
				field.Send(objcrt.Sel("setDelegate:"), objc.ID(class).Send(objcrt.Sel("new")))
				detach := attach(t, w, 7, field)
				attach(t, w, 8, newButton())
				remove := map[string]func(){"detach": detach, "close": w.Close, "hide": func() { _ = w.Draw(&scene.Scene{}) },
					"draw": func() { _ = w.Draw(sceneWith([4]float32{})) }}
				_ = w.Draw(sceneWith([4]float32{}))
				w.SetFocusedNativeView(7, false)
				editEnded = func() { ended++; remove[inner]() }
				remove[outer]()
				w.Close()
				destroyed := slices.Index(r.calls, "destroy")
				if destroyed != len(r.calls)-1 {
					t.Errorf("%s in %s: renderer calls = %v, want destroy once and last", inner, outer, r.calls)
				}
			})
			maintest.Run(t, turnRunLoop)
			if ended != 1 {
				t.Errorf("%s in %s: editing ended %d times", inner, outer, ended)
			}
		}
	}
}

func TestHidingFocusedView(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, _ *fakeRenderer) {
		attach(t, w, 7, objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x")))
		_ = w.Draw(sceneWith([4]float32{}))
		w.SetFocusedNativeView(7, false)
		_ = w.Draw(&scene.Scene{})
		if w.window.Send(objcrt.Sel("firstResponder")) != w.view {
			t.Error("the keyboard did not return to the drawing view")
		}
	})
}

// newField returns a text field that calls editEnded.
func newField(t *testing.T) objc.ID {
	class, err := editDelegate()
	if err != nil {
		t.Fatal(err)
	}
	field := objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x"))
	field.Send(objcrt.Sel("setDelegate:"), objc.ID(class).Send(objcrt.Sel("new")))
	return field
}

func TestDrawWhileEditingEnds(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, r *fakeRenderer) {
		field, button := newField(t), newButton()
		attach(t, w, 7, field)
		attach(t, w, 8, button)
		both := func() *scene.Scene {
			s := sceneWith([4]float32{})
			s.AddNativeView(scene.NativeView{ID: 8, Bounds: [4]float32{0, 0, 20, 20}, ContentMask: [4]float32{0, 0, 600, 400}})
			return s
		}
		_ = w.Draw(both())
		w.SetFocusedNativeView(7, false)
		r.calls = nil
		editEnded = func() { _ = w.Draw(both()) }
		_ = w.Draw(&scene.Scene{})
		if hiddenOnScreen(field) || hiddenOnScreen(button) {
			t.Error("the older scene hides views of the newer one")
		}
		if !slices.Equal(r.calls, []string{"draw"}) {
			t.Errorf("renderer calls = %v, want one draw", r.calls)
		}
		editEnded = func() {}
	})
}

func TestDetachTwice(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, _ *fakeRenderer) {
		detach := attach(t, w, 7, newButton())
		detach()
		attach(t, w, 7, newButton())
		detach()
		if len(w.natives) != 1 {
			t.Error("an old detach removed a newer view")
		}
	})
}

func TestFocusInTwoWindows(t *testing.T) {
	h := &nativeHandler{}
	hidden(t, &nativeHandler{}, func(a *Window, _ *fakeRenderer) {
		b, err := a.platform.newWindow(platform.WindowOptions{Size: scene.Size{W: 300, H: 200}}, h)
		if err != nil {
			t.Error(err)
			return
		}
		defer b.Close()
		field := objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x"))
		attach(t, a, 7, newField(t))
		attach(t, b, 7, field)
		for _, w := range []*Window{a, b} {
			_ = w.Draw(sceneWith([4]float32{}))
			w.SetFocusedNativeView(7, false)
		}
		editEnded = func() { b.SetFocusedNativeView(0, false) }
		a.SetFocusedNativeView(0, false)
		b.window.Send(objcrt.Sel("makeFirstResponder:"), field) // as a click does
		if !slices.Equal(h.focused, []uint64{7}) {
			t.Errorf("focus reports = %v, want one for view 7", h.focused)
		}
		editEnded = func() {}
	})
}

func TestNestedFocusRequest(t *testing.T) {
	h := &nativeHandler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		attach(t, w, 7, objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x")))
		attach(t, w, 8, newField(t))
		s := sceneWith([4]float32{})
		s.AddNativeView(scene.NativeView{ID: 8, Bounds: [4]float32{0, 0, 20, 20}, ContentMask: [4]float32{0, 0, 600, 400}})
		_ = w.Draw(s)
		w.SetFocusedNativeView(8, false)
		editEnded = func() { editEnded = func() {}; w.SetFocusedNativeView(0, false) }
		w.SetFocusedNativeView(7, false)
		if len(h.focused) != 0 {
			t.Errorf("the handler was told about its own request: %v", h.focused)
		}
	})
}

// pretendKey makes a hidden window handle keys like the one with the keyboard.
func pretendKey(w *Window) (stop func()) {
	objc.Send[objc.Class](w.window, objcrt.Sel("class")).AddMethod(objcrt.Sel("isKeyWindow"), objc.NewIMP(func(objc.ID, objc.SEL) bool { return pretending }), "B@:")
	pretending = true
	return func() { pretending = false }
}

var pretending bool

func TestNativeKeys(t *testing.T) {
	const tab, k, cmd = 48, 40, 1 << 20
	h := &nativeHandler{takes: "tab"}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		defer pretendKey(w)()
		field, button := objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x")), newButton()
		button.Send(objcrt.Sel("setRefusesFirstResponder:"), false)
		attach(t, w, 7, field)
		attach(t, w, 8, button)
		s := sceneWith([4]float32{})
		s.AddNativeView(scene.NativeView{ID: 8, Bounds: [4]float32{0, 0, 20, 20}, ContentMask: [4]float32{0, 0, 600, 400}})
		_ = w.Draw(s)
		press := func(code uint16, flags uint64) {
			e := keyEvent(code, true, flags)
			if flags&cmd == 0 || !objc.Send[bool](w.window, objcrt.Sel("performKeyEquivalent:"), e) {
				w.window.Send(objcrt.Sel("sendEvent:"), e)
			}
		}
		expect := func(what string, before []string, passed ...string) {
			t.Helper()
			var keys []string
			for _, e := range h.events {
				if e, ok := e.(platform.KeyEvent); ok {
					keys = append(keys, e.Key)
				}
			}
			if !slices.Equal(h.before, before) || !slices.Equal(keys, passed) {
				t.Errorf("%s: offered %q, passed on %q", what, h.before, keys)
			}
			h.before, h.events = nil, nil
		}

		w.window.Send(objcrt.Sel("makeFirstResponder:"), w.view)
		h.events = nil
		press(tab, 0)
		expect("without a native view", nil, "tab")

		w.SetFocusedNativeView(7, false)
		h.before, h.events = nil, nil
		press(tab, 0)
		expect("a reserved key", []string{"tab"})
		press(k, cmd)
		if !slices.Equal(h.before, []string{keyOf(k)}) {
			t.Errorf("a shortcut was offered as %q", h.before)
		}
		h.before, h.events = nil, nil

		editor := field.Send(objcrt.Sel("currentEditor"))
		for name, unused := range map[string]bool{"noop:": true, "cancelOperation:": true, "moveLeft:": false} {
			w.nativeKey = keyEvent(tab, true, 0)
			h.events = nil
			editor.Send(objcrt.Sel("doCommandBySelector:"), objcrt.Sel(name))
			editor.Send(objcrt.Sel("doCommandBySelector:"), objcrt.Sel(name))
			if (len(h.events) == 1) != unused {
				t.Errorf("%s gave the handler %d keys", name, len(h.events))
			}
			w.nativeKey = 0
		}
		h.events = nil
		w.nativeKey = keyEvent(tab, true, 0)
		button.Send(objcrt.Sel("keyDown:"), w.nativeKey)
		button.Send(objcrt.Sel("keyUp:"), keyEvent(tab, false, 0))
		w.nativeKey = 0
		expect("a button", nil, "tab", "tab")

		editor.Send(objcrt.Sel("setMarkedText:selectedRange:replacementRange:"), objcrt.NSString("đươ"), objcrt.NSRange{Location: 3}, objcrt.NSRange{Location: objcrt.NSNotFound})
		press(tab, 0)
		press(k, cmd)
		if len(h.before) != 0 {
			t.Errorf("the handler got %q before an unfinished word", h.before)
		}
		w.SetFocusedNativeView(0, false)
		if value := objcrt.GoString(field.Send(objcrt.Sel("stringValue"))); value != "đươx" { // it is part of the text
			t.Errorf("the unfinished word became %q", value)
		}
	})
}

// keyOf returns the name of a key in a test's event.
func keyOf(code uint16) string { return key(keyEvent(code, true, 1<<20), true).Key }

// The window's own content takes the keyboard from a native view only when the
// handler asks for it.
func TestNativeViewKeepsKeyboard(t *testing.T) {
	h := &nativeHandler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		attach(t, w, 7, objcrt.Class("NSTextField").Send(objcrt.Sel("textFieldWithString:"), objcrt.NSString("x")))
		_ = w.Draw(sceneWith([4]float32{}))
		accepts := func() bool { return objc.Send[bool](w.view, objcrt.Sel("acceptsFirstResponder")) }
		if !accepts() {
			t.Error("the content does not take the keyboard")
		}
		w.SetFocusedNativeView(7, false)
		if accepts() {
			t.Error("a click takes the keyboard from the native view")
		}
		w.SetFocusedNativeView(0, false)
		if w.window.Send(objcrt.Sel("firstResponder")) != w.view || len(h.focused) != 0 {
			t.Errorf("the keyboard did not return, reports %v", h.focused)
		}
		w.SetFocusedNativeView(7, false)
		w.window.Send(objcrt.Sel("makeFirstResponder:"), objc.ID(0)) // the view gives it up
		if !slices.Equal(h.focused, []uint64{0}) {
			t.Errorf("reports %v", h.focused)
		}
	})
}

// AppKit can be in the middle of a call to a view that goes away.
func TestDetachReleasesLater(t *testing.T) {
	hidden(t, &nativeHandler{}, func(w *Window, _ *fakeRenderer) {
		button := newButton()
		detach := attach(t, w, 7, button)
		count := func() uint { return objc.Send[uint](button, objcrt.Sel("retainCount")) }
		before := count()
		objcrt.Pool(detach)
		if after := count(); after < before-1 || after == 0 { // its superview gives up one
			t.Errorf("%d references after %d", after, before)
		}
		held := count()
		turnRunLoop()
		if after := count(); after >= held {
			t.Errorf("%d references remain of %d", after, held)
		}
	})
}

func TestBlurIsBehindNativeViews(t *testing.T) {
	hiddenWith(t, platform.WindowOptions{Size: scene.Size{W: 100, H: 100}, Background: platform.WindowBlurred}, func(w *Window, _ *fakeRenderer) {
		attach(t, w, 7, newButton())
		views := w.root.Send(objcrt.Sel("subviews"))
		found := false
		for i := range objc.Send[uint](views, objcrt.Sel("count")) {
			v := views.Send(objcrt.Sel("objectAtIndex:"), i)
			if objc.Send[bool](v, objcrt.Sel("isKindOfClass:"), objcrt.Class("NSVisualEffectView")) {
				found = true
				if z := objc.Send[float64](v.Send(objcrt.Sel("layer")), objcrt.Sel("zPosition")); z > -1e5 {
					t.Errorf("the blur has the depth %v", z)
				}
			}
		}
		if !found {
			t.Error("the window has no blur")
		}
	})
}

// A key sent in the course of another one leaves that one to the view.
func TestKeyInsideOfAKey(t *testing.T) {
	h := &nativeHandler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		outer := keyEvent(0, true, 0)
		w.nativeKey = outer
		w.window.Send(objcrt.Sel("sendEvent:"), keyEvent(1, true, 0))
		if w.nativeKey != outer {
			t.Error("the first key is lost")
		}
		w.nativeKey = 0
	})
}

var textUsesKeys bool

var usingText = sync.OnceValues(func() (objc.Class, error) {
	return objc.RegisterClass("GoTestUsingText", objc.GetClass("NSTextView"), nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if textUsesKeys {
				self.Send(objcrt.Sel("setString:"), objcrt.NSString("used"))
			}
		}},
	})
})

// A native text can drop a key silently. The handler gets it only then.
func TestSilentKeys(t *testing.T) {
	class, err := usingText()
	if err != nil {
		t.Fatal(err)
	}
	h := &nativeHandler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		defer pretendKey(w)()
		text := objc.ID(class).Send(objcrt.Sel("new")).Send(objcrt.Sel("autorelease"))
		attach(t, w, 7, text)
		_ = w.Draw(sceneWith([4]float32{}))
		w.SetFocusedNativeView(7, false)
		const k, command, option = 40, 1 << 20, 1 << 19
		for _, textUsesKeys = range []bool{false, true} {
			h.events = nil
			w.window.Send(objcrt.Sel("sendEvent:"), keyEvent(k, true, command|option))
			if (len(h.events) == 0) != textUsesKeys {
				t.Errorf("the text uses the key: %v, the handler gets %d keys", textUsesKeys, len(h.events))
			}
		}
		textUsesKeys = false
	})
}

// A press that the content does not get is reported before AppKit handles it.
func TestPressElsewhere(t *testing.T) {
	h := &nativeHandler{hit: scene.Bounds{X: 40, Y: 30, W: 100, H: 24}}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		attach(t, w, 7, objcrt.Class("NSView").Send(objcrt.Sel("new")).Send(objcrt.Sel("autorelease")))
		_ = w.Draw(sceneWith([4]float32{}))
		press := func(x, y float64) {
			const other = 25 // of the buttons, which starts no tracking
			w.window.Send(objcrt.Sel("sendEvent:"), mouseEvent(w, other, x, y, 0))
		}
		press(90, 160)  // on the view
		press(200, 20)  // on the content
		press(150, 210) // on the titlebar
		if want := []scene.Point{{X: 90, Y: 40}, {X: 150, Y: -10}}; !slices.Equal(h.pressed, want) {
			t.Errorf("reported %v, want %v", h.pressed, want)
		}
		sheet := objcrt.Class("NSPanel").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithContentRect:styleMask:backing:defer:"), objcrt.CGRect{W: 50, H: 50}, uint(1), uint(2), true)
		block := objc.NewBlock(func(objc.Block, int) {})
		defer block.Release()
		w.window.Send(objcrt.Sel("beginSheet:completionHandler:"), sheet, block)
		if press(90, 160); len(h.pressed) != 2 {
			t.Error("a press is reported while a question is open")
		}
	})
}
