package text

import (
	"unicode"
	"unicode/utf16"

	"github.com/go-text/typesetting/segmenter"
)

// maxWord limits how far Word looks in each direction, in UTF-16 units.
const maxWord = 1024

// runeAt decodes the character that starts at or contains the unit at i.
func runeAt(s []uint16, i int) (r rune, start, end int) {
	if i > 0 && 0xdc00 <= s[i] && s[i] <= 0xdfff && 0xd800 <= s[i-1] && s[i-1] <= 0xdbff {
		i--
	}
	if i+1 < len(s) {
		if r := utf16.DecodeRune(rune(s[i]), rune(s[i+1])); r != unicode.ReplacementChar {
			return r, i, i + 2
		}
	}
	return rune(s[i]), i, i + 1
}

// unjoined reports whether r neither joins the character before it nor the one
// after it, as long as the other one is unjoined too.
func unjoined(r rune) bool {
	switch {
	case r < 0x300:
		return r != '\r' && r != '\n' && r != 0xad
	case 0x370 <= r && r <= 0x482, 0x48a <= r && r <= 0x52f, 0x1e00 <= r && r <= 0x1eff, 0x2010 <= r && r <= 0x2027, 0x3041 <= r && r <= 0x3096, 0x30a1 <= r && r <= 0x30fa,
		0x3400 <= r && r <= 0x9fff, 0xac00 <= r && r <= 0xd7a3:
		return true
	case 0x1f300 <= r && r <= 0x1faff:
		return r < 0x1f3fb || r > 0x1f3ff
	}
	return false
}

// certain reports that a grapheme ends between two characters, whatever is
// around them.
func certain(before, after rune) bool {
	if unjoined(before) && unjoined(after) {
		return true
	}
	return before == ' ' && unicode.IsLetter(after) && !unicode.Is(unicode.Lm, after) && after != 0xe33 && after != 0xeb3
}

// flagLetter reports whether half of a flag starts at the unit at i.
func flagLetter(s []uint16, i int) bool {
	return i+1 < len(s) && s[i] == 0xd83c && 0xdde6 <= s[i+1] && s[i+1] <= 0xddff
}

// around returns the closest range around the unit at i whose ends are certain.
func around(s []uint16, i int) (lo, hi int) {
	r, lo, hi := runeAt(s, i)
	start, flag := 0, flagLetter(s, lo)
	if flag { // two make a flag, counted from the first in a row
		first := lo
		for first >= 2 && flagLetter(s, first-2) {
			first -= 2
		}
		if lo -= (lo - first) % 4; lo > first {
			start = lo
		}
		if hi = lo + 2; flagLetter(s, hi) {
			hi += 2
		}
	}
	for first := r; lo > start; {
		before, at, _ := runeAt(s, lo-1)
		if certain(before, first) {
			break
		}
		first, lo = before, at
	}
	for last, pair := r, hi; hi < len(s) && !(flag && hi == pair && flagLetter(s, hi)); {
		after, _, end := runeAt(s, hi)
		if certain(last, after) {
			break
		}
		last, hi = after, end
	}
	return lo, hi
}

// Grapheme returns the range of the character, as a reader sees it, that the
// UTF-16 unit at i belongs to. It returns the length of s twice at its end.
func Grapheme(s []uint16, i int) (start, end int) {
	if i >= len(s) {
		return len(s), len(s)
	}
	start, hi := around(s, i)
	graphemes(s[start:hi], func(length int) bool {
		end = start + length
		if i < end {
			return false
		}
		start = end
		return true
	})
	return start, end
}

// graphemes calls f with the length of each character until f returns false.
func graphemes(s []uint16, f func(length int) bool) {
	var seg segmenter.Segmenter
	for len(s) > 0 {
		_, hi := around(s, 0)
		if hi == 1 {
			if !f(1) {
				return
			}
			s = s[1:]
			continue
		}
		seg.Init(utf16.Decode(s[:hi]))
		for it := seg.GraphemeIterator(); it.Next(); {
			if !f(units(it.Grapheme().Text)) {
				return
			}
		}
		s = s[hi:]
	}
}

// Graphemes counts the characters of s as a reader sees them.
func Graphemes(s []uint16) (n int) {
	graphemes(s, func(int) bool { n++; return true })
	return n
}

// CutGraphemes returns the first n characters of s as a reader sees them.
func CutGraphemes(s []uint16, n int) []uint16 {
	end := 0
	graphemes(s, func(length int) bool {
		if n--; n < 0 {
			return false
		}
		end += length
		return true
	})
	return s[:end]
}

func units(runes []rune) (n int) {
	for _, r := range runes {
		n += max(utf16.RuneLen(r), 1)
	}
	return n
}

func blank(u uint16) bool { return u != '\n' && u != '\r' && unicode.IsSpace(rune(u)) }

// joinsWords reports whether r can be part of a word, or keep one together.
func joinsWords(r rune) bool {
	return r == '_' || unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.Cf, unicode.Pc)
}

// Word returns the range that a double click on the UTF-16 unit at i selects: a
// word, a run of spaces, or a single other character. letters reports a word.
func Word(s []uint16, i int) (start, end int, letters bool) {
	if i >= len(s) {
		return len(s), len(s), false
	}
	i, first := Grapheme(s, i)
	if blank(s[i]) {
		for start = i; start > 0 && blank(s[start-1]); start-- {
		}
		for end = first; end < len(s) && blank(s[end]); {
			_, end = Grapheme(s, end)
		}
		return start, end, false
	}
	r, lo, hi := runeAt(s, i)
	if !joinsWords(r) {
		inside := lo > 0 && hi < len(s)
		if inside {
			before, _, _ := runeAt(s, lo-1)
			after, _, _ := runeAt(s, hi)
			inside = joinsWords(before) && joinsWords(after)
		}
		if !inside {
			return i, first, false
		}
	}
	for ; lo > 0 && i-lo < maxWord && !unicode.IsSpace(rune(s[lo-1])); lo-- {
	}
	for ; hi < len(s) && hi-i < maxWord && !unicode.IsSpace(rune(s[hi])); hi++ {
	}
	lo, _ = Grapheme(s, lo)
	if hi < len(s) {
		if at, end := Grapheme(s, hi); at < hi {
			hi = end
		}
	}
	runes := utf16.Decode(s[lo:hi])
	for i, r := range runes {
		if r == '_' {
			runes[i] = '0' // the iterator skips words that start with _
		}
	}
	var seg segmenter.Segmenter
	seg.Init(runes)
	at, done := lo, 0
	for it := seg.WordIterator(); it.Next(); {
		w := it.Word()
		start = at + units(runes[done:w.Offset])
		at, done = start+units(w.Text), w.Offset+len(w.Text)
		if i < start {
			break
		}
		if i < at {
			_, end = Grapheme(s, at-1)
			return start, end, true
		}
	}
	return i, first, false
}
