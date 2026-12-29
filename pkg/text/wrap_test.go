package text

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/scene"
)

var infinite = float32(math.Inf(1))

// lines returns the text of each line of p, and checks that together they
// cover the source.
func lines(t *testing.T, source string, p *Paragraph) (out []string) {
	t.Helper()
	units := utf16.Encode([]rune(source))
	if len(p.Lines) != len(p.rows) || len(p.Lines) == 0 || p.Start(0) != 0 {
		t.Fatalf("%d lines, rows %v", len(p.Lines), p.rows)
	}
	for i, l := range p.Lines {
		end := len(units)
		if i+1 < len(p.Lines) {
			end = p.Start(i + 1)
		}
		covered := string(utf16.Decode(units[p.Start(i):end]))
		if got := l.key.text; !strings.HasPrefix(covered, got) || strings.Trim(covered[len(got):], " \r\n") != "" {
			t.Errorf("line %d draws %q for %q", i, got, covered)
		}
		out = append(out, l.key.text)
	}
	return out
}

func TestWrap(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	width := func(text string) float32 { return s.Shape(text, st).Width }
	for _, c := range []struct {
		name, text string
		width      float32
		want       []string
	}{
		{"fits", "tôi đang gõ", infinite, []string{"tôi đang gõ"}},
		{"spaces", "tôi đang gõ tiếng việt", width("tôi đang gõ") + 1, []string{"tôi đang gõ", "tiếng việt"}},
		{"exact", "tôi đang gõ", width("tôi đang gõ"), []string{"tôi đang gõ"}},
		{"trailing spaces", "tôi đang   ", width("tôi đang"), []string{"tôi đang"}},
		{"many spaces", "tôi     đang", width("đang") + 1, []string{"tôi", "đang"}},
		{"hyphen", "well-known", width("known") + 1, []string{"well-", "known"}},
		{"newlines", "a\n\nb", infinite, []string{"a", "", "b"}},
		{"last newline", "a\r\nb\n", infinite, []string{"a", "b", ""}},
		{"empty", "", 10, []string{""}},
		{"decomposed", "e\u0323\u0302e\u0323\u0302", width("e\u0323\u0302") + 1, []string{"e\u0323\u0302", "e\u0323\u0302"}},
		{"emoji", "👍👍", width("👍") + 1, []string{"👍", "👍"}},
		{"smaller than a letter", "việt", 0.5, []string{"v", "i", "ệ", "t"}},
		{"zero", "tôi đang", 0, []string{"tôi", "đang"}},
		{"negative", "tôi đang", -5, []string{"tôi", "đang"}},
		{"not a number", "tôi đang", float32(math.NaN()), []string{"tôi đang"}},
		{"invalid", "a\xff\xfe b", infinite, []string{"a\xff\xfe b"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := s.Wrap(c.text, st, c.width)
			var got []string
			if c.name == "invalid" {
				got = []string{p.Lines[0].key.text}
			} else {
				got = lines(t, c.text, p)
			}
			if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
			widest := float32(0)
			for _, l := range p.Lines {
				widest = max(widest, l.Width)
			}
			if p.Width != widest {
				t.Errorf("width %v, want %v", p.Width, widest)
			}
		})
	}
}

func TestWrapEveryWidth(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	const text = "AVAVA To Ty We. Tôi đang gõ tiếng Việt với emoji 👍🏽 và một-từ-rất-dài-không-nghỉ\nWAWAWAWAWAWA"
	for w := float32(20); w < 700; w += 3.7 {
		p := s.Wrap(text, st, w)
		lines(t, text, p)
		if p.Width > w+0.02 {
			t.Errorf("width %v for %v available", p.Width, w)
		}
	}
}

func TestLongParagraph(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	p := s.Wrap(strings.Repeat("tiếng Việt ", 10_000), st, 300)
	if n := len(p.Lines); n < 1000 || p.Width > 300.02 {
		t.Errorf("%d lines, width %v", n, p.Width)
	}
}

func TestWrapCached(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	run := func() {
		s.Wrap("tôi đang gõ tiếng việt", st, 60)
		s.Wrap("tôi đang gõ tiếng việt", st, infinite)
		s.Wrap("tôi đang gõ tiếng việt", st, 0)
	}
	run()
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
	a := s.NewAtlas()
	const n = 60_000
	for i := range n {
		if s.Wrap(fmt.Sprint(i), st, infinite); i%100 == 0 {
			a.Begin(new(scene.Scene), 2)
		}
	}
	if kept := len(s.paragraphs.entries); kept >= n || s.paragraphs.recent.Len() != kept || s.paragraphs.bytes > 2*maxCacheBytes {
		t.Errorf("%d paragraphs with %d bytes and %d list entries kept", kept, s.paragraphs.bytes, s.paragraphs.recent.Len())
	}
}

func TestOddFontSizes(t *testing.T) {
	s := NewSystem()
	for _, size := range []float32{0, -3, float32(math.NaN()), infinite} {
		for range 10 {
			if p := s.Wrap("tôi đang", Style{Size: size}, 50); p.Width != p.Width || math.IsInf(float64(p.Width), 0) {
				t.Errorf("size %v gives width %v", size, p.Width)
			}
		}
	}
	if len(s.lines.entries) > 20 {
		t.Errorf("%d lines kept", len(s.lines.entries))
	}
}
