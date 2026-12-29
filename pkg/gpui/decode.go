package gpui

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // for image.Decode, like PNG
	_ "image/png"
	"sync"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/text"
)

const (
	maxPictureMemory = 400_000_000 // bytes of a decoded picture
	largePicture     = 100_000_000 // bytes above which pictures are decoded one at a time
)

var decodingLarge sync.Mutex

// pictureInfo is what is known about a picture before its pixels are decoded.
type pictureInfo struct {
	size  layout.Size // in points
	w, h  int         // in pixels, once it is turned upright
	large bool
	turn  int       // EXIF orientation, from 1 to 8
	svg   *text.SVG // for SVG files, which have no size limit
}

func isSVG(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\ufeff")), " \t\r\n"), []byte("<"))
}

// inspectPicture reads the size of a picture.
func inspectPicture(data []byte) (pictureInfo, error) {
	if isSVG(data) {
		s, err := text.ParseSVG(data)
		if err != nil {
			return pictureInfo{}, err
		}
		size := func(v float32) int { return int(min(max(v+0.5, 1), maxPictureSide)) }
		return pictureInfo{size: layout.Size{W: s.Width, H: s.Height}, w: size(s.Width), h: size(s.Height), turn: 1, svg: s}, nil
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return pictureInfo{}, err
	}
	each := pngBytes(c.ColorModel)
	if format == "jpeg" {
		each = jpegBytes(data)
	} else if format == "png" && data[28] != 0 { // interlaced, which is decoded in parts
		each *= 1.5
	}
	if c.Width <= 0 || c.Height <= 0 || float64(c.Width)*float64(c.Height)*each > maxPictureMemory {
		return pictureInfo{}, fmt.Errorf("a picture of %d by %d pixels is too large", c.Width, c.Height)
	}
	p := pictureInfo{w: c.Width, h: c.Height, turn: exifOrientation(data), large: float64(c.Width)*float64(c.Height)*each > largePicture}
	if p.turn > 4 {
		p.w, p.h = p.h, p.w
	}
	p.size = layout.Size{W: float32(p.w), H: float32(p.h)}
	return p, nil
}

// pngBytes returns the memory for each pixel of a decoded PNG. Gray ones have
// colors in memory if one of them is transparent.
func pngBytes(m color.Model) float64 {
	switch m {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
		return 8
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 4
}

// decodePicture returns a picture as w by h pixels of premultiplied BGRA. They
// are not larger than the picture itself.
func decodePicture(data []byte, p pictureInfo, w, h int) ([]byte, error) {
	if p.svg != nil {
		return p.svg.Image(w, h), nil
	}
	if p.large {
		decodingLarge.Lock()
		defer decodingLarge.Unlock()
	}
	m, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	fileW, fileH := p.w, p.h
	if p.turn > 4 {
		fileW, fileH, w, h = fileH, fileW, h, w
	}
	if m.Bounds().Dx() != fileW || m.Bounds().Dy() != fileH {
		return nil, errors.New("the picture changed while it was read")
	}
	return turnUpright(scaleDown(m, w, h), w, h, p.turn), nil
}

// scaleDown returns the average color of the area that each of w by h pixels
// covers, as premultiplied BGRA.
func scaleDown(m image.Image, w, h int) []byte {
	const strip = 16
	b := m.Bounds()
	from := image.NewRGBA(image.Rect(0, 0, b.Dx(), min(strip, b.Dy())))
	columns := shares(b.Dx(), w)
	rows := shares(b.Dy(), h)
	line := make([]float32, 4*w) // the row being added up
	out := make([]byte, 4*w*h)
	next := 0 // in rows
	for y := range b.Dy() {
		if y%strip == 0 {
			draw.Draw(from, from.Rect, m, image.Pt(b.Min.X, b.Min.Y+y), draw.Src)
		}
		source := from.Pix[y%strip*from.Stride:]
		for ; next < len(rows) && rows[next].from == y; next++ {
			r := rows[next]
			for _, c := range columns {
				share := c.share * r.share
				p, q := source[4*c.from:4*c.from+4:4*c.from+4], line[4*c.to:4*c.to+4:4*c.to+4]
				q[0] += share * float32(p[0])
				q[1] += share * float32(p[1])
				q[2] += share * float32(p[2])
				q[3] += share * float32(p[3])
			}
			if next == len(rows)-1 || rows[next+1].to != r.to {
				to := out[4*w*r.to:]
				for x := range w {
					to[4*x], to[4*x+1], to[4*x+2], to[4*x+3] = byte(line[4*x+2]+0.5), byte(line[4*x+1]+0.5), byte(line[4*x]+0.5), byte(line[4*x+3]+0.5)
				}
				clear(line)
			}
		}
	}
	return out
}

// pixelShare is the part that a pixel of a picture has in one of the result.
type pixelShare struct {
	from, to int
	share    float32
}

// shares divides n pixels among fewer or equally many.
func shares(n, among int) []pixelShare {
	out := make([]pixelShare, 0, n+among)
	for to := range among {
		start, end := to*n, (to+1)*n // in units of 1/among of a pixel
		for from := start / among; from*among < end; from++ {
			covered := min(end, (from+1)*among) - max(start, from*among)
			out = append(out, pixelShare{from, to, float32(covered) / float32(n)})
		}
	}
	return out
}

// turnUpright applies an EXIF orientation to w by h pixels.
func turnUpright(pixels []byte, w, h, turn int) []byte {
	if turn <= 1 {
		return pixels
	}
	out := make([]byte, len(pixels))
	outW := w
	if turn > 4 {
		outW = h
	}
	for y := range h {
		for x := range w {
			var u, v int
			switch turn {
			case 2:
				u, v = w-1-x, y
			case 3:
				u, v = w-1-x, h-1-y
			case 4:
				u, v = x, h-1-y
			case 5:
				u, v = y, x
			case 6:
				u, v = h-1-y, x
			case 7:
				u, v = h-1-y, w-1-x
			case 8:
				u, v = y, w-1-x
			}
			copy(out[4*(v*outW+u):][:4], pixels[4*(y*w+x):])
		}
	}
	return out
}

// jpegBytes returns the memory for each pixel while a JPEG is decoded.
func jpegBytes(data []byte) float64 {
	each := 20.0 // the most for any file
	jpegSegments(data, func(marker byte, body []byte) (more bool) {
		if marker < 0xc0 || marker > 0xc2 || len(body) < 6 {
			return true
		}
		n := int(body[5])
		if len(body) < 6+3*n || n == 0 {
			return false
		}
		sum, most := 0, 1
		for i := range n {
			factors := int(body[6+3*i+1])
			sum += (factors >> 4) * (factors & 15)
			most = max(most, (factors>>4)*(factors&15))
		}
		each = float64(sum) / float64(most)
		if n == 1 {
			each = 1
		}
		if marker == 0xc2 { // progressive files keep their coefficients until the end
			each *= 5
		}
		if n == 4 {
			each += 4
		}
		return false
	})
	return each
}

// jpegSegments calls f for the segments before the pixels, while it returns true.
func jpegSegments(data []byte, f func(marker byte, body []byte) (more bool)) {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return
	}
	for at := 2; at+4 <= len(data) && data[at] == 0xff; {
		marker, size := data[at+1], int(binary.BigEndian.Uint16(data[at+2:]))
		if marker == 0xff { // padding
			at++
			continue
		}
		if marker == 0xda || size < 2 || at+2+size > len(data) {
			return
		}
		if !f(marker, data[at+4:at+2+size]) {
			return
		}
		at += 2 + size
	}
}

// exifOrientation returns how a JPEG has to be turned, from 1 to 8. 1 is upright.
func exifOrientation(data []byte) int {
	turn := 1
	jpegSegments(data, func(marker byte, body []byte) (more bool) {
		if marker != 0xe1 || !bytes.HasPrefix(body, []byte("Exif\x00\x00")) {
			return true
		}
		turn = tiffOrientation(body[6:])
		return false
	})
	return turn
}

func tiffOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if b[0] == 'I' {
		order = binary.LittleEndian
	}
	at := uint64(order.Uint32(b[4:]))
	if at+2 > uint64(len(b)) {
		return 1
	}
	count := uint64(order.Uint16(b[at:]))
	for i := range count {
		entry := at + 2 + 12*i
		if entry+12 > uint64(len(b)) {
			return 1
		}
		if order.Uint16(b[entry:]) == 0x0112 {
			if v := order.Uint16(b[entry+8:]); v >= 1 && v <= 8 {
				return int(v)
			}
			return 1
		}
	}
	return 1
}
