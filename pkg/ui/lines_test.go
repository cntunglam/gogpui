package ui

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/text"
)

var plain = text.Style{Size: 14}

func units(s string) []uint16 { return utf16.Encode([]rune(s)) }

func wrap(s string, width float32) *wrapped {
	l := &wrapped{}
	l.update(text.NewSystem(), plain, units(s), width)
	return l
}

// shown returns the text of every row, without spaces that are not shown.
func (l *wrapped) shown() (out []string) {
	for row := range l.count() {
		r := l.row(row)
		out = append(out, string(utf16.Decode(l.units[r.start:r.end])))
	}
	return out
}

// check reports parts that do not fit together.
func (l *wrapped) check(t *testing.T) {
	t.Helper()
	at, row := 0, 0
	for i, p := range l.parts {
		if p.start != at || p.row != row || p.end < p.start || len(p.rows) == 0 || p.last != (p.end == len(l.units) || l.units[p.end] == '\n') {
			t.Fatalf("part %d is %+v, want its start at %d and row %d", i, p, at, row)
		}
		at, row = p.end, row+len(p.rows)
		if p.last {
			at++
		}
	}
	if at != len(l.units)+1 {
		t.Fatalf("the parts end at %d of %d", at, len(l.units))
	}
}

func TestWrappedRows(t *testing.T) {
	system := text.NewSystem()
	width := system.Shape("một hai", plain).Width + 1
	letters := system.Shape("abc", plain).Width + 0.5
	for _, c := range []struct {
		s     string
		width float32
		want  []string
	}{
		{"", 100, []string{""}},
		{"\n", 100, []string{"", ""}},
		{"một hai ba", width, []string{"một hai", "ba"}},
		{"abcabc", letters, []string{"abc", "abc"}},
		{"a\n\nb\n", 100, []string{"a", "", "b", ""}},
	} {
		l := wrap(c.s, c.width)
		if got := l.shown(); !slices.Equal(got, c.want) {
			t.Errorf("%q has the rows %q, want %q", c.s, got, c.want)
		}
		l.check(t)
	}
}

func TestWrappedPlaces(t *testing.T) {
	for _, s := range []string{
		"Người dùng gõ tiếng Việt có dấu trong một đoạn dài\nvà một đoạn nữa\n",
		"👨‍👩‍👧 và 😀 trong một dòng 🇻🇳🇻🇳🇻🇳 dài",
		"שלום לכולם וברוכים הבאים\nabc",
		strings.Repeat("x", 60),
	} {
		l := wrap(s, 90)
		l.check(t)
		for i := 0; i <= len(l.units); {
			row := l.rowOf(i, false)
			if r := l.row(row); i > r.end && l.units[i-1] == ' ' {
				// a space that is not shown
			} else if got, _ := l.index(row, r.x(i)); got != i || i < r.start {
				t.Errorf("%q: offset %d in row %d is found as %d", s, i, row, got)
			}
			_, next := text.Grapheme(l.units, i)
			if next == i {
				break
			}
			i = next
		}
	}
}

func TestWrappedEnds(t *testing.T) {
	l := wrap("abcabc", text.NewSystem().Shape("abc", plain).Width+0.5)
	if i, atEnd := l.index(0, 1000); i != 3 || !atEnd {
		t.Errorf("the end of the first row is %d, %v", i, atEnd)
	}
	if a, b := l.rowOf(3, true), l.rowOf(3, false); a != 0 || b != 1 {
		t.Errorf("offset 3 is in the rows %d and %d", a, b)
	}
	if i, atEnd := l.index(1, 1000); i != 6 || atEnd {
		t.Errorf("the end of the text is %d, %v", i, atEnd)
	}
	for i, want := range []int{1, 2, 3, 4, 5, 6, 6} {
		if got := l.beside(l.rowOf(i, false), i, true); got != want {
			t.Errorf("right of %d is %d", i, got)
		}
		if got := l.beside(l.rowOf(i, false), i, false); got != max(i-1, 0) {
			t.Errorf("left of %d is %d", i, got)
		}
	}
}

// Editing gives the same rows as wrapping the whole text.
func TestWrappedEdits(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	words := []string{"một ", "hai ", "đường ", "\n", "a", "supercalifragilistic ", "😀", " ", "\n\n", "ba, "}
	system := text.NewSystem()
	for _, size := range []int{5, 200, 4000} {
		var s []uint16
		for range size {
			w := words[r.IntN(len(words))]
			if size == 4000 && w[0] == '\n' {
				continue // one long paragraph
			}
			s = append(s, units(w)...)
		}
		l := &wrapped{}
		l.update(system, plain, s, 120)
		for range 150 {
			from, _ := text.Grapheme(s, r.IntN(len(s)+1))
			to, _ := text.Grapheme(s, min(from+r.IntN(12), len(s)))
			s = slices.Replace(slices.Clone(s), from, max(from, to), units(words[r.IntN(len(words))])...)
			l.update(system, plain, s, 120)
			l.check(t)
			whole := &wrapped{}
			whole.update(system, plain, s, 120)
			if a, b := l.shown(), whole.shown(); !slices.Equal(a, b) {
				for i := range min(len(a), len(b)) {
					if a[i] != b[i] {
						t.Fatalf("size %d: row %d is %q after editing, %q anew", size, i, a[i], b[i])
					}
				}
				t.Fatalf("size %d: %d rows after editing, %d anew", size, len(a), len(b))
			}
		}
	}
}

// Rows that never line up again after an edit do not cost more and more.
func TestWrappedWithoutSpaces(t *testing.T) {
	l := wrap(strings.Repeat("x", 100000), 300)
	parts := len(l.parts)
	for i := range 200 {
		l.update(l.system, plain, slices.Insert(slices.Clone(l.units), 10+i, 'a'), 300)
		l.check(t)
	}
	if n := len(l.parts); n > parts+parts/4 {
		t.Errorf("%d parts became %d", parts, n)
	}
}

func TestWrappedReusesParagraphs(t *testing.T) {
	l := wrap(strings.Repeat("một đoạn văn ngắn\n", 1000), 200)
	for i := range l.parts {
		l.parts[i].text = "kept"
	}
	l.update(l.system, plain, slices.Insert(slices.Clone(l.units), l.parts[5].start+3, 'x'), 200)
	l.check(t)
	for i, p := range l.parts {
		if (p.text == "kept") == (i == 5) {
			t.Errorf("paragraph %d has the text %q", i, p.text)
		}
	}
}

func BenchmarkTypeInLongText(b *testing.B) {
	paragraph := strings.Repeat("Người dùng gõ tiếng Việt có dấu. ", 12)
	for _, c := range []struct{ name, s string }{
		{"paragraphs", strings.Repeat(paragraph+"\n", 1<<20/len(paragraph))},
		{"one paragraph", strings.Repeat(paragraph, 1<<20/len(paragraph))},
		{"one word", strings.Repeat("x", 100000)},
	} {
		b.Run(c.name, func(b *testing.B) {
			l := wrap(c.s, 400)
			s := slices.Clone(l.units)
			for b.Loop() {
				s = slices.Insert(s, 5000, 'a')
				l.update(l.system, plain, s, 400)
			}
		})
	}
}
