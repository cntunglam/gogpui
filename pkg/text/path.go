package text

import (
	"encoding/binary"
	"errors"
	"hash/maphash"
	"math"
	"slices"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// FillRule decides which areas are inside a path whose contours overlap.
type FillRule uint8

const (
	EvenOdd FillRule = iota // areas inside an odd number of contours
	NonZero                 // areas that contours wind around, in total
)

// LineCap is the shape of the ends of strokes and dashes.
type LineCap uint8

const (
	CapButt LineCap = iota
	CapRound
	CapSquare
)

// LineJoin is the shape of the corners of strokes.
type LineJoin uint8

const (
	JoinMiter LineJoin = iota
	JoinRound
	JoinBevel
)

// Matrix maps (x, y) to (m[0]x + m[2]y + m[4], m[1]x + m[3]y + m[5]).
type Matrix [6]float32

var identity = Matrix{1, 0, 0, 1, 0, 0}

// then returns the matrix that applies m first and n second.
func (m Matrix) then(n Matrix) Matrix {
	return Matrix{
		n[0]*m[0] + n[2]*m[1], n[1]*m[0] + n[3]*m[1],
		n[0]*m[2] + n[2]*m[3], n[1]*m[2] + n[3]*m[3],
		n[0]*m[4] + n[2]*m[5] + n[4], n[1]*m[4] + n[3]*m[5] + n[5],
	}
}

// stretch returns the largest factor by which m changes a length.
func (m Matrix) stretch() float64 {
	a, b, c, d := float64(m[0]), float64(m[1]), float64(m[2]), float64(m[3])
	return (math.Hypot(a+d, b-c) + math.Hypot(a-d, b+c)) / 2
}

// Rotation returns a clockwise turn around the origin.
func Rotation(degrees float32) Matrix {
	sin, cos := math.Sincos(float64(degrees) * math.Pi / 180)
	return Matrix{float32(cos), float32(sin), float32(-sin), float32(cos), 0, 0}
}

type segmentKind byte

const (
	moveTo segmentKind = iota // to p[0], like the last point of the others
	lineTo
	quadTo
	cubicTo
	closePath
)

type segment struct {
	kind segmentKind
	p    [3][2]float32
}

// points returns how many points a kind of segment has.
func (k segmentKind) points() int { return [...]int{1, 1, 2, 3, 0}[k] }

type stroke struct {
	width, miterLimit float32
	cap               LineCap
	join              LineJoin
	dash              []float32
	dashOffset        float32
}

// PathBuilder collects the contours of a Path. Coordinates are points, with y
// pointing down. A contour that does not begin with MoveTo begins where the one
// before was closed, or at the origin. A path is filled unless Stroke is called.
type PathBuilder struct {
	segments       []segment
	start, current [2]float32
	open           bool // a contour has begun
	rule           FillRule
	stroked        bool
	stroke         stroke
	matrix         Matrix
}

// NewPath returns an empty builder.
func NewPath() *PathBuilder {
	return &PathBuilder{matrix: identity, stroke: stroke{miterLimit: 4}}
}

func (b *PathBuilder) add(kind segmentKind, p ...[2]float32) *PathBuilder {
	if !b.open && kind != moveTo {
		b.open = true
		b.start = b.current
		b.segments = append(b.segments, segment{kind: moveTo, p: [3][2]float32{b.current}})
	}
	s := segment{kind: kind}
	copy(s.p[:], p)
	b.segments = append(b.segments, s)
	b.current = p[len(p)-1]
	return b
}

// MoveTo begins a contour.
func (b *PathBuilder) MoveTo(x, y float32) *PathBuilder {
	b.add(moveTo, [2]float32{x, y})
	b.start, b.open = b.current, true
	return b
}

// LineTo adds a straight line.
func (b *PathBuilder) LineTo(x, y float32) *PathBuilder { return b.add(lineTo, [2]float32{x, y}) }

// QuadTo adds a curve with one control point.
func (b *PathBuilder) QuadTo(cx, cy, x, y float32) *PathBuilder {
	return b.add(quadTo, [2]float32{cx, cy}, [2]float32{x, y})
}

// CubicTo adds a curve with two control points.
func (b *PathBuilder) CubicTo(ax, ay, bx, by, x, y float32) *PathBuilder {
	return b.add(cubicTo, [2]float32{ax, ay}, [2]float32{bx, by}, [2]float32{x, y})
}

// ArcTo adds a part of an ellipse with radii rx and ry, turned clockwise by some
// degrees. Of the four possible arcs, large chooses one that spans more than 180
// degrees, and sweep one that runs clockwise. Radii that are too small grow.
func (b *PathBuilder) ArcTo(rx, ry, degrees float32, large, sweep bool, x, y float32) *PathBuilder {
	from, to := b.current, [2]float32{x, y}
	if from == to {
		return b
	}
	a, c := math.Abs(float64(rx)), math.Abs(float64(ry))
	if a == 0 || c == 0 {
		return b.LineTo(x, y)
	}
	// The conversion to a center follows the SVG specification, appendix B.2.
	sin, cos := math.Sincos(float64(degrees) * math.Pi / 180)
	dx, dy := (float64(from[0])-float64(to[0]))/2, (float64(from[1])-float64(to[1]))/2
	ux, uy := (cos*dx+sin*dy)/a, (cos*dy-sin*dx)/c // on the unit circle
	length := ux*ux + uy*uy
	if length < 1e-14 && !large && finite(rx, ry) { // the arc is as good as straight
		return b.LineTo(x, y)
	}
	k := 0.0
	if length > 1 {
		grow := math.Sqrt(length)
		a, c, ux, uy = a*grow, c*grow, ux/grow, uy/grow
	} else {
		k = math.Sqrt((1 - length) / length)
	}
	if large == sweep {
		k = -k
	}
	cx, cy := k*uy, -k*ux
	at := func(u, v float64) [2]float32 { // from the unit circle around the center
		u, v = (u+cx)*a, (v+cy)*c
		return [2]float32{
			float32(cos*u - sin*v + (float64(from[0])+float64(to[0]))/2),
			float32(sin*u + cos*v + (float64(from[1])+float64(to[1]))/2),
		}
	}
	first := math.Atan2(uy-cy, ux-cx)
	span := math.Atan2(-uy-cy, -ux-cx) - first
	if sweep && span < 0 {
		span += 2 * math.Pi
	} else if !sweep && span > 0 {
		span -= 2 * math.Pi
	}
	if !(math.Abs(span) <= 7) { // a point or radius is not finite
		return b.LineTo(float32(math.NaN()), y)
	}
	n := max(int(math.Ceil(math.Abs(span)/(math.Pi/4)-1e-6)), 1)
	step := span / float64(n)
	h := 4.0 / 3 * math.Tan(step/4)
	s0, c0 := math.Sincos(first)
	for i := range n {
		s1, c1 := math.Sincos(first + step*float64(i+1))
		end := at(c1, s1)
		if i == n-1 {
			end = to
		}
		b.add(cubicTo, at(c0-h*s0, s0+h*c0), at(c1+h*s1, s1-h*c1), end)
		s0, c0 = s1, c1
	}
	return b
}

// Close ends the contour with a line to its start. The next contour begins there
// unless MoveTo is called.
func (b *PathBuilder) Close() *PathBuilder {
	if b.open {
		b.segments = append(b.segments, segment{kind: closePath})
		b.current, b.open = b.start, false
	}
	return b
}

// FillRule chooses the rule for filling, which is EvenOdd by default.
func (b *PathBuilder) FillRule(r FillRule) *PathBuilder { b.rule = r; return b }

// Stroke draws a line along the contours in place of filling them.
func (b *PathBuilder) Stroke(width float32) *PathBuilder {
	b.stroked, b.stroke.width = true, width
	return b
}

// Cap sets the shape of the ends of a stroke, which is CapButt by default.
func (b *PathBuilder) Cap(c LineCap) *PathBuilder { b.stroke.cap = c; return b }

// Join sets the shape of the corners of a stroke, which is JoinMiter by default.
func (b *PathBuilder) Join(j LineJoin) *PathBuilder { b.stroke.join = j; return b }

// MiterLimit sets how far a pointed corner may reach, as a multiple of the width,
// before it is cut off. The default is 4.
func (b *PathBuilder) MiterLimit(limit float32) *PathBuilder { b.stroke.miterLimit = limit; return b }

// Dash interrupts a stroke. The lengths are those of dashes and gaps in turn. A
// list with a negative length, or without a positive one, has no effect.
func (b *PathBuilder) Dash(lengths ...float32) *PathBuilder {
	b.stroke.dash = slices.Clone(lengths)
	return b
}

// DashOffset starts the pattern of Dash at a distance from its beginning.
func (b *PathBuilder) DashOffset(d float32) *PathBuilder { b.stroke.dashOffset = d; return b }

// Translate moves the whole path. Transformations apply in the order of their
// calls, and to the width of strokes too.
func (b *PathBuilder) Translate(x, y float32) *PathBuilder {
	return b.transform(Matrix{1, 0, 0, 1, x, y})
}

// Scale enlarges the path around the origin.
func (b *PathBuilder) Scale(s float32) *PathBuilder { return b.transform(Matrix{s, 0, 0, s, 0, 0}) }

// Rotate turns the path clockwise around the origin.
func (b *PathBuilder) Rotate(degrees float32) *PathBuilder { return b.transform(Rotation(degrees)) }

func (b *PathBuilder) transform(m Matrix) *PathBuilder { b.matrix = b.matrix.then(m); return b }

// Path is a shape to paint. It does not change, and may be painted in several
// windows and frames.
type Path struct {
	*shape
	x, y float32 // where the shape's origin is
}

// shape is a path without its position. Its first point is the origin.
type shape struct {
	segments []segment
	rule     FillRule
	stroked  bool
	stroke   stroke
	matrix   Matrix // without a translation
	hash     [2]uint64
}

var errNotFinite = errors.New("text: a path has a coordinate that is not a finite number")

func finite(values ...float32) bool {
	for _, v := range values {
		if !(v >= -math.MaxFloat32 && v <= math.MaxFloat32) {
			return false
		}
	}
	return true
}

var hashSeeds = [2]maphash.Seed{maphash.MakeSeed(), maphash.MakeSeed()}

// Build returns the path. The builder can be used further.
func (b *PathBuilder) Build() (*Path, error) {
	s := &shape{segments: slices.Clone(b.segments), rule: b.rule, stroked: b.stroked, matrix: b.matrix}
	if s.stroked {
		s.rule, s.stroke = NonZero, b.stroke
		if !(s.stroke.width >= 0) {
			return nil, errors.New("text: a path has a stroke of negative width")
		}
	}
	m := &s.matrix
	if !finite(m[:]...) || !finite(s.stroke.width, s.stroke.miterLimit, s.stroke.dashOffset) || !finite(s.stroke.dash...) {
		return nil, errNotFinite
	}
	var origin [2]float32
	if len(s.segments) > 0 {
		origin = s.segments[0].p[0]
	}
	p := &Path{s, m[0]*origin[0] + m[2]*origin[1] + m[4], m[1]*origin[0] + m[3]*origin[1] + m[5]}
	m[4], m[5] = 0, 0
	if !finite(p.x, p.y) {
		return nil, errNotFinite
	}

	// Moving a shape changes the last bits of its coordinates, which the hash
	// leaves out.
	unit := 1024 * float32(s.matrix.stretch())
	data := make([]byte, 0, 64+len(s.segments)*16)
	number := func(values ...float32) {
		for _, v := range values {
			data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
		}
	}
	for i := range s.segments {
		g := &s.segments[i]
		data = append(data, byte(g.kind))
		for j := range g.kind.points() {
			for axis := range 2 {
				v := g.p[j][axis] - origin[axis]
				if !finite(v) {
					return nil, errNotFinite
				}
				g.p[j][axis] = v
				if r := v * unit; r < 1<<23 && r > -1<<23 {
					v = float32(math.Floor(float64(r) + 0.5))
				}
				number(v)
			}
		}
	}
	number(m[:4]...)
	number(s.stroke.width, s.stroke.miterLimit, s.stroke.dashOffset)
	number(s.stroke.dash...)
	data = append(data, byte(s.rule), byte(s.stroke.cap), byte(s.stroke.join))
	for i, seed := range hashSeeds {
		s.hash[i] = maphash.Bytes(seed, data)
	}
	return p, nil
}

// Translate returns the path at another place. It shares the memory of p.
func (p *Path) Translate(x, y float32) *Path { return &Path{p.shape, p.x + x, p.y + y} }

// Bounds returns the area that the path covers, in points.
func (p *Path) Bounds() scene.Bounds {
	const scale = 8
	var o outliner
	b := boundsOf(o.outline(p.shape, scale))
	if !b.some() {
		return scene.Bounds{X: p.x, Y: p.y}
	}
	return scene.Bounds{
		X: p.x + float32(b.x0/scale), Y: p.y + float32(b.y0/scale),
		W: float32((b.x1 - b.x0) / scale), H: float32((b.y1 - b.y0) / scale),
	}
}

// box is an area in pixels. An empty one has no area and no place.
type box struct{ x0, y0, x1, y1 float64 }

var emptyBox = box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}

func (b box) some() bool { return b.x0 < b.x1 && b.y0 < b.y1 }

func boundsOf(edges []pathEdge) box {
	b := emptyBox
	for _, e := range edges {
		b.x0, b.x1 = min(b.x0, e.x0, e.x1), max(b.x1, e.x0, e.x1)
		b.y0, b.y1 = min(b.y0, e.y0, e.y1), max(b.y1, e.y0, e.y1)
	}
	return b
}
