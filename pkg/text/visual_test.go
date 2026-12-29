package text

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unicode/utf16"
)

// The orders are those of an NSTextView.
func TestBeside(t *testing.T) {
	s := NewSystem()
	path := func(l *Line, from int, right bool) (out []int) {
		out = []int{from}
		for {
			next := l.Beside(from, right)
			if next == from || len(out) > 100 {
				return out
			}
			out, from = append(out, next), next
		}
	}
	for _, c := range []struct {
		text string
		want []int // from left to right
	}{
		{"", []int{0}},
		{"a👍b", []int{0, 1, 3, 4}},
		{"שלום", []int{4, 3, 2, 1, 0}},
		{"ab שלום cd", []int{0, 1, 2, 3, 6, 5, 4, 7, 8, 9, 10}},
		{"שלום ab", []int{7, 6, 5, 4, 3, 2, 1, 0}},
		{"ab שלום", []int{0, 1, 2, 3, 6, 5, 4, 7}},
		{"שלום abc עולם", []int{13, 12, 11, 10, 9, 8, 6, 7, 5, 4, 3, 2, 1, 0}},
		{"abc שלום עולם def 123", []int{0, 1, 2, 3, 4, 12, 11, 10, 9, 8, 7, 6, 5, 13, 14, 15, 16, 17, 18, 19, 20, 21}},
	} {
		l := s.Shape(c.text, Style{Size: 16})
		if got := path(l, c.want[0], true); !slices.Equal(got, c.want) {
			t.Errorf("%q to the right: %v, want %v", c.text, got, c.want)
		}
		slices.Reverse(c.want)
		if got := path(l, c.want[0], false); !slices.Equal(got, c.want) {
			t.Errorf("%q to the left: %v, want %v", c.text, got, c.want)
		}
	}
	r := rand.New(rand.NewPCG(1, 2))
	letters := []rune("ab 12שלم🙂.(\t")
	for range 300 {
		var runes []rune
		for range r.IntN(20) {
			runes = append(runes, letters[r.IntN(len(letters))])
		}
		l := s.Shape(string(runes), Style{Size: 16})
		n := len(utf16.Encode(runes))
		ends := [2]int{0, n}
		if l.RightToLeft() {
			ends = [2]int{n, 0}
		}
		got := path(l, ends[0], true)
		sorted := slices.Compact(slices.Sorted(slices.Values(got)))
		if got[len(got)-1] != ends[1] || len(sorted) != len(got) || len(got) != len(l.stops) {
			t.Fatalf("%q: the caret passes %v", string(runes), got)
		}
	}
}
