package gpui_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type reserve struct{}

const handle = 7

func newNative(t *testing.T, w *Window, handle uintptr) *NativeView {
	t.Helper()
	n, err := NewNativeView(handle, w)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNativeViewMouse(t *testing.T) {
	var got log
	var n *NativeView
	cover, popover := false, false
	x := show(t, func() Element {
		d := Div().SizeFull().Relative().OnMouseDown(0, func(MouseEvent, *Window, *App) { got.add("outside") })
		if n != nil {
			d.Child(Div().ID("native").Absolute().Left(20).Top(10).W(100).H(40).Child(n.Element()))
		}
		if cover {
			d.Child(Div().Absolute().Left(20).Top(10).Size(30).OnMouseDown(0, func(MouseEvent, *Window, *App) { got.add("over") }))
		}
		if popover {
			d.Child(Deferred(Div().Absolute().Left(80).Top(0).Size(60).Occlude()))
		}
		return d
	})
	p := x.Platform()
	n = newNative(t, x.Window(), handle)
	if _, attached, shown := p.NativePlace(handle); !attached || shown {
		t.Errorf("before it is painted: attached %v, shown %v", attached, shown)
	}
	redraw(x)
	if v, _, shown := p.NativePlace(handle); !shown || v.Bounds != [4]float32{40, 20, 200, 80} {
		t.Errorf("painted: shown %v at %v", shown, v.Bounds)
	}
	clicks := func(what string, at scene.Point, want int) {
		t.Helper()
		_, before := p.NativeInput(handle)
		x.Down(at)
		x.Up(at)
		if _, after := p.NativeInput(handle); after-before != want {
			t.Errorf("%s: %d clicks, want %d", what, after-before, want)
		}
	}
	clicks("on the view", pt(100, 30), 1)
	if !n.FocusHandle().IsFocused(x.Window()) || p.FocusedNative() != handle {
		t.Error("a click does not give the view the focus")
	}
	clicks("beside the view", pt(200, 100), 0)
	got.expect(t, "the mouse", "outside")
	cover, popover = true, true
	redraw(x)
	clicks("under a popover", pt(100, 30), 0)
	clicks("under an element that does not block", pt(30, 20), 1)
	got = nil
	cover, popover = false, false
	n.SetInteractive(false)
	redraw(x)
	clicks("on a view for display", pt(100, 30), 0)
	got.expect(t, "the mouse", "outside")
	if n.FocusHandle().IsFocused(x.Window()) || p.FocusedNative() != 0 {
		t.Error("a view for display has the focus")
	}
	if x.Key("tab"); n.FocusHandle().IsFocused(x.Window()) {
		t.Error("Tab stops at a view for display")
	}
}

func TestNativeViewKeys(t *testing.T) {
	var got log
	var n *NativeView
	var first, last FocusHandle
	x := show(t, func() Element {
		d := Div().OnAction(func(reserve, *Window, *App) { got.add("reserved") }).
			OnAction(func(openFile, *Window, *App) { got.add("open") }).
			OnKeyDown(func(e KeyEvent, _ *Window, _ *App) { got.add("key " + e.Key) }).
			Child(Div().TrackFocus(first).Size(10))
		if n != nil {
			d.Child(Div().Size(20).Child(n.Element()))
		}
		return d.Child(Div().TrackFocus(last).Size(10))
	})
	first, last = x.App().FocusHandle().TabStop(true), x.App().FocusHandle().TabStop(true)
	x.App().BindKeys(Bind("cmd-r", reserve{}, ""), Bind("cmd-o", openFile{}, ""))
	p, w := x.Platform(), x.Window()
	n = newNative(t, w, handle)
	n.ReserveAction(reserve{})
	redraw(x)
	seen := func(what string, want ...string) {
		t.Helper()
		keys, _ := p.NativeInput(handle)
		var names []string
		for _, k := range keys {
			if k.Down {
				names = append(names, k.Key)
			}
		}
		if !slices.Equal(names, want) {
			t.Errorf("%s: the view saw %q, want %q", what, names, want)
		}
	}
	first.Focus(w)
	x.Key("tab")
	if p.FocusedNative() != handle || !n.FocusHandle().IsFocused(w) {
		t.Error("Tab does not enter the view")
	}
	x.Key("tab")
	if p.FocusedNative() != 0 || !last.IsFocused(w) {
		t.Error("Tab does not leave the view")
	}
	x.Key("shift-tab")
	if p.FocusedNative() != handle {
		t.Error("Shift-Tab does not enter the view")
	}
	seen("Tab")

	x.Key("cmd-r")
	x.Key("cmd-o")
	x.Key("x")
	got.expect(t, "a view that uses no keys", "reserved", "open", "key x")
	seen("keys", "o", "x")
	got = nil
	p.NativeUses(handle, func(platform.KeyEvent) bool { return true })
	x.Key("cmd-o")
	x.Key("cmd-r")
	got.expect(t, "a view that uses all keys", "reserved")
	got = nil
	p.ComposeInNative(true)
	x.Key("cmd-r")
	x.Key("tab")
	got.expect(t, "unfinished text")
	p.ComposeInNative(false)
	seen("unfinished text", "o", "x", "o", "r", "tab")

	n.ReleaseAction(FocusNext{})
	x.Key("tab")
	if p.FocusedNative() != handle {
		t.Error("Tab leaves a view that keeps it")
	}
	x.Key("shift-tab")
	if !first.IsFocused(w) {
		t.Error("Shift-Tab does not leave")
	}
}

// A reserved action that nothing keeps runs once, although the key comes back from
// the view.
func TestNativeViewReservedOnce(t *testing.T) {
	var got log
	var n *NativeView
	x := show(t, func() Element {
		d := Div().OnAction(func(_ reserve, _ *Window, cx *App) { got.add("reserved"); cx.Propagate() })
		if n != nil {
			d.Child(Div().Size(20).Child(n.Element()))
		}
		return d
	})
	x.App().BindKeys(Bind("cmd-r", reserve{}, ""))
	n = newNative(t, x.Window(), handle)
	n.ReserveAction(reserve{})
	redraw(x)
	n.FocusHandle().Focus(x.Window())
	x.Key("cmd-r")
	got.expect(t, "one key", "reserved")
	x.Key("cmd-r")
	got.expect(t, "the key again", "reserved")
}

func TestNativeViewComesAndGoes(t *testing.T) {
	var n *NativeView
	var other FocusHandle
	times, mask := 1, false
	x := show(t, func() Element {
		d := Div().Child(Div().TrackFocus(other).Size(10))
		for range times {
			box := Div().Size(20)
			if mask {
				box = Div().Size(20).H(0).OverflowHidden()
			}
			if n != nil {
				d.Child(box.Child(n.Element()))
			}
		}
		return d
	})
	other = x.App().FocusHandle()
	p, w := x.Platform(), x.Window()
	n = newNative(t, w, handle)
	n.FocusHandle().Focus(w)
	if p.FocusedNative() != 0 {
		t.Error("a view that is not shown has the keyboard")
	}
	redraw(x)
	if p.FocusedNative() != handle {
		t.Error("the view does not get the keyboard when it appears")
	}
	for _, hide := range []func(){func() { times = 0 }, func() { mask = true }} {
		hide()
		redraw(x)
		if _, attached, shown := p.NativePlace(handle); !attached || shown || p.FocusedNative() != 0 {
			t.Errorf("missing from a frame: attached %v, shown %v, keyboard %d", attached, shown, p.FocusedNative())
		}
		times, mask = 1, false
		redraw(x)
		if p.FocusedNative() != handle {
			t.Error("the view does not get the keyboard back")
		}
	}
	p.FocusNative(0)
	if n.FocusHandle().IsFocused(w) {
		t.Error("the view keeps the focus after it gave up the keyboard")
	}
	p.FocusNative(handle)
	if !n.FocusHandle().IsFocused(w) {
		t.Error("the view took the keyboard without the focus")
	}
	other.Focus(w)
	if p.FocusedNative() != 0 {
		t.Error("the view keeps the keyboard")
	}

	n.SetBackground(Color{1, 0, 0, 0.5})
	x.Step()
	if v, _, _ := p.NativePlace(handle); v.Background != [4]float32{0.5, 0, 0, 0.5} {
		t.Errorf("the background is %v", v.Background)
	}

	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	defer slog.SetDefault(old)
	times = 2
	redraw(x)
	redraw(x)
	if strings.Count(out.String(), "twice") != 1 || len(x.Scene().NativeViews) != 1 {
		t.Errorf("painted twice: %d in the scene, %q", len(x.Scene().NativeViews), out.String())
	}

	n.FocusHandle().Focus(w)
	n.Close()
	n.Close()
	redraw(x) // the page still has its element
	if _, attached, _ := p.NativePlace(handle); attached || p.FocusedNative() != 0 || n.FocusHandle().IsFocused(w) {
		t.Error("a closed view remains")
	}
	n = newNative(t, w, handle)
	w.Close()
	n.Close()
	if _, err := NewNativeView(8, w); err == nil {
		t.Error("a closed window takes a view")
	}
}

// A word that is being typed ends once, where it was typed.
func TestNativeViewEndsComposition(t *testing.T) {
	var n *NativeView
	var focus FocusHandle
	in := &fakeInput{}
	x := show(t, func() Element {
		d := Div().Child(Canvas(nil, func(_ scene.Bounds, _ any, w *Window, _ *App) { w.HandleInput(focus, in) })).Child(Div().TrackFocus(focus).Size(10))
		if n != nil {
			d.Child(Div().ID("native").Size(20).Child(n.Element()))
		}
		return d
	})
	focus = x.App().FocusHandle()
	n = newNative(t, x.Window(), handle)
	redraw(x)
	focus.Focus(x.Window())
	in.marked = true
	x.Click("native")
	if in.unmarked != 1 || in.marked || x.Window().InputHandler() != nil {
		t.Errorf("the word was finished %d times", in.unmarked)
	}
}

type fakeInput struct {
	platform.PlatformInputHandler
	marked   bool
	unmarked int
}

func (f *fakeInput) MarkedRange() (platform.Range, bool) { return platform.Range{}, f.marked }
func (f *fakeInput) Unmark()                             { f.marked = false; f.unmarked++ }

func TestFocusOutsideTheContent(t *testing.T) {
	first := FocusHandle{}
	x := show(t, func() Element { return Div().Child(Div().TrackFocus(first).Size(10)) })
	first = x.App().FocusHandle()
	n := newNative(t, x.Window(), handle)
	defer n.Close()
	first.Focus(x.Window())
	redraw(x)
	x.Platform().FocusOutside()
	if redraw(x); first.IsFocused(x.Window()) {
		t.Error("the element keeps the focus")
	}
	x.Platform().FocusNative(0)
	x.Platform().FocusOutside()
	x.Window().Blur()
	redraw(x)
	first.Focus(x.Window())
	if redraw(x); !first.IsFocused(x.Window()) || x.Platform().FocusedNative() != 0 {
		t.Error("the element does not get the focus")
	}
}

func TestNativeViewInput(t *testing.T) {
	var got log
	var n *NativeView
	scroll, sending := NewScrollHandle(), false
	handle2 := FocusHandle{}
	var x interface {
		Send(platform.Event) bool
	}
	page := show(t, func() Element {
		if sending {
			sending = false
			x.Send(KeyEvent{Key: "f1", Down: true})
		}
		d := Div().ID("area").Size(100).OverflowYScroll().TrackScroll(scroll).OnAction(func(o openFile, _ *Window, _ *App) { got.add(o.name) }).
			Child(Div().TrackFocus(handle2).Size(10).OnDrag(card{"ace"}, noPreview))
		if n != nil {
			d.Child(Div().Size(50).ShrinkNone().Child(n.Element()))
		}
		return d.Child(Div().H(500).ShrinkNone())
	})
	x = page.Platform()
	w := page.Window()
	handle2 = page.App().FocusHandle().TabStop(true)
	n = newNative(t, w, handle)
	n.ReserveAction(openFile{"a"})
	page.App().BindKeys(Bind("f1", openFile{"a"}, ""))
	redraw(page)

	page.Scroll(pt(20, 30), pt(0, -20))
	if scroll.Offset().Y != -20 {
		t.Errorf("offset %v after scrolling over a view", scroll.Offset())
	}
	scroll.SetOffset(pt(0, 0))
	redraw(page)

	n.SetTabStop(false)
	redraw(page)
	for range 2 {
		if w.FocusNext(); !handle2.IsFocused(w) {
			t.Error("Tab stops at the view")
		}
	}
	n.FocusHandle().Focus(w)
	redraw(page)
	page.Key("f1")
	got.expect(t, "a reserved key", "a")
	sending = true
	w.Refresh()
	page.Step()
	got.expect(t, "a reserved key while the window is drawn")

	page.Down(pt(5, 5))
	page.Drag(pt(30, 5))
	n.FocusHandle().Focus(w)
	redraw(page)
	if _, ok := w.Dragging[card](); !ok || page.Platform().FocusedNative() != handle {
		t.Error("nothing is dragged beside a view with the keyboard")
	}
	page.Platform().NativeUses(handle, func(KeyEvent) bool { return true })
	page.Key("escape")
	if _, ok := w.Dragging[card](); ok {
		t.Error("Escape does not end the drag")
	}
}

func TestNativeViewInAnotherWindow(t *testing.T) {
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	defer slog.SetDefault(before)
	x := show(t, func() Element { return Div() })
	n := newNative(t, x.Window(), handle)
	y := show(t, func() Element { return Div().Size(50).Child(n.Element()) })
	redraw(y)
	if len(y.Scene().NativeViews) != 0 || strings.Count(out.String(), "another window") != 1 {
		t.Errorf("%d views in the scene, %q", len(y.Scene().NativeViews), out.String())
	}
}

// An element keeps the mouse while it is over a native view inside, but one beneath
// the view does not.
func TestAroundANativeView(t *testing.T) {
	var got log
	var n *NativeView
	revealed, tips := false, 0
	x := show(t, func() Element {
		hover := func(name string) func(bool, *Window, *App) {
			return func(on bool, _ *Window, _ *App) { got.add(fmt.Sprint(name, " ", on)) }
		}
		revealed = false
		row := Div().ID("row").Absolute().Left(0).Top(0).W(200).H(60).Group("row").OnHover(hover("row")).
			OnMouseDownOut(func(MouseEvent, *Window, *App) { got.add("out of row") }).
			Tooltip(func(*Window, *App) Element { tips++; return Div().Size(5) }).
			OnDrop(func(c card, _ *Window, _ *App) { got.add("card") }).
			OnDrop(func(FilePaths, *Window, *App) { got.add("files") })
		if n != nil {
			row.Child(Div().Absolute().Left(100).Top(10).W(80).H(40).Child(n.Element()))
		}
		row.Child(Div().Absolute().Left(0).Top(0).Size(5).GroupHover("row", func(*StyleBuilder) { revealed = true }))
		return Div().SizeFull().Relative().
			Child(Div().ID("beneath").Absolute().Left(100).Top(0).W(80).H(200).OnHover(hover("beneath"))).
			Child(row).
			Child(Div().ID("menu").Absolute().Left(0).Top(100).Size(50).OnMouseDownOut(func(MouseEvent, *Window, *App) { got.add("out of menu") })).
			Child(Div().ID("source").Absolute().Left(300).Top(100).Size(50).OnDrag(card{}, noPreview))
	})
	n = newNative(t, x.Window(), handle)
	redraw(x)
	x.Move(pt(20, 30))
	x.Move(pt(140, 30))
	redraw(x)
	got.expect(t, "from the row to the view inside", "row true")
	if !revealed {
		t.Error("the group is not hovered")
	}
	if x.Advance(time.Second); tips != 1 {
		t.Errorf("%d tooltips", tips)
	}

	got = nil
	x.Down(pt(140, 30))
	x.Up(pt(140, 30))
	got.expect(t, "a press on the view", "out of menu")
	if _, clicks := x.Platform().NativeInput(handle); clicks != 1 {
		t.Errorf("the view gets %d clicks", clicks)
	}

	got = nil
	dragTo(x, pt(310, 110), pt(140, 30))
	x.Up(pt(140, 30))
	if !slices.Contains(got, "card") {
		t.Errorf("a card dropped on the view: %q", got)
	}
	got = nil
	for _, kind := range []platform.FileDropKind{platform.FileEnter, platform.FileDrop} {
		x.Send(platform.FileDropEvent{Kind: kind, Position: pt(140, 30), Paths: []string{"/a"}})
	}
	if !slices.Contains(got, "files") {
		t.Errorf("files dropped on the view: %q", got)
	}
}

func TestWindowClosesAtNativePress(t *testing.T) {
	var n *NativeView
	var w *Window
	x := show(t, func() Element {
		if n == nil {
			return Div()
		}
		return Div().SizeFull().Child(Div().W(100).H(40).Child(n.Element())).
			Child(Div().Size(10).OnMouseDownOut(func(MouseEvent, *Window, *App) { w.Close() })).
			Child(Div().Size(10).OnMouseDownOut(func(MouseEvent, *Window, *App) { t.Error("another handler runs") }))
	})
	w = x.Window()
	n = newNative(t, w, handle)
	redraw(x)
	x.Down(pt(50, 20))
	if len(x.App().Windows()) != 0 {
		t.Error("the window is open")
	}
}

func TestCursorOverANativeView(t *testing.T) {
	var n *NativeView
	x := show(t, func() Element {
		if n == nil {
			return Div()
		}
		return ContainerQuery(func(scene.Size, *Window, *App) Element { return Div().Size(50).Child(n.Element()) }).Size(100).CursorPointer()
	})
	n = newNative(t, x.Window(), handle)
	redraw(x)
	if x.Move(pt(20, 20)); x.Platform().Cursor() != platform.CursorPointingHand {
		t.Errorf("the cursor is %v", x.Platform().Cursor())
	}
}

// The layers of deferred elements are ordered by priority, not by their place in the
// tree.
func TestNativeViewOverALaterLayer(t *testing.T) {
	var got log
	var n *NativeView
	x := show(t, func() Element {
		if n == nil {
			return Div()
		}
		lower := Div().ID("lower").Absolute().Left(0).Top(0).Size(100).OnHover(func(bool, *Window, *App) { got.add("hover") }).Child(Div().Size(10))
		return Div().SizeFull().Relative().
			Child(Deferred(Div().Absolute().Left(0).Top(0).Size(50).Child(n.Element())).Priority(1)).Child(Deferred(lower))
	})
	n = newNative(t, x.Window(), handle)
	redraw(x)
	x.Move(pt(20, 20))
	got.expect(t, "over the native view")
	x.Move(pt(80, 80))
	got.expect(t, "beside it", "hover")
}
