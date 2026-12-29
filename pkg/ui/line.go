package ui

import (
	"slices"
	"sort"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/text"
)

const (
	maxWhole = 4096 // longer texts are shaped in chunks
	maxChunk = 1024
)

// textLine lays out a text on one line. It shapes a long text in chunks, so that
// an edit costs the same however long the text is.
type textLine struct {
	system *text.System
	style  text.Style
	units  []uint16
	chunks []chunk // at least one after update
}

type chunk struct {
	start, end int // UTF-16 offsets
	x, width   float32
}

// update lays out units, reusing what did not change since the last call.
func (l *textLine) update(system *text.System, style text.Style, units []uint16) {
	same := l.system == system && l.style == style && len(l.chunks) > 0
	if same && slices.Equal(l.units, units) {
		return
	}
	first, last := 0, len(l.chunks) // the chunks between them change
	from, to, shift := 0, len(units), len(units)-len(l.units)
	if same && len(units) > maxWhole && len(l.chunks) > 1 {
		prefix := 0
		for prefix < min(len(units), len(l.units)) && units[prefix] == l.units[prefix] {
			prefix++
		}
		suffix := 0
		for suffix < min(len(units), len(l.units))-prefix && units[len(units)-1-suffix] == l.units[len(l.units)-1-suffix] {
			suffix++
		}
		for first < len(l.chunks) && l.chunks[first].end < prefix {
			from = l.chunks[first].end
			first++
		}
		for last > first && l.chunks[last-1].start > len(l.units)-suffix {
			last--
			to = l.chunks[last].start + shift
		}
		if to-from < maxChunk/2 && last < len(l.chunks) { // chunks do not become ever smaller
			to = l.chunks[last].end + shift
			last++
		}
	} else {
		first = 0
	}
	l.system, l.style, l.units = system, style, append(l.units[:0], units...)
	var changed []chunk
	for from < to || len(changed) == 0 && first == 0 && last == len(l.chunks) {
		c := chunk{start: from, end: l.split(from, to)}
		c.width = l.shape(c).Width
		changed = append(changed, c)
		from = c.end
	}
	for i := last; i < len(l.chunks); i++ {
		l.chunks[i].start += shift
		l.chunks[i].end += shift
	}
	l.chunks = slices.Replace(l.chunks, first, last, changed...)
	l.place()
}

// split returns where the chunk that starts at from ends: behind a space if
// there is one nearby.
func (l *textLine) split(from, to int) int {
	if len(l.units) <= maxWhole || to-from <= maxChunk*3/2 {
		return to
	}
	end := from + maxChunk
	for at := end; at > end-maxChunk/4; at-- {
		if l.units[at-1] == ' ' && l.units[at] != ' ' {
			end = at
			break
		}
	}
	if start, _ := text.Grapheme(l.units, end); start > from {
		return start
	}
	return to
}

func (l *textLine) place() {
	x := float32(0)
	for i := range l.chunks {
		l.chunks[i].x = x
		x += l.chunks[i].width
	}
}

func (l *textLine) shape(c chunk) *text.Line {
	return l.system.Shape(string(utf16.Decode(l.units[c.start:c.end])), l.style)
}

func (l *textLine) width() float32 {
	c := l.chunks[len(l.chunks)-1]
	return c.x + c.width
}

// visible calls f for the chunks that show something between two positions. Their
// widths are brought up to date first, as fonts can arrive later.
func (l *textLine) visible(left, right float32, f func(c chunk, line *text.Line)) {
	first := l.chunkAt(left)
	for i := first; i < len(l.chunks) && (i == first || l.chunks[i].x <= right); i++ {
		if line := l.shape(l.chunks[i]); line.Width != l.chunks[i].width {
			l.chunks[i].width = line.Width
			l.place()
		}
		f(l.chunks[i], l.shape(l.chunks[i]))
	}
}

func (l *textLine) chunkAt(x float32) int {
	return max(sort.Search(len(l.chunks), func(i int) bool { return l.chunks[i].x > x })-1, 0)
}

// xForIndex returns the position of the caret at a UTF-16 offset.
func (l *textLine) xForIndex(index int) float32 {
	i := max(sort.Search(len(l.chunks), func(i int) bool { return l.chunks[i].start > index })-1, 0)
	c := l.chunks[i]
	return c.x + l.shape(c).XForIndex(index-c.start)
}

// indexForX returns the offset of the caret position nearest to x.
func (l *textLine) indexForX(x float32) int {
	c := l.chunks[l.chunkAt(x)]
	return c.start + l.shape(c).IndexForX(x-c.x)
}

// rightToLeft reports whether the main direction is from right to left.
func (l *textLine) rightToLeft() bool { return l.shape(l.chunks[0]).RightToLeft() }

// beside returns the next caret position to the right or to the left. In a text of
// several chunks it follows the main direction only.
func (l *textLine) beside(index int, right bool) int {
	if len(l.chunks) == 1 {
		return l.shape(l.chunks[0]).Beside(index, right)
	}
	if right != l.rightToLeft() {
		_, index = text.Grapheme(l.units, index)
	} else if index > 0 {
		index, _ = text.Grapheme(l.units, index-1)
	}
	return index
}

// characterAt returns the start of the character under x.
func (l *textLine) characterAt(x float32) int {
	i := l.indexForX(x)
	start, end := i, i
	if i > 0 {
		start, end = text.Grapheme(l.units, i-1)
	}
	for _, v := range l.selection(nil, start, end) {
		if v.Left <= x && x < v.Right {
			return start
		}
	}
	return i
}

// selection appends the parts of the line between two offsets to out.
func (l *textLine) selection(out []text.Interval, start, end int) []text.Interval {
	for _, c := range l.chunks {
		if c.end <= start || c.start >= end {
			continue
		}
		if start <= c.start && c.end <= end {
			out = append(out, text.Interval{Left: c.x, Right: c.x + c.width})
			continue
		}
		first := len(out)
		out = l.shape(c).Selection(out, max(start-c.start, 0), min(end, c.end)-c.start)
		for i := first; i < len(out); i++ {
			out[i].Left += c.x
			out[i].Right += c.x
		}
	}
	return out
}
