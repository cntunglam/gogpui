package scene

// Point is a position. Its unit depends on the API that uses it.
type Point struct{ X, Y float32 }

// Size is a width and height.
type Size struct{ W, H float32 }

// Bounds is a rectangle with its origin at the top left.
type Bounds struct{ X, Y, W, H float32 }

// Intersect returns the area shared by b and c, or zero Bounds if there is none
// or an edge is not a number.
func (b Bounds) Intersect(c Bounds) Bounds {
	x0, y0 := max(b.X, c.X), max(b.Y, c.Y)
	x1, y1 := min(b.X+b.W, c.X+c.W), min(b.Y+b.H, c.Y+c.H)
	if x1 > x0 && y1 > y0 {
		return Bounds{x0, y0, x1 - x0, y1 - y0}
	}
	return Bounds{}
}

// Contains reports whether p is inside b. The right and bottom edges are outside.
func (b Bounds) Contains(p Point) bool {
	return p.X >= b.X && p.Y >= b.Y && p.X < b.X+b.W && p.Y < b.Y+b.H
}

// Array returns b in the x, y, w, h form used by primitives.
func (b Bounds) Array() [4]float32 { return [4]float32{b.X, b.Y, b.W, b.H} }

func (b Bounds) grow(d float32) Bounds { return Bounds{b.X - d, b.Y - d, b.W + 2*d, b.H + 2*d} }

func fromArray(a [4]float32) Bounds { return Bounds{a[0], a[1], a[2], a[3]} }
