package text

import "math"

const (
	flatness    = 0.01    // how far lines may be from a curve, in pixels
	maxPieces   = 2000    // lines per curve
	maxDashes   = 100_000 // per contour
	maxArcSteps = 200     // lines per round corner
	maxEdges    = 1 << 20 // of a shape, above which curves and dashes become lines
)

type vec struct{ x, y float64 }

func (a vec) add(b vec) vec            { return vec{a.x + b.x, a.y + b.y} }
func (a vec) sub(b vec) vec            { return vec{a.x - b.x, a.y - b.y} }
func (a vec) times(f float64) vec      { return vec{a.x * f, a.y * f} }
func (a vec) dot(b vec) float64        { return a.x*b.x + a.y*b.y }
func (a vec) cross(b vec) float64      { return a.x*b.y - a.y*b.x }
func (a vec) length() float64          { return math.Hypot(a.x, a.y) }
func (a vec) mix(b vec, t float64) vec { return vec{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }

// node is a point of a flattened contour. The contour has no corner at a smooth
// one, although the lines that take the place of a curve may.
type node struct {
	vec
	smooth bool
}

// outliner turns shapes into closed contours of lines. It reuses its memory.
type outliner struct {
	edges  []pathEdge
	nodes  []node
	part   []node // of a dash
	sides  []side
	matrix [4]float64
	fine   float64 // flatness in the units of the shape
	begin  vec     // direction of the contour at its start
	ahead  vec     // direction at the last node
}

// outline returns the edges of a shape at scale pixels per point, relative to its
// origin. They are valid until the next call.
func (o *outliner) outline(s *shape, scale float32) []pathEdge {
	return o.outlineIn(s, s.matrix.then(Matrix{scale, 0, 0, scale}))
}

// outlineIn returns the edges of a shape with another matrix, whose translation
// it ignores.
func (o *outliner) outlineIn(s *shape, m Matrix) []pathEdge {
	o.edges = o.edges[:0]
	for i := range o.matrix {
		o.matrix[i] = float64(m[i])
	}
	stretch := m.stretch()
	if !(stretch > 0) {
		return nil
	}
	o.fine = flatness / stretch
	o.nodes = o.nodes[:0]
	for i := range s.segments {
		g := &s.segments[i]
		at := func(j int) vec { return vec{float64(g.p[j][0]), float64(g.p[j][1])} }
		switch g.kind {
		case moveTo:
			o.contour(s, false)
			o.nodes = append(o.nodes, node{vec: at(0)})
		case lineTo:
			o.direct(o.nodes[len(o.nodes)-1].vec, at(0))
			o.nodes = append(o.nodes, node{vec: at(0)})
		case quadTo:
			a, b, c := o.nodes[len(o.nodes)-1].vec, at(0), at(1)
			o.direct(a, b, c)
			o.curve(a.sub(b.times(2)).add(c).length()/4, func(t float64) vec {
				return a.mix(b, t).mix(b.mix(c, t), t)
			}, c)
		case cubicTo:
			a, b, c, d := o.nodes[len(o.nodes)-1].vec, at(0), at(1), at(2)
			o.direct(a, b, c, d)
			bend := max(a.sub(b.times(2)).add(c).length(), b.sub(c.times(2)).add(d).length())
			o.curve(bend*3/4, func(t float64) vec {
				ab, bc, cd := a.mix(b, t), b.mix(c, t), c.mix(d, t)
				return ab.mix(bc, t).mix(bc.mix(cd, t), t)
			}, d)
		case closePath:
			o.contour(s, true)
		}
	}
	o.contour(s, false)
	return o.edges
}

// reach returns a box around a shape with another matrix, relative to its origin.
func (s *shape) reach(m Matrix) box {
	b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	points := [...]int{moveTo: 1, lineTo: 1, quadTo: 2, cubicTo: 3, closePath: 0}
	for i := range s.segments {
		g := &s.segments[i]
		for _, p := range g.p[:points[g.kind]] {
			x := float64(m[0])*float64(p[0]) + float64(m[2])*float64(p[1])
			y := float64(m[1])*float64(p[0]) + float64(m[3])*float64(p[1])
			b = box{min(b.x0, x), min(b.y0, y), max(b.x1, x), max(b.y1, y)}
		}
	}
	if s.stroked {
		out := float64(s.stroke.width) / 2 * m.stretch() * max(math.Sqrt2, float64(s.stroke.miterLimit))
		b = box{b.x0 - out, b.y0 - out, b.x1 + out, b.y1 + out}
	}
	return b
}

// crowded reports whether a shape takes too much time and memory.
func (o *outliner) crowded() bool { return len(o.edges)+len(o.nodes) > maxEdges }

// direct notes the directions of the next segment, which has the given points.
func (o *outliner) direct(p ...vec) {
	last := len(p) - 1
	var from, to vec
	for i := 1; i <= last && from == (vec{}); i++ {
		from = p[i].sub(p[0])
	}
	if from == (vec{}) {
		return
	}
	for i := last - 1; to == (vec{}); i-- {
		to = p[last].sub(p[i])
	}
	if len(o.nodes) == 1 {
		o.begin = from
	} else {
		o.nodes[len(o.nodes)-1].smooth = parallel(o.ahead, from)
	}
	o.ahead = to
}

// parallel reports whether two directions differ by less than a degree.
func parallel(a, b vec) bool { return a.dot(b) > 0.99985*a.length()*b.length() }

// curve adds lines whose distance from a curve is at most bend divided by the
// square of their number.
func (o *outliner) curve(bend float64, at func(t float64) vec, end vec) {
	n := int(min(math.Ceil(math.Sqrt(bend/o.fine)), maxPieces))
	if o.crowded() {
		n = 1
	}
	for i := 1; i < n; i++ {
		o.nodes = append(o.nodes, node{at(float64(i) / float64(n)), true})
	}
	o.nodes = append(o.nodes, node{vec: end})
}

// contour finishes the nodes collected so far.
func (o *outliner) contour(s *shape, closed bool) {
	n := o.nodes
	if len(n) == 0 {
		return
	}
	defer func() { o.nodes = o.nodes[:0] }()
	if !s.stroked {
		for i := range n {
			o.line(n[i].vec, n[(i+1)%len(n)].vec)
		}
		return
	}
	if s.stroke.width == 0 {
		return
	}
	if closed && n[len(n)-1].vec != n[0].vec {
		o.direct(n[len(n)-1].vec, n[0].vec)
		o.nodes = append(o.nodes, node{vec: n[0].vec})
		n = o.nodes
	}
	n[0].smooth = closed && parallel(o.ahead, o.begin)
	if !o.dash(&s.stroke, n) {
		o.stroke(&s.stroke, n, closed)
	}
}

func (o *outliner) line(a, b vec) {
	m := &o.matrix
	o.edges = append(o.edges, pathEdge{m[0]*a.x + m[2]*a.y, m[1]*a.x + m[3]*a.y, m[0]*b.x + m[2]*b.y, m[1]*b.x + m[3]*b.y})
}

// dash strokes the dashes along a contour, or returns false if it has none.
func (o *outliner) dash(s *stroke, n []node) bool {
	period, positive := 0.0, false
	for _, d := range s.dash {
		if d < 0 {
			return false
		}
		period, positive = period+float64(d), positive || d > 0
	}
	if !positive {
		return false
	}
	lengths := len(s.dash)
	if lengths%2 == 1 {
		lengths, period = 2*lengths, 2*period
	}
	total := 0.0
	for i := 1; i < len(n); i++ {
		total += n[i].sub(n[i-1].vec).length()
	}
	if total == 0 || !(total/period*float64(lengths) < maxDashes) || o.crowded() {
		return false
	}
	length := func(i int) float64 { return float64(s.dash[i%len(s.dash)]) }
	left := math.Mod(float64(s.dashOffset), period)
	if left < 0 {
		left += period
	}
	i := 0 // even ones are dashes
	for left > 0 && left >= length(i) {
		left -= length(i)
		i = (i + 1) % lengths
	}
	left = length(i) - left // of the present dash or gap
	o.part = append(o.part[:0], n[0])
	for j := 1; j < len(n); j++ {
		a, b := n[j-1].vec, n[j]
		size, done := b.sub(a).length(), 0.0
		for size-done > left {
			done += left
			at := node{vec: a.mix(b.vec, done/size)}
			if i%2 == 0 {
				o.part = append(o.part, at)
				o.stroke(s, o.part, false)
			}
			o.part = append(o.part[:0], at)
			i = (i + 1) % lengths
			left = length(i)
		}
		left -= size - done
		o.part = append(o.part, b)
	}
	if i%2 == 0 && len(o.part) > 1 {
		o.stroke(s, o.part, false)
	}
	return true
}

// pen adds a contour point by point.
type pen struct {
	o           *outliner
	first, last vec
	down        bool
}

func (p *pen) to(v vec) {
	if p.down {
		p.o.line(p.last, v)
	} else {
		p.first, p.down = v, true
	}
	p.last = v
}

func (p *pen) close() {
	if p.down {
		p.o.line(p.last, p.first)
		p.down = false
	}
}

// arc goes around a center from an offset to another one, clockwise on the screen
// for a positive turn.
func (p *pen) arc(center, from vec, turn float64) {
	r := from.length()
	step := 2 * math.Acos(max(1-p.o.fine/r, 0))
	n := int(min(math.Ceil(math.Abs(turn)/step), maxArcSteps))
	if p.o.crowded() {
		n = 2
	}
	for i := 1; i < n; i++ {
		sin, cos := math.Sincos(turn * float64(i) / float64(n))
		p.to(center.add(vec{from.x*cos - from.y*sin, from.x*sin + from.y*cos}))
	}
}

// side is a line of a contour with its direction.
type side struct {
	from, to  vec
	direction vec
	length    float64
	smooth    bool // its start lies within a curve
}

// stroke adds the area around a contour: along its left side to the end, and back
// along the other one. Every area is wound around in the same direction.
func (o *outliner) stroke(s *stroke, n []node, closed bool) {
	sides := o.sides[:0]
	for i := 1; i < len(n); i++ {
		d := n[i].sub(n[i-1].vec)
		if l := d.length(); l > 0 {
			from := n[i-1]
			if len(sides) > 0 { // skips points that repeat
				from.vec = sides[len(sides)-1].to
			}
			sides = append(sides, side{from.vec, n[i].vec, d.times(1 / l), l, from.smooth})
		}
	}
	o.sides = sides
	half := float64(s.width) / 2
	p := pen{o: o}
	if len(sides) == 0 {
		o.dot(&p, s, n[0].vec, half)
		return
	}
	last := len(sides) - 1
	forward := func(i int) side { return sides[i] }
	backward := func(i int) side {
		r := sides[last-i]
		r.from, r.to, r.direction = r.to, r.from, r.direction.times(-1)
		r.smooth = sides[(last-i+1)%len(sides)].smooth
		return r
	}
	for turn, at := range []func(int) side{forward, backward} {
		for i := range sides {
			if i > 0 {
				o.join(&p, s, at(i-1), at(i), half)
			} else if closed {
				o.join(&p, s, at(last), at(0), half)
			} else if turn == 0 {
				p.to(at(0).from.add(leftOf(at(0), half)))
			}
		}
		if closed {
			p.close()
		} else {
			o.cap(&p, s, at(last), half)
		}
	}
	p.close()
}

// leftOf returns the way from a line to its left side.
func leftOf(s side, half float64) vec { return vec{s.direction.y * half, -s.direction.x * half} }

func (o *outliner) dot(p *pen, s *stroke, at vec, half float64) {
	switch s.cap {
	case CapRound:
		from := vec{0, -half}
		p.to(at.add(from))
		p.arc(at, from, 2*math.Pi)
	case CapSquare:
		for _, c := range []vec{{-half, -half}, {half, -half}, {half, half}, {-half, half}} {
			p.to(at.add(c))
		}
	}
	p.close()
}

// cap goes from the left of a line's end to its right.
func (o *outliner) cap(p *pen, s *stroke, e side, half float64) {
	n := leftOf(e, half)
	p.to(e.to.add(n))
	switch s.cap {
	case CapRound:
		p.arc(e.to, n, math.Pi)
	case CapSquare:
		ahead := e.direction.times(half)
		p.to(e.to.add(n).add(ahead))
		p.to(e.to.sub(n).add(ahead))
	}
	p.to(e.to.sub(n))
}

// join goes along the left side of the corner between two lines.
func (o *outliner) join(p *pen, s *stroke, a, b side, half float64) {
	na, nb := leftOf(a, half), leftOf(b, half)
	sin, cos := a.direction.cross(b.direction), a.direction.dot(b.direction)
	corner := b.from
	if sin < 0 { // a turn to the left, whose inner side this is
		if reach := half * -sin / (1 + cos); reach <= min(a.length, b.length)/2 {
			p.to(corner.add(na).sub(a.direction.times(reach)))
			return
		}
		p.to(corner.add(na))
		p.to(corner)
		p.to(corner.add(nb))
		return
	}
	p.to(corner.add(na))
	switch {
	case b.smooth || s.join == JoinRound:
		p.arc(corner, na, math.Atan2(sin, cos))
	case s.join == JoinMiter:
		// The tip is 1/cos(angle/2) times as far away as the sides are.
		if limit := float64(s.miterLimit); 2 <= limit*limit*(1+cos) {
			p.to(corner.add(na).add(a.direction.times(half * sin / (1 + cos))))
		}
	}
	p.to(corner.add(nb))
}
