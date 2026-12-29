package gpui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// Color is sRGB red, green, blue, and alpha from 0 to 1, not premultiplied.
type Color [4]float32

// Named colors.
var (
	Black       = Color{0, 0, 0, 1}
	White       = Color{1, 1, 1, 1}
	Red         = Color{1, 0, 0, 1}
	Green       = Color{0, 0.5, 0, 1}
	Blue        = Color{0, 0, 1, 1}
	Yellow      = Color{1, 1, 0, 1}
	Transparent = Color{}
)

// RGB returns an opaque color, such as 0x3b5cf6.
func RGB(hex uint32) Color {
	return Color{float32(hex>>16&0xff) / 255, float32(hex>>8&0xff) / 255, float32(hex&0xff) / 255, 1}
}

// RGBA returns a color with alpha, such as 0x3b5cf680.
func RGBA(hex uint32) Color {
	c := RGB(hex >> 8)
	c[3] = float32(hex&0xff) / 255
	return c
}

// HSLA returns a color from hue, saturation, lightness, and alpha, each from 0
// to 1.
func HSLA(h, s, l, a float32) Color {
	h -= float32(math.Floor(float64(h)))
	channel := func(n float32) float32 {
		k := float32(math.Mod(float64(n+h*12), 12))
		return l - s*min(l, 1-l)*max(-1, min(k-3, 9-k, 1))
	}
	return Color{channel(0), channel(8), channel(4), a}
}

// Opacity returns c with its alpha multiplied by o.
func (c Color) Opacity(o float32) Color {
	c[3] *= o
	return c
}

func (c Color) premultiply(opacity float32) [4]float32 {
	a := c[3] * opacity
	return [4]float32{c[0] * a, c[1] * a, c[2] * a, a}
}

// Fill is how an area is colored. Its lengths are in points, and its colors are
// not premultiplied.
type Fill scene.Background

// Solid returns a fill of one color.
func Solid(c Color) Fill { return Fill{Color0: c} }

// LinearGradient returns a gradient. An angle of 0 degrees runs upward, and
// larger angles turn clockwise.
func LinearGradient(angle float32, from, to Color) Fill {
	return LinearGradientStops(angle, from, 0, to, 1)
}

// LinearGradientStops returns a gradient between two positions, which are
// fractions of its length.
func LinearGradientStops(angle float32, from Color, start float32, to Color, end float32) Fill {
	return Fill(scene.LinearGradient(angle, from, to, start, end))
}

// Oklab returns f with its gradient mixed in the Oklab color space.
func (f Fill) Oklab() Fill {
	f.ColorSpace = 1
	return f
}

// Slash returns a pattern of diagonal lines.
func Slash(c Color, width, interval float32) Fill { return Fill(scene.Slash(c, width, interval)) }

// Checkerboard returns a pattern of squares.
func Checkerboard(c Color, size float32) Fill { return Fill(scene.Checkerboard(c, size)) }

func (f *Fill) visible() bool {
	return f.Color0[3] > 0 || f.Kind == scene.BackgroundLinearGradient && f.Color1[3] > 0
}

// background converts f for a scene with the given pixels per point.
func (f *Fill) background(scale, opacity float32) scene.Background {
	b := scene.Background(*f)
	b.Color0 = Color(f.Color0).premultiply(opacity)
	switch f.Kind {
	case scene.BackgroundLinearGradient:
		b.Color1 = Color(f.Color1).premultiply(opacity)
	case scene.BackgroundSlash, scene.BackgroundCheckerboard:
		b.Params[0] *= scale
		b.Params[1] *= scale
	}
	return b
}
