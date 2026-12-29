package text

import "slices"

// RightToLeft reports whether the line's main direction is from right to left.
func (l *Line) RightToLeft() bool { return l.rightToLeft }

// Beside returns the UTF-16 offset of the next caret position to the right or to
// the left. At the end of the line it returns the offset it was given. Repeated
// calls pass every position once, also where the direction of the text changes.
func (l *Line) Beside(utf16 int, right bool) int {
	at, step := l.stopAt(utf16), -1
	if right {
		step = 1
	}
	if !l.turns {
		return int(l.stops[min(max(at+step, 0), len(l.stops)-1)].index)
	}
	carets := l.carets()
	next := min(max(slices.Index(carets, at)+step, 0), len(carets)-1)
	return int(l.stops[carets[next]].index)
}

// carets returns the numbers of the stops as a caret meets them from left to
// right. Between two directions, the text that contains the other decides.
func (l *Line) carets() []int {
	n := len(l.levels)
	order := make([]int, n) // graphemes from left to right
	for i := range order {
		order[i] = i
	}
	for level := slices.Max(l.levels); level > 0; level-- {
		for i := 0; i < n; i++ {
			first := i
			for i < n && l.levels[order[i]] >= level {
				i++
			}
			slices.Reverse(order[first:i])
		}
	}
	base := uint8(0)
	if l.rightToLeft {
		base = 1
	}
	out := make([]int, n+1)
	for i := range out {
		left, right := base, base
		if i > 0 {
			left = l.levels[order[i-1]]
		}
		if i < n {
			right = l.levels[order[i]]
		}
		switch {
		case i > 0 && (left <= right || i == n && left == base): // the right side of the one before
			out[i] = order[i-1] + 1 - int(left%2)
		case i < n && (right <= left || i == 0 && right == base): // the left side of the one behind
			out[i] = order[i] + int(right%2)
		case (i == 0) == (base == 0):
			out[i] = 0
		default:
			out[i] = n
		}
	}
	return out
}
