package gpui

import (
	"math"
	"slices"
)

// heights holds the heights of rows, of which many are unknown. A row that was
// never measured counts as the average of the others.
type heights struct {
	blocks []heightBlock
	count  int
	known  int
	sum    float64 // of the known ones
}

// heightBlock holds successive rows. values is nil while none is known, whatever
// their number; an unknown height in it is NaN.
type heightBlock struct {
	count, known int
	sum          float64
	values       []float32
}

const heightBlockSize = 256

var unknownHeight = float32(math.NaN())

// average is the height of a row that was not measured.
func (h *heights) average() float64 {
	if h.known == 0 {
		return 0
	}
	return h.sum / float64(h.known)
}

func (b *heightBlock) total(average float64) float64 {
	return b.sum + float64(b.count-b.known)*average
}

// total returns the height of all rows.
func (h *heights) total() float64 { return h.sum + float64(h.count-h.known)*h.average() }

// find returns the block that contains row i, and the row's number in it.
func (h *heights) find(i int) (block, within int) {
	for block = range h.blocks {
		if i < h.blocks[block].count {
			return block, i
		}
		i -= h.blocks[block].count
	}
	return len(h.blocks), 0
}

// split makes row i the first of a block, and returns that block.
func (h *heights) split(i int) int {
	at, within := h.find(i)
	if within == 0 {
		return at
	}
	b := h.blocks[at]
	first, second := heightBlock{count: within}, heightBlock{count: b.count - within}
	if b.values != nil {
		first.values, second.values = slices.Clone(b.values[:within]), slices.Clone(b.values[within:])
		first.add()
		second.add()
	}
	h.blocks = slices.Insert(h.blocks, at+1, second)
	h.blocks[at] = first
	return at + 1
}

// add computes the sums from the values.
func (b *heightBlock) add() {
	b.known, b.sum = 0, 0
	for _, v := range b.values {
		if v == v {
			b.known++
			b.sum += float64(v)
		}
	}
	if b.known == 0 {
		b.values = nil
	}
}

// splice replaces the rows from up to to by count rows of unknown height.
func (h *heights) splice(from, to, count int) {
	first, last := h.split(from), 0
	last = h.split(to)
	for _, b := range h.blocks[first:last] {
		h.known -= b.known
		h.sum -= b.sum
	}
	h.count += count - (to - from)
	if count > 0 {
		h.blocks = slices.Replace(h.blocks, first, last, heightBlock{count: count})
	} else {
		h.blocks = slices.Delete(h.blocks, first, last)
	}
	for i := min(first+1, len(h.blocks)-1); i > 0 && i >= first; i-- {
		h.join(i)
	}
	if h.known == 0 {
		h.sum = 0
	}
}

// join merges block i into the one before it, if both are small or unknown.
func (h *heights) join(i int) {
	a, b := &h.blocks[i-1], &h.blocks[i]
	switch {
	case a.values == nil && b.values == nil:
	case a.count+b.count > heightBlockSize:
		return
	default:
		values := make([]float32, 0, heightBlockSize)
		for _, part := range [...]*heightBlock{a, b} {
			if part.values != nil {
				values = append(values, part.values...)
				continue
			}
			for range part.count {
				values = append(values, unknownHeight)
			}
		}
		a.values = values
	}
	a.count, a.known, a.sum = a.count+b.count, a.known+b.known, a.sum+b.sum
	h.blocks = slices.Delete(h.blocks, i, i+1)
}

// set stores the measured height of row i.
func (h *heights) set(i int, v float32) {
	at, within := h.find(i)
	if b := &h.blocks[at]; b.values == nil && b.count > heightBlockSize {
		start := i - within%heightBlockSize
		at = h.split(start)
		h.split(min(start+heightBlockSize, h.count))
		within = i - start
	}
	b := &h.blocks[at]
	if b.values == nil {
		b.values = make([]float32, b.count)
		for k := range b.values {
			b.values[k] = unknownHeight
		}
	}
	old := b.values[within]
	if old == v {
		return
	}
	if old == old {
		b.sum -= float64(old)
		h.sum -= float64(old)
	} else {
		b.known++
		h.known++
	}
	b.values[within] = v
	b.sum += float64(v)
	h.sum += float64(v)
}

// unknown returns the first row from i on that was not measured, or the number of
// rows.
func (h *heights) unknown(i int) int {
	if h.known == h.count {
		return h.count
	}
	at, within := h.find(i)
	i -= within
	for ; at < len(h.blocks); at++ {
		b := &h.blocks[at]
		if b.values == nil && within < b.count {
			return i + within
		}
		for k := within; k < len(b.values) && b.known < b.count; k++ {
			if v := b.values[k]; v != v {
				return i + k
			}
		}
		i, within = i+b.count, 0
	}
	return h.count
}

// top returns the distance from the first row to row i.
func (h *heights) top(i int) (y float64) {
	average := h.average()
	for k := range h.blocks {
		b := &h.blocks[k]
		if i >= b.count {
			y += b.total(average)
			i -= b.count
			continue
		}
		if b.values == nil {
			return y + float64(i)*average
		}
		for _, v := range b.values[:i] {
			y += orAverage(v, average)
		}
		return y
	}
	return y
}

func orAverage(v float32, average float64) float64 {
	if v != v {
		return average
	}
	return float64(v)
}

// at returns the row at a distance from the first one, and the rest of the
// distance. The result is the number of rows if the distance is beyond the last.
func (h *heights) at(y float64) (row int, rest float64) {
	average := h.average()
	for k := range h.blocks {
		b := &h.blocks[k]
		if t := b.total(average); y >= t {
			y -= t
			row += b.count
			continue
		}
		if b.values == nil {
			n := min(int(y/average), b.count-1)
			return row + n, y - float64(n)*average
		}
		for _, v := range b.values {
			if v := orAverage(v, average); y >= v {
				y -= v
				row++
				continue
			}
			return row, y
		}
	}
	return h.count, 0
}
