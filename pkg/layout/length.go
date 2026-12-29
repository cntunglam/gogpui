package layout

import "math"

// Length is a distance in points plus a fraction of the parent's size, held as
// the real and imaginary parts. A plain number is a distance in points.
type Length complex64

// Px returns a length in points.
func Px(points float32) Length { return Length(complex(points, 0)) }

// Rel returns a fraction of the parent's size.
func Rel(fraction float32) Length { return Length(complex(0, fraction)) }

// Auto returns the length that layout chooses.
func Auto() Length { return Px(unknown) }

var unknown, unlimited = float32(math.NaN()), float32(math.Inf(1))

const longest = 1e9 // keeps sums of lengths finite

func isKnown(v float32) bool { return v == v }

// resolve returns l in points, or unknown if it is automatic or depends on an
// unknown parent size.
func (l Length) resolve(parent float32) float32 {
	v := real(l)
	if f := imag(l); f != 0 {
		v += f * parent
	}
	return min(max(v, -longest), longest)
}

func or(v, instead float32) float32 {
	if isKnown(v) {
		return v
	}
	return instead
}
