package text

import "math"

// edge is a directed line in pixels.
type pathEdge struct{ x0, y0, x1, y1 float64 }

// canvas adds up the signed area that edges cover in a rectangle of pixels. Between
// two shapes all of area is zero.
type canvas struct {
	w, h   int
	stride int         // two more columns than w take what lies on the right edge
	area   []float32   // the change of the covered area from one pixel to the next
	rows   []canvasRow // the part of area in use
	steps  int         // pixels visited since reset
}

type canvasRow struct {
	start       float32 // the covered area of what lies to the left
	first, last int32   // the pixels that differ from the one before
}

func (c *canvas) reset(w, h int) {
	c.w, c.h, c.stride, c.steps = w, h, w+2, 0
	if n := c.stride * h; n > len(c.area) {
		c.area = make([]float32, n)
	}
	c.rows = c.rows[:0]
	for range h {
		c.rows = append(c.rows, canvasRow{first: int32(c.stride)})
	}
}

// add adds an edge of a closed contour. The canvas starts at (left, top).
func (c *canvas) add(e pathEdge, left, top float64) {
	x0, y0, x1, y1, sign := e.x0-left, e.y0-top, e.x1-left, e.y1-top, 1.0
	if y0 == y1 {
		return
	}
	if y0 > y1 {
		x0, y0, x1, y1, sign = x1, y1, x0, y0, -1
	}
	if y1 <= 0 || y0 >= float64(c.h) {
		return
	}
	slope := (x1 - x0) / (y1 - y0)
	low, high := min(x0, x1), max(x0, x1)
	at := func(y float64) float64 { return min(max(x0+(y-y0)*slope, low), high) }
	from, to := max(y0, 0), min(y1, float64(c.h))
	x := at(from)
	for row := int(from); row < c.h && float64(row) < to; row++ {
		end := min(float64(row+1), to)
		next := at(end)
		c.span(row, x, next, (end-max(float64(row), from))*sign)
		x = next
	}
}

// span adds an edge within one row, which goes from x0 to x1 and covers the
// signed height d.
func (c *canvas) span(y int, x0, x1, d float64) {
	c.steps += 6 // takes about as long as so many pixels
	r := &c.rows[y]
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	w := float64(c.w)
	if x1 <= 0 {
		r.start += float32(d)
		return
	}
	if x0 >= w {
		return
	}
	if x0 < 0 {
		part := d * -x0 / (x1 - x0)
		r.start += float32(part)
		d, x0 = d-part, 0
	}
	if x1 > w {
		d, x1 = d*(w-x0)/(x1-x0), w
	}
	row := c.area[y*c.stride : (y+1)*c.stride]
	first, last := int(x0), int(math.Ceil(x1))
	r.first, r.last = min(r.first, int32(first)), max(r.last, int32(max(last, first+1)))
	if last <= first+1 {
		right := (x0+x1)/2 - float64(first)
		row[first] += float32(d * (1 - right))
		row[first+1] += float32(d * right)
		return
	}
	c.steps += last - first
	// The covered share of each pixel is the integral of a ramp from x0 to x1.
	covered, slope := 0.0, 1/(x1-x0)
	integral := func(x float64) float64 {
		t := min(max(x-x0, 0), x1-x0)
		return t*t*slope/2 + max(x-x1, 0)
	}
	before := 0.0
	for i := first; i <= last; i++ {
		after := integral(float64(i + 1))
		share := after - before
		row[i] += float32(d * (share - covered))
		covered, before = share, after
	}
}

// opacity returns the pixel for a covered area.
func (rule FillRule) opacity(area float32) byte {
	if area < 0 {
		area = -area
	}
	if rule == EvenOdd && area > 1 {
		if area -= 2 * float32(int(area/2)); area > 1 {
			area = 2 - area
		}
	}
	return byte(min(area, 1)*255 + 0.5)
}

// plain returns the pixel that fills the canvas if no edge lies within it.
func (c *canvas) plain(rule FillRule) (v byte, ok bool) {
	for i := range c.rows {
		r := &c.rows[i]
		pixel := rule.opacity(r.start)
		if r.last > 0 || i > 0 && pixel != v {
			return 0, false
		}
		v = pixel
	}
	return v, true
}

// coverage writes the pixels of the shape into rows of the given stride, and
// reports whether all are blank or all are covered. It leaves the canvas empty.
func (c *canvas) coverage(rule FillRule, pixels []byte, stride int) (blank, solid bool) {
	blank, solid = true, true
	fill := func(out []byte, v byte) {
		if len(out) == 0 {
			return
		}
		blank, solid = blank && v == 0, solid && v == 255
		for i := range out {
			out[i] = v
		}
	}
	for y := range c.rows {
		r, out := &c.rows[y], pixels[y*stride:y*stride+c.w]
		sum := r.start
		first, last := min(int(r.first), c.w), min(int(r.last)+1, c.w)
		if r.last == 0 {
			fill(out, rule.opacity(sum))
			continue
		}
		fill(out[:first], rule.opacity(sum))
		row := c.area[y*c.stride:]
		for x := first; x < last; x++ {
			sum += row[x]
			v := rule.opacity(sum)
			blank, solid = blank && v == 0, solid && v == 255
			out[x] = v
		}
		fill(out[last:], rule.opacity(sum))
		clear(row[r.first : r.last+1])
	}
	return blank, solid
}
