package text

import (
	"slices"
	"sort"
	"strings"
	"unicode"
	"weak"

	"github.com/go-text/typesetting/language"
)

const (
	// minGrowing is the length of text, in bytes, from which its shape and its lines
	// are made from those of an earlier text with the same start.
	minGrowing = 1024
	// growingMargin is the number of bytes at the end of a text that can look
	// different when more text follows, and of those in front of a letter that can
	// change it.
	growingMargin = 64
	maxGrowing    = 32 // long lines and paragraphs to remember
)

// growing remembers recent long results, as long as something else keeps them.
type growing struct {
	lines      recent[Line]
	paragraphs recent[cached[paragraphKey, *Paragraph]]
}

type recent[T any] struct {
	items [maxGrowing]weak.Pointer[T]
	added [maxGrowing]uint64 // the value of count when the item came
	count uint64
}

// longest returns the item with the longest common start, its length, and its place.
func (r *recent[T]) longest(common func(*T) int) (item *T, length, place int) {
	place = -1
	for i := range r.items {
		if v := r.items[i].Value(); v != nil {
			if n := common(v); n > length {
				item, length, place = v, n, i
			}
		}
	}
	return item, length, place
}

// add remembers an item in the place of the one that it continues, or of the oldest
// one if place is negative.
func (r *recent[T]) add(item *T, place int) {
	if place < 0 {
		place = 0
		for i, n := range r.added {
			if n < r.added[place] {
				place = i
			}
		}
	}
	r.count++
	r.items[place], r.added[place] = weak.Make(item), r.count
}

// continues reports whether a text that shares its first bytes with an old one is
// likely the same text at a later time.
func continues(old string, same int) bool { return len(old)-same < minGrowing/2 }

// common returns the length of the start that two texts share, with its fonts.
func (t styled) common(o styled) int {
	n := min(len(t.text), len(o.text))
	const block = 512
	at := 0
	for at+block <= n && t.text[at:at+block] == o.text[at:at+block] {
		at += block
	}
	for at < n && t.text[at] == o.text[at] {
		at++
	}
	if t.runs == "" && o.runs == "" && t.font == o.font {
		return at
	}
	for from := 0; from < at; {
		f, end := t.fontAt(from)
		g, otherEnd := o.fontAt(from)
		if f != g {
			return from
		}
		from = min(end, otherEnd)
	}
	return at
}

// longLine shapes a long line. It keeps the start of an earlier one, and shapes the
// rest together with some letters that both have.
func (s *System) longLine(key lineKey) *Line {
	if key.context.base == directionAuto {
		key.context = contextOf(key.text)
	}
	old, same, place := s.growing.lines.longest(func(l *Line) int {
		if l.turns || l.rightToLeft || l.key.context != key.context {
			return 0
		}
		return l.key.common(key.styled)
	})
	var l *Line
	if same > minGrowing/2 {
		l = s.extend(old, key, same)
	}
	if l == nil {
		l = s.shape(key)
	}
	if old != nil && !continues(old.key.text, same) {
		place = -1
	}
	s.growing.lines.add(l, place)
	return l
}

// extend returns the line for key, whose first bytes are the same as in old. It
// returns nil if the start of the line could look different.
func (s *System) extend(old *Line, key lineKey, same int) *Line {
	// The old line lasts to join. The new part starts at from, two margins earlier,
	// and must agree with the old line for a margin on both sides of join.
	join := old.stopAtByte(same - 2*growingMargin)
	from := old.stopAtByte(int(old.stops[join].at) - 2*growingMargin)
	joinAt, start := old.stops[join].at, old.stops[from]
	rest := s.shape(lineKey{s.slice(key.styled, int(start.at), len(key.text), ""), key.context})
	if rest.turns {
		return nil
	}
	first, last := max(joinAt-growingMargin, 0), joinAt+growingMargin

	oldStops := old.stops[old.stopAtByte(int(first)):old.stopAtByte(int(last))]
	newStops := rest.stops[rest.stopAtByte(int(first-start.at)):rest.stopAtByte(int(last-start.at))]
	if !slices.EqualFunc(oldStops, newStops, func(a, b stop) bool { return a.at == b.at+start.at }) {
		return nil
	}
	glyphAt := func(l *Line, at int32) int {
		return sort.Search(len(l.glyphs), func(i int) bool { return l.glyphs[i].at >= at })
	}
	oldGlyphs := old.glyphs[glyphAt(old, first):glyphAt(old, last)]
	newGlyphs := rest.glyphs[glyphAt(rest, first-start.at):glyphAt(rest, last-start.at)]
	if !slices.EqualFunc(oldGlyphs, newGlyphs, func(a, b glyph) bool {
		return a.face == b.face && a.id == b.id && a.at == b.at+start.at && a.size == b.size
	}) {
		return nil
	}

	// The font of a sign that the main font lacks depends on the letters and signs
	// around it, at any distance.
	foreign := func(r rune) bool {
		sc := language.LookupScript(r)
		return sc.Strong() && sc != language.Latin
	}
	fontOf := func(at int) *face {
		f, _ := rest.key.fontAt(at)
		return s.mainFace(f)
	}
	replaced := func(g glyph) bool { return g.face.emoji == nil && g.face != fontOf(int(g.at)) }
	known := slices.ContainsFunc(newGlyphs, replaced)
	signs := slices.ContainsFunc(rest.glyphs[glyphAt(rest, joinAt-start.at):], func(g glyph) bool { return g.id == 0 || replaced(g) })
	for at, r := range key.text[joinAt:] { // spaces have no glyph
		if r > ' ' && unicode.IsSpace(r) && !fontOf(int(joinAt-start.at)+at).has([]rune{r}) {
			signs = true
		}
	}
	letters := strings.ContainsFunc(key.text[joinAt:], foreign) || strings.ContainsFunc(old.key.text[joinAt:], foreign)
	if signs && !known ||
		(signs || letters) && !strings.ContainsFunc(key.text[first:last], foreign) {
		return nil
	}

	l := &Line{key: key}
	s.fitFonts(l)
	next := rest.stopAtByte(int(joinAt - start.at))
	shift := float64(old.stops[join].x) - float64(rest.stops[next].x)
	move := func(x float32) float32 { return float32(float64(x) + shift) }
	l.Width = move(rest.Width)

	kept, added := old.glyphs[:glyphAt(old, joinAt)], rest.glyphs[glyphAt(rest, joinAt-start.at):]
	l.glyphs = append(make([]glyph, 0, len(kept)+len(added)), kept...)
	for _, g := range added {
		g.at += start.at
		g.x = move(g.x)
		l.glyphs = append(l.glyphs, g)
	}
	l.stops = append(make([]stop, 0, join+len(rest.stops)-next), old.stops[:join]...)
	for _, st := range rest.stops[next:] {
		l.stops = append(l.stops, stop{st.index + start.index, st.at + start.at, move(st.x), move(st.end)})
	}
	return l
}

// sameWidth compares the space of a grapheme in two lines, apart from rounding.
func sameWidth(a, b stop) bool {
	return abs(abs(a.end-a.x)-abs(b.end-b.x)) <= roundingSlack+max(abs(a.x), abs(a.end), abs(b.x), abs(b.end))*3e-7
}

// earlier is a paragraph of the same width, whose text starts in the same way.
type earlier struct {
	*Paragraph
	row  int // the first one of the line of text to break
	safe int // text in front of this byte is the same, and can be broken in the same places
}

// before returns the earlier paragraph with the longest common start, and its place in
// growing. at is where the line of text begins in which the common start ends, or 0 if
// there is no such paragraph.
func (s *System) before(key paragraphKey) (e earlier, at, place int) {
	old, same, place := s.growing.paragraphs.longest(func(o *cached[paragraphKey, *Paragraph]) int {
		if o.key.width != key.width {
			return 0
		}
		return o.key.common(key.styled)
	})
	if same <= minGrowing/2 {
		return earlier{}, 0, -1
	}
	at = strings.LastIndexByte(key.text[:same], '\n') + 1
	rows := old.value.rows
	row := sort.Search(len(rows), func(i int) bool { return rows[i].at >= at })
	if !continues(old.key.text, same) {
		place = -1
	}
	return earlier{old.value, row, same - growingMargin}, at, place
}

// keep appends the lines of the earlier paragraph that stay, and returns the byte
// offset where the next line starts. whole is the line of text to break. The end of a
// line depends on the widths in it and in the next one.
func (e earlier) keep(p *Paragraph, whole *Line) (at int, ok bool) {
	if e.Paragraph == nil || e.longRow != e.row {
		return 0, false
	}
	old := e.long.Value()
	if old == nil || old.key.context != whole.key.context {
		return 0, false
	}
	rows := e.rows[e.row:]
	safe := e.safe
	for i, st := range old.stops[:min(len(old.stops), len(whole.stops))] {
		if at := rows[0].at + int(st.at); at >= safe || st.at != whole.stops[i].at || !sameWidth(st, whole.stops[i]) {
			safe = min(at, safe)
			break
		}
	}
	n := sort.Search(len(rows), func(i int) bool { return rows[i].at > safe }) - 2
	if n < 1 {
		return 0, false
	}
	p.Lines = append(p.Lines, e.Lines[e.row:e.row+n]...)
	p.rows = append(p.rows, rows[:n]...)
	return rows[n].at, true
}
