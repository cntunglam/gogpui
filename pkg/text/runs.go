package text

import (
	"encoding/binary"
	"math"
	"sort"
)

// Run styles a part of a text.
type Run struct {
	Len   int // in bytes; the last run reaches to the end of the text
	Style Style
	Color [4]float32 // premultiplied RGBA
}

// typefaceID stands for a Style apart from its size.
type typefaceID uint32

type typeface struct {
	Style
	face *face // nil until it is needed
}

func (s *System) typeface(st Style) typefaceID {
	st.Size = 0
	if len(s.typefaces) > 0 && s.typefaces[s.lastTypeface].Style == st {
		return s.lastTypeface
	}
	id, ok := s.typefaceIDs[st]
	if !ok {
		id = typefaceID(len(s.typefaces))
		s.typefaceIDs[st] = id
		s.typefaces = append(s.typefaces, typeface{Style: st})
	}
	s.lastTypeface = id
	return id
}

// fontRef is everything about a style that affects shaping.
type fontRef struct {
	typeface typefaceID
	size     float32
}

func (s *System) fontOf(st Style) fontRef {
	st = st.usable()
	return fontRef{s.typeface(st), st.Size}
}

func (s *System) mainFace(f fontRef) *face {
	t := &s.typefaces[f.typeface]
	if t.face == nil {
		t.face = s.findFace(t.Style)
	}
	return t.face
}

// fontRuns lists the fonts of a text in a comparable form: the end of each run
// in bytes, its typeface, and its size. It is empty for text in a single font.
type fontRuns string

const fontRunBytes = 12

func appendFontRun(b []byte, end int, f fontRef) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(end))
	b = binary.LittleEndian.AppendUint32(b, uint32(f.typeface))
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(f.size))
}

func (r fontRuns) len() int { return len(r) / fontRunBytes }

func (r fontRuns) at(i int) (end int, f fontRef) {
	var b [fontRunBytes]byte
	copy(b[:], r[i*fontRunBytes:])
	return int(binary.LittleEndian.Uint32(b[:])),
		fontRef{typefaceID(binary.LittleEndian.Uint32(b[4:])), math.Float32frombits(binary.LittleEndian.Uint32(b[8:]))}
}

// styled is text with its fonts. When runs is not empty, font is that of the
// first run.
type styled struct {
	text string
	runs fontRuns
	font fontRef
}

func (s *System) styled(text string, runs []Run) styled {
	first := Style{}
	if len(runs) > 0 {
		first = runs[0].Style
	}
	out := styled{text: text, font: s.fontOf(first)}
	b, end := s.runBytes[:0], 0
	for i := range runs {
		r := &runs[i]
		n := min(max(r.Len, 0), len(text)-end)
		if i == len(runs)-1 {
			n = len(text) - end
		}
		if n == 0 {
			continue
		}
		f := s.fontOf(r.Style)
		end += n
		if len(b) == 0 {
			out.font = f
		} else if _, last := fontRuns(b[len(b)-fontRunBytes:]).at(0); last == f {
			b = b[:len(b)-fontRunBytes]
		}
		b = appendFontRun(b, end, f)
	}
	if len(b) > fontRunBytes {
		out.runs = fontRuns(b)
	}
	s.runBytes = b
	return out
}

// fontAt returns the font of the byte at an offset, and the end of its run.
func (t styled) fontAt(at int) (fontRef, int) {
	i := sort.Search(t.runs.len(), func(i int) bool { end, _ := t.runs.at(i); return at < end })
	if i == t.runs.len() {
		return t.font, len(t.text)
	}
	end, f := t.runs.at(i)
	return f, end
}

// slice returns a part of t, followed by a suffix in the font of the last byte
// before it.
func (s *System) slice(t styled, from, to int, suffix string) styled {
	out := styled{text: t.text[from:to], font: t.font}
	if suffix != "" {
		out.text += suffix
	}
	if t.runs == "" {
		return out
	}
	b := s.runBytes[:0]
	for at := from; at < to; {
		f, end := t.fontAt(at)
		if at == from {
			out.font = f
		}
		at = min(end, to)
		b = appendFontRun(b, at-from, f)
	}
	if to == from {
		out.font, _ = t.fontAt(max(from-1, 0))
	} else if suffix != "" {
		_, f := fontRuns(b[len(b)-fontRunBytes:]).at(0)
		b = appendFontRun(b[:len(b)-fontRunBytes], len(out.text), f)
	}
	if len(b) > fontRunBytes {
		out.runs = fontRuns(b)
	}
	s.runBytes = b
	return out
}
