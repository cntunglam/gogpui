package gpui

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/scene"
)

func pngOf(m image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// corners is a white picture with a red, green, and blue corner, clockwise from
// the top left.
func corners(w, h, side int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{255, 255, 255, 255}
			switch {
			case x < side && y < side:
				c = color.NRGBA{255, 0, 0, 255}
			case x >= w-side && y < side:
				c = color.NRGBA{0, 255, 0, 255}
			case x >= w-side && y >= h-side:
				c = color.NRGBA{0, 0, 255, 255}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

// jpegWithOrientation returns a JPEG that has to be turned.
func jpegWithOrientation(m image.Image, orientation uint16, order binary.AppendByteOrder) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 100}); err != nil {
		panic(err)
	}
	exif := []byte("Exif\x00\x00MM\x00*")
	if order.String() == "LittleEndian" {
		exif = []byte("Exif\x00\x00II*\x00")
	}
	exif = order.AppendUint32(exif, 8)
	exif = order.AppendUint16(exif, 2)
	exif = append(exif, make([]byte, 12)...) // another entry
	exif = order.AppendUint16(exif, 0x0112)
	exif = order.AppendUint16(exif, 3)
	exif = order.AppendUint32(exif, 1)
	exif = order.AppendUint16(exif, orientation)
	exif = append(exif, 0, 0, 0, 0, 0, 0)
	out := append([]byte{}, b.Bytes()[:2]...)
	out = append(out, 0xff, 0xe0, 0, 4, 'J', 'F', 0xff, 0xff, 0xe1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(exif)+2))
	return append(append(out, exif...), b.Bytes()[2:]...)
}

func at(pixels []byte, w, x, y int) [4]int {
	p := pixels[4*(y*w+x):]
	return [4]int{int(p[2]), int(p[1]), int(p[0]), int(p[3])}
}

func near(a, b [4]int, by int) bool {
	for i := range a {
		if d := a[i] - b[i]; d > by || d < -by {
			return false
		}
	}
	return true
}

func TestOrientation(t *testing.T) {
	upright := corners(64, 32, 16)
	red, green, blue, white := [4]int{255, 0, 0, 255}, [4]int{0, 255, 0, 255}, [4]int{0, 0, 255, 255}, [4]int{255, 255, 255, 255}
	for turn, want := range [][4][4]int{ // clockwise from the top left
		1: {red, green, blue, white}, 2: {green, red, white, blue}, 3: {blue, white, red, green}, 4: {white, blue, green, red},
		5: {red, white, blue, green}, 6: {white, red, green, blue}, 7: {blue, green, red, white}, 8: {green, blue, white, red},
	} {
		if turn == 0 {
			continue
		}
		for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
			data := jpegWithOrientation(upright, uint16(turn), order)
			info, err := inspectPicture(data)
			w, h := 64, 32
			if turn > 4 {
				w, h = h, w
			}
			if err != nil || info.w != w || info.h != h || info.turn != turn {
				t.Fatalf("orientation %d: %+v, %v", turn, info, err)
			}
			pixels, err := decodePicture(data, info, w/2, h/2)
			if err != nil {
				t.Fatal(err)
			}
			w, h = w/2, h/2
			for i, p := range [][2]int{{2, 2}, {w - 3, 2}, {w - 3, h - 3}, {2, h - 3}} {
				if got := at(pixels, w, p[0], p[1]); !near(got, want[i], 12) {
					t.Errorf("orientation %d: corner %d is %v, want %v", turn, i, got, want[i])
				}
			}
		}
	}
	for _, turn := range []uint16{0, 9, 70} {
		if got := exifOrientation(jpegWithOrientation(upright, turn, binary.BigEndian)); got != 1 {
			t.Errorf("orientation %d counts as %d", turn, got)
		}
	}
	data := jpegWithOrientation(upright, 6, binary.BigEndian)
	for n := range 80 {
		exifOrientation(data[:n])
	}
}

func FuzzOrientation(f *testing.F) {
	f.Add(jpegWithOrientation(corners(8, 8, 4), 6, binary.LittleEndian)[:80])
	f.Fuzz(func(t *testing.T, data []byte) {
		if v := exifOrientation(data); v < 1 || v > 8 {
			t.Errorf("orientation %d", v)
		}
	})
}

func TestScaleDown(t *testing.T) {
	m := image.NewNRGBA(image.Rect(5, 7, 5+100, 7+40)) // a picture can start anywhere
	for y := range 40 {
		for x := range 100 {
			m.SetNRGBA(5+x, 7+y, color.NRGBA{uint8(2 * x), uint8(5 * y), 200, 255})
		}
	}
	for _, size := range [][2]int{{100, 40}, {50, 20}, {33, 17}, {99, 39}, {1, 1}, {100, 1}} {
		w, h := size[0], size[1]
		pixels := scaleDown(m, w, h)
		for y := range h {
			for x := range w {
				// The average of a gradient is its value in the middle.
				want := [4]int{int(2*((float64(x)+0.5)*100/float64(w)-0.5) + 0.5), int(5*((float64(y)+0.5)*40/float64(h)-0.5) + 0.5), 200, 255}
				if got := at(pixels, w, x, y); !near(got, want, 2) {
					t.Fatalf("%v: pixel %d, %d is %v, want %v", size, x, y, got, want)
				}
			}
		}
	}
	half := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	half.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255}) // beside a transparent pixel
	if got := at(scaleDown(half, 1, 1), 1, 0, 0); !near(got, [4]int{128, 0, 0, 128}, 1) {
		t.Errorf("red and transparent make %v", got)
	}
}

func TestDecodeFormats(t *testing.T) {
	gray := image.NewGray16(image.Rect(0, 0, 4, 4))
	palette := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.NRGBA{0, 0, 255, 128}})
	for i := range gray.Pix {
		gray.Pix[i] = 0x80
	}
	for name, c := range map[string]struct {
		data []byte
		want [4]int
	}{
		"gray with 16 bits": {pngOf(gray), [4]int{128, 128, 128, 255}},
		"palette":           {pngOf(palette), [4]int{0, 0, 128, 128}},
		"SVG":               {[]byte("\ufeff \n<svg width='4' height='4'><rect width='4' height='4' fill='#ff0'/></svg>"), [4]int{255, 255, 0, 255}},
	} {
		info, err := inspectPicture(c.data)
		if err != nil || info.w != 4 || info.h != 4 {
			t.Errorf("%s: %+v, %v", name, info, err)
			continue
		}
		pixels, err := decodePicture(c.data, info, 2, 2)
		if err != nil || !near(at(pixels, 2, 1, 1), c.want, 1) {
			t.Errorf("%s: %v, %v, want %v", name, at(pixels, 2, 1, 1), err, c.want)
		}
	}
}

// hugePNG claims a size that its content does not have.
func hugePNG(w, h uint32) []byte {
	data := pngOf(image.NewGray(image.Rect(0, 0, 1, 1)))
	binary.BigEndian.PutUint32(data[16:], w)
	binary.BigEndian.PutUint32(data[20:], h)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

// hugeJPEG is the start of a progressive file in color.
func hugeJPEG(w, h uint16) []byte {
	data := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, 0xc2, 0, 17, 8}, h)
	data = binary.BigEndian.AppendUint16(data, w)
	return append(data, 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0, 0xff, 0xda, 0, 12)
}

// deepPNG claims to have 8 bytes for each pixel.
func deepPNG(w, h uint32) []byte {
	data := hugePNG(w, h)
	data[24], data[25] = 16, 6
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func TestBrokenPictures(t *testing.T) {
	good := pngOf(corners(64, 64, 9))
	for name, data := range map[string][]byte{
		"empty": nil, "text": []byte("hello"), "HTML": []byte("<html>"), "no pixels": good[:40],
		"large": hugePNG(100_000, 100_000), "large depth": deepPNG(9000, 11000), "a large gray": hugePNG(19900, 20000), "large, progressive": hugeJPEG(11500, 11500), "overflow": hugePNG(1<<31-1, 1<<31-1), "a large row": hugePNG(1<<31-1, 1), "no width": hugePNG(0, 5),
	} {
		start := time.Now()
		info, err := inspectPicture(data)
		if strings.Contains(name, "large") != (err != nil && strings.Contains(err.Error(), "too large")) {
			t.Errorf("%s: %v", name, err)
		}
		if err == nil {
			_, err = decodePicture(data, info, 8, 8)
		}
		if err == nil || time.Since(start) > time.Second {
			t.Errorf("%s: error %v after %v", name, err, time.Since(start))
		}
	}
	for interlace, large := range map[byte]bool{0: false, 1: true} {
		data := hugePNG(9000, 9000)
		data[25], data[28] = 6, interlace
		binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
		if _, err := inspectPicture(data); (err != nil) != large {
			t.Errorf("interlace %d: %v", interlace, err)
		}
	}
	info, err := inspectPicture(good)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodePicture(good[:len(good)/2], info, 8, 8); err == nil {
		t.Error("half a file is decoded")
	}
	if _, err := decodePicture(pngOf(corners(32, 64, 9)), info, 8, 8); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Errorf("a file of another size: %v", err)
	}
}

func TestObjectFit(t *testing.T) {
	box := func(x, y, w, h float32) [4]float32 { return [4]float32{x, y, w, h} }
	for _, c := range []struct {
		fit         ObjectFit
		w, h        float32
		want, large [4]float32 // for a picture of w by h, and one ten times as large
	}{
		{FitContain, 20, 10, box(10, 45, 100, 50), box(10, 45, 100, 50)},
		{FitContain, 10, 20, box(35, 20, 50, 100), box(35, 20, 50, 100)},
		{FitCover, 20, 10, box(-40, 20, 200, 100), box(-40, 20, 200, 100)},
		{FitCover, 10, 20, box(10, -30, 100, 200), box(10, -30, 100, 200)},
		{FitFill, 20, 10, box(10, 20, 100, 100), box(10, 20, 100, 100)},
		{FitScaleDown, 20, 10, box(50, 65, 20, 10), box(10, 45, 100, 50)},
		{FitNone, 20, 10, box(10, 20, 20, 10), box(10, 20, 200, 100)},
	} {
		for i, want := range [][4]float32{c.want, c.large} {
			f := float32(1 + 9*i)
			b := c.fit.place(scene.Bounds{X: 10, Y: 20, W: 100, H: 100}, c.w*f, c.h*f)
			for j, v := range [4]float32{b.X, b.Y, b.W, b.H} {
				if math.Abs(float64(v-want[j])) > 0.001 {
					t.Errorf("fit %d of %v by %v: %v, want %v", c.fit, c.w*f, c.h*f, b, want)
					break
				}
			}
		}
	}
}

func TestFairShare(t *testing.T) {
	for _, c := range []struct {
		areas []int
		room  int
		want  int
	}{
		{[]int{100, 10, 100}, 110, 50},
		{[]int{100, 100}, 100, 50},
		{[]int{1000}, 100, 100},
		{[]int{30, 100, 20, 100}, 170, 60},
		{[]int{5, 5, 5}, 1, 1},
		{[]int{5, 5}, 10, math.MaxInt},
	} {
		if got := fairShare(c.areas, c.room); got != c.want {
			t.Errorf("%v in %d: %d, want %d", c.areas, c.room, got, c.want)
		}
	}
}
