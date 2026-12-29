package gpui_test

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestContainerQuery(t *testing.T) {
	var sizes []scene.Size
	var clicks int
	x := show(t, func() Element {
		return Div().ID("root").Flex().SizeFull().Child(Div().W(100)).Child(
			ContainerQuery(func(size scene.Size, w *Window, _ *App) Element {
				sizes = append(sizes, size)
				if w.TextStyle().Size != 30 {
					t.Errorf("text of size %v", w.TextStyle().Size)
				}
				button := Div().ID("button").H(20).OnClick(func(ClickEvent, *Window, *App) { clicks++ })
				if size.W < 200 {
					return Div().ID("narrow").SizeFull().Child(button.W(Rel(0.5)))
				}
				return Div().ID("wide").Child(button.W(40))
			}).Flex1().P(10).Border(2).TextSize(30))
	})
	x.Resize(scene.Size{W: 400, H: 100}, 2)
	sizes = nil
	redraw(x)
	if len(sizes) != 1 || sizes[0] != (scene.Size{W: 276, H: 76}) {
		t.Fatalf("sizes %v", sizes)
	}
	if got := x.Bounds("root", "wide"); got != (scene.Bounds{X: 112, Y: 12, W: 276, H: 20}) {
		t.Errorf("wide content at %v", got)
	}
	x.Click("root", "wide", "button")

	sizes = nil
	x.Resize(scene.Size{W: 300, H: 100}, 2)
	if len(sizes) != 1 || sizes[0].W != 176 {
		t.Errorf("sizes %v after one change", sizes)
	}
	if got := x.Bounds("root", "narrow"); got != (scene.Bounds{X: 112, Y: 12, W: 176, H: 76}) {
		t.Errorf("narrow content at %v", got)
	}
	x.Click("root", "narrow", "button")
	if clicks != 2 {
		t.Errorf("%d clicks", clicks)
	}
}

func TestContainersInContainers(t *testing.T) {
	x := show(t, func() Element {
		return ContainerQuery(func(outer scene.Size, _ *Window, _ *App) Element {
			return Div().ID("outer").SizeFull().Children(
				ContainerQuery(func(inner scene.Size, _ *Window, _ *App) Element {
					return Div().ID("inner").W(Px(inner.W / 2)).H(Px(inner.H / 2))
				}).W(Rel(0.5)).H(Rel(0.5)),
				ContainerQuery(func(scene.Size, *Window, *App) Element { return nil }).H(10).Bg(Red),
				ContainerQuery(func(scene.Size, *Window, *App) Element { t.Error("a hidden container was built"); return nil }).Hidden(),
			)
		})
	})
	x.Resize(scene.Size{W: 400, H: 200}, 2)
	if got := x.Bounds("outer", "inner"); got != (scene.Bounds{W: 100, H: 50}) {
		t.Errorf("inner content at %v", got)
	}
	if q := x.Scene().Quads; len(q) != 1 || q[0].Bounds != [4]float32{0, 200, 800, 20} {
		t.Errorf("quads %+v", q)
	}
}

func TestGrid(t *testing.T) {
	x := show(t, func() Element {
		cell := func(name string) *DivElement { return Div().ID(name).H(10) }
		return Div().ID("grid").Grid().W(300).GridCols(Px(60), Repeat(2, Fr(1)), MaxContent()).GridRows(MinContent(), Px(30)).Gap(10).Children(
			cell("a").ColSpan(2), cell("b"), cell("c").W(30), cell("d").ColSpanFull(), cell("e").ColStart(3).RowStart(3), cell("f").RowSpan(2).HFull())
	})
	for name, want := range map[string]scene.Bounds{
		"a": {W: 160, H: 10}, "b": {X: 170, W: 90, H: 10}, "c": {X: 270, W: 30, H: 10},
		"d": {Y: 20, W: 300, H: 10}, "e": {X: 170, Y: 60, W: 90, H: 10}, "f": {Y: 60, W: 60, H: 20},
	} {
		if got := x.Bounds("grid", name); got != want {
			t.Errorf("%s is at %v, want %v", name, got, want)
		}
	}
}

func TestExtremeGrids(t *testing.T) {
	const huge = 1 << 40
	for i, grid := range []func(*DivElement) *DivElement{
		func(d *DivElement) *DivElement { return d },
		func(d *DivElement) *DivElement { return d.GridCols().GridRows() },
		func(d *DivElement) *DivElement { return d.GridCols(Repeat(0, Fr(1)), Repeat(-5, Px(10))) },
		func(d *DivElement) *DivElement { return d.GridCols(Repeat(3, Repeat(huge, Fr(1)))) },
		func(d *DivElement) *DivElement { return d.GridCols(nil, Fr(0), Fr(-1), Px(-50), Auto()) },
		func(d *DivElement) *DivElement { return d.GridCols(Fr(1), Fr(1)).Gap(1e30) },
	} {
		x := show(t, func() Element {
			d := grid(Div().ID("grid").Grid().W(200))
			for k, n := range []int{0, -1, 7, huge, -huge} {
				d.Children(Div().ID("c", k).ColSpan(n).H(5), Div().ID("r", k).RowSpan(n).H(5),
					Div().ID("s", k).ColStart(n).H(5), Div().ID("t", k).RowStart(n).H(5))
			}
			return d
		})
		if b := x.Bounds("grid"); b.W != 200 || b.H != b.H {
			t.Errorf("grid %d is at %v", i, b)
		}
	}
}

func TestGridAllocations(t *testing.T) {
	x := show(t, func() Element {
		root := Div()
		for range 100 {
			root.Child(Div().Grid().GridCols(Px(60), Fr(1), Repeat(2, MinContent())).GridRows(Auto()).
				Child(Div().ColSpan(2)).Child(Div()))
		}
		return root
	})
	for range 3 {
		redraw(x)
	}
	if n := testing.AllocsPerRun(20, func() { redraw(x) }); n >= 20 {
		t.Errorf("%v allocations per frame with 100 grids", n)
	}
}

// The content is laid out like a child of a Div.
func TestContainerContent(t *testing.T) {
	cell := func(name string) *DivElement { return Div().ID(name).H(10) }
	for name, content := range map[string]func() Element{
		"grid": func() Element { return Div().ID("a").Grid().GridCols(Fr(1), Fr(1)).Children(cell("b"), cell("c")) },
		"flex": func() Element {
			return Div().ID("a").Flex().JustifyBetween().Children(cell("b").W(20), cell("c").W(20))
		},
		"margin":  func() Element { return Div().ID("a").M(20).H(10).Children(cell("b"), cell("c")) },
		"percent": func() Element { return Div().ID("a").H(Rel(0.5)).Children(cell("b"), cell("c")) },
		"absolute": func() Element {
			return Div().ID("a").Absolute().Right(0).Bottom(0).W(30).Children(cell("b"), cell("c"))
		},
	} {
		x := show(t, func() Element {
			return Div().Flex().Children(
				Div().ID("div").W(150).H(200).P(5).Relative().Child(content()),
				Div().ID("query").W(150).H(200).Child(ContainerQuery(func(scene.Size, *Window, *App) Element { return content() }).P(5)))
		})
		for _, id := range []string{"a", "b", "c"} {
			path := []string{"div", "a", id}
			if id == "a" {
				path = path[:2]
			}
			want := x.Bounds(path...)
			path[0] = "query"
			got := x.Bounds(path...)
			if want.X += 150; name == "absolute" { // the area of the content has no padding to stand in
				want.X, want.Y = want.X-5, want.Y-5
			}
			if got != want {
				t.Errorf("%s: %q is at %v, want %v", name, id, got, want)
			}
		}
	}
}

func TestContainerLook(t *testing.T) {
	x := show(t, func() Element {
		return ContainerQuery(func(_ scene.Size, w *Window, _ *App) Element {
			return Div().Size(200).Bg(Blue).Child(Div().ID("scrolls").Size(50).OverflowYScroll().Child(Div().ID("inner").H(500).ShrinkNone()))
		}).W(100).H(80).OverflowHidden().Opacity(0.5).CursorPointer()
	})
	q := x.Scene().Quads
	if len(q) != 1 || q[0].ContentMask != [4]float32{0, 0, 200, 160} || q[0].Background.Color0[3] != 0.5 {
		t.Errorf("quads %+v", q)
	}
	x.Move(pt(90, 70))
	if got := x.Platform().Cursor(); got != platform.CursorPointingHand {
		t.Errorf("cursor %v", got)
	}
	x.Scroll(pt(5, 5), pt(0, -30))
	if y := x.Bounds("scrolls", "inner").Y; y != -30 {
		t.Errorf("the content is scrolled to %v", y)
	}
}

func TestContainerClipsMouse(t *testing.T) {
	clicks := 0
	x := show(t, func() Element {
		return ContainerQuery(func(scene.Size, *Window, *App) Element {
			return Div().Size(200).OnClick(func(ClickEvent, *Window, *App) { clicks++ })
		}).W(100).H(80).OverflowHidden()
	})
	for _, p := range []scene.Point{pt(50, 50), pt(150, 50), pt(50, 90)} {
		x.Move(p)
		x.Down(p)
		x.Up(p)
	}
	if clicks != 1 {
		t.Errorf("%d clicks", clicks)
	}
}

// keeper compares its state in Prepaint and Paint.
type keeper struct {
	t     *testing.T
	state *int
}

func (k *keeper) get(w *Window) *int {
	return ElementState(w, ElementID{Name: "kept"}, func() int { return 0 })
}
func (k *keeper) RequestLayout(w *Window, _ *App) layout.LayoutID {
	s := layout.DefaultStyle()
	return w.Layout(&s, nil)
}
func (k *keeper) Prepaint(w *Window, _ *App, _ scene.Bounds) { k.state = k.get(w) }
func (k *keeper) Paint(w *Window, _ *App, _ scene.Bounds) {
	if k.get(w) != k.state {
		k.t.Error("Paint sees other state than Prepaint")
	}
}

func TestContainerState(t *testing.T) {
	show(t, func() Element {
		return ContainerQuery(func(scene.Size, *Window, *App) Element { return &keeper{t: t} })
	})
}

func TestContainersKeepTheirState(t *testing.T) {
	hidden, popover := false, false
	x := show(t, func() Element {
		row := Div().Flex()
		if popover {
			row.Child(Deferred(Div().ID("popover").Absolute().Size(10)))
		}
		for i := range 2 {
			c := ContainerQuery(func(scene.Size, *Window, *App) Element {
				return Div().SizeFull().OverflowYScroll().Child(Div().ID("content", i).H(500).ShrinkNone())
			}).W(100).H(100)
			if i == 0 && hidden {
				c.Hidden()
			}
			row.Child(c)
		}
		return row
	})
	x.Scroll(pt(150, 5), pt(0, -30))
	if a, b := x.Bounds("content/0").Y, x.Bounds("content/1").Y; a != 0 || b != -30 {
		t.Errorf("the contents are at %v and %v", a, b)
	}
	hidden = true
	if redraw(x); x.Bounds("content/1").Y != -30 {
		t.Errorf("beside a hidden container the content is at %v", x.Bounds("content/1").Y)
	}
	popover = true
	if redraw(x); x.Bounds("content/1").Y != -30 {
		t.Errorf("beside a popover the content is at %v", x.Bounds("content/1").Y)
	}
}
