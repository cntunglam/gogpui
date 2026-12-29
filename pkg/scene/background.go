package scene

// Values of Background.Kind, which selects how a shape is filled.
const (
	BackgroundSolid uint32 = iota
	BackgroundLinearGradient
	BackgroundSlash
	BackgroundCheckerboard
)

// Background fills a Quad or Path.
type Background struct {
	Kind       uint32
	ColorSpace uint32  // gradient interpolation: 0 sRGB, 1 Oklab
	Angle      float32 // gradient angle in degrees
	_pad0      uint32
	Params     [2]float32 // gradient: stop positions; slash: line width, interval; checkerboard: square size
	_pad1      [2]uint32
	Color0     [4]float32 // premultiplied RGBA
	Color1     [4]float32
}

// Solid returns a single-color background from premultiplied RGBA.
func Solid(rgba [4]float32) Background { return Background{Color0: rgba} }

// LinearGradient returns a gradient between two premultiplied colors. At an
// angle of 0 degrees it runs upward, and it turns clockwise. The stops start and
// end are fractions of its length.
func LinearGradient(angle float32, from, to [4]float32, start, end float32) Background {
	return Background{Kind: BackgroundLinearGradient, Angle: angle, Params: [2]float32{start, end}, Color0: from, Color1: to}
}

// Slash returns diagonal lines. The pattern repeats vertically every
// width+interval pixels, so it continues across stacked shapes whose heights are
// multiples of that.
func Slash(rgba [4]float32, width, interval float32) Background {
	width = max(width, 0)
	if !(interval > 0) || width != width {
		return Solid(rgba)
	}
	return Background{Kind: BackgroundSlash, Params: [2]float32{width, interval}, Color0: rgba}
}

// Checkerboard returns squares that alternate between transparent and the color.
func Checkerboard(rgba [4]float32, size float32) Background {
	if !(size > 0) {
		return Solid(rgba)
	}
	return Background{Kind: BackgroundCheckerboard, Params: [2]float32{size}, Color0: rgba}
}
