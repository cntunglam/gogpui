//go:build darwin

package metal

import (
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/scene"
)

var update = flag.Bool("update", false, "rewrite reference images")

func offscreen(t testing.TB, w, h uint32) *Renderer {
	t.Helper()
	if defaultDevice() == 0 {
		t.Skip("this machine has no Metal device")
	}
	r, err := NewOffscreen(w, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Destroy)
	return r
}

func TestBrokenLibrary(t *testing.T) {
	r := offscreen(t, 8, 8)
	objcrt.Pool(func() {
		for _, library := range []string{"", "not a Metal library"} {
			if _, err := load(r.device, library); err == nil {
				t.Errorf("%q loaded", library)
			}
		}
	})
}

var (
	full  = [4]float32{0, 0, 200, 200}
	white = [4]float32{1, 1, 1, 1}
	blue  = [4]float32{0.23, 0.36, 0.96, 1}
	pink  = [4]float32{0.97, 0.6, 0.78, 1}
	black = [4]float32{0, 0, 0, 1}
)

func backdrop(s *scene.Scene) {
	s.AddQuad(scene.Quad{Bounds: full, ContentMask: full, Background: scene.Solid([4]float32{0.9, 0.9, 0.88, 1})})
}

var renderCases = []struct {
	name string
	draw func(s *scene.Scene)
}{
	{"quad_solid", func(s *scene.Scene) {
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 30, 160, 120}, ContentMask: full, Background: scene.Solid(blue)})
	}},
	{"quad_corner_radii", func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 160}, ContentMask: full, Background: scene.Solid(blue), CornerRadii: [4]float32{0, 15, 40, 80}})
	}},
	{"quad_borders", func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 160}, ContentMask: full, Background: scene.Solid(blue), BorderColor: pink,
			CornerRadii: [4]float32{40, 40, 40, 40}, BorderWidths: [4]float32{2, 8, 16, 30}})
	}},
	{"quad_clipped", func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 160}, ContentMask: [4]float32{35, 0, 100, 100}, Background: scene.Solid(blue), BorderColor: black,
			CornerRadii: [4]float32{50, 50, 50, 50}, BorderWidths: [4]float32{4, 4, 4, 4}})
	}},
	{"quad_overlap", func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 100, 100}, ContentMask: full, Background: scene.Solid(blue)})
		s.AddQuad(scene.Quad{Bounds: [4]float32{70, 70, 100, 100}, ContentMask: full, Background: scene.Solid([4]float32{0.5, 0, 0, 0.5}), CornerRadii: [4]float32{20, 20, 20, 20}})
	}},
	{"shadow_drop", func(s *scene.Scene) {
		backdrop(s)
		s.AddShadow(scene.Shadow{Bounds: [4]float32{50, 60, 100, 100}, ShapeBounds: [4]float32{50, 50, 100, 100}, ContentMask: full, BlurRadius: 12,
			CornerRadii: [4]float32{20, 20, 20, 20}, Color: [4]float32{0, 0, 0, 0.6}})
	}},
	{"shadow_inset", func(s *scene.Scene) {
		backdrop(s)
		r := [4]float32{30, 30, 30, 30}
		s.AddShadow(scene.Shadow{Inset: 1, Bounds: [4]float32{40, 45, 130, 130}, ShapeBounds: [4]float32{30, 30, 140, 140}, ContentMask: full, BlurRadius: 8,
			CornerRadii: r, ShapeCornerRadii: r, Color: [4]float32{0, 0, 0, 0.7}})
	}},
	{"shadow_under_quad", func(s *scene.Scene) {
		backdrop(s)
		r := [4]float32{16, 16, 16, 16}
		s.AddShadow(scene.Shadow{Bounds: [4]float32{40, 52, 120, 100}, ShapeBounds: [4]float32{40, 40, 120, 100}, ContentMask: full, BlurRadius: 10, CornerRadii: r, Color: [4]float32{0, 0, 0, 0.5}})
		s.AddQuad(scene.Quad{Bounds: [4]float32{40, 40, 120, 100}, ContentMask: full, Background: scene.Solid(white), CornerRadii: r})
	}},
}

var styleCases = []struct {
	name string
	draw func(s *scene.Scene)
}{
	{"gradient_down", gradient(180, false)},
	{"gradient_diagonal", gradient(45, false)},
	{"gradient_right_oklab", gradient(90, true)},
	{"gradient_to_transparent", func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 160}, ContentMask: full, Background: scene.LinearGradient(90, blue, [4]float32{}, 0, 1)})
	}},
	{"gradient_stops", func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 70}, ContentMask: full, Background: scene.LinearGradient(90, blue, pink, 0.25, 0.75)})
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 110, 160, 70}, ContentMask: full, Background: scene.LinearGradient(90, blue, pink, 0.5, 0.5)})
	}},
	{"slash_stacked", func(s *scene.Scene) {
		backdrop(s)
		for i := range 3 {
			s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20 + 48*float32(i), 160, 48}, ContentMask: full, Background: scene.Slash(blue, 8, 16)})
		}
	}},
	{"checkerboard", func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 160}, ContentMask: full, Background: scene.Checkerboard(blue, 20), CornerRadii: [4]float32{40, 40, 40, 40}})
	}},
	{"dashes_square", dashes([4]float32{}, [4]float32{4, 4, 4, 4})},
	{"dashes_rounded", dashes([4]float32{40, 20, 40, 0}, [4]float32{4, 4, 4, 4})},
	{"dashes_uneven", dashes([4]float32{30, 30, 30, 30}, [4]float32{2, 4, 8, 6})},
	{"dashes_one_side", func(s *scene.Scene) {
		backdrop(s)
		for i := range 4 {
			var w [4]float32
			w[i] = 3
			s.AddQuad(scene.Quad{Bounds: [4]float32{20 + 90*float32(i%2), 20 + 90*float32(i/2), 70, 70}, ContentMask: full, BorderStyle: 1, BorderColor: blue, BorderWidths: w})
		}
	}},
}

func gradient(angle float32, oklab bool) func(*scene.Scene) {
	return func(s *scene.Scene) {
		b := scene.LinearGradient(angle, blue, [4]float32{1, 0.85, 0.1, 1}, 0, 1)
		if oklab {
			b.ColorSpace = 1
		}
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 160}, ContentMask: full, Background: b})
	}
}

func dashes(radii, widths [4]float32) func(*scene.Scene) {
	return func(s *scene.Scene) {
		backdrop(s)
		s.AddQuad(scene.Quad{Bounds: [4]float32{20, 20, 160, 160}, ContentMask: full, Background: scene.Solid(white),
			BorderStyle: 1, BorderColor: blue, CornerRadii: radii, BorderWidths: widths})
	}
}

func TestGradientEnds(t *testing.T) {
	r := offscreen(t, 256, 16)
	area := [4]float32{0, 0, 256, 16}
	pixel := func(b scene.Background, x int) [4]int {
		var s scene.Scene
		s.AddQuad(scene.Quad{Bounds: area, ContentMask: area, Background: scene.Solid(white)})
		s.AddQuad(scene.Quad{Bounds: area, ContentMask: area, Background: b})
		c := render(t, r, &s).NRGBAAt(x, 8)
		return [4]int{int(c.R), int(c.G), int(c.B), int(c.A)}
	}
	near := func(name string, got, want [4]int, tolerance int) {
		for i := range got {
			if d := got[i] - want[i]; d > tolerance || d < -tolerance {
				t.Errorf("%s: %v, want %v", name, got, want)
				return
			}
		}
	}
	for space := range uint32(2) {
		b := scene.LinearGradient(90, [4]float32{1, 0, 0, 1}, [4]float32{0, 0, 1, 1}, 0, 1)
		b.ColorSpace = space
		near("first", pixel(b, 0), [4]int{255, 0, 0, 255}, 12) // Oklab changes fastest at the ends
		near("last", pixel(b, 255), [4]int{0, 0, 255, 255}, 12)
		clear := scene.LinearGradient(90, [4]float32{1, 0, 0, 1}, [4]float32{}, 0, 1)
		clear.ColorSpace = space
		// Red stays at full strength over white; darkening would lower it.
		for x := range 256 {
			if got := pixel(clear, x); got[0] < 253 || got[3] != 255 {
				t.Fatalf("color space %d: %v at %d on the way to transparent", space, got, x)
			}
		}
	}
	b := scene.LinearGradient(90, [4]float32{1, 0, 0, 1}, [4]float32{0, 0, 1, 1}, 0, 1)
	near("first in sRGB", pixel(b, 0), [4]int{255, 0, 0, 255}, 2)
	near("last in sRGB", pixel(b, 255), [4]int{0, 0, 255, 255}, 2)
	near("middle in sRGB", pixel(b, 128), [4]int{127, 0, 128, 255}, 2)
}

// checkImage compares img with testdata/name.png, allowing 2/255 per channel.
func checkImage(t *testing.T, name string, img *image.NRGBA) {
	t.Helper()
	path := filepath.Join("testdata", name+".png")
	if *update {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ref, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if ref.Bounds() != img.Bounds() {
		t.Fatalf("size %v, want %v", img.Bounds(), ref.Bounds())
	}
	worst, count := 0, 0
	var at image.Point
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r0, g0, b0, a0 := ref.At(x, y).RGBA()
			r1, g1, b1, a1 := img.At(x, y).RGBA()
			d := 0
			for _, p := range [][2]uint32{{r0, r1}, {g0, g1}, {b0, b1}, {a0, a1}} {
				d = max(d, int(p[0]>>8)-int(p[1]>>8), int(p[1]>>8)-int(p[0]>>8))
			}
			if d > 2 {
				count++
			}
			if d > worst {
				worst, at = d, image.Pt(x, y)
			}
		}
	}
	if worst > 2 {
		out := filepath.Join(os.TempDir(), "gogpui-"+name+".png")
		if o, err := os.Create(out); err == nil {
			_ = png.Encode(o, img)
			o.Close()
		}
		t.Errorf("%d pixels differ, by up to %d/255 at %v; result saved to %s", count, worst, at, out)
	}
}

func render(t *testing.T, r *Renderer, s *scene.Scene) *image.NRGBA {
	t.Helper()
	if err := r.Draw(s); err != nil {
		t.Fatal(err)
	}
	return r.Pixels()
}

func TestRender(t *testing.T) {
	r := offscreen(t, 200, 200)
	for _, c := range append(renderCases, styleCases...) {
		t.Run(c.name, func(t *testing.T) {
			var s scene.Scene
			c.draw(&s)
			checkImage(t, c.name, render(t, r, &s))
		})
	}
}

func TestMasksShareBatch(t *testing.T) {
	r := offscreen(t, 200, 200)
	var s scene.Scene
	s.AddQuad(scene.Quad{Bounds: full, ContentMask: [4]float32{0, 0, 50, 200}, Background: scene.Solid(blue)})
	s.AddQuad(scene.Quad{Bounds: full, ContentMask: [4]float32{100, 0, 50, 200}, Background: scene.Solid(white)})
	n := 0
	for range s.Batches() {
		n++
	}
	img := render(t, r, &s)
	if n != 1 {
		t.Errorf("%d batches, want 1", n)
	}
	for x, want := range map[int]uint8{25: 59, 49: 59, 50: 0, 75: 0, 99: 0, 100: 255, 149: 255, 150: 0} {
		if got := img.NRGBAAt(x, 100).R; got < want-min(want, 1) || got > want {
			t.Errorf("red at x=%d is %d, want %d", x, got, want)
		}
	}
}

func TestFramesInFlight(t *testing.T) {
	r := offscreen(t, 200, 200)
	var s scene.Scene
	for i := range 100 {
		s.Clear()
		// The number of quads grows so that instance buffers are replaced while in use.
		for j := range i * 40 {
			s.AddQuad(scene.Quad{Bounds: [4]float32{float32(j % 200), 0, 1, 50}, ContentMask: full, Background: scene.Solid(blue)})
		}
		s.AddQuad(scene.Quad{Bounds: [4]float32{float32(i), 100, 1, 50}, ContentMask: full, Background: scene.Solid(white)})
		if err := r.Draw(&s); err != nil {
			t.Fatal(err)
		}
	}
	img := r.Pixels()
	for i := range r.frames {
		if size := r.frames[i].buffers[scene.KindQuad].size; size < 4*minBufferSize {
			t.Errorf("the buffer of slot %d has only %d bytes, so it was not replaced often", i, size)
		}
	}
	for x := range 200 {
		want := uint8(0)
		if x == 99 {
			want = 255
		}
		if got := img.NRGBAAt(x, 120).R; got != want {
			t.Errorf("red at x=%d is %d, want %d", x, got, want)
		}
	}
	times := r.GPUTimes(nil)
	if len(times) != 100 {
		t.Errorf("%d GPU times, want 100", len(times))
	}
	for _, ms := range times {
		if ms < 0 || ms > 1000 {
			t.Errorf("GPU time %v ms is not plausible", ms)
		}
	}
	if left := r.GPUTimes(nil); len(left) != 0 {
		t.Errorf("%d GPU times left after reading them", len(left))
	}
}

func BenchmarkDrawSteady(b *testing.B) {
	r := offscreen(b, 2560, 1600)
	var s scene.Scene
	for i := range 600 {
		s.AddQuad(scene.Quad{Bounds: [4]float32{float32(i % 30 * 84), float32(i / 30 * 78), 80, 74}, ContentMask: everything,
			Background: scene.Solid(blue), BorderColor: white, CornerRadii: [4]float32{8, 8, 8, 8}, BorderWidths: [4]float32{2, 2, 2, 2}})
	}
	var times []float64
	b.ReportAllocs()
	for b.Loop() {
		if err := r.Draw(&s); err != nil {
			b.Fatal(err)
		}
		times = r.GPUTimes(times[:0])
	}
}

var everything = [4]float32{0, 0, 1 << 20, 1 << 20}
