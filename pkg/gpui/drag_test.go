package gpui_test

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type card struct{ name string }

// dragBoard has a card at the top left, a slot for cards that contains a smaller
// one, and a slot for numbers.
type dragBoard struct {
	clicks int
	got    []string
	moves  []scene.Point
	onDrop func(w *Window)
	gone   bool // the card
}

func (b *dragBoard) Render(_ *Window, _ *Context[dragBoard]) Element {
	slot := func(name string) *DivElement {
		return Div().ID(name).OnDrop(func(c card, w *Window, _ *App) {
			b.got = append(b.got, name+" "+c.name)
			if b.onDrop != nil {
				b.onDrop(w)
			}
		}).DragOver[card](func(s *StyleBuilder) { s.Bg(Green) })
	}
	source := Div().ID("card").Size(50).Bg(Blue).
		OnClick(func(ClickEvent, *Window, *App) { b.clicks++ }).
		OnDrag(card{"ace"}, func(c card, grabbed scene.Point, _ *Window, _ *App) Element {
			return Div().ID("preview").Size(20).Bg(Red).Child(Div().ID(c.name).Size(5))
		})
	return Div().Size(400).Relative().
		When(!b.gone, func(d *DivElement) { d.Child(source) }).
		Child(slot("outer").Absolute().Left(100).Top(0).Size(100).Child(slot("inner").Size(50))).
		Child(Div().ID("numbers").Absolute().Left(200).Top(0).Size(100).
			OnDrop(func(int, *Window, *App) { b.got = append(b.got, "number") }).DragOver[int](func(s *StyleBuilder) { s.Bg(Green) })).
		Child(Div().ID("mover").Absolute().Left(300).Size(10).OnDragMove(func(e DragMoveEvent[card], _ *Window, _ *App) {
			if e.Value.name != "ace" || e.Bounds != bounds(300, 50, 10, 10) && e.Bounds != bounds(300, 0, 10, 10) {
				panic("wrong event")
			}
			b.moves = append(b.moves, e.Position)
		}))
}

func showBoard(t *testing.T) (*gpuitest.Test[dragBoard], *dragBoard) {
	x := gpuitest.New(t, scene.Size{W: 400, H: 400}, func(*Window, *Context[dragBoard]) dragBoard { return dragBoard{} })
	return x, x.Root()
}

func press(x *gpuitest.Test[dragBoard], p scene.Point) { x.Move(p); x.Down(p) }

func TestDragStarts(t *testing.T) {
	x, b := showBoard(t)
	press(x, pt(10, 15))
	x.Drag(pt(12, 15))
	if len(colors(x, Red)) != 0 {
		t.Error("a drag began after 2 points")
	}
	x.Up(pt(12, 15))
	if b.clicks != 1 || len(b.moves) != 0 {
		t.Errorf("%d clicks, moves %v", b.clicks, b.moves)
	}
	press(x, pt(10, 15))
	x.Drag(pt(13, 15))
	if got := colors(x, Red); !slices.Equal(got, []scene.Bounds{bounds(3, 0, 20, 20)}) {
		t.Errorf("the preview is at %v", got)
	}
	x.Drag(pt(210, 115))
	if got := colors(x, Red); !slices.Equal(got, []scene.Bounds{bounds(200, 100, 20, 20)}) {
		t.Errorf("the preview moved to %v", got)
	}
	if q := x.Scene().Quads; q[len(q)-1].Background.Color0 != Red {
		t.Error("the preview is not in front")
	}
	if c, ok := x.Window().Dragging[card](); !ok || c.name != "ace" {
		t.Errorf("dragging %v, %v", c, ok)
	}
	if _, ok := x.Window().Dragging[int](); ok {
		t.Error("dragging a number")
	}
	x.Up(pt(12, 15)) // on the card itself
	if b.clicks != 1 || len(colors(x, Red)) != 0 || len(b.got) != 0 {
		t.Errorf("after a drag there are %d clicks and drops %v", b.clicks, b.got)
	}
	if want := []scene.Point{pt(13, 15), pt(210, 115)}; !slices.Equal(b.moves, want) {
		t.Errorf("moves %v, want %v", b.moves, want)
	}
}

func TestDrop(t *testing.T) {
	x, b := showBoard(t)
	for _, c := range []struct {
		at    scene.Point
		green []scene.Bounds
		got   []string
	}{
		{pt(180, 80), []scene.Bounds{bounds(100, 0, 100, 100)}, []string{"outer ace"}},
		{pt(120, 20), []scene.Bounds{bounds(100, 0, 50, 50)}, []string{"inner ace"}},
		{pt(250, 20), nil, nil}, // takes numbers
		{pt(20, 300), nil, nil},
		{pt(-50, 20), nil, nil},
	} {
		b.got = nil
		press(x, pt(10, 10))
		x.Drag(c.at)
		if got := colors(x, Green); !slices.Equal(got, c.green) {
			t.Errorf("at %v these change: %v, want %v", c.at, got, c.green)
		}
		if n := restFrames(x, 5); n != 0 {
			t.Errorf("at %v a drag at rest draws %d frames", c.at, n)
		}
		x.Up(c.at)
		if !slices.Equal(b.got, c.got) || len(colors(x, Green))+len(colors(x, Red)) != 0 {
			t.Errorf("at %v dropped %v, want %v", c.at, b.got, c.got)
		}
	}
	b.got = nil
	x.Up(pt(120, 20))
	if len(b.got) != 0 {
		t.Errorf("a release without a drag dropped %v", b.got)
	}
}

// restFrames counts the frames that are drawn while nothing happens.
func restFrames(x *gpuitest.Test[dragBoard], n int) (drawn int) {
	for range n {
		x.Platform().Advance(time.Second / 60)
		if x.Platform().Pending() {
			drawn++
		}
		x.Step()
	}
	return drawn
}

func TestDragEnds(t *testing.T) {
	for name, end := range map[string]func(x *gpuitest.Test[dragBoard]){
		"Escape":           func(x *gpuitest.Test[dragBoard]) { x.Key("escape") },
		"lost release":     func(x *gpuitest.Test[dragBoard]) { x.Move(pt(120, 20)) },
		"another press":    func(x *gpuitest.Test[dragBoard]) { x.Down(pt(120, 20)) },
		"CancelDrag":       func(x *gpuitest.Test[dragBoard]) { x.Window().CancelDrag(); x.Step() },
		"window is closed": func(x *gpuitest.Test[dragBoard]) { x.Window().Close() },
	} {
		x, b := showBoard(t)
		press(x, pt(10, 10))
		x.Drag(pt(120, 20))
		end(x)
		if name != "window is closed" {
			if len(colors(x, Red))+len(colors(x, Green)) != 0 {
				t.Errorf("%s: the preview or a target remains", name)
			}
			x.Drag(pt(125, 25))
			x.Up(pt(125, 25))
		}
		if len(b.got) != 0 {
			t.Errorf("%s: dropped %v", name, b.got)
		}
	}
}

func TestDragSurvivesItsSource(t *testing.T) {
	x, b := showBoard(t)
	press(x, pt(10, 10))
	b.gone = true
	redraw(x)
	if x.Drag(pt(120, 20)); len(colors(x, Red)) != 0 {
		t.Error("an element that is gone is dragged")
	}
	x.Up(pt(120, 20))
	b.gone = false
	redraw(x)
	press(x, pt(10, 10))
	x.Drag(pt(20, 20))
	b.gone = true
	redraw(x)
	x.Drag(pt(120, 20))
	b.onDrop = func(w *Window) { w.Close() }
	x.Up(pt(120, 20))
	if !slices.Equal(b.got, []string{"inner ace"}) {
		t.Errorf("dropped %v", b.got)
	}
}

func TestFileDrop(t *testing.T) {
	var got []FilePaths
	clicks := 0
	x := show(t, func() Element {
		return Div().Size(400).Relative().Children(
			Div().ID("files").Size(100).OnDrop(func(p FilePaths, _ *Window, _ *App) { got = append(got, p) }).
				DragOver[FilePaths](func(s *StyleBuilder) { s.Bg(Green) }).
				OnClick(func(ClickEvent, *Window, *App) { clicks++ }).
				Tooltip(func(*Window, *App) Element { return Div().Size(5).Bg(Red) }),
			Div().Size(100).OnDrop(func(card, *Window, *App) { t.Error("a card") }))
	})
	send := func(kind platform.FileDropKind, p scene.Point, paths ...string) bool {
		return x.Send(platform.FileDropEvent{Kind: kind, Position: p, Paths: paths})
	}
	paths := []string{"/a/Ti\u1ebfng.txt", "/a/Tie\u0302\u0301ng.txt"}
	if send(platform.FileMove, pt(50, 50)) {
		t.Error("a move without files is welcome")
	}
	if send(platform.FileEnter, pt(300, 300), paths...) || !send(platform.FileMove, pt(50, 50)) || len(colors(x, Green)) != 1 {
		t.Error("the files are not welcome")
	}
	x.Advance(time.Second)
	if len(colors(x, Red)) != 0 {
		t.Error("a tooltip shows during a drag")
	}
	if send(platform.FileMove, pt(50, 150)) || len(colors(x, Green)) != 0 {
		t.Error("the files are welcome at a slot for cards")
	}
	send(platform.FileMove, pt(50, 50))
	if !send(platform.FileDrop, pt(50, 50)) || len(got) != 1 || !slices.Equal(got[0], paths) || clicks != 0 {
		t.Errorf("dropped %q, %d clicks", got, clicks)
	}
	send(platform.FileEnter, pt(50, 50), paths...)
	send(platform.FileExit, scene.Point{})
	if send(platform.FileDrop, pt(50, 50)) || len(got) != 1 || len(colors(x, Green)) != 0 {
		t.Errorf("after the files left: %q", got)
	}
}

func TestDragScrollsAtTheEdge(t *testing.T) {
	state, uniform, div := NewListState(100, AlignTop, 0), NewUniformListHandle(), NewScrollHandle()
	row := func(i int) *DivElement {
		return Div().H(20).ShrinkNone().OnDrag(i, func(int, scene.Point, *Window, *App) Element { return Div().Size(5) })
	}
	offsets := map[string]func() float64{
		"List":        func() float64 { v, _ := state.PixelOffset(); return v },
		"UniformList": func() float64 { return uniform.Offset() },
		"Div":         func() float64 { return -float64(div.Offset().Y) },
	}
	for name, list := range map[string]func() Element{
		"List": func() Element {
			return List("list", state, func(i int, _ *Window, _ *App) Element { return row(i) }).W(100).H(200)
		},
		"UniformList": func() Element {
			return UniformList("list", 100, func(from, to int, _ *Window, _ *App) (rows []Element) {
				for i := from; i < to; i++ {
					rows = append(rows, row(i))
				}
				return rows
			}).W(100).H(200).TrackScroll(uniform)
		},
		"Div": func() Element {
			d := Div().FlexCol().W(100).H(200).OverflowYScroll().TrackScroll(div)
			for i := range 100 {
				d.Child(row(i))
			}
			return d
		},
	} {
		x, offset := show(t, list), offsets[name]
		x.Move(pt(50, 100))
		x.Down(pt(50, 100))
		x.Drag(pt(50, 120))
		if n := frames(x, time.Second/60, 10); n != 0 || offset() != 0 {
			t.Errorf("%s: %d frames in the middle, scrolled to %v", name, n, offset())
		}
		x.Drag(pt(50, 199))
		frames(x, time.Second/60, 60)
		down := offset()
		if down < 500 || down > 1300 {
			t.Errorf("%s: scrolled to %v in a second", name, down)
		}
		frames(x, time.Second/60, 200)
		if n := frames(x, time.Second/60, 10); n != 0 || math.Abs(offset()-1800) > 0.01 {
			t.Errorf("%s: %d frames at the end, %v", name, n, offset())
		}
		x.Drag(pt(50, 1))
		if frames(x, time.Second/60, 400); offset() != 0 {
			t.Errorf("%s: scrolled up to %v", name, offset())
		}
		x.Drag(pt(50, 199))
		x.Up(pt(50, 199))
		before := offset()
		if frames(x, time.Second/60, 10); offset() != before {
			t.Errorf("%s: scrolls on after the drag", name)
		}
	}
}

// A drag without a preview resizes something, and scrolls nothing.
func TestDragToResize(t *testing.T) {
	type divider struct{}
	width, scroll := float32(100), NewScrollHandle()
	x := show(t, func() Element {
		return Div().Flex().H(200).W(400).OverflowYScroll().TrackScroll(scroll).
			OnDragMove(func(e DragMoveEvent[divider], w *Window, _ *App) { width = e.Position.X - e.Bounds.X; w.Refresh() }).
			Children(Div().ID("left").W(Px(width)).H(1000).ShrinkNone(),
				Div().W(5).H(1000).ShrinkNone().CursorPointer().OnDrag[divider](divider{}, nil))
	})
	x.Move(pt(102, 199))
	x.Down(pt(102, 199))
	x.Drag(pt(150, 199))
	if frames(x, time.Second/60, 5); x.Bounds("left").W != 150 || scroll.Offset().Y != 0 {
		t.Errorf("the left part is %v wide, scrolled to %v", x.Bounds("left").W, scroll.Offset())
	}
	if got := x.Platform().Cursor(); got != platform.CursorPointingHand {
		t.Errorf("cursor %v during the drag", got)
	}
	x.Up(pt(350, 199))
	if got := x.Platform().Cursor(); got != platform.CursorArrow {
		t.Errorf("cursor %v after the drag", got)
	}
}

// Ending the drag inside of its own functions.
func TestDragEndsWhileDrawing(t *testing.T) {
	type mode struct{ preview, over bool }
	for _, cancel := range []mode{{preview: true}, {over: true}} {
		x := show(t, func() Element {
			return Div().Relative().Children(
				Div().Size(50).OnDrag(card{"ace"}, func(_ card, _ scene.Point, w *Window, _ *App) Element {
					if cancel.preview {
						w.CancelDrag()
					}
					return Div().Size(20).Bg(Red)
				}),
				Div().Absolute().Left(100).Top(0).Size(50).
					DragOver[card](func(s *StyleBuilder) {
					if cancel.over {
						theWindow.CancelDrag()
					}
				}).DragOver[card](func(s *StyleBuilder) { s.Bg(Green) }))
		})
		theWindow = x.Window()
		x.Move(pt(10, 10))
		x.Down(pt(10, 10))
		x.Drag(pt(110, 10))
		if cancel.preview && len(colors(x, Red)) != 0 {
			t.Error("the preview shows although it ended the drag")
		}
		x.Step()
		if len(colors(x, Red))+len(colors(x, Green)) != 0 {
			t.Errorf("%+v: the drag is still shown", cancel)
		}
		if _, ok := x.Window().Dragging[card](); ok {
			t.Errorf("%+v: the drag goes on", cancel)
		}
	}
}

var theWindow *Window

func dragTo(x *gpuitest.Test[screen], from, to scene.Point) {
	x.Move(from)
	x.Down(from)
	x.Drag(to)
}

func noPreview(card, scene.Point, *Window, *App) Element { return Div() }

// The preview can be the same element as the source.
func TestPreviewHandlesNothing(t *testing.T) {
	calls := 0
	var source func() *DivElement
	source = func() *DivElement {
		return Div().Size(50).OnDragMove(func(DragMoveEvent[card], *Window, *App) { calls++ }).
			OnDrag(card{"ace"}, func(card, scene.Point, *Window, *App) Element { return source() })
	}
	x := show(t, func() Element { return Div().Child(source()) })
	dragTo(x, pt(10, 10), pt(100, 100))
	x.Drag(pt(110, 100))
	x.Drag(pt(120, 100))
	if calls != 3 {
		t.Errorf("%d calls for 3 moves", calls)
	}
}

// Elements keep their look and their pointer while something is dragged over them.
func TestDragFreezesHover(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Relative().Children(Div().Size(50).CursorPointer().OnDrag(card{"ace"}, noPreview),
			Div().Group("g").Absolute().Left(100).Top(0).Size(50).CursorText().Hover(func(s *StyleBuilder) { s.Bg(Green) }).
				OnHover(func(on bool, _ *Window, _ *App) { got.add(fmt.Sprint(on)) }).
				Child(Div().Size(10).GroupHover("g", func(s *StyleBuilder) { s.Bg(Red) })))
	})
	dragTo(x, pt(10, 10), pt(110, 10))
	if len(colors(x, Green))+len(colors(x, Red)) != 0 || x.Platform().Cursor() != platform.CursorPointingHand {
		t.Errorf("a drag changes what it passes over, pointer %v", x.Platform().Cursor())
	}
	got.expect(t, "during the drag")
	x.Up(pt(110, 10))
	if len(colors(x, Green)) != 1 || len(colors(x, Red)) != 1 {
		t.Error("nothing changes after the drag")
	}
	got.expect(t, "after the drag", "true")
}

func TestDragSources(t *testing.T) {
	x := show(t, func() Element {
		preview := func(c card, _ scene.Point, _ *Window, _ *App) Element { return Div().Size(20).Bg(Red) }
		return Div().Size(100).OnDrag(card{"outer"}, preview).Child(Div().Size(50).OnDrag(card{"inner"}, preview))
	})
	button := func(kind platform.MouseKind, p scene.Point) {
		x.Send(platform.MouseEvent{Kind: kind, Button: 1, Position: p, ClickCount: 1})
	}
	button(platform.MouseDown, pt(10, 10))
	button(platform.MouseDrag, pt(60, 10))
	if _, ok := x.Window().Dragging[card](); ok {
		t.Error("the right button drags")
	}
	button(platform.MouseUp, pt(60, 10))
	x.Down(pt(10, 10))
	button(platform.MouseDrag, pt(60, 10))
	if _, ok := x.Window().Dragging[card](); ok {
		t.Error("the right button moves the press of the left one")
	}
	x.Up(pt(10, 10))
	for at, want := range map[scene.Point]string{pt(10, 10): "inner", pt(70, 70): "outer"} {
		dragTo(x, at, pt(200, 200))
		if c, _ := x.Window().Dragging[card](); c.name != want {
			t.Errorf("at %v the user drags %q", at, c.name)
		}
		x.Send(platform.MouseEvent{Kind: platform.MouseExit, Position: pt(-1, -1)})
		redraw(x)
		if len(colors(x, Red)) != 0 {
			t.Error("the preview stays when the mouse has left")
		}
		x.Drag(pt(200, 200))
		if len(colors(x, Red)) != 1 {
			t.Error("the preview does not come back")
		}
		x.Up(pt(200, 200))
	}
}

func TestDropTargets(t *testing.T) {
	var got log
	slot := func(name string) *DivElement {
		return Div().Size(50).Absolute().Top(0).OnDrop(func(card, *Window, *App) { got.add(name) })
	}
	x := show(t, func() Element {
		return Div().Size(400).Relative().Children(
			Div().Size(50).OnDrag(card{"ace"}, noPreview),
			slot("covered").Left(100), Div().Absolute().Top(0).Left(100).Size(50).Occlude(),
			Deferred(slot("in front").Left(200)), slot("later").Left(200),
			Deferred(slot("highest").Left(300)).Priority(1), Deferred(slot("lower").Left(300)))
	})
	for _, c := range []struct {
		at   scene.Point
		want []string
	}{{pt(110, 10), nil}, {pt(210, 10), []string{"in front"}}, {pt(310, 10), []string{"highest"}}, {pt(10, 310), nil}} {
		dragTo(x, pt(10, 10), c.at)
		taken := x.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: c.at, ClickCount: 1})
		if got.expect(t, fmt.Sprint(c.at), c.want...); taken != (c.want != nil) {
			t.Errorf("at %v the drop is handled: %v", c.at, taken)
		}
	}
}

// No handler runs once another one has ended the drag or closed the window.
func TestDragHandlersStop(t *testing.T) {
	for name, end := range map[string]func(w *Window){"cancel": (*Window).CancelDrag, "close": (*Window).Close} {
		var got log
		move := func(name string) func(DragMoveEvent[card], *Window, *App) {
			return func(_ DragMoveEvent[card], w *Window, _ *App) { got.add(name); end(w) }
		}
		x := show(t, func() Element {
			return Div().Children(Div().Size(50).OnDrag(card{"ace"}, noPreview).OnDragMove(move("first")).OnDragMove(move("second")), Div().OnDragMove(move("third")))
		})
		dragTo(x, pt(10, 10), pt(100, 100))
		got.expect(t, name, "first")
	}
	var got log
	x := show(t, func() Element {
		return Div().Size(50).OnDrag(card{"ace"}, noPreview).
			OnDrop(func(_ card, w *Window, _ *App) { got.add("first"); w.Close() }).
			OnDrop(func(card, *Window, *App) { got.add("second") })
	})
	dragTo(x, pt(10, 10), pt(20, 20))
	x.Up(pt(20, 20))
	got.expect(t, "a drop that closes the window", "first")
}

func TestDragScrollsNestedAreas(t *testing.T) {
	outer, inner, other := NewScrollHandle(), NewScrollHandle(), NewScrollHandle()
	x := show(t, func() Element {
		area := func(h ScrollHandle) *DivElement {
			return Div().FlexCol().ShrinkNone().W(100).H(100).OverflowScroll().TrackScroll(h)
		}
		return Div().Relative().Children(
			area(outer).H(200).
				Child(Div().H(100).ShrinkNone().OnDrag(card{"ace"}, noPreview)).
				Child(area(inner).Child(Div().W(300).H(300).ShrinkNone())).
				Child(Div().H(500).ShrinkNone()),
			Div().Absolute().Left(200).Top(0).Child(area(other).H(200).Child(Div().H(500).ShrinkNone())))
	})
	dragTo(x, pt(10, 10), pt(50, 199))
	frames(x, time.Second/60, 5)
	if inner.Offset().Y >= 0 || outer.Offset().Y != 0 {
		t.Errorf("the inner area is at %v, the outer one at %v", inner.Offset(), outer.Offset())
	}
	frames(x, time.Second/60, 60)
	if inner.Offset().Y != -200 || outer.Offset().Y >= 0 || other.Offset().Y != 0 {
		t.Errorf("then they are at %v and %v, one elsewhere at %v", inner.Offset(), outer.Offset(), other.Offset())
	}
	x.Drag(pt(250, 199))
	frames(x, time.Second/60, 2)
	before := other.Offset().Y
	x.Platform().Advance(10 * time.Second) // without a frame
	x.Step()
	if by := before - other.Offset().Y; before >= 0 || by <= 0 || by > 61 {
		t.Errorf("after a pause it scrolls by %v", by)
	}

	side := NewScrollHandle()
	x = show(t, func() Element {
		return Div().Flex().W(200).H(100).OverflowXScroll().TrackScroll(side).Child(Div().W(900).H(100).ShrinkNone().OnDrag(card{"ace"}, noPreview))
	})
	dragTo(x, pt(100, 50), pt(199, 50))
	if frames(x, time.Second/60, 60); side.Offset().X >= 0 {
		t.Error("it does not scroll sideways")
	}
	x.Drag(pt(1, 50))
	if frames(x, time.Second/60, 200); side.Offset().X != 0 {
		t.Errorf("back at the start it is at %v", side.Offset())
	}
}

func TestFilesAndOtherInput(t *testing.T) {
	clicks := 0
	x := show(t, func() Element {
		return Div().Size(50).OnClick(func(ClickEvent, *Window, *App) { clicks++ }).OnDrag(card{"ace"}, noPreview)
	})
	files := func(kind platform.FileDropKind, paths ...string) {
		x.Send(platform.FileDropEvent{Kind: kind, Position: pt(10, 10), Paths: paths})
	}
	x.Move(pt(10, 10))
	x.Down(pt(10, 10))
	files(platform.FileEnter, "/a")
	x.Key("escape")
	if p, ok := x.Window().Dragging[FilePaths](); !ok || len(p) != 1 {
		t.Error("Escape ends a drag that belongs to the system")
	}
	files(platform.FileExit)
	if x.Up(pt(10, 10)); clicks != 0 {
		t.Error("the press before the files is a click")
	}
	dragTo(x, pt(10, 10), pt(30, 30))
	files(platform.FileMove)
	files(platform.FileExit)
	if _, ok := x.Window().Dragging[card](); !ok {
		t.Error("the files that are not there end a drag")
	}
}

func TestDragHidesTooltip(t *testing.T) {
	for _, files := range []bool{false, true} {
		x := show(t, func() Element {
			return Div().Size(50).OnDrag(card{"ace"}, noPreview).Tooltip(func(*Window, *App) Element { return Div().Size(5).Bg(Red) })
		})
		x.Move(pt(10, 10))
		x.Advance(2 * time.Second)
		if len(colors(x, Red)) != 1 {
			t.Fatal("no tooltip")
		}
		if files {
			x.Send(platform.FileDropEvent{Kind: platform.FileEnter, Position: pt(10, 10), Paths: []string{"/a"}})
		} else {
			x.Down(pt(10, 10))
			x.Advance(2 * time.Second)
			x.Drag(pt(20, 20))
		}
		if redraw(x); len(colors(x, Red)) != 0 {
			t.Errorf("files %v: the tooltip stays", files)
		}
		if files {
			x.Send(platform.FileDropEvent{Kind: platform.FileDrop, Position: pt(10, 10)})
		} else {
			x.Key("escape")
		}
		if redraw(x); len(colors(x, Red)) != 0 {
			t.Errorf("files %v: the tooltip is back at once", files)
		}
	}
}

func TestOtherInputDuringDrag(t *testing.T) {
	var got log
	x := show(t, func() Element {
		return Div().Children(
			Div().Size(50).OnDrag(card{"ace"}, noPreview),
			Div().Size(50).OnDrop(func(c card, _ *Window, _ *App) { got.add(c.name) }).OnHover(func(on bool, _ *Window, _ *App) { got.add(fmt.Sprint("hover ", on)) }))
	})
	dragTo(x, pt(10, 10), pt(10, 70))
	x.Send(platform.MouseEvent{Kind: platform.MouseUp, Button: 1, Position: pt(10, 70), ClickCount: 1})
	got.expect(t, "a release of the right button")
	if _, ok := x.Window().Dragging[card](); !ok {
		t.Error("the right button ends the drag")
	}
	x.Up(pt(10, 70))
	got.expect(t, "the drop", "ace", "hover true")
	x.Move(pt(200, 200))
	got.expect(t, "away", "hover false")
	x.Send(platform.FileDropEvent{Kind: platform.FileEnter, Position: pt(10, 70), Paths: []string{"/a"}})
	x.Send(platform.FileDropEvent{Kind: platform.FileMove, Position: pt(12, 70)})
	got.expect(t, "files above")
}
