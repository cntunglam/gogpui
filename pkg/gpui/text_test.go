package gpui_test

import (
	"strings"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

var (
	pureRed   = [4]float32{1, 0, 0, 1}
	pureGreen = [4]float32{0, 1, 0, 1}
	pureBlue  = [4]float32{0, 0, 1, 1}
)

func TestTextWeightsInherit(t *testing.T) {
	x := show(t, func() Element {
		return Div().FlexCol().ItemsStart().TextSize(20).Children(
			Div().ID("normal").Child(Text("Tiếng Việt")),
			Div().ID("long").Child(Text("Tiếng Việt, Tiếng Việt, Tiếng Việt")),
			Div().FontBold().Child(Div().ID("bold").Child(Text("Tiếng Việt"))),
			Div().FontBold().Child(Div().ID("reset").FontWeight(WeightNormal).Child(Text("Tiếng Việt"))),
			Div().Italic().Child(Div().ID("italic").Child(Text("Tiếng Việt, Tiếng Việt, Tiếng Việt"))),
			Div().FontFamily("No Such Font").Child(Div().ID("unknown").Child(Text("Tiếng Việt"))),
		)
	})
	normal := x.Bounds("normal").W
	if x.Bounds("bold").W <= normal || x.Bounds("reset").W != normal || x.Bounds("unknown").W != normal {
		t.Errorf("widths: normal %v, bold %v, reset %v, unknown family %v", normal, x.Bounds("bold").W, x.Bounds("reset").W, x.Bounds("unknown").W)
	}
	if x.Bounds("italic").W == x.Bounds("long").W {
		t.Error("italic text looks like normal text")
	}
}

func TestTruncate(t *testing.T) {
	const words = "tôi đang gõ tiếng việt với nhiều từ"
	x := show(t, func() Element {
		return Div().W(200).TextSize(10).LineHeight(Rel(1.5)).Children(
			Div().ID("one").W(80).Truncate().Child(Text(words)),
			Div().Flex().Gap(5).Children(
				Div().ID("name").Flex1().Truncate().Child(Text(words)),
				Div().ID("size").ShrinkNone().Child(Text("12 KB")),
			),
			Div().Flex().Children(
				Div().ID("label").TextEllipsis().Child(Text("a short label")),
				Div().WFull().Child(Text("a")),
			),
			Div().Flex().Child(Div().ID("free").Child(Text("a short label"))),
			Div().ID("two").W(80).LineClamp(2).Child(Text(words)),
			Div().ID("short").W(80).LineClamp(2).Child(Text("tôi")),
			Div().ID("cut").W(80).LineClamp(2).TextOverflow("").Child(Text(words)),
			Div().ID("edge").W(80).OverflowHidden().TextOverflow("").Child(Text(words)),
			Div().ID("ellipsis").W(80).TextEllipsis().Child(Text(words)),
		)
	})
	for path, lines := range map[string]float32{"one": 1, "name": 1, "size": 1, "two": 2, "short": 1, "cut": 2, "edge": 1, "ellipsis": 1} {
		if got := x.Bounds(path).H; got != 15*lines {
			t.Errorf("%s is %v high, want %v lines", path, got, lines)
		}
	}
	if whole, kept := x.Bounds("size").W, x.Bounds("label").W; kept != x.Bounds("free").W || kept <= whole {
		t.Errorf("a label shrinks to %v in a row, want %v", kept, x.Bounds("free").W)
	}
	if name, size := x.Bounds("name"), x.Bounds("size"); name.X+name.W+5 != size.X || size.X+size.W != 200 {
		t.Errorf("a long name pushes its neighbor: %v, %v", name, size)
	}
}

func TestTextLines(t *testing.T) {
	x := show(t, func() Element {
		return Div().TextSize(20).LineHeight(Px(40)).TextColor(RGB(0xff0000)).Children(
			Div().Underline().Child(Text("ab")),
			Div().LineThrough().Child(Text("ab")),
			Div().UnderlineColor(RGB(0x0000ff)).UnderlineWavy().Child(Text("ab")),
			Div().Underline().Child(Div().TextUnderline(TextLine{}).Child(Text("ab"))),
			Div().Opacity(0).Underline().Child(Text("ab")),
			Div().W(20).Underline().Child(Text("ab cd")),
		)
	})
	s := x.Scene()
	if len(s.Underlines) != 5 {
		t.Fatalf("%d lines, want 5: %+v", len(s.Underlines), s.Underlines)
	}
	under, through, wavy := s.Underlines[0], s.Underlines[1], s.Underlines[2]
	if under.Color != pureRed || under.Bounds[3] != 2 || under.Wavy != 0 || under.Bounds[1] < 40 || under.Bounds[1] > 80 {
		t.Errorf("underline %+v", under)
	}
	if y := through.Bounds[1] - 80; y < 30 || y > 50 || y+10 > under.Bounds[1] {
		t.Errorf("the line through text is at %v, the underline at %v", y, under.Bounds[1])
	}
	if wavy.Color != pureBlue || wavy.Wavy != 1 || wavy.Bounds[3] != 6 {
		t.Errorf("wavy line %+v", wavy)
	}
	if first, second := s.Underlines[3], s.Underlines[4]; second.Bounds[1]-first.Bounds[1] != 80 {
		t.Errorf("lines of wrapped text at %v and %v", first.Bounds, second.Bounds)
	}
	order := func(i int) uint32 { return s.MonochromeSprites[i].Order }
	if under.Order >= order(0) && under.Bounds[1] < s.MonochromeSprites[0].Bounds[1]+s.MonochromeSprites[0].Bounds[3] {
		t.Error("the underline covers the letters")
	}
	if through.Order <= order(2) {
		t.Error("the line through text is behind the letters")
	}
}

func TestStyledText(t *testing.T) {
	var e *TextElement
	x := show(t, func() Element {
		e = StyledText("ab cd ef",
			TextRun{Len: 3, Color: RGB(0x00ff00), Background: RGB(0x0000ff)},
			TextRun{Len: 2, Weight: WeightBold, Underline: TextLine{Thickness: 1}},
		).Selected(1, 4, RGBA(0xff000080))
		return Div().TextSize(20).TextColor(RGB(0xff0000)).Child(e)
	})
	s := x.Scene()
	var colors [][4]float32
	for _, m := range s.MonochromeSprites {
		colors = append(colors, m.Color)
	}
	want := [][4]float32{pureGreen, pureGreen, pureRed, pureRed, pureRed, pureRed}
	if len(colors) != len(want) {
		t.Fatalf("%d letters", len(colors))
	}
	for i := range want {
		if colors[i] != want[i] {
			t.Errorf("letter %d is %v, want %v", i, colors[i], want[i])
		}
	}
	if len(s.Quads) != 2 || s.Quads[0].Background.Color0 != pureBlue || !(s.Quads[0].Order < s.Quads[1].Order && s.Quads[1].Order < s.MonochromeSprites[1].Order) {
		t.Errorf("background, selection, and text are out of order: %+v", s.Quads)
	}
	l := e.LayoutInfo()
	line := s.Underlines[0].Bounds
	if from, to := l.PositionForIndex(3).X*2, l.PositionForIndex(5).X*2; abs(line[0]-from) > 1 || abs(line[0]+line[2]-to) > 1 {
		t.Errorf("underline %v, want from %v to %v", line, from, to)
	}
}

func abs(v float32) float32 { return max(v, -v) }

func TestTextPositions(t *testing.T) {
	const words = "tôi đang gõ 👍🏽 tiếng việt\nxin chào"
	for _, align := range []func(*DivElement){func(d *DivElement) { d.TextLeft() }, func(d *DivElement) { d.TextCenter() }, func(d *DivElement) { d.TextRight() }} {
		var e *TextElement
		show(t, func() Element {
			e = Text(words)
			return Div().W(100).P(7).TextSize(12).When(true, align).Child(e)
		})
		l := e.LayoutInfo()
		if n := len(l.Paragraph().Lines); n < 3 {
			t.Fatalf("%d lines", n)
		}
		seen := 0
		for i := range len([]rune(words)) + 3 {
			p := l.PositionForIndex(i)
			if p.X < 7 || p.X > 94 {
				t.Errorf("offset %d is at %v", i, p)
			}
			p.Y += l.LineHeight() / 2
			back := l.IndexForPosition(p)
			if q := l.PositionForIndex(back); q.X != p.X || q.Y+l.LineHeight()/2 != p.Y {
				t.Errorf("offset %d comes back as %d", i, back)
			}
			if back == i {
				seen++
			}
		}
		if seen < 25 {
			t.Errorf("only %d offsets come back", seen)
		}
		end := len([]rune(words)) + 2
		if got := l.IndexForPosition(scene.Point{X: 1000, Y: 1000}); got != end {
			t.Errorf("a click behind the text gives %d, want %d", got, end)
		}
		if got := l.IndexForPosition(scene.Point{X: -1000, Y: -1000}); got != 0 {
			t.Errorf("a click before the text gives %d", got)
		}
		if n := len(l.Selection(0, end)); n != len(l.Paragraph().Lines) {
			t.Errorf("%d boxes select %d lines", n, len(l.Paragraph().Lines))
		}
		if l.Selection(3, 3) != nil || l.Selection(5, 3) != nil {
			t.Error("an empty selection has boxes")
		}
	}
}

func TestLongStyledTextIsClipped(t *testing.T) {
	long := strings.Repeat("việt\n", 2000)
	x := show(t, func() Element {
		return Div().H(100).OverflowHidden().Child(StyledText(long, TextRun{Len: len(long), Background: RGB(0xff0000), Underline: TextLine{Thickness: 1}}))
	})
	if s := x.Scene(); len(s.Quads) > 10 || len(s.Underlines) > 10 || len(s.MonochromeSprites) > 100 {
		t.Errorf("%d boxes, %d lines, %d letters for a small part", len(s.Quads), len(s.Underlines), len(s.MonochromeSprites))
	}
}

func TestHoverKeepsTheTextStyleOfTheElement(t *testing.T) {
	var box *DivElement
	x := show(t, func() Element {
		box = Div().ID("a").TextColor(RGB(0xff0000)).
			Hover(func(s *StyleBuilder) { s.TextColor(RGB(0x00ff00)) }).Child(Text("a"))
		return Div().P(50).Child(box)
	})
	x.Hover("a")
	x.RunUntilParked()
	if c := box.OwnTextColor(); c != RGB(0xff0000) {
		t.Errorf("the hover style changed the color of the element to %v", c)
	}
	if c := x.Scene().MonochromeSprites[0].Color; c != pureGreen {
		t.Errorf("under the mouse the text is %v", c)
	}
	x.Move(scene.Point{X: 1, Y: 1})
	x.RunUntilParked()
	if c := x.Scene().MonochromeSprites[0].Color; c != pureRed {
		t.Errorf("after the mouse left the text is %v", c)
	}
}

func TestTruncateInColumns(t *testing.T) {
	const words = "a long line of text without any end"
	for name, build := range map[string]func(e *TextElement) Element{
		"items-start":           func(e *TextElement) Element { return Div().FlexCol().ItemsStart().Child(Div().Truncate().Child(e)) },
		"items-center":          func(e *TextElement) Element { return Div().FlexCol().ItemsCenter().Child(Div().Truncate().Child(e)) },
		"column that truncates": func(e *TextElement) Element { return Div().FlexCol().ItemsStart().Truncate().Child(e) },
		"row that truncates":    func(e *TextElement) Element { return Div().Flex().Truncate().Child(e) },
		"row":                   func(e *TextElement) Element { return Div().Flex().Child(Div().Truncate().Child(e)) },
	} {
		var e *TextElement
		show(t, func() Element {
			e = Text(words)
			return Div().W(80).TextSize(10).Child(build(e))
		})
		if p := e.LayoutInfo().Paragraph(); p.Width > 80 || p.Width < 60 {
			t.Errorf("%s: the text is %v wide in a space of 80", name, p.Width)
		}
	}
}

func TestWrappingMethodsReplaceEachOther(t *testing.T) {
	const words = "enough words for three lines of text here"
	for name, c := range map[string]struct {
		style func(d *DivElement)
		lines int
	}{
		"plain":                   {func(d *DivElement) {}, 3},
		"clamp 0":                 {func(d *DivElement) { d.LineClamp(0) }, 3},
		"clamp -1":                {func(d *DivElement) { d.LineClamp(-1) }, 3},
		"truncate":                {func(d *DivElement) { d.Truncate() }, 1},
		"truncate, wrap":          {func(d *DivElement) { d.Truncate().WrapText() }, 3},
		"truncate, clamp 2":       {func(d *DivElement) { d.Truncate().LineClamp(2) }, 2},
		"clamp 2, truncate":       {func(d *DivElement) { d.LineClamp(2).Truncate() }, 1},
		"ending, clamp 2":         {func(d *DivElement) { d.TextOverflow("!").LineClamp(2) }, 2},
		"clamp 2, ending":         {func(d *DivElement) { d.LineClamp(2).TextOverflow("!") }, 2},
		"parent truncates, wraps": {func(d *DivElement) { d.WrapText() }, 3},
	} {
		var e *TextElement
		show(t, func() Element {
			e = Text(words)
			return Div().W(80).TextSize(10).When(strings.HasPrefix(name, "parent"), func(d *DivElement) { d.Truncate() }).
				Child(Div().When(true, c.style).Child(e))
		})
		if n := len(e.LayoutInfo().Paragraph().Lines); n != c.lines {
			t.Errorf("%s: %d lines, want %d", name, n, c.lines)
		}
	}
	last := func(ending string) [4]float32 {
		x := show(t, func() Element { return Div().W(80).TextSize(10).TextOverflow(ending).LineClamp(1).Child(Text(words)) })
		s := x.Scene().MonochromeSprites
		return s[len(s)-1].Bounds
	}
	if last("") == last("…") {
		t.Error("LineClamp replaces the ending")
	}
	x := show(t, func() Element { return Div().ID("lines").W(80).TextSize(10).Truncate().Child(Text("a\nb")) })
	if h := x.Bounds("lines").H; h > 20 {
		t.Errorf("a truncated text with two lines is %v high", h)
	}
}

func TestRunFields(t *testing.T) {
	const words = "iiWW"
	var plain, e *TextElement
	run := TextRun{}
	x := show(t, func() Element {
		plain, e = Text(words), StyledText(words, run, TextRun{})
		return Div().FlexCol().ItemsStart().TextSize(20).Children(plain, e)
	})
	x.App().UseInstalledFonts(t.TempDir())
	for name, r := range map[string]TextRun{
		"size":   {Size: 30},
		"weight": {Weight: WeightBlack},
		"italic": {Italic: true},
	} {
		r.Len = len(words)
		run = r
		x.Window().Refresh()
		x.RunUntilParked()
		if a, b := plain.LayoutInfo().Paragraph().Width, e.LayoutInfo().Paragraph().Width; a == b {
			t.Errorf("%s changes nothing", name)
		}
	}
}

func TestRunFamily(t *testing.T) {
	var e *TextElement
	x := show(t, func() Element {
		e = StyledText("iiiiWWWW漢", TextRun{Len: 4, Family: "Menlo"}, TextRun{Len: 4, Family: "Menlo"})
		return Div().NoWrap().Child(e)
	})
	x.UseInstalledFonts()
	l := e.LayoutInfo()
	if a, b := l.PositionForIndex(4).X-l.PositionForIndex(0).X, l.PositionForIndex(8).X-l.PositionForIndex(4).X; abs(a-b) > 0.01 {
		t.Errorf("Menlo is not fixed-width: %v and %v", a, b)
	}
}

func TestInheritedTextStyles(t *testing.T) {
	x := show(t, func() Element {
		return Div().TextSize(20).Children(
			Div().TextBg(RGB(0x0000ff)).Child(Div().Child(Text("a"))),
			Div().Opacity(0.5).TextColor(RGB(0xff0000)).Underline().Child(StyledText("b", TextRun{Len: 1, Color: RGB(0x00ff00)})),
			Div().FlexCol().ItemsStart().NoWrap().Children(
				Div().ID("upright").Child(Text("Tiếng Việt, Tiếng Việt, Tiếng Việt, Tiếng Việt")),
				Div().Italic().Children(Div().NotItalic().Flex().Child(Div().ID("back").Child(Text("Tiếng Việt, Tiếng Việt, Tiếng Việt, Tiếng Việt")))),
			),
		)
	})
	s := x.Scene()
	if len(s.Quads) != 1 || s.Quads[0].Background.Color0 != pureBlue {
		t.Errorf("backgrounds %+v", s.Quads)
	}
	half := [4]float32{0, 0.5, 0, 0.5}
	if got := s.MonochromeSprites[1].Color; got != half {
		t.Errorf("a run at half opacity is %v", got)
	}
	if got := s.Underlines[0].Color; got != half {
		t.Errorf("a line at half opacity is %v", got)
	}
	if a, b := x.Bounds("upright").W, x.Bounds("back").W; a != b {
		t.Errorf("text that is not italic is %v wide, upright text %v", b, a)
	}
}

func TestTextIsCenteredInItsLine(t *testing.T) {
	top := func(height float32) float32 {
		x := show(t, func() Element { return Div().TextSize(10).LineHeight(Px(height)).Child(Text("x")) })
		return x.Scene().MonochromeSprites[0].Bounds[1]
	}
	if a, b := top(20), top(60); b-a != 40 {
		t.Errorf("40 points more line height move the text by %v pixels, want 40", b-a)
	}
}

type measuring struct {
	*DivElement
	during func(w *Window)
}

func (m *measuring) Prepaint(w *Window, cx *App, b scene.Bounds) {
	m.DivElement.Prepaint(w, cx, b)
	m.during(w)
}

func TestTextElementTwiceInAFrame(t *testing.T) {
	var again, fresh scene.Size
	show(t, func() Element {
		return &measuring{Div().Size(10), func(w *Window) {
			e, space := Text("the same text"), scene.Size{W: 1000, H: 1000}
			w.LayoutSubtree(Div().Flex().NoWrap().TextSize(10).Child(e), space)
			again = w.LayoutSubtree(Div().Flex().NoWrap().TextSize(40).Child(e), space)
			fresh = w.LayoutSubtree(Div().Flex().NoWrap().TextSize(40).Child(Text("the same text")), space)
		}}
	})
	if again != fresh || fresh.W == 0 {
		t.Errorf("a text used again is %v, a new one %v", again, fresh)
	}
}

// A window draws again when the fonts it needs were found, and when another
// window took the memory of its glyphs.
func TestAppConnectsTheTextSystem(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := platform.NewTestPlatform()
	app := NewApp(p)
	size := float32(20)
	shown, words := true, "漢 ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	var w *Window
	if err := app.Run(func(cx *App) {
		w, _ = cx.OpenWindow(WindowOptions{Size: scene.Size{W: 800, H: 600}}, func(*Window, *Context[screen]) screen {
			return screen{func(*Window, *Context[screen]) Element {
				return Div().When(shown, func(d *DivElement) { d.TextSize(size).NoWrap().Child(Text(words)) })
			}}
		})
	}); err != nil {
		t.Fatal(err)
	}
	p.Step()
	sys := w.TextSystem()
	for start := time.Now(); sys.Searching(); time.Sleep(time.Millisecond) {
		if p.Step(); time.Since(start) > 30*time.Second {
			t.Fatal("the window was not drawn again after the search for fonts")
		}
	}

	if st := (text.Style{Size: 20}); sys.Shape("漢", st).Width == text.NewSystem().Shape("漢", st).Width {
		t.Error("the app does not use the installed fonts")
	}

	for size = 200; size < 330; size += 5 {
		w.Refresh()
		p.Step()
	}
	shown = false
	w.Refresh()
	p.Step()
	if p.Pending() {
		t.Fatal("the window draws without a reason")
	}
	for range 4 {
		a, sc := sys.NewAtlas(), &scene.Scene{}
		for i := range 40 {
			a.Begin(sc, 1)
			a.Draw(sys.Shape(words, text.Style{Size: 300 + float32(i)}), 0, 600, pureRed, scene.Bounds{W: 1e5, H: 1e5})
		}
	}
	if !p.Pending() {
		t.Error("the window does not draw again after it lost glyphs")
	}
}

func TestBoxIsAsHighAsItsLines(t *testing.T) {
	for width := float32(30); width < 200; width += 0.37 {
		var e *TextElement
		x := show(t, func() Element {
			e = Text("tôi đang gõ tiếng việt với nhiều từ khác nhau")
			return Div().TextSize(10).LineHeight(Px(10)).Child(Div().Flex().Child(Div().ID("box").MaxW(Px(width)).Child(e)))
		})
		if h, n := x.Bounds("box").H, len(e.LayoutInfo().Paragraph().Lines); h != float32(10*n) {
			t.Fatalf("at a width of %v the box is %v high for %d lines", width, h, n)
		}
	}
}
