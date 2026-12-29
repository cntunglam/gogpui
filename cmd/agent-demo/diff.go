package main

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/cntunglam/gogpui/pkg/text"
)

type rowKind uint8

const (
	same rowKind = iota
	removed
	added
	edited // a removed line beside the added one that replaces it
)

// row is a line of a diff that shows both files side by side.
type row struct {
	kind             rowKind
	oldLine, newLine int    // numbers from 1, or 0 on a side without a line
	old, new         string // with their line breaks

	// The bytes of an edited line that differ. They begin and end between characters
	// as the user sees them.
	oldPart, newPart [2]int
}

// maxTable limits the comparison of two blocks of lines that have no unique line in
// common. Larger blocks count as replaced.
const maxTable = 1 << 20

// diffLines compares two texts line by line.
func diffLines(old, new string) []row {
	d := differ{old: lines(old), new: lines(new)}
	ids := map[string]int{}
	number := func(all []string) []int {
		out := make([]int, len(all))
		for i, l := range all {
			id, ok := ids[l]
			if !ok {
				id = len(ids)
				ids[l] = id
			}
			out[i] = id
		}
		return out
	}
	d.a, d.b = number(d.old), number(d.new)
	d.count = make([][2]int, len(ids))
	d.place = make([]int, len(ids))
	d.compare(0, len(d.a), 0, len(d.b))
	d.flush()
	return d.rows
}

// lines divides a text after its line breaks.
func lines(s string) []string {
	out := strings.SplitAfter(s, "\n")
	if out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

type differ struct {
	old, new []string
	a, b     []int // numbers for the lines; equal lines have the same
	rows     []row
	count    [][2]int // how often a line is in the compared parts
	place    []int    // of a line in b

	// Where the lines start that are not in rows yet: removed ones up to na, and added
	// ones up to nb.
	oldFrom, na, newFrom, nb int
}

// equal adds n lines that both texts have.
func (d *differ) equal(i, j, n int) {
	if n == 0 {
		return
	}
	d.flush()
	for k := range n {
		d.rows = append(d.rows, row{oldLine: i + k + 1, newLine: j + k + 1, old: d.old[i+k], new: d.new[j+k]})
	}
	d.oldFrom, d.newFrom = i+n, j+n
	d.na, d.nb = d.oldFrom, d.newFrom
}

// flush adds the lines that differ since the last equal ones.
func (d *differ) flush() {
	for d.oldFrom < d.na || d.newFrom < d.nb {
		var r row
		if d.oldFrom < d.na {
			r.kind, r.oldLine, r.old = removed, d.oldFrom+1, d.old[d.oldFrom]
			d.oldFrom++
		}
		if d.newFrom < d.nb {
			r.kind, r.newLine, r.new = r.kind+added, d.newFrom+1, d.new[d.newFrom]
			d.newFrom++
		}
		if r.kind == edited {
			r.oldPart, r.newPart = changedPart(r.old, r.new)
		}
		d.rows = append(d.rows, r)
	}
}

// compare finds the equal lines of a[i:iEnd] and b[j:jEnd].
func (d *differ) compare(i, iEnd, j, jEnd int) {
	n := 0
	for i+n < iEnd && j+n < jEnd && d.a[i+n] == d.b[j+n] {
		n++
	}
	d.equal(i, j, n)
	i, j = i+n, j+n
	n = 0
	for iEnd-n > i && jEnd-n > j && d.a[iEnd-n-1] == d.b[jEnd-n-1] {
		n++
	}
	iEnd, jEnd = iEnd-n, jEnd-n
	switch anchors := d.anchors(i, iEnd, j, jEnd); {
	case i == iEnd || j == jEnd:
		d.na, d.nb = iEnd, jEnd
	case len(anchors) > 0:
		for _, at := range anchors {
			d.compare(i, at[0], j, at[1])
			d.equal(at[0], at[1], 1)
			i, j = at[0]+1, at[1]+1
		}
		d.compare(i, iEnd, j, jEnd)
	case (iEnd-i)*(jEnd-j) <= maxTable:
		d.table(i, iEnd, j, jEnd)
	default:
		d.na, d.nb = iEnd, jEnd
	}
	d.equal(iEnd, jEnd, n)
}

// anchors returns the places of lines that are in both parts just once, as many as have
// the same order in both.
func (d *differ) anchors(i, iEnd, j, jEnd int) [][2]int {
	if i == iEnd || j == jEnd {
		return nil
	}
	for _, id := range d.a[i:iEnd] {
		d.count[id][0]++
	}
	for k, id := range d.b[j:jEnd] {
		d.count[id][1]++
		d.place[id] = j + k
	}
	var both [][2]int
	for k, id := range d.a[i:iEnd] {
		if d.count[id] == [2]int{1, 1} {
			both = append(both, [2]int{i + k, d.place[id]})
		}
	}
	for _, id := range d.a[i:iEnd] {
		d.count[id] = [2]int{}
	}
	for _, id := range d.b[j:jEnd] {
		d.count[id] = [2]int{}
	}
	// The longest rising sequence: ends holds the last place of the best one per length.
	var ends []int
	before := make([]int, len(both))
	for k, p := range both {
		n, _ := slices.BinarySearchFunc(ends, p[1], func(e, at int) int { return cmp.Compare(both[e][1], at) })
		before[k] = -1
		if n > 0 {
			before[k] = ends[n-1]
		}
		if n == len(ends) {
			ends = append(ends, k)
		} else {
			ends[n] = k
		}
	}
	if len(ends) == 0 {
		return nil
	}
	out := make([][2]int, len(ends))
	for n, k := len(ends)-1, ends[len(ends)-1]; k >= 0; n, k = n-1, before[k] {
		out[n] = both[k]
	}
	return out
}

// table finds the longest common sequence of two small parts.
func (d *differ) table(i, iEnd, j, jEnd int) {
	h, w := iEnd-i, jEnd-j
	length := make([]int32, (h+1)*(w+1))
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			at := y*(w+1) + x
			if d.a[i+y] == d.b[j+x] {
				length[at] = length[at+w+2] + 1
			} else {
				length[at] = max(length[at+w+1], length[at+1])
			}
		}
	}
	for y, x := 0, 0; ; {
		switch at := y*(w+1) + x; {
		case y == h || x == w:
			d.na, d.nb = iEnd, jEnd
			return
		case d.a[i+y] == d.b[j+x]:
			d.na, d.nb = i+y, j+x
			d.equal(i+y, j+x, 1)
			y, x = y+1, x+1
		case length[at+w+1] >= length[at+1]:
			y++
		default:
			x++
		}
	}
}

// changedPart returns the bytes in the middle of two lines that differ.
func changedPart(a, b string) (inA, inB [2]int) {
	const most = 512 // bytes to look for the start of a character, before giving up
	from := 0
	for from < min(len(a), len(b)) && a[from] == b[from] {
		from++
	}
	for start := from; !between(a, from) || !between(b, from); {
		if from--; start-from > most {
			from = 0
		}
	}
	n := 0
	for n < min(len(a), len(b))-from && a[len(a)-n-1] == b[len(b)-n-1] {
		n++
	}
	for start := n; !between(a, len(a)-n) || !between(b, len(b)-n); {
		if n--; start-n > most {
			n = 0
		}
	}
	return [2]int{from, len(a) - n}, [2]int{from, len(b) - n}
}

// between reports whether an offset is not inside a character as the user sees it.
func between(s string, at int) bool {
	if at <= 0 || at >= len(s) {
		return true
	}
	if !utf8.RuneStart(s[at]) {
		return false
	}
	if s[at-1] < utf8.RuneSelf && s[at] < utf8.RuneSelf {
		return s[at-1] != '\r' || s[at] != '\n'
	}
	const near = 64 // more than the characters that people write
	from, to := max(at-near, 0), min(at+near, len(s))
	for from > 0 && !utf8.RuneStart(s[from]) {
		from--
	}
	for from > 0 { // flags are pairs, which count from the first one
		r, n := utf8.DecodeLastRuneInString(s[:from])
		if r < '🇦' || r > '🇿' {
			break
		}
		from -= n
	}
	before := utf16.Encode([]rune(s[from:at]))
	start, _ := text.Grapheme(append(before, utf16.Encode([]rune(s[at:to]))...), len(before))
	return start == len(before)
}
