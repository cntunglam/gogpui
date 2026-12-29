package text

import (
	"strings"
	"testing"

	"github.com/go-text/typesetting/language"
	"golang.org/x/text/unicode/norm"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// installedSystem returns a System that has finished its search for fonts.
func installedSystem(t *testing.T) *System {
	t.Helper()
	s, done := NewSystem(), make(chan bool, 1)
	s.UseInstalledFonts(t.TempDir(), func() { done <- true })
	s.fontMap()
	<-done
	s.refresh()
	return s
}

// Chinese characters beside Japanese ones come from a font of the same look.
func TestChineseBesideJapanese(t *testing.T) {
	s := installedSystem(t)
	m := s.fontMap()
	if s.resolve(m, '这', Style{Weight: WeightNormal}, language.Han, "Hiragino Sans GB") == nil {
		t.Skip("no Chinese font is installed")
	}
	for _, w := range []Weight{WeightNormal, WeightBold} {
		for _, g := range s.Shape("你好世界这段是中文，こんにちは", Style{Size: 20, Weight: w}).glyphs {
			if family, _ := m.FontMetadata(g.face.Font); !strings.HasPrefix(family, "hiragino") && !strings.HasPrefix(family, "pingfang") {
				t.Errorf("weight %d: a character is drawn with %q", w, family)
			}
		}
	}
}

// Signs come from the font of the letters that they belong to.
func TestSignsBesideChinese(t *testing.T) {
	s := installedSystem(t)
	m := s.fontMap()
	if s.resolve(m, '这', Style{Weight: WeightNormal}, language.Han, "Hiragino Sans GB") == nil {
		t.Skip("no Chinese font is installed")
	}
	family := func(g glyph) string { name, _ := m.FontMetadata(g.face.Font); return name }
	want := family(s.Shape("这", Style{Size: 20}).glyphs[0])
	for _, text := range []string{"【重要】通知：直接", "（这是）", "《红楼梦》这是", "，这是", "１２这是", "这是。", "【】"} {
		for i, g := range s.Shape(text, Style{Size: 20}).glyphs {
			if got := family(g); got != want {
				t.Errorf("%s: glyph %d comes from %q, letters from %q", text, i, got, want)
			}
		}
	}
	line := s.Shape("「です」", Style{Size: 20}).glyphs
	if a, b := family(line[0]), family(line[1]); a != b {
		t.Errorf("a Japanese bracket comes from %q, letters from %q", a, b)
	}
}

func TestScriptOfSigns(t *testing.T) {
	for _, c := range []struct {
		text string
		at   int
		want language.Script
	}{
		{"「한글", 0, language.Hangul}, {"한글。", 2, language.Hangul}, {"한글。这", 2, language.Han},
		{"这 abc 。", 6, language.Han}, {"abc。", 3, language.Han}, {"→", 0, language.Common},
		{"这。한글。", 4, language.Hangul}, {"한。这。글 →", 6, language.Hangul},
	} {
		runes := []rune(c.text)
		var s scripts
		if got := s.find(runes, c.at, c.at+1); got != c.want {
			t.Errorf("%s: sign %d belongs to %v, want %v", c.text, c.at, got, c.want)
		}
		var steps scripts // asked for each sign on the way
		var got language.Script
		for i := range c.at + 1 {
			if sc := strongScript(runes[i : i+1]); sc == language.Common {
				got = steps.find(runes, i, i+1)
			}
		}
		if got != c.want {
			t.Errorf("%s: sign %d belongs to %v after the ones before, want %v", c.text, c.at, got, c.want)
		}
	}
}

func missing(l *Line) (n int) {
	for _, g := range l.glyphs {
		if g.id == 0 {
			n++
		}
	}
	return n
}

func TestWeights(t *testing.T) {
	s := NewSystem()
	last := float32(0)
	for _, w := range []Weight{WeightLight, WeightNormal, WeightMedium, WeightSemibold, WeightBold, WeightBlack} {
		l := s.Shape("Tiếng Việt nặng", Style{Size: 20, Weight: w})
		if l.Width <= last {
			t.Errorf("weight %d is %v wide, the lighter one %v", w, l.Width, last)
		}
		last = l.Width
	}
	if s.Shape("a", Style{Size: 20}) != s.Shape("a", Style{Size: 20, Weight: WeightNormal, Family: Inter}) {
		t.Error("the default style and its explicit form are shaped apart")
	}
	upright, italic := s.Shape("a", Style{Size: 20}), s.Shape("a", Style{Size: 20, Italic: true})
	if upright.glyphs[0].face.Font == italic.glyphs[0].face.Font {
		t.Error("italic text uses the upright font")
	}
	for _, w := range []Weight{1, 1000, 65535} {
		if l := s.Shape("a", Style{Size: 20, Weight: w}); l.Width <= 0 {
			t.Errorf("weight %d is %v wide", w, l.Width)
		}
	}
}

// Glyphs of two weights share an atlas but not a place in it.
func TestWeightsInAtlas(t *testing.T) {
	s := NewSystem()
	var sc scene.Scene
	frame(s.NewAtlas(), &sc, 2, s.Shape("a", Style{Size: 20}), s.Shape("a", Style{Size: 20, Weight: WeightBold}))
	if n := len(sc.Uploads); n != 2 {
		t.Errorf("%d uploads for two weights of a letter", n)
	}
}

func TestFamilies(t *testing.T) {
	s := installedSystem(t)
	width := func(text string, st Style) float32 { return s.Shape(text, st).Width }
	menlo := Style{Size: 20, Family: "Menlo"}
	if _, ok := s.fontMap().FindSystemFont("Menlo"); !ok {
		t.Skip("this machine has no Menlo")
	}
	if a, b := width("iiii", menlo), width("WWWW", menlo); a != b {
		t.Errorf("Menlo is not fixed-width: %v and %v", a, b)
	}
	if a, b := s.Shape("a", menlo), s.Shape("a", Style{Size: 20, Family: "Menlo", Weight: WeightBold}); a.glyphs[0].face.Font == b.glyphs[0].face.Font {
		t.Error("bold Menlo uses the regular font")
	}
	if a, b := width("iiii", Style{Size: 20, Family: "No Such Font"}), width("iiii", Style{Size: 20}); a != b {
		t.Errorf("an unknown family is %v wide, Inter %v", a, b)
	}
	// Menlo lacks some letters; a decomposed text looks like the composed one.
	const text = "tiếng Việt ưỡng"
	a, b := s.Shape(norm.NFC.String(text), menlo), s.Shape(norm.NFD.String(text), menlo)
	if missing(a)+missing(b) != 0 || a.Width != b.Width {
		t.Errorf("composed: %v wide, %d missing; decomposed: %v wide, %d missing", a.Width, missing(a), b.Width, missing(b))
	}
}

func TestFallback(t *testing.T) {
	s, st := installedSystem(t), Style{Size: 20}
	upright := s.mainFace(s.fontOf(st))
	for _, text := range []string{"漢字 việt", "你好世界", "カタカナ", "한국어", "ภาษาไทย", "العربية", "हिन्दी", "עברית", "→ ✓ ∑", "mix 漢 한 ไ ا end"} {
		l := s.Shape(text, st)
		if n := missing(l); n != 0 || len(l.glyphs) == 0 {
			t.Errorf("%q: %d of %d glyphs are missing", text, n, len(l.glyphs))
		}
		last := float32(-1)
		for _, p := range l.stops {
			if p.x < last && !l.turns {
				t.Errorf("%q: caret positions %v", text, l.stops)
				break
			}
			last = p.x
		}
	}
	l := s.Shape("漢việt", st)
	if l.glyphs[0].face == upright {
		t.Error("Inter drew a Chinese letter")
	}
	for _, g := range l.glyphs[1:] {
		if g.face != upright {
			t.Error("a Vietnamese letter is not drawn with Inter")
		}
	}
	// One font for a whole word.
	word := s.Shape("漢字漢字かな", st)
	for _, g := range word.glyphs {
		if g.face != word.glyphs[0].face {
			t.Error("a word changes its font")
			break
		}
	}
	if n := testing.AllocsPerRun(20, func() { s.Shape("漢việt", st) }); n != 0 {
		t.Errorf("%v allocations for cached text", n)
	}
}

func TestFallbackArrivesLate(t *testing.T) {
	s, st, done := NewSystem(), Style{Size: 20}, make(chan bool, 1)
	s.UseInstalledFonts(t.TempDir(), func() { done <- true })
	s.Shape("only Latin, tiếng Việt", st)
	if s.installed.search != searchIdle {
		t.Error("Latin text started the search for fonts")
	}
	early := s.Wrap("漢字", st, 300)
	<-done
	late := s.Wrap("漢字", st, 300)
	if missing(early.Lines[0]) == 0 && early != late {
		t.Log("the search ended before the first text")
	}
	if n := missing(late.Lines[0]); n != 0 {
		t.Errorf("%d glyphs are missing after the search", n)
	}
	if s.Wrap("漢字", st, 300) != late {
		t.Error("the text is shaped again on every frame")
	}
}

func TestNoInstalledFonts(t *testing.T) {
	l := NewSystem().Shape("a漢b", Style{Size: 20})
	if missing(l) != 1 || l.Width <= 0 {
		t.Errorf("%d missing glyphs, width %v, want one box", missing(l), l.Width)
	}
}
