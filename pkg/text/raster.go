package text

import (
	"image"
	"image/draw"
	"math"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/vector"
)

// bitmap is a glyph's coverage with one empty pixel along its right and bottom
// edges, which separates it from its neighbors in an atlas.
type bitmap struct {
	left, top int // from the pen position to the first pixel
	w, h      int // without the empty edge
	pixels    []byte
}

// outlineBounds returns the corners of a box around an outline, in font units
// with y up. A box without area means that there is nothing to draw.
func outlineBounds(o *font.GlyphOutline) (x0, y0, x1, y1 float32, ok bool) {
	x0, y0 = float32(math.Inf(1)), float32(math.Inf(1))
	x1, y1 = -x0, -y0
	for i := range o.Segments {
		for _, p := range o.Segments[i].ArgsSlice() {
			x0, x1 = min(x0, p.X), max(x1, p.X)
			y0, y1 = min(y0, p.Y), max(y1, p.Y)
		}
	}
	return x0, y0, x1, y1, x0 < x1 && y0 < y1
}

// rasterize draws a glyph at size physical pixels per em, moved right by offset.
func rasterize(face *face, id uint32, size, offset float32) bitmap {
	outline, _ := face.outline(font.GID(id))
	x0, bottom, x1, top, ok := outlineBounds(&outline)
	if !ok {
		return bitmap{}
	}
	scale := size / float32(face.Upem())
	x0, x1 = x0*scale+offset, x1*scale+offset
	y0, y1 := -top*scale, -bottom*scale
	left, first := int(math.Floor(float64(x0))), int(math.Floor(float64(y0)))
	b := bitmap{left: left, top: first, w: int(math.Ceil(float64(x1))) - left, h: int(math.Ceil(float64(y1))) - first}
	if b.w >= maxAtlasSize || b.h >= maxAtlasSize {
		return b
	}
	at := func(p opentype.SegmentPoint) (x, y float32) {
		return p.X*scale + offset - float32(left), -p.Y*scale - float32(first)
	}
	z := vector.NewRasterizer(b.w, b.h)
	z.DrawOp = draw.Src
	for i := range outline.Segments {
		s := &outline.Segments[i]
		ax, ay := at(s.Args[0])
		bx, by := at(s.Args[1])
		cx, cy := at(s.Args[2])
		switch s.Op {
		case opentype.SegmentOpMoveTo:
			z.ClosePath()
			z.MoveTo(ax, ay)
		case opentype.SegmentOpLineTo:
			z.LineTo(ax, ay)
		case opentype.SegmentOpQuadTo:
			z.QuadTo(ax, ay, bx, by)
		case opentype.SegmentOpCubeTo:
			z.CubeTo(ax, ay, bx, by, cx, cy)
		}
	}
	z.ClosePath()
	img := &image.Alpha{Pix: make([]byte, (b.w+1)*(b.h+1)), Stride: b.w + 1, Rect: image.Rect(0, 0, b.w+1, b.h+1)}
	z.Draw(img, image.Rect(0, 0, b.w, b.h), image.Opaque, image.Point{})
	b.pixels = img.Pix
	return b
}
