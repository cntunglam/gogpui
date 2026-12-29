package text

import (
	"slices"
	"strings"

	"github.com/go-text/typesetting/bidi"
	unicodebidi "golang.org/x/text/unicode/bidi"
)

// direction is the main direction of a line. The zero value takes it from the
// first letter.
type direction uint8

const (
	directionAuto direction = iota
	leftToRight
	rightToLeft
)

// context is what a line inherits from its paragraph.
type context struct {
	base     direction
	japanese bool // Han characters look Japanese
}

func contextOf(text string) context {
	return context{baseDirection(text), strings.ContainsFunc(text, func(r rune) bool { return 0x3041 <= r && r <= 0x30ff })}
}

// mayTurn reports whether a character can cause right-to-left text.
func mayTurn(r rune) bool {
	switch {
	case r < 0x590:
		return false
	case r <= 0x8ff, 0xfb1d <= r && r <= 0xfdff, 0xfe70 <= r && r <= 0xfeff, 0x10800 <= r && r <= 0x10fff, 0x1e800 <= r && r <= 0x1efff:
		return true
	}
	return r == 0x200f || 0x202a <= r && r <= 0x202e || 0x2066 <= r && r <= 0x2069
}

// baseDirection returns the direction of the first letter.
func baseDirection(text string) direction {
	for _, r := range text {
		if r < 0x590 && ('a' <= r|0x20 && r|0x20 <= 'z' || r >= 0xc0) {
			return leftToRight
		}
		p, _ := unicodebidi.LookupRune(r)
		switch p.Class() {
		case unicodebidi.L:
			return leftToRight
		case unicodebidi.R, unicodebidi.AL:
			return rightToLeft
		}
	}
	return leftToRight
}

// levels returns the embedding level of each character, or nil if all of them
// run from left to right. Odd levels run from right to left.
func (s *System) levels(runes []rune, base direction) []uint8 {
	if base != rightToLeft && !slices.ContainsFunc(runes, mayTurn) {
		return nil
	}
	d := bidi.LeftToRight
	if base == rightToLeft {
		d = bidi.RightToLeft
	}
	out := make([]uint8, 0, len(runes))
	for len(out) < len(runes) { // the segmenter stops after a paragraph separator
		start := len(out)
		found := s.bidi.Segment(runes[start:], d)
		for i := range found.NumRuns() {
			r := found.Run(i)
			for range r.End - r.Start {
				out = append(out, uint8(r.Level))
			}
		}
		if len(out) == start {
			out = append(out, uint8(d&1^1))
		}
	}
	return out
}

// reorder puts spans from logical into visual order.
func reorder(spans []span) {
	highest := uint8(0)
	for _, p := range spans {
		highest = max(highest, p.level)
	}
	for level := highest; level > 0; level-- {
		for i := 0; i < len(spans); i++ {
			first := i
			for i < len(spans) && spans[i].level >= level {
				i++
			}
			slices.Reverse(spans[first:i])
		}
	}
}
