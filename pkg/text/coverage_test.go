package text

import (
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/go-text/typesetting/font"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// Every character of the emoji font can be seen, also where it asks for text.
func TestSymbolsAreDrawn(t *testing.T) {
	NewSystem().Shape("a", normal)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	s := installedSystem(t)
	emoji := s.openEmoji()
	if emoji == nil {
		t.Skip("this machine has no color emoji")
	}
	if missing(s.Shape("\u0378", normal)) != 1 {
		t.Error("a character that no font has is not a box")
	}
	a := s.NewAtlas()
	var sc scene.Scene
	for r := rune(0xa9); r < 0x1fb00; r++ {
		if _, ok := emoji.NominalGlyph(r); !ok || invisible(r) || r == 0x20e3 || r == 0x2002 || r == 0x2003 {
			continue
		}
		for _, text := range []string{string(r), string(r) + "\ufe0e"} {
			l := s.Shape(text, Style{Size: 20})
			frame(a, &sc, 1, l)
			box := missing(l) > 0
			for _, g := range l.glyphs {
				family, _ := s.fontMap().FontMetadata(g.face.Font)
				box = box || strings.Contains(family, "lastresort")
			}
			if half := unicode.Is(unicode.Regional_Indicator, r); box != half || len(sc.MonochromeSprites)+len(sc.PolychromeSprites) == 0 {
				t.Errorf("%+q: %d sprites, box %v", text, len(sc.MonochromeSprites)+len(sc.PolychromeSprites), box)
			}
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if used := int(after.HeapAlloc) - int(before.HeapAlloc); used > 100<<20 {
		t.Errorf("symbols use %d bytes of memory", used)
	}
	runtime.KeepAlive(s)
}

func TestControlCharacters(t *testing.T) {
	s := NewSystem()
	space := s.Shape("a b", normal).Width - s.Shape("ab", normal).Width
	for _, c := range []struct {
		text  string
		extra float32
	}{{"a\tb", tabSpaces * space}, {"a\rb", 0}, {"a\x1bb", 0}, {"a\x7fb", 0}, {"a\x00b", 0}, {"a\u0085b", 0}, {"a\u009fb", 0}, {"a\u2028b", 0}, {"a\u2029b", 0}} {
		l := s.Shape(c.text, normal)
		// Neighbors of a control character are not kerned.
		if got := l.Width - s.Shape("a", normal).Width - s.Shape("b", normal).Width; abs(got-c.extra) > 0.2 || len(l.glyphs) != 2 || len(l.stops) != 4 {
			t.Errorf("%q: %v extra width, want %v; %d glyphs, %d stops", c.text, got, c.extra, len(l.glyphs), len(l.stops))
		}
	}
}

func TestLongRunLength(t *testing.T) {
	s := NewSystem()
	var sc scene.Scene
	a := s.NewAtlas()
	runs := []Run{{Len: 1, Style: normal, Color: [4]float32{1, 0, 0, 1}}, {Len: math.MaxInt, Style: normal, Color: [4]float32{0, 1, 0, 1}}, {Style: normal}}
	a.Begin(&sc, 1)
	a.DrawRuns(s.Layout("abc", runs, Limits{Width: 100}), 0, runs, 0, 50, page)
	for i, want := range []Run{runs[0], runs[1], runs[1]} {
		if got := sc.MonochromeSprites[i].Color; got != want.Color {
			t.Errorf("letter %d is %v", i, got)
		}
	}
}

func TestSpacesAtTheEndNeedNoEllipsis(t *testing.T) {
	s := NewSystem()
	width := s.Shape("hello", normal).Width + 1
	for _, l := range []Limits{{Lines: 1}, {NoWrap: true}} {
		l.Width, l.Ellipsis = width, "…"
		if p := s.Fit("hello   ", normal, l); p.Lines[0].key.text != "hello" {
			t.Errorf("%+v: %q", l, p.Lines[0].key.text)
		}
		if p := s.Fit("hello   you", normal, l); p.Lines[0].key.text == "hello" {
			t.Errorf("%+v: hidden text without an ellipsis", l)
		}
		l.Width, l.Lines = 100, 1
		for _, text := range []string{"abc\n", "abc\r\n", "abc\n\n", "abc\n  "} {
			if p := s.Fit(text, normal, l); p.Lines[0].key.text != "abc" {
				t.Errorf("%+v: %q ends as %q", l, text, p.Lines[0].key.text)
			}
		}
		if p := s.Fit("abc\n\nd", normal, l); p.Lines[0].key.text != "abc…" {
			t.Errorf("%+v: a hidden line without an ellipsis", l)
		}
	}
}

func TestSelectHiddenText(t *testing.T) {
	s := NewSystem()
	const text = "hello world and more\nsecond"
	p := s.Fit(text, normal, Limits{Width: 60, NoWrap: true, Ellipsis: "…"})
	l, hidden := p.Lines[0], p.rows[0].end
	for _, c := range []struct {
		start, end int
		marked     bool
	}{{hidden, 20, true}, {hidden + 1, 20, true}, {15, 18, true}, {21, 25, false}, {22, 27, false}} {
		got := p.Selection(nil, 0, c.start, c.end)
		if marked := len(got) == 1 && got[0].Right == l.Width && got[0].Left < l.Width; marked != c.marked {
			t.Errorf("selecting %d to %d gives %v on a line of %v", c.start, c.end, got, l.Width)
		}
	}
	long := s.Fit(text, normal, Limits{Width: 60, NoWrap: true, Ellipsis: "..."})
	end := long.rows[0].end
	if got := long.Selection(nil, 0, 0, end+1); len(got) != 1 || got[0].Right != long.Lines[0].Width {
		t.Errorf("an ending of three letters is marked in part: %v", got)
	}
	if got := p.Selection(nil, 1, 21, 27); len(got) != 1 {
		t.Errorf("the second line gives %v", got)
	}
}

func TestFamilyWithoutLetters(t *testing.T) {
	s := installedSystem(t)
	inter := s.Shape("abc", normal)
	for _, family := range []string{"Zapf Dingbats", "Apple Braille", "Apple Color Emoji"} {
		if l := s.Shape("abc", Style{Size: 14, Family: family}); l.Width != inter.Width {
			t.Errorf("letters in %s are %v wide, in Inter %v", family, l.Width, inter.Width)
		}
	}
	if _, ok := s.fontMap().FindSystemFont("Zapf Dingbats"); !ok {
		t.Skip("this machine has no Zapf Dingbats")
	}
	l := s.Shape("\u2714", Style{Size: 14, Family: "Zapf Dingbats"})
	if family, _ := s.fontMap().FontMetadata(l.glyphs[0].face.Font); family != font.NormalizeFamily("Zapf Dingbats") {
		t.Errorf("a check mark comes from %q", family)
	}
}

func TestJapaneseUsesOneFont(t *testing.T) {
	s := installedSystem(t)
	first := func(text string) *face { return s.Shape(text, normal).glyphs[0].face }
	kana := first("これは日本語です")
	if first("日本語テスト") != kana {
		t.Error("Japanese text that starts with Han characters has another font")
	}
	if first("中文") == kana {
		t.Skip("this machine has one font for both languages")
	}
	p := s.Wrap("日本語日本語日本語テスト", normal, 45)
	for i, l := range p.Lines {
		if l.glyphs[0].face != kana {
			t.Errorf("line %d has another font", i)
		}
	}
}

type countingFile struct{ reads int }

func (f *countingFile) ReadAt([]byte, int64) (int, error) { f.reads++; return 0, errEmoji }

func TestMissingPictureIsReadOnce(t *testing.T) {
	var logged strings.Builder
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(old)
	s := emojiSystem(t)
	file := &countingFile{}
	s.emoji.emoji.file = file
	l := s.Shape("😀👍", normal)
	a := s.NewAtlas()
	var sc scene.Scene
	frame(a, &sc, 1, l)
	reads := file.reads
	for range 10 {
		frame(a, &sc, 1, l)
	}
	if file.reads != reads || strings.Count(logged.String(), "\n") != 1 {
		t.Errorf("%d reads, then %d; log: %s", reads, file.reads-reads, &logged)
	}
}

func TestInstalledFontsCanComeLater(t *testing.T) {
	s := NewSystem()
	s.Shape("漢", normal)
	s.Shape("a", Style{Size: 14, Family: "Menlo"})
	for range 2 {
		done := make(chan bool, 1)
		s.UseInstalledFonts(t.TempDir(), func() { done <- true })
		if missing(s.Shape("漢", normal)) == 1 && !s.Searching() {
			t.Fatal("no search was started")
		}
		early := s.Shape("a", Style{Size: 14, Family: "Menlo"}).Width
		<-done
		if n := missing(s.Shape("漢", normal)); n != 0 || s.Searching() {
			t.Errorf("%d missing letters after the search", n)
		}
		if _, ok := s.fontMap().FindSystemFont("Menlo"); ok && s.Shape("a", Style{Size: 14, Family: "Menlo"}).Width == s.Shape("a", normal).Width {
			t.Errorf("a family asked for early stays Inter, %v wide", early)
		}
	}
	s.UseInstalledFonts(t.TempDir(), func() {}) // while one search may run
	s.Shape("漢", normal)
	done := make(chan bool, 1)
	s.UseInstalledFonts(t.TempDir(), func() { done <- true })
	s.Shape("漢", normal)
	<-done
}

func TestManyRuns(t *testing.T) {
	const n = 20000
	s, runs := NewSystem(), make([]Run, n)
	for i := range runs {
		runs[i] = Run{Len: 2, Style: Style{Size: 14, Weight: WeightNormal + 100*Weight(i%2)}}
	}
	start := time.Now()
	s.Layout(strings.Repeat("a ", n), runs, Limits{Width: 400})
	if d := time.Since(start); d > 5*time.Second && !testing.Short() { // make test uses -short with the race detector
		t.Errorf("%d runs take %v", n, d)
	}
	st := s.styled(strings.Repeat("a ", n), runs)
	for _, at := range []int{0, 1, 2, 777, 2*n - 1} {
		if f, end := st.fontAt(at); end != at/2*2+2 || f != s.fontOf(runs[at/2].Style) {
			t.Errorf("the run at %d ends at %d", at, end)
		}
	}
}

func TestWindowsShareTheBudget(t *testing.T) {
	s := NewSystem()
	var atlases []*Atlas
	for range 80 {
		atlases = append(atlases, s.NewAtlas())
	}
	if n := s.AtlasBytes(); n != 0 {
		t.Errorf("windows without text use %d bytes", n)
	}
	for i, a := range atlases {
		var sc scene.Scene
		if frame(a, &sc, 1, s.Shape("a", normal)); len(sc.MonochromeSprites) != 1 {
			t.Errorf("window %d shows no text", i)
		}
	}
}

func TestStylesAreForgotten(t *testing.T) {
	s := NewSystem()
	a := s.NewAtlas()
	var sc scene.Scene
	for i := range 5000 {
		frame(a, &sc, 1, s.Shape("a", Style{Size: 14, Weight: Weight(i%900 + 1)}))
		s.Fit("a b", normal, Limits{Width: 10, Lines: i})
	}
	if n := max(len(s.faces), len(s.typefaces), len(s.limits)); n > maxStyles+2 {
		t.Errorf("%d styles are remembered", n)
	}
}

func TestEmojiAdvance(t *testing.T) {
	s := emojiSystem(t)
	for size, want := range map[float32]float32{0: 0, 16: 21, 20: 23, 32: 32} {
		if got := s.Shape("😀", Style{Size: size}).Width; abs(got-want) > 0.01 {
			t.Errorf("at %v points an emoji is %v wide, want %v", size, got, want)
		}
	}
}

func TestColorSheetFollowsTheAtlas(t *testing.T) {
	s := emojiSystem(t)
	a, l := s.NewAtlas(), s.Shape("😀", normal)
	var sc scene.Scene
	emoji := func() int {
		return len(slices.DeleteFunc(slices.Clone(sc.Uploads), func(u scene.AtlasUpload) bool { return u.Kind != scene.AtlasPolychrome }))
	}
	frame(a, &sc, 1, l)
	if frame(a, &sc, 1, l); emoji() != 0 {
		t.Error("an emoji is uploaded in every frame")
	}
	sc.AtlasLost = true
	if frame(a, &sc, 1, l); emoji() != 1 {
		t.Error("a lost emoji is not uploaded again")
	}
	frame(a, &sc, 2, l)
	if n := len(a.color.entries); n != 1 || emoji() != 1 {
		t.Errorf("%d emoji stay after the scale changed", n)
	}
}

func TestDraws(t *testing.T) {
	s := NewSystem()
	fc := s.mainFace(s.fontOf(normal))
	id, _ := fc.NominalGlyph('b')
	*fc.ink(id) = inkNone // as in a font that has only pictures
	if !fc.draws('a') || fc.draws('b') || !fc.draws(' ') || fc.draws('漢') {
		t.Error("draws does not tell which characters can be seen")
	}
}

func TestEllipsisAfterALargeLetter(t *testing.T) {
	s := NewSystem()
	const text = "A small letters follow here and go on for a while"
	p := s.Layout(text, []Run{{Len: 1, Style: Style{Size: 60}}, {Style: Style{Size: 10}}}, Limits{Width: 150, NoWrap: true, Ellipsis: "…"})
	if w := p.Width; w > 150.01 || w < 138 {
		t.Errorf("the line is %v wide in a space of 150", w)
	}
}

func TestEllipsisAloneBelongsToOneRun(t *testing.T) {
	s := NewSystem()
	p := s.Layout("ab cd ef", []Run{{Len: 3, Style: normal}, {Style: normal}}, Limits{Width: 20, Lines: 2, Ellipsis: "…"})
	if got := p.Lines[1].key.text; got != "…" {
		t.Fatalf("the second line is %q", got)
	}
	if a, b := p.BytesOnLine(nil, 1, 0, 3), p.BytesOnLine(nil, 1, 3, 8); len(a) != 0 || len(b) != 1 {
		t.Errorf("the first run has %v, the second %v", a, b)
	}
}

func TestFallbackFollowsTheWeight(t *testing.T) {
	s := installedSystem(t)
	l := s.Layout("漢漢", []Run{{Len: 3, Style: normal}, {Style: bold}}, Limits{Width: 100}).Lines[0]
	if l.glyphs[1].face != s.Shape("漢", bold).glyphs[0].face || l.glyphs[0].face == l.glyphs[1].face {
		t.Error("bold letters use the font of the normal ones before them")
	}
}

func TestBundledFontsOnly(t *testing.T) {
	s := installedSystem(t)
	for range 2 {
		if missing(s.Shape("漢", normal)) != 0 {
			t.Error("the installed fonts are not used")
		}
		s.UseBundledFonts()
		if l := s.Shape("漢😀", normal); missing(l) != 2 || s.Searching() {
			t.Errorf("%d missing letters, want 2", missing(l))
		}
		done := make(chan bool, 1)
		s.UseInstalledFonts(t.TempDir(), func() { done <- true })
		s.Shape("漢", normal)
		<-done
	}
}
