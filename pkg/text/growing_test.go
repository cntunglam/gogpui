package text

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"time"
)

// sameParagraph compares two paragraphs, whose positions may differ by rounding.
func sameParagraph(t *testing.T, got, want *Paragraph) bool {
	t.Helper()
	near := func(a, b float32) bool { return abs(a-b) <= 0.02+want.Width*1e-5 }
	if len(got.Lines) != len(want.Lines) || !near(got.Width, want.Width) {
		t.Errorf("%d lines, %v wide; want %d, %v", len(got.Lines), got.Width, len(want.Lines), want.Width)
		return false
	}
	for i, w := range want.Lines {
		g := got.Lines[i]
		if got.rows[i] != want.rows[i] || g.key != w.key {
			t.Errorf("line %d is %+v %q, want %+v %q", i, got.rows[i], g.key.text, want.rows[i], w.key.text)
			return false
		}
		if len(g.glyphs) != len(w.glyphs) || len(g.stops) != len(w.stops) || g.turns != w.turns ||
			g.Ascent != w.Ascent || g.Descent != w.Descent || g.size != w.size || !near(g.Width, w.Width) {
			t.Errorf("line %d has another shape", i)
			return false
		}
		for k, a := range g.glyphs {
			b := w.glyphs[k]
			if a.face.Describe() != b.face.Describe() || a.id != b.id || a.at != b.at || a.size != b.size || a.y != b.y || !near(a.x, b.x) {
				t.Errorf("line %d, glyph %d is %+v, want %+v", i, k, a, b)
				return false
			}
		}
		for k, a := range g.stops {
			if b := w.stops[k]; a.index != b.index || a.at != b.at || !near(a.x, b.x) || !near(a.end, b.end) {
				t.Errorf("line %d, stop %d is %+v, want %+v", i, k, a, b)
				return false
			}
		}
	}
	return true
}

// Text that grows, or changes near its end, looks like text that is new.
func TestGrowingText(t *testing.T) {
	kinds := map[string][]string{
		"words":      {"some", "words", " ", " ", " ", "of", "text", ", ", "AVAVA", "To", "fi", "office", "->", "12:30", "tiếng", "Việt"},
		"no spaces":  {"-", "bbb", `{"a":`, "1", "23,", "[", "]", "true", `"x"`, "e\u0323", "-", "/", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		"spaces":     {"a", "(", ")", "«", strings.Repeat(" ", 90), "\t", "\u00a0", "b "},
		"new lines":  {"some ", "words ", "a line of text ", "\n", "\r\n", "\r", "x", "\xff"},
		"scripts":    {"漢字", "かな", "→", "☃", "Привет ", "👍🏽", "🇻🇳", "abc ", "1 ", "，"},
		"directions": {"some ", "words ", "text ", "1, 2 ", "(a) ", "שלום ", "\u200f"},
	}
	styles := []Style{{Size: 14}, {Size: 14, Weight: WeightBold}, {Size: 20, Italic: true}}
	changes := 40
	if testing.Short() {
		changes = 3
	}
	for name, pieces := range kinds {
		t.Run(name, func(t *testing.T) {
			grown, fresh := installedSystem(t), installedSystem(t)
			for round := range 2 {
				r := rand.New(rand.NewPCG(uint64(round), 7))
				var text strings.Builder
				for text.Len() < minGrowing {
					text.WriteString(pieces[r.IntN(len(pieces))])
				}
				content := text.String()
				var runs []Run
				if round%2 == 1 {
					for at := 0; at < len(content); at += 300 {
						runs = append(runs, Run{Len: 300, Style: styles[r.IntN(len(styles))]})
					}
				}
				runs = append(runs, Run{Style: styles[0]})
				for range changes {
					if r.IntN(8) == 0 {
						content = content[:len(content)-r.IntN(min(200, len(content)))]
					}
					for range 1 + r.IntN(12) {
						content += pieces[r.IntN(len(pieces))]
					}
					if r.IntN(6) == 0 && len(runs) > 1 {
						runs[len(runs)-2].Style = styles[r.IntN(len(styles))]
					}
					for _, l := range []Limits{
						{Width: infinite}, {Width: 0}, {Width: 9}, {Width: 30}, {Width: 130}, {Width: 700},
						{Width: 130, Lines: 3, Ellipsis: "…"}, {Width: 130, Ellipsis: "…", NoWrap: true}, {Width: 130, Lines: 12}, {NoWrap: true},
					} {
						fresh.startAgain()
						if !sameParagraph(t, grown.Layout(content, runs, l), fresh.Layout(content, runs, l)) {
							t.Fatalf("round %d, %+v, text %q", round, l, content)
						}
					}
				}
			}
		})
	}
}

// startAgain forgets every result.
func (s *System) startAgain() {
	s.growing = growing{}
	s.lines, s.paragraphs = newCache[lineKey, *Line](), newCache[paragraphKey, *Paragraph]()
}

// Letters can change what stands far in front of them or behind them.
func TestGrowingTextWithDistantLetters(t *testing.T) {
	grown, fresh := installedSystem(t), installedSystem(t)
	words, russian, han := strings.Repeat("some words ", 100), strings.Repeat("Привет ", 100), strings.Repeat("漢字", 200)
	letters, signs := []string{"这", "か", "한", "ש", "\u200f", "x"}, []string{"█ ", "〒", "，", "\u3000"}
	if testing.Short() {
		letters, signs = letters[1:4], signs[:1]
	}
	for _, sign := range signs {
		many := strings.Repeat(sign, 400)
		for _, a := range letters {
			changes := [][2]string{
				{many + "word", many + "word " + a},
				{many + words, many + words + a},
				{a + words, a + words + sign},
				{a + words + "\n" + a, a + words + "\n" + a + words + sign},
				{a + words, a + words + "\n" + sign + words + words},
				{a + words + russian, a + words + russian + sign},
				{a + words + russian + sign + "ab ", a + words + russian + sign + "ab " + sign + "ab П cd"},
				{han, han + a},
				{many + "word\n" + many + "word " + a, many + "word " + a},
				{a + "\u3000" + words + "П\u3000" + strings.Repeat("x", 90), a + "\u3000" + words + "П\u3000" + strings.Repeat("x", 90) + "♨♨ ab"},
				{a + " " + russian, a + " " + russian + "\u3164 ab"},
				{a + strings.Repeat("สวัสดี ", 100), a + strings.Repeat("สวัสดี ", 100) + "漢字"},
				{"漢字" + strings.Repeat("한국 ", 200), "漢字" + strings.Repeat("한국 ", 200) + a},
			}
			for _, b := range letters {
				changes = append(changes, [2]string{sign + words + a, sign + words + b})
			}
			for _, change := range changes {
				for _, width := range []float32{0, 300} { // 0 stands for Shape
					grown.startAgain()
					fresh.startAgain()
					layout := func(s *System, text string) *Paragraph {
						if width > 0 {
							return s.Wrap(text, Style{Size: 14}, width)
						}
						l := s.Shape(text, Style{Size: 14})
						return &Paragraph{Lines: []*Line{l}, rows: []row{{}}, Width: l.Width}
					}
					layout(grown, change[0])
					if !sameParagraph(t, layout(grown, change[1]), layout(fresh, change[1])) {
						t.Errorf("width %v, sign %q, letter %q, then %q", width, sign, a, change[1][len(change[1])-20:])
					}
				}
			}
		}
	}
}

// The direction and the Han characters of a part depend on its paragraph.
func TestLongPartOfTwoParagraphs(t *testing.T) {
	s, fresh := installedSystem(t), installedSystem(t)
	part := strings.Repeat("漢字 1, 2 ", 200)
	for _, paragraph := range []string{"x", "か", "ש"} {
		got, want := s.ShapeWithin(paragraph, part, Style{Size: 14}), fresh.ShapeWithin(paragraph, part, Style{Size: 14})
		fresh.startAgain()
		one := func(l *Line) *Paragraph { return &Paragraph{Lines: []*Line{l}, rows: []row{{}}, Width: l.Width} }
		sameParagraph(t, one(got), one(want))
	}
}

func TestGrowingTextWithLongGraphemes(t *testing.T) {
	for _, mark := range []string{"\u0301", "\u200d"} {
		for _, n := range []int{20, 300, 450, 510, 600, 1000} {
			for _, start := range []string{"a", "漢 "} {
				s, fresh := NewSystem(), NewSystem()
				text := start + strings.Repeat(mark, n) + strings.Repeat("Привет ", 100)
				for range 3 {
					fresh.startAgain()
					sameParagraph(t, s.Wrap(text, Style{Size: 14}, 300), fresh.Wrap(text, Style{Size: 14}, 300))
					text += "漢字 → "
				}
			}
		}
	}
}

// A line can start inside a word, where the hyphen does not begin a word.
func TestGrowingTextWithHyphens(t *testing.T) {
	s, fresh := NewSystem(), NewSystem()
	step := float32(1.5)
	if testing.Short() {
		step = 12
	}
	for width := float32(1); width < 60; width += step {
		text := strings.Repeat("aaaa-bbb", 140)
		for range 9 {
			fresh.startAgain()
			sameParagraph(t, s.Wrap(text, Style{Size: 14}, width), fresh.Wrap(text, Style{Size: 14}, width))
			text += "aaa-b"
		}
	}
}

// Halves of flags pair up from the start of their row of halves.
func TestGrowingTextWithHalfFlags(t *testing.T) {
	s, fresh := NewSystem(), NewSystem()
	r := rand.New(rand.NewPCG(3, 4))
	for range 20 {
		var text strings.Builder
		for range 12 {
			for range 30 {
				text.WriteString([]string{"🇻", "🇻", "\u200d"}[r.IntN(3)])
			}
			fresh.startAgain()
			sameParagraph(t, s.Wrap(text.String(), Style{Size: 14}, 200), fresh.Wrap(text.String(), Style{Size: 14}, 200))
		}
	}
}

// Texts that grow next to each other stay remembered.
func TestSeveralTextsGrow(t *testing.T) {
	s := NewSystem()
	start := strings.Repeat("the same start ", 60)
	texts := []string{start + "one ", start + "two "}
	for i := range texts {
		texts[i] += strings.Repeat("words of a text ", 300)
	}
	for frame := range 10 {
		for i := range texts {
			texts[i] += "more "
			s.Wrap(texts[i], Style{Size: 14}, 300)
		}
		for i := range 4 {
			s.Wrap(fmt.Sprint(frame, i, start, start), Style{Size: 14}, 300)
		}
		for i := range texts {
			_, line, _ := s.growing.lines.longest(func(l *Line) int { return l.key.common(styled{text: texts[i], font: l.key.font}) })
			if _, same, _ := s.growing.paragraphs.longest(func(o *cached[paragraphKey, *Paragraph]) int {
				if o.key.width != 300 {
					return 0
				}
				return o.key.common(styled{text: texts[i], font: o.key.font})
			}); same != len(texts[i]) || line != same {
				t.Fatalf("frame %d: text %d is forgotten", frame, i)
			}
		}
	}
}

// Adding a word to a long paragraph costs little of what the paragraph does.
func TestGrowingTextIsCheap(t *testing.T) {
	var text strings.Builder
	r := rand.New(rand.NewPCG(1, 2))
	for text.Len() < 200_000 {
		for range 2 + r.IntN(8) {
			text.WriteByte(byte('a' + r.IntN(26)))
		}
		text.WriteByte(' ')
	}
	s, content := NewSystem(), text.String()
	layout := func() time.Duration {
		s.lines = newCache[lineKey, *Line]() // what the paragraphs keep has to be enough
		start := time.Now()
		for _, width := range []float32{infinite, 0, 500} {
			s.Wrap(content, Style{Size: 14}, width)
		}
		return time.Since(start)
	}
	first, more := layout(), time.Hour
	for range 5 {
		content += "more "
		more = min(more, layout())
	}
	if more > first/8 {
		t.Errorf("a word more takes %v, and the whole text %v", more, first)
	}
}

// Numbers of fonts mean something else after the fonts changed.
func TestGrowingTextWithNewFonts(t *testing.T) {
	s, fresh := NewSystem(), NewSystem()
	text := strings.Repeat("some words ", 500)
	old := s.Wrap(text, Style{Size: 14, Weight: WeightBold}, 300)
	s.UseBundledFonts()
	sameParagraph(t, s.Wrap(text+"more", Style{Size: 14}, 300), fresh.Wrap(text+"more", Style{Size: 14}, 300))
	runtime.KeepAlive(old)
}
