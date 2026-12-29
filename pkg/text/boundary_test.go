package text

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/go-text/typesetting/segmenter"
)

func allGraphemes(runes []rune) (ends []int) {
	var seg segmenter.Segmenter
	seg.Init(runes)
	at := 0
	for it := seg.GraphemeIterator(); it.Next(); {
		at += units(it.Grapheme().Text)
		ends = append(ends, at)
	}
	return ends
}

// Grapheme looks only at the surroundings, and has to find what a pass over the
// whole text finds.
func TestGraphemeMatchesWholeText(t *testing.T) {
	pool := []rune("abд ω…–\t\r\n\u00ad\u0301\u0302\u200d\u200c\ufe0f\u20e3đườ1漢字かカ\u3099ﾞ한\u1100\u1161\u11a8각😀👨👩🏽🏿❤️🇻🇳🇫กำ\u0eb3าनमस्ते\u094dक\u0600\u0d4eعر\u0651\U000e0061\ue000\ufffd，。\u2028")
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		runes := make([]rune, 1+r.IntN(12))
		for i := range runes {
			runes[i] = pool[r.IntN(len(pool))]
			if r.IntN(4) == 0 {
				runes[i] = '🇻'
			}
		}
		s := utf16.Encode(runes)
		want, start := allGraphemes(runes), 0
		for _, end := range want {
			for i := start; i < end; i++ {
				if a, b := Grapheme(s, i); a != start || b != end {
					t.Fatalf("%+q: Grapheme(%d) = %d, %d, want %d, %d", string(runes), i, a, b, start, end)
				}
			}
			start = end
		}
		if n := r.IntN(len(want) + 1); len(CutGraphemes(s, n)) != append([]int{0}, want...)[n] {
			t.Fatalf("%+q: the first %d characters are %d units", string(runes), n, len(CutGraphemes(s, n)))
		}
		if n := Graphemes(s); n != len(want) {
			t.Fatalf("%+q: %d characters, want %d", string(runes), n, len(want))
		}
	}
}

func TestWord(t *testing.T) {
	for _, c := range []struct {
		text  string
		words []string
	}{
		{"xin chào, việt‑nam!", []string{"xin", " ", "chào", ",", " ", "việt", "‑", "nam", "!"}},
		{"don't foo.bar 3.14 a_b", []string{"don't", " ", "foo.bar", " ", "3.14", " ", "a_b"}},
		{"_foo __ self._x", []string{"_foo", " ", "__", " ", "self", ".", "_x"}},
		{"“a”  \t b\n\nc 👨‍👩‍👧‍👦👍🏽", []string{"“", "a", "”", "  \t ", "b", "\n", "\n", "c", " ", "👨‍👩‍👧‍👦", "👍🏽"}},
		{"中文 カタカナ 한국어", []string{"中", "文", " ", "カタカナ", " ", "한국어"}},
	} {
		s := utf16.Encode([]rune(c.text))
		var got []string
		for i := 0; i < len(s); {
			start, end, _ := Word(s, i)
			for at := start; at < end; at++ {
				if a, b, _ := Word(s, at); a != start || b != end {
					t.Errorf("%q: Word(%d) = %d, %d, want %d, %d", c.text, at, a, b, start, end)
				}
			}
			got, i = append(got, string(utf16.Decode(s[start:end]))), end
		}
		if !slices.Equal(got, c.words) {
			t.Errorf("%q: %q", c.text, got)
		}
	}
	if start, end, letters := Word(nil, 0); start != 0 || end != 0 || letters {
		t.Error("an empty text has a word")
	}
}

func TestWordInLongText(t *testing.T) {
	s := slices.Repeat(utf16.Encode([]rune("a👨‍👩‍👧‍👦")), 1<<16)
	for _, i := range []int{0, 1, 5000, len(s) / 2, len(s) - 1} {
		if start, end, _ := Word(s, i); start > i || end <= i {
			t.Errorf("Word(%d) = %d, %d", i, start, end)
		}
	}
	if start, end, letters := Word(utf16.Encode([]rune("a--b")), 1); start != 1 || end != 2 || letters {
		t.Errorf("a dash is %d, %d, %v", start, end, letters)
	}
	allocs := testing.AllocsPerRun(1, func() { Word(slices.Repeat([]uint16{'a'}, 1<<20), 1<<19) })
	if allocs > 100 {
		t.Errorf("%v allocations", allocs)
	}
}
