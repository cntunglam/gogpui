package text

import (
	"container/list"
	"math"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
	"weak"
)

// Paragraph is text broken into lines. Width is the widest line, in points. It
// is read-only.
type Paragraph struct {
	Lines []*Line
	Width float32

	rows []row

	// narrower is the cache entry of the same text at the last width that was too
	// small for this paragraph. It saves a lookup.
	narrower *list.Element

	// long is the last line of text before it was broken, if it is long, and longRow
	// its first row.
	long    weak.Pointer[Line]
	longRow int
}

// row is the source of a line. Offsets are in UTF-16 and in bytes.
type row struct {
	index, end int // the text that the line shows, without an ellipsis
	at, atEnd  int
}

// Limits is the space for a paragraph.
type Limits struct {
	Width    float32 // in points; may be infinite
	Lines    int     // the most lines, or 0 for any number
	Ellipsis string  // ends text that is cut off
	NoWrap   bool    // break only at newlines
	Cut      bool    // cut text off between letters even without an ellipsis
}

func (l *Limits) cuts() bool { return l.Cut || l.Ellipsis != "" }

type paragraphKey struct {
	styled
	width   float32
	options uint32 // the other limits, by number
}

// limitsID numbers limits apart from their width, which keeps keys small.
func (s *System) limitsID(l Limits) uint32 {
	l.Width = 0
	if s.lastLimits < uint32(len(s.limits)) && s.limits[s.lastLimits] == l {
		return s.lastLimits
	}
	id, ok := s.limitsIDs[l]
	if !ok {
		id = uint32(len(s.limits))
		s.limitsIDs[l] = id
		s.limits = append(s.limits, l)
	}
	s.lastLimits = id
	return id
}

// roundingSlack accepts text in the width that was measured for it, after layout
// arithmetic.
const roundingSlack = 0.01

var infinity = float32(math.Inf(1))

// Wrap breaks text at newlines, and where a line would be wider than width. It
// splits a word only if the word alone is wider. With a width of 0 it breaks at
// every opportunity but keeps words whole, which gives the smallest width that
// layout should use. Spaces at the end of a wrapped line are not drawn.
func (s *System) Wrap(text string, st Style, width float32) *Paragraph {
	return s.Fit(text, st, Limits{Width: width})
}

// Fit is Wrap within more limits.
func (s *System) Fit(text string, st Style, l Limits) *Paragraph {
	s.refresh()
	return s.paragraph(styled{text: text, font: s.fontOf(st)}, l)
}

// Layout is Fit for text in several styles. The colors of the runs do not matter.
func (s *System) Layout(text string, runs []Run, l Limits) *Paragraph {
	s.refresh()
	return s.paragraph(s.styled(text, runs), l)
}

func (s *System) paragraph(t styled, l Limits) *Paragraph {
	if l.Width != l.Width || l.NoWrap && !l.cuts() {
		l.Width = infinity
	}
	l.Width, l.Lines = max(l.Width, 0), max(l.Lines, 0)
	key := paragraphKey{t, l.Width, s.limitsID(l)}
	var wide *Paragraph
	if l.Width != infinity {
		key.width = infinity
		var ok bool
		wide, ok = s.paragraphs.get(key)
		if !ok {
			wide = s.breakText(key, t, Limits{infinity, l.Lines, l.Ellipsis, l.NoWrap, l.Cut})
		}
		if wide.Width <= l.Width+roundingSlack {
			return wide
		}
		if e := wide.narrower; e != nil {
			if entry := e.Value.(*cached[paragraphKey, *Paragraph]); entry.key.width == l.Width && !entry.gone {
				return s.paragraphs.use(entry, e)
			}
		}
		key.width = l.Width
	}
	p, ok := s.paragraphs.get(key)
	if !ok {
		p = s.breakText(key, t, l)
	}
	if wide != nil {
		wide.narrower = s.paragraphs.entries[key]
	}
	return p
}

// breakText makes a paragraph and remembers it.
func (s *System) breakText(key paragraphKey, t styled, l Limits) *Paragraph {
	p := &Paragraph{}
	at, index := 0, 0
	long := len(t.text) >= minGrowing && l.Lines == 0 && !l.cuts()
	var old earlier
	place := -1
	if long {
		if old, at, place = s.before(key); old.row > 0 {
			p.Lines = append(p.Lines, old.Lines[:old.row]...)
			p.rows = append(p.rows, old.rows[:old.row]...)
		}
		if at > 0 {
			index = old.rows[old.row].index
		}
	}
	for more := true; more; {
		line, _, found := strings.Cut(t.text[at:], "\n")
		more = found
		end := at + len(line)
		shown := at + len(strings.TrimSuffix(line, "\r"))
		hidden := more && strings.Trim(t.text[end:], " \t\r\n") != ""
		if !s.breakLine(p, s.slice(t, at, shown, ""), at, index, l, hidden, old) {
			break
		}
		old = earlier{}
		at = end + 1
		index += utf16Len(line) + 1
	}
	bytes := 256
	for _, l := range p.Lines { // which the paragraph keeps in memory
		p.Width = max(p.Width, l.Width)
		bytes += l.bytes() + int(unsafe.Sizeof(row{}))
	}
	s.paragraphs.put(key, p, bytes)
	if long {
		s.growing.paragraphs.add(s.paragraphs.entries[key].Value.(*cached[paragraphKey, *Paragraph]), place)
	}
	return p
}

// Start returns the UTF-16 offset of a line in the text.
func (p *Paragraph) Start(line int) int { return p.rows[line].index }

// End returns the UTF-16 offset behind what a line shows. Spaces after it are not
// shown.
func (p *Paragraph) End(line int) int { return p.rows[line].end }

// LineAt returns the line that contains a UTF-16 offset. An offset between two
// lines belongs to the second one.
func (p *Paragraph) LineAt(index int) int {
	i := sort.Search(len(p.rows), func(i int) bool { return p.rows[i].index > index })
	return max(i-1, 0)
}

// IndexForX returns the UTF-16 offset in the text that is nearest to x in a line.
func (p *Paragraph) IndexForX(line int, x float32) int {
	r := p.rows[line]
	return min(r.index+p.Lines[line].IndexForX(x), r.end)
}

// XForIndex returns the caret position for a UTF-16 offset in a line.
func (p *Paragraph) XForIndex(line, index int) float32 {
	r := p.rows[line]
	return p.Lines[line].XForIndex(min(index, r.end) - r.index)
}

// Selection appends the parts of a line that show the text between two UTF-16
// offsets to out. An ellipsis stands for the text that it hides.
func (p *Paragraph) Selection(out []Interval, line, start, end int) []Interval {
	r, l := p.rows[line], p.Lines[line]
	if line+1 < len(p.rows) && start >= p.rows[line+1].index {
		return out
	}
	last := l.stopAt(end - r.index)
	if end > r.end {
		last = len(l.stops) - 1
	}
	return l.intervals(out, l.stopAt(min(start, r.end)-r.index), last)
}

// BytesOnLine appends the parts of a line that show a range of bytes to out.
func (p *Paragraph) BytesOnLine(out []Interval, line, start, end int) []Interval {
	r, l := p.rows[line], p.Lines[line]
	find := func(at int) int {
		return sort.Search(len(l.stops), func(i int) bool { return int(l.stops[i].at) >= at-r.at })
	}
	last := len(l.stops) - 1
	first := min(find(start), last)
	if end < r.atEnd {
		last = min(find(end), last)
	}
	if start >= r.atEnd && r.atEnd > r.at || start < r.at && end <= r.at {
		return out
	}
	return l.intervals(out, first, last)
}

func utf16Len(s string) (n int) {
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// cut is a grapheme boundary, where a line can end.
type cut struct {
	index int     // UTF-16 offset
	at    int     // byte offset
	x     float32 // width of the text in front of it
	allow bool    // Unicode allows a line break here
	// The end of the text before any spaces in front of the cut.
	textIndex int
	textAt    int
	textX     float32
}

// breakLine appends the lines for t, which has no newlines and starts at the
// given offsets of the paragraph. more says that there is more to see after t.
// The first lines come from an earlier paragraph, if there is one. It returns false
// when no further line may follow.
func (s *System) breakLine(p *Paragraph, t styled, at, index int, l Limits, more bool, old earlier) bool {
	add := func(line *Line, from, to cut) {
		p.Lines = append(p.Lines, line)
		p.rows = append(p.rows, row{
			index: index + from.index, end: index + max(to.textIndex, from.index),
			at: at + from.at, atEnd: at + max(to.textAt, from.at),
		})
	}
	full := func(lines int) bool { return l.Lines > 0 && len(p.Lines) >= l.Lines-lines }
	c := contextOf(t.text)
	whole := s.line(t, c)
	fits := whole.Width <= l.Width+roundingSlack
	if fits && !(more && full(1) && l.cuts()) {
		end := whole.stops[len(whole.stops)-1]
		add(whole, cut{}, cut{textIndex: int(end.index), textAt: int(end.at)})
		return !full(0)
	}
	from, first := 0, 0
	if len(t.text) >= minGrowing {
		p.long, p.longRow = weak.Make(whole), len(p.rows)
	}
	next, kept := old.keep(p, whole)
	if kept {
		next -= at
		first = whole.stopAtByte(next - growingMargin)
		for first > 0 && flagHalf(t.text[whole.stops[first].at:]) { // which pair up from the first one
			first--
		}
	}
	cuts := s.cuts(t.text, whole, first)
	end := len(cuts) - 1
	if kept {
		from = sort.Search(end, func(i int) bool { return cuts[i].at >= next })
	}
	if l.NoWrap && !(more && full(1)) && cuts[end].textX <= l.Width+roundingSlack {
		add(s.piece(t, c, cuts, 0, end, ""), cuts[0], cuts[end])
		return !full(0)
	}
	for {
		to, line := from, whole
		if !l.NoWrap && from < end {
			to, line = s.nextLine(t, c, cuts, from, l.Width)
		}
		if l.cuts() && (l.NoWrap || full(1) && (more || to < end)) {
			to, line = s.shorten(t, c, cuts, from, l)
		}
		add(line, cuts[from], cuts[to])
		if full(0) {
			return false
		}
		if l.NoWrap || to == end {
			return true
		}
		from = to
	}
}

// nextLine returns the line that starts at a cut, and the cut where it ends.
func (s *System) nextLine(t styled, c context, cuts []cut, from int, width float32) (int, *Line) {
	limit := width + roundingSlack
	// The width from the whole line is close; the shaped piece decides.
	fits := func(to int) bool { return max(cuts[to].textX-cuts[from].x, 0) <= limit }
	to, widest := -1, from+1
	for i := from + 1; i < len(cuts); i++ {
		ok := fits(i)
		if ok {
			widest = i
		}
		if cuts[i].allow && (ok || width == 0 && to < 0) {
			to = i
		}
		if !ok && (to >= 0 || width > 0) {
			break
		}
	}
	words := to >= 0
	if !words {
		to = widest
	}
	l := s.piece(t, c, cuts, from, to, "")
	for l.Width > limit && width > 0 {
		next := to - 1
		for words && next > from && !cuts[next].allow {
			next--
		}
		if next <= from {
			if !words {
				break
			}
			words, next = false, to-1 // the word alone is too wide
			if next <= from {
				break
			}
		}
		to = next
		l = s.piece(t, c, cuts, from, to, "")
	}
	return to, l
}

// shorten returns the longest line from a cut that fits with an ellipsis, and
// the cut where its text ends. The ellipsis alone may be too wide.
func (s *System) shorten(t styled, c context, cuts []cut, from int, l Limits) (int, *Line) {
	limit := l.Width + roundingSlack
	to := from // the ellipsis has the font of the last letter, so its width depends on to
	for to < len(cuts)-1 && cuts[to+1].textX-cuts[from].x <= limit {
		to++
	}
	for {
		line := s.piece(t, c, cuts, from, to, l.Ellipsis)
		if line.Width <= limit || to == from {
			return to, line
		}
		to--
	}
}

// piece shapes the text between two cuts, without the spaces at its end.
func (s *System) piece(t styled, c context, cuts []cut, from, to int, suffix string) *Line {
	return s.line(s.slice(t, cuts[from].at, max(cuts[to].textAt, cuts[from].at), suffix), c)
}

func flagHalf(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return '🇦' <= r && r <= '🇿'
}

// cuts returns the grapheme boundaries of a shaped line from a stop on, including
// both ends.
func (s *System) cuts(text string, l *Line, first int) []cut {
	s.breaks = s.breaks[:0]
	start := l.stops[first]
	runes := []rune(text[start.at:])
	allowed := make([]bool, len(runes)+1)
	s.segments.Init(runes)
	for it := s.segments.LineIterator(); it.Next(); {
		allowed[it.Line().Offset] = true
	}
	allowed[len(runes)] = true

	i := 0 // the character at the cut
	next := cut{index: int(start.index), at: int(start.at), textIndex: int(start.index), textAt: int(start.at)}
	for n := first; n < len(l.stops); n++ {
		st := l.stops[n]
		if at := int(st.at); at > next.at {
			previous := text[next.at:at]
			i += utf8.RuneCountInString(previous)
			next.index, next.at = int(st.index), at
			next.x += abs(l.stops[n-1].end - l.stops[n-1].x)
			if strings.Trim(previous, " \t") != "" {
				next.textIndex, next.textAt, next.textX = next.index, at, next.x
			}
		}
		next.allow = allowed[i]
		s.breaks = append(s.breaks, next)
	}
	return s.breaks
}
