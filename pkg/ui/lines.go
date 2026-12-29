package ui

import (
	"slices"
	"sort"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/text"
)

const (
	maxPart  = 2048 // UTF-16 units; longer paragraphs are wrapped in parts
	maxMoved = 8    // the parts behind an edit that may wrap differently
)

// wrapped lays out a text of several paragraphs in rows of a limited width. An
// edit wraps only the paragraph around it, and only a part of a long one.
type wrapped struct {
	box      float32 // the width of the box, with room for the caret
	revision int     // of the document

	system *text.System
	fonts  int // of the system
	style  text.Style
	width  float32
	units  []uint16
	parts  []part // at least one after update
}

// part is a paragraph without its line break, or some rows of a long paragraph.
type part struct {
	start, end int // UTF-16 offsets
	row        int // the number of its first row
	rows       []int32
	last       bool   // the paragraph ends here
	text       string // set when it is first needed
}

// oneRow holds where the rows of most parts start, relative to the part.
var oneRow = []int32{0}

func common(a, b []uint16) (prefix, suffix int) {
	n := min(len(a), len(b))
	for prefix < n && a[prefix] == b[prefix] {
		prefix++
	}
	for suffix < n-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	return prefix, suffix
}

// update wraps units, reusing what did not change since the last call.
func (l *wrapped) update(system *text.System, style text.Style, units []uint16, width float32) {
	fonts := system.Fonts()
	same := l.system == system && l.fonts == fonts && l.style == style && l.width == width && len(l.parts) > 0
	if same && slices.Equal(l.units, units) {
		return
	}
	old := l.parts
	first, rest := 0, len(old) // old[rest:] can stay
	from, shift, unchanged := 0, len(units)-len(l.units), len(units)+1
	if same {
		prefix, suffix := common(l.units, units)
		first = sort.Search(len(old), func(i int) bool { return old[i].end >= prefix })
		if first > 0 && !old[first-1].last { // a shorter word can move up to its last row
			first--
		}
		from = old[first].start
		rest = sort.Search(len(old), func(i int) bool { return old[i].start > len(l.units)-suffix })
		unchanged = len(units) - suffix
	}
	l.system, l.fonts, l.style, l.width, l.units = system, fonts, style, width, append(l.units[:0], units...)

	var changed []part
	moved := 0
	for {
		for rest < len(old) && old[rest].start+shift < from {
			rest++
		}
		if rest < len(old) && old[rest].start+shift == from {
			break
		}
		p := l.wrap(from)
		if from > unchanged && !p.last {
			moved++
		}
		p, moved = l.join(p, old[rest:], shift, moved)
		changed = append(changed, p)
		if from = p.end; p.last {
			if from++; from > len(units) {
				rest = len(old)
				break
			}
		}
	}
	for i := rest; i < len(old); i++ {
		old[i].start += shift
		old[i].end += shift
	}
	l.parts = slices.Replace(old, first, rest, changed...)
	l.number(first)
}

// wrap returns the part that starts at from.
func (l *wrapped) wrap(from int) part {
	end := from
	for end < len(l.units) && l.units[end] != '\n' && end-from <= maxPart*3/2 {
		end++
	}
	if end == len(l.units) || l.units[end] == '\n' {
		return l.rows(from, end, true)
	}
	for size := maxPart; ; size *= 2 {
		end = from
		for end < len(l.units) && l.units[end] != '\n' && end-from < size {
			end++
		}
		last := end == len(l.units) || l.units[end] == '\n'
		if !last && utf16.IsSurrogate(rune(l.units[end-1])) && l.units[end-1] < 0xdc00 {
			end--
		}
		p := l.rows(from, end, last)
		if last {
			return p
		}
		if n := len(p.rows); n > 1 { // its last row can go on
			return part{start: from, end: from + int(p.rows[n-1]), rows: p.rows[:n-1]}
		}
	}
}

func (l *wrapped) rows(from, end int, last bool) part {
	p := part{start: from, end: end, last: last, rows: oneRow}
	if from < end {
		p.rows = starts(l.paragraph(&p))
		p.text = "" // only for parts that are seen
	}
	return p
}

func starts(p *text.Paragraph) []int32 {
	if len(p.Lines) == 1 {
		return oneRow
	}
	rows := make([]int32, len(p.Lines))
	for i := range rows {
		rows[i] = int32(p.Start(i))
	}
	return rows
}

// join ends p where an old part of the same paragraph starts, if a row starts
// there too. After some parts without such a place, it makes one.
func (l *wrapped) join(p part, old []part, shift, moved int) (part, int) {
	for i := len(old) - 1; i >= 0; i-- {
		at := old[i].start + shift
		if at <= p.start || at >= p.end {
			continue
		}
		row, found := slices.BinarySearch(p.rows, int32(at-p.start))
		if found {
			p.end, p.rows, p.last = at, p.rows[:row], false
			return p, 0
		}
	}
	if moved > maxMoved {
		for i := len(old) - 1; i >= 0; i-- { // the last one, so that parts stay large
			if at := old[i].start + shift; at > p.start && at < p.end && l.units[at-1] != '\n' {
				return l.rows(p.start, at, false), 0
			}
		}
	}
	return p, moved
}

// number counts the rows from a part on.
func (l *wrapped) number(from int) {
	row := 0
	if from > 0 {
		row = l.parts[from-1].row + len(l.parts[from-1].rows)
	}
	for i := from; i < len(l.parts); i++ {
		l.parts[i].row = row
		row += len(l.parts[i].rows)
	}
}

func (l *wrapped) paragraph(p *part) *text.Paragraph {
	if p.text == "" {
		p.text = string(utf16.Decode(l.units[p.start:p.end]))
	}
	return l.system.Wrap(p.text, l.style, l.width)
}

func (l *wrapped) count() int {
	p := l.parts[len(l.parts)-1]
	return p.row + len(p.rows)
}

func (l *wrapped) partAt(row int) int {
	return max(sort.Search(len(l.parts), func(i int) bool { return l.parts[i].row > row })-1, 0)
}

// row is a line of the box. Its end leaves out the spaces after which the
// paragraph goes on in the next row.
type row struct {
	*text.Line
	start, end int
}

func (l *wrapped) row(n int) row {
	o := &l.parts[l.partAt(n)]
	p := l.paragraph(o)
	line := min(max(n-o.row, 0), len(p.Lines)-1)
	r := row{p.Lines[line], o.start + p.Start(line), o.start + p.End(line)}
	if line < len(p.Lines)-1 {
		return r
	}
	end := o.end
	for !o.last && end > r.start && l.units[end-1] == ' ' {
		end--
	}
	if r.end != end { // the paragraph has left out spaces, or has too many
		r.Line = l.system.ShapeWithin(o.text, string(utf16.Decode(l.units[r.start:end])), l.style)
		r.end = end
	}
	return r
}

// x returns the position of the caret at an offset, from the start of the row.
func (r row) x(index int) float32 { return r.XForIndex(min(index, r.end) - r.start) }

// selection appends the parts of the row that show the text between two offsets.
func (r row) selection(out []text.Interval, from, to int) []text.Interval {
	if from, to = max(from, r.start), min(to, r.end); from < to {
		out = r.Selection(out, from-r.start, to-r.start)
	}
	return out
}

// rowOf returns the row of an offset. Between two rows of a word that is split,
// atEnd chooses the first one.
func (l *wrapped) rowOf(index int, atEnd bool) int {
	i := max(sort.Search(len(l.parts), func(i int) bool { return l.parts[i].start > index })-1, 0)
	p := l.parts[i]
	line := max(sort.Search(len(p.rows), func(i int) bool { return p.start+int(p.rows[i]) > index })-1, 0)
	row := p.row + line
	if atEnd && row > 0 {
		if l.row(row-1).end == index {
			return row - 1
		}
	}
	return row
}

// index returns the offset of the caret position nearest to x in a row, and
// whether it is the end of the row and also the start of the next one.
func (l *wrapped) index(row int, x float32) (index int, atEnd bool) {
	r := l.row(row)
	index = min(r.start+r.IndexForX(x), r.end)
	return index, l.rowOf(index, false) != row
}

func abs(v float32) float32 { return max(v, -v) }

// characterAt returns the start of the character under x, or of the last one if
// x is behind it.
func (l *wrapped) characterAt(row int, x float32) int {
	r := l.row(row)
	i, _ := l.index(row, x)
	if i > r.start {
		start, _ := text.Grapheme(l.units, i-1)
		if i == r.end {
			return start
		}
		for _, v := range r.selection(nil, start, i) {
			if v.Left <= x && x < v.Right {
				return start
			}
		}
	}
	return i
}

// beside returns the next caret position to the right or to the left of an
// offset in a row.
func (l *wrapped) beside(row, index int, right bool) int {
	r := l.row(row)
	if index <= r.end {
		if to := r.start + r.Beside(index-r.start, right); to != index {
			return to
		}
	}
	if right != r.RightToLeft() {
		_, index = text.Grapheme(l.units, index)
	} else if index > 0 {
		index, _ = text.Grapheme(l.units, index-1)
	}
	return index
}
