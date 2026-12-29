package gpui_test

import (
	"fmt"
	"math"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

func show(t testing.TB, build func() Element) *gpuitest.Test[screen] {
	t.Helper()
	return open(t, func(*Window, *Context[screen]) Element { return build() })
}

func bounds(x, y, w, h float32) scene.Bounds { return scene.Bounds{X: x, Y: y, W: w, H: h} }

func TestDivLayout(t *testing.T) {
	x := show(t, func() Element {
		return Div().ID("root").Flex().SizeFull().P(10).Gap(5).Child(nil).Children(
			Div().ID("side").W(100),
			Div().ID("main").Flex1().Children(
				Div().ID("row", 1).H(20),
				Div().ID("row", 2).H(Rel(0.5)).Mx(8),
			),
			Div().ID("gone").Hidden().Child(Div().ID("inside")),
		)
	})
	for path, want := range map[string]scene.Bounds{
		"root": bounds(0, 0, 400, 300), "side": bounds(10, 10, 100, 280), "main": bounds(115, 10, 275, 280),
		"row/1": bounds(115, 10, 275, 20), "row/2": bounds(123, 30, 259, 140),
	} {
		if got := x.Bounds(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
	if got := x.Bounds("root", "main", "row/2"); got.X != 123 {
		t.Errorf("a longer path finds %v", got)
	}
	if _, err := x.Window().FindElement(ElementID{Name: "inside"}); err == nil {
		t.Error("a hidden element was laid out")
	}
}

func TestSharedEdges(t *testing.T) {
	x := show(t, func() Element {
		return Div().Flex().Children(Div().ID("a").W(10.25).H(10), Div().ID("b").W(10.25).H(10), Div().ID("c").W(10.25).H(10))
	})
	a, b, c := x.Bounds("a"), x.Bounds("b"), x.Bounds("c")
	if a.X+a.W != b.X || b.X+b.W != c.X {
		t.Errorf("gaps between %v, %v, %v", a, b, c)
	}
	for _, v := range []float32{a.W, b.X, b.W, c.X, c.W} {
		if v*2 != float32(math.Trunc(float64(v*2))) {
			t.Errorf("%v is not on a physical pixel", v)
		}
	}
}

func TestTextInherits(t *testing.T) {
	other := *text.DefaultFont()
	x := show(t, func() Element {
		return Div().TextColor(RGB(0xff0000)).TextSize(20).Children(
			Text("a"),
			Div().TextSize(10).Font(&other).Child(Text("a")),
			Div().TextColor(RGB(0x00ff00)).Child(Div().Child(Text("a"))),
			Text("a"),
		)
	})
	s := x.Scene().MonochromeSprites
	if len(s) != 4 {
		t.Fatalf("%d glyphs", len(s))
	}
	red, green := [4]float32{1, 0, 0, 1}, [4]float32{0, 1, 0, 1}
	if s[0].Color != red || s[1].Color != red || s[2].Color != green || s[3].Color != red {
		t.Errorf("colors %v %v %v %v", s[0].Color, s[1].Color, s[2].Color, s[3].Color)
	}
	if !(s[1].Bounds[3] < s[0].Bounds[3]*0.7) || s[2].Bounds[3] != s[0].Bounds[3] {
		t.Errorf("heights %v %v %v", s[0].Bounds[3], s[1].Bounds[3], s[2].Bounds[3])
	}
}

func TestTextLayout(t *testing.T) {
	const words = "tôi đang gõ tiếng việt"
	x := show(t, func() Element {
		return Div().TextSize(10).LineHeight(Rel(1.5)).Children(
			Div().ID("wide").Child(Text(words)),
			Div().ID("narrow").W(45).Child(Text(words)),
			Div().ID("one line").W(60).NoWrap().Child(Text(words)),
			Div().Flex().Children(Div().ID("left").W(380).ShrinkNone(), Div().ID("squeezed").Child(Text("tôi đang"))),
			Div().Flex().Child(Div().ID("fits").Child(Text(words))),
			Div().ID("empty").Child(Text("")),
		)
	})
	for path, lines := range map[string]float32{"wide": 1, "narrow": 3, "one line": 1, "squeezed": 2, "fits": 1, "empty": 1} {
		if got := x.Bounds(path).H; got != lines*15 {
			t.Errorf("%s is %v high, want %v lines of 15", path, got, lines)
		}
	}
}

func TestTextAlign(t *testing.T) {
	at := func(align func(*DivElement)) float32 {
		x := show(t, func() Element { return Div().W(100).When(true, align).Child(Text("l")) })
		return x.Scene().MonochromeSprites[0].Bounds[0]
	}
	left, center, right := at(func(d *DivElement) { d.TextLeft() }), at(func(d *DivElement) { d.TextCenter() }), at(func(d *DivElement) { d.TextRight() })
	if !(left < 10 && center > 90 && center < 110 && right > 185 && right < 200) {
		t.Errorf("glyph at %v, %v, %v", left, center, right)
	}
}

func TestPaintOrder(t *testing.T) {
	x := show(t, func() Element {
		return Div().Size(100).Bg(White).Border(2).BorderColor(Red).Rounded(8).
			Shadow(BoxShadow{Color: Black, Blur: 4, Offset: scene.Point{Y: 1}}, BoxShadow{Color: Blue, Blur: 2, Spread: 3, Inset: true}).
			Child(Div().Absolute().Inset(-2).Bg(Green))
	})
	s := x.Scene()
	if len(s.Quads) != 3 || len(s.Shadows) != 2 {
		t.Fatalf("%d quads and %d shadows", len(s.Quads), len(s.Shadows))
	}
	var drop, inset scene.Shadow
	for _, sh := range s.Shadows {
		if sh.Inset == 1 {
			inset = sh
		} else {
			drop = sh
		}
	}
	bg, child, border := s.Quads[0], s.Quads[1], s.Quads[2]
	if !(drop.Order < bg.Order && bg.Order < inset.Order && inset.Order < child.Order && child.Order < border.Order) {
		t.Errorf("orders: shadow %d, background %d, inset %d, child %d, border %d", drop.Order, bg.Order, inset.Order, child.Order, border.Order)
	}
	if border.BorderWidths != [4]float32{4, 4, 4, 4} || border.Background.Color0[3] != 0 || border.CornerRadii != [4]float32{16, 16, 16, 16} {
		t.Errorf("border = %+v", border)
	}
	if drop.BlurRadius != 8 || drop.Bounds != [4]float32{0, 2, 200, 200} || inset.Bounds != [4]float32{6, 6, 188, 188} || inset.CornerRadii[0] != 10 {
		t.Errorf("shadows = %+v, %+v", drop, inset)
	}
}

func TestOverflowHidden(t *testing.T) {
	build := func(f func(*DivElement)) [4]float32 {
		x := show(t, func() Element {
			return Div().Size(100).M(10).Border(5).P(7).When(true, f).Child(Div().ShrinkNone().Size(500).Bg(Red))
		})
		return x.Scene().Quads[0].ContentMask
	}
	for name, c := range map[string]struct {
		f    func(*DivElement)
		want [4]float32
	}{
		"both": {func(d *DivElement) { d.OverflowHidden() }, [4]float32{30, 30, 180, 180}},
		"x":    {func(d *DivElement) { d.OverflowXHidden() }, [4]float32{30, 0, 180, 600}},
		"none": {func(*DivElement) {}, [4]float32{0, 0, 800, 600}},
	} {
		if got := build(c.f); got != c.want {
			t.Errorf("%s: mask %v, want %v", name, got, c.want)
		}
	}
}

func TestOpacity(t *testing.T) {
	x := show(t, func() Element {
		return Div().Opacity(0.5).Child(Div().Opacity(0.5).Size(50).Bg(White).Border(1).BorderColor(White).ShadowSm().TextColor(White).Child(Text("a")))
	})
	s := x.Scene()
	for name, got := range map[string]float32{
		"background": s.Quads[0].Background.Color0[3], "border": s.Quads[1].BorderColor[3], "text": s.MonochromeSprites[0].Color[3], "shadow": s.Shadows[0].Color[3] * 10,
	} {
		if math.Abs(float64(got)-0.25) > 0.001 {
			t.Errorf("%s has alpha %v, want 0.25", name, got)
		}
	}
}

func TestWhen(t *testing.T) {
	x := show(t, func() Element {
		return Div().ID("a").When(false, func(*DivElement) { t.Error("called") }).When(true, func(d *DivElement) { d.W(7) })
	})
	if got := x.Bounds("a").W; got != 7 {
		t.Errorf("width %v", got)
	}
}

func TestRoot(t *testing.T) {
	x := show(t, func() Element { return Div().ID("a").Size(Rel(0.5)).Border(0.1).BorderColor(Red) })
	if got := x.Bounds("a"); got != bounds(0, 0, 200, 150) {
		t.Errorf("bounds %v", got)
	}
	if got := x.Scene().Quads[0].BorderWidths[0]; got != 1 {
		t.Errorf("a thin border is %v pixels wide, want 1", got)
	}
}

func TestColors(t *testing.T) {
	for _, c := range []struct{ got, want Color }{
		{RGB(0xff8000), Color{1, 128. / 255, 0, 1}}, {RGBA(0x00ff0080), Color{0, 1, 0, 128. / 255}},
		{HSLA(0, 1, 0.5, 1), Red}, {HSLA(1./3, 1, 0.25, 1), Green}, {HSLA(2./3, 1, 0.5, 0.5), Blue.Opacity(0.5)}, {HSLA(7, 0, 1, 1), White},
	} {
		for i := range c.got {
			if math.Abs(float64(c.got[i]-c.want[i])) > 0.001 {
				t.Errorf("got %v, want %v", c.got, c.want)
				break
			}
		}
	}
	x := show(t, func() Element { return Div().Size(10).Opacity(0.5).BgFill(Slash(Red, 3, 4)) })
	if b := x.Scene().Quads[0].Background; b.Params != [2]float32{6, 8} || b.Color0 != [4]float32{0.5, 0, 0, 0.5} {
		t.Errorf("slash = %+v", b)
	}
}

// tree1000 is 1,000 elements: 142 rows with an icon, two texts, and a button.
func tree1000() Element {
	root := Div().SizeFull().FlexCol().OverflowHidden().Bg(White).TextSize(12)
	for i := range 142 {
		root.Child(Div().ID("row", i).Flex().ItemsCenter().Gap(8).Px(8).Py(2).Border(1).BorderColor(Black).
			Hover(func(s *StyleBuilder) { s.Bg(Blue) }).
			Child(Div().Size(12).Rounded(3).Bg(Red)).
			Child(Div().Flex1().Child(Text("Tiếng Việt"))).
			Child(Div().Px(6).Rounded(4).Bg(Green).Child(Text("Open"))))
	}
	return root
}

func TestTreeAllocations(t *testing.T) {
	x := show(t, tree1000)
	x.Resize(scene.Size{W: 400, H: 4000}, 2)
	for range 3 {
		redraw(x)
	}
	if n := testing.AllocsPerRun(50, func() { redraw(x) }); n >= 100 {
		t.Errorf("%v allocations per frame, want fewer than 100", n)
	}
}

func BenchmarkTree1000(b *testing.B) {
	x := show(b, tree1000)
	x.Resize(scene.Size{W: 400, H: 4000}, 2) // every row is visible
	if n := len(x.Scene().Quads); n < 3*142 {
		b.Fatalf("only %d quads", n)
	}
	b.ReportAllocs()
	for b.Loop() {
		redraw(x)
	}
}

// Text that every frame shows is shaped only once, however much there is.
func BenchmarkWrappedTexts5000(b *testing.B) {
	texts := make([]string, 5000)
	for i := range texts {
		texts[i] = fmt.Sprintf("Row %d has enough words to need two lines", i)
	}
	x := show(b, func() Element {
		d := Div().W(200)
		for _, s := range texts {
			d.Child(Text(s))
		}
		return d
	})
	redraw(x)
	for b.Loop() {
		redraw(x)
	}
}
