package text

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/scene"
)

var (
	normal = Style{Size: 14}
	bold   = Style{Size: 14, Weight: WeightBold}
)

func TestRunInsideGrapheme(t *testing.T) {
	const text = "vie\u0323\u0302t"
	p := NewSystem().Layout(text, []Run{{Len: 3, Style: normal}, {Len: 100, Style: bold}}, Limits{Width: infinity})
	var at []int32
	for _, st := range p.Lines[0].stops {
		at = append(at, st.at)
	}
	if want := []int32{0, 1, 2, 7, 8}; !slices.Equal(at, want) {
		t.Errorf("graphemes at %v, want %v", at, want)
	}
	faces := map[*face]int{}
	for _, g := range p.Lines[0].glyphs {
		faces[g.face]++
	}
	if len(faces) != 2 || p.Lines[0].glyphs[len(p.Lines[0].glyphs)-1].face == p.Lines[0].glyphs[0].face {
		t.Errorf("%d faces", len(faces))
	}
}

func TestEqualRuns(t *testing.T) {
	s := NewSystem()
	const text = "AVAVA Tôi đang gõ"
	one := s.Layout(text, []Run{{Style: normal}}, Limits{Width: infinity})
	red, blue := [4]float32{1, 0, 0, 1}, [4]float32{0, 0, 1, 1}
	three := s.Layout(text, []Run{{Len: 1, Style: normal, Color: red}, {Len: 4, Style: normal, Color: blue}, {Len: 0, Style: bold}, {Style: normal}}, Limits{Width: infinity})
	if one != three || one != s.Wrap(text, normal, infinity) {
		t.Error("colors change the shape or miss the cache")
	}
	if s.Layout(text, []Run{{Len: 5, Style: normal}, {Style: bold}}, Limits{Width: infinity}).Width <= one.Width {
		t.Error("bold text is not wider")
	}
}

func TestOddRuns(t *testing.T) {
	s := NewSystem()
	for _, runs := range [][]Run{
		nil, {}, {{Len: -5, Style: normal}}, {{Len: 99, Style: normal}, {Len: 99, Style: bold}}, {{Len: 2, Style: normal}},
		{{Len: 0, Style: bold}, {Len: 0, Style: bold}}, {{Len: 3, Style: Style{}}, {Len: 1, Style: bold}},
	} {
		for _, text := range []string{"", "việt nam", "\n", "a\n\nb"} {
			for _, l := range []Limits{{}, {Width: 30}, {Width: 30, Lines: 1, Ellipsis: "…"}, {Width: 5, NoWrap: true, Ellipsis: "…"}, {Lines: -1}} {
				p := s.Layout(text, runs, l)
				if len(p.Lines) == 0 {
					t.Errorf("%q %v %v: no lines", text, runs, l)
				}
				a := s.NewAtlas()
				a.Begin(new(scene.Scene), 2)
				for i := range p.Lines {
					a.DrawRuns(p, i, runs, 0, 20, page)
					p.BytesOnLine(nil, i, 0, len(text))
				}
				a.Close()
			}
		}
	}
	if l := s.Layout("", []Run{{Style: bold}}, Limits{}).Lines[0]; l.Ascent <= 0 {
		t.Error("an empty text has no height")
	}
}

func TestSizesInOneLine(t *testing.T) {
	s := NewSystem()
	p := s.Layout("ab", []Run{{Len: 1, Style: normal}, {Len: 1, Style: Style{Size: 28}}}, Limits{Width: infinity})
	l, small, large := p.Lines[0], s.Shape("a", normal), s.Shape("b", Style{Size: 28})
	if l.Ascent != large.Ascent || l.Descent != large.Descent || abs(l.Width-small.Width-large.Width) > 0.01 {
		t.Errorf("line %v x %v+%v, want %v x %v+%v", l.Width, l.Ascent, l.Descent, small.Width+large.Width, large.Ascent, large.Descent)
	}
}

func TestDrawRuns(t *testing.T) {
	s := NewSystem()
	red, blue, green := [4]float32{1, 0, 0, 1}, [4]float32{0, 0, 1, 1}, [4]float32{0, 1, 0, 1}
	runs := []Run{{Len: 2, Style: normal, Color: red}, {Len: 3, Style: bold, Color: blue}, {Style: normal, Color: green}}
	draw := func(text string, l Limits) (out [][4]float32) {
		p, a := s.Layout(text, runs, l), s.NewAtlas()
		var sc scene.Scene
		a.Begin(&sc, 2)
		for i := range p.Lines {
			a.DrawRuns(p, i, runs, 0, 20, page)
		}
		for _, m := range sc.MonochromeSprites {
			out = append(out, m.Color)
		}
		return out
	}
	want := [][4]float32{red, red, blue, blue, green, green}
	if got := draw("ab cd ef", Limits{Width: infinity}); !slices.Equal(got, want) {
		t.Errorf("one line: %v", got)
	}
	if got := draw("ab cd ef", Limits{}); !slices.Equal(got, want) {
		t.Errorf("three lines: %v", got)
	}
	// An ellipsis has the color of the letter before it.
	w := s.Layout("ab c…", []Run{{Len: 2, Style: normal}, {Style: bold}}, Limits{Width: infinity}).Width
	if got := draw("ab cd ef", Limits{Width: w, NoWrap: true, Ellipsis: "…"}); !slices.Equal(got, [][4]float32{red, red, blue, blue}) {
		t.Errorf("ellipsis: %v", got)
	}
	// Each of these letters has two bytes.
	if got := draw("אבגדה", Limits{Width: infinity}); !slices.Equal(got, [][4]float32{green, green, blue, blue, red}) {
		t.Errorf("right to left: %v", got)
	}
}

func TestEllipsis(t *testing.T) {
	s := NewSystem()
	const text = "Tôi đang gõ tiếng Việt với nhiều từ khác nhau"
	width := s.Shape("Tôi đang gõ tiếng", normal).Width
	texts := func(l Limits, text string) (out []string) {
		p := s.Layout(text, []Run{{Style: normal}}, l)
		for _, line := range p.Lines {
			out = append(out, line.key.text)
		}
		if p.Width > l.Width+0.02 {
			t.Errorf("%q in %+v is %v wide", text, l, p.Width)
		}
		return out
	}
	for _, c := range []struct {
		name, text string
		limits     Limits
		want       []string
	}{
		{"fits", text, Limits{Width: 1000, NoWrap: true, Ellipsis: "…"}, []string{text}},
		{"one line", text, Limits{Width: width, NoWrap: true, Ellipsis: "…"}, nil},
		{"clamp", text, Limits{Width: width, Lines: 2, Ellipsis: "…"}, nil},
		{"cut after a line", "a\nb\nc", Limits{Width: 100, Lines: 2, Ellipsis: "…"}, []string{"a", "b…"}},
		{"cut at an empty line", "a\n\nc", Limits{Width: 100, Lines: 2, Ellipsis: "…"}, []string{"a", "…"}},
		{"exact lines", "a\nb", Limits{Width: 100, Lines: 2, Ellipsis: "…"}, []string{"a", "b"}},
		{"no ellipsis", "a\nb\nc", Limits{Width: 100, Lines: 2}, []string{"a", "b"}},
		{"each line", "aaaaaaaa\nb", Limits{Width: 30, NoWrap: true, Ellipsis: "…"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := texts(c.limits, c.text)
			if c.want != nil {
				if !slices.Equal(got, c.want) {
					t.Errorf("got %q, want %q", got, c.want)
				}
				return
			}
			if n := c.limits.Lines; n > 0 && len(got) != n {
				t.Errorf("%d lines: %q", len(got), got)
			}
			if !slices.ContainsFunc(got, func(l string) bool { return strings.HasSuffix(l, "…") && !strings.HasSuffix(l, " …") }) {
				t.Errorf("no ellipsis: %q", got)
			}
		})
	}
	// A letter of several characters stays whole.
	for w := s.Shape("…", normal).Width; w < 60; w += 0.5 {
		l := texts(Limits{Width: w, NoWrap: true, Ellipsis: "…"}, "e\u0323\u0302👍🏽e\u0323\u0302👍🏽")[0]
		rest := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSuffix(l, "…"), "e\u0323\u0302", ""), "👍🏽", "")
		if rest != "" {
			t.Errorf("width %v cuts a letter: %q", w, l)
		}
	}
	p := s.Layout(text, []Run{{Style: normal}}, Limits{Width: width, NoWrap: true, Ellipsis: "…"})
	shown := utf16Len(strings.TrimSuffix(p.Lines[0].key.text, "…"))
	if got := p.IndexForX(0, 1e6); got != shown {
		t.Errorf("a click behind the ellipsis gives %d, want %d", got, shown)
	}
	if got := p.Selection(nil, 0, 0, utf16Len(text)); len(got) != 1 || got[0] != (Interval{0, p.Width}) {
		t.Errorf("selection of everything = %v, width %v", got, p.Width)
	}
}

func TestDirections(t *testing.T) {
	s := installedSystem(t)
	l := s.Shape("abc אבג def", normal)
	if n := missing(l); n > 0 {
		t.Skip("this machine has no Hebrew font")
	}
	// Visually: a b c _ ג ב א _ d e f.
	x := func(i int) float32 { return l.XForIndex(i) }
	for _, order := range [][]int{{0, 1, 2}, {6, 5, 4}, {8, 9, 10, 11}} {
		for i := range order[1:] {
			if x(order[i]) >= x(order[i+1]) {
				t.Errorf("caret %d at %v, caret %d at %v", order[i], x(order[i]), order[i+1], x(order[i+1]))
			}
		}
	}
	if len(l.Selection(nil, 1, 6)) != 2 {
		t.Errorf("selecting across a change of direction gives %v", l.Selection(nil, 1, 6))
	}
	if got := l.Selection(nil, 0, 11); len(got) != 1 || abs(got[0].Right-l.Width) > 0.01 || got[0].Left != 0 {
		t.Errorf("selecting everything gives %v", got)
	}
	// Hebrew first makes the whole line run from right to left.
	r := s.Shape("אבג def", normal)
	if !(r.XForIndex(0) == r.Width && r.XForIndex(7) == 0 && r.XForIndex(4) < r.XForIndex(6)) {
		t.Errorf("carets at %v, %v, %v, %v of %v", r.XForIndex(0), r.XForIndex(4), r.XForIndex(6), r.XForIndex(7), r.Width)
	}
	if arabic := s.Shape("مرحبا بالعالم 123", normal); missing(arabic) > 0 || arabic.XForIndex(0) != arabic.Width {
		t.Errorf("Arabic starts at %v of %v", arabic.XForIndex(0), arabic.Width)
	}
	// Lines of one paragraph keep its direction.
	p := s.Wrap("אבג דהו abc def", normal, 40)
	for i, l := range p.Lines {
		if l.key.base != rightToLeft {
			t.Errorf("line %d changes its direction", i)
		}
	}
}

// Every kind of text keeps these rules, in any width.
func TestRandomTexts(t *testing.T) {
	s := installedSystem(t)
	pieces := []string{"a", "AV", "fi", " ", "  ", "\n", "\r\n", "ệ", "e\u0323\u0302", "漢字", "한국", "אב", "مرح", "12", "(", ")", "👍🏽", "-", "\t", "\u200f", "\xff", "ไทย", "."}
	styles := []Style{normal, bold, {Size: 20}, {Size: 14, Italic: true}, {Size: 14, Family: "Menlo"}}
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		var b strings.Builder
		var runs []Run
		for range r.IntN(14) {
			piece := pieces[r.IntN(len(pieces))]
			b.WriteString(piece)
			runs = append(runs, Run{Len: len(piece) - r.IntN(2), Style: styles[r.IntN(len(styles))]})
		}
		text := b.String()
		runs = append(runs, Run{Style: normal})
		l := Limits{Width: r.Float32() * 150, Lines: r.IntN(4), NoWrap: r.IntN(4) == 0}
		if r.IntN(2) == 0 {
			l.Ellipsis = "…"
		}
		p := s.Layout(text, runs, l)
		if l.Lines > 0 && len(p.Lines) > l.Lines {
			t.Fatalf("%q %+v: %d lines", text, l, len(p.Lines))
		}
		length := len(utf16.Encode([]rune(text)))
		previous := 0
		for i, line := range p.Lines {
			row := p.rows[i]
			if row.index < previous || row.end < row.index || row.end > length || row.atEnd > len(text) || row.at > row.atEnd {
				t.Fatalf("%q %+v: rows %+v", text, l, p.rows)
			}
			previous = row.end
			if !strings.HasPrefix(line.key.text, text[row.at:row.atEnd]) {
				t.Fatalf("%q %+v: line %q shows %q", text, l, line.key.text, text[row.at:row.atEnd])
			}
			for _, st := range line.stops {
				if st.x < -0.01 || st.x > line.Width+0.01 || st.end < -0.01 || st.end > line.Width+0.01 {
					t.Fatalf("%q: stop %+v outside of %v", text, st, line.Width)
				}
			}
			var sum float32 // graphemes fill the line without overlapping
			for _, st := range line.stops {
				sum += abs(st.end - st.x)
			}
			if abs(sum-line.Width) > 0.05 {
				t.Fatalf("%q: graphemes are %v wide, the line %v", text, sum, line.Width)
			}
			if all := line.Selection(nil, 0, length); line.Width > 0 && (len(all) != 1 || abs(all[0].Right-all[0].Left-line.Width) > 0.05) {
				t.Fatalf("%q: selecting a line gives %v of %v", text, all, line.Width)
			}
			if !line.turns {
				for _, st := range line.stops {
					index := row.index + int(st.index)
					if got := p.IndexForX(i, p.XForIndex(i, index)); index <= row.end && got != index && p.XForIndex(i, got) != p.XForIndex(i, index) {
						t.Fatalf("%q: index %d comes back as %d", text, index, got)
					}
				}
			}
		}
	}
}

func TestLayoutIsCached(t *testing.T) {
	s, runs := NewSystem(), []Run{{Len: 3, Style: normal}, {Style: bold}}
	l := Limits{Width: 60, Lines: 2, Ellipsis: "…"}
	first := s.Layout("tôi đang gõ tiếng việt", runs, l)
	if !reflect.DeepEqual(first, s.Layout("tôi đang gõ tiếng việt", runs, l)) || first != s.Layout("tôi đang gõ tiếng việt", runs, l) {
		t.Error("the paragraph is made again")
	}
	if n := testing.AllocsPerRun(50, func() { s.Layout("tôi đang gõ tiếng việt", runs, l) }); n > 1 {
		t.Errorf("%v allocations", n)
	}
}

func TestCutWithoutEllipsis(t *testing.T) {
	s := NewSystem()
	const words = "tiếng việt pneumonoultramicroscopic"
	for _, l := range []Limits{{NoWrap: true, Cut: true}, {Lines: 1, Cut: true}, {Lines: 2, Cut: true}} {
		for l.Width = 21; l.Width < 300; l.Width += 7 {
			p := s.Fit(words, Style{Size: 16}, l)
			if p.Width > l.Width+roundingSlack {
				t.Fatalf("%+v: %v wide", l, p.Width)
			}
			last := p.rows[len(p.rows)-1]
			next := s.Shape(words[last.at:min(last.atEnd+4, len(words))], Style{Size: 16})
			if last.atEnd < len(words) && next.Width+30 < l.Width {
				t.Errorf("%+v: the last line %q leaves space", l, words[last.at:last.atEnd])
			}
		}
	}
}
