//go:build darwin

package metal

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// photo returns opaque pixels, red growing to the right and green downward, with
// a blue square in the top left quarter.
func photo(w, h uint32) []byte {
	p := make([]byte, 0, w*h*4)
	for y := range h {
		for x := range w {
			b := byte(0)
			if x < w/2 && y < h/2 {
				b = 255
			}
			p = append(p, b, byte(y*255/(h-1)), byte(x*255/(w-1)), 255)
		}
	}
	return p
}

// disc returns the coverage of a disc that fills the tile.
func disc(size uint32) []byte {
	p := make([]byte, 0, size*size)
	r := float64(size) / 2
	for y := range size {
		for x := range size {
			d := math.Hypot(float64(x)+0.5-r, float64(y)+0.5-r)
			p = append(p, byte(255*min(max(r-d, 0), 1)))
		}
	}
	return p
}

func TestRenderPrimitives(t *testing.T) {
	for _, c := range []struct {
		name string
		draw func(s *scene.Scene)
	}{
		{"underlines", func(s *scene.Scene) {
			backdrop(s)
			s.AddUnderline(scene.Underline{Thickness: 1, Bounds: [4]float32{20, 20, 160, 1}, ContentMask: full, Color: black})
			s.AddUnderline(scene.Underline{Thickness: 3, Bounds: [4]float32{20, 40, 160, 3}, ContentMask: full, Color: blue})
			s.AddUnderline(scene.Underline{Thickness: 2, Wavy: 1, Bounds: [4]float32{20, 70, 160, 6}, ContentMask: full, Color: black})
			s.AddUnderline(scene.Underline{Thickness: 6, Wavy: 1, Bounds: [4]float32{20, 100, 160, 18}, ContentMask: full, Color: [4]float32{0.5, 0, 0, 0.5}})
			s.AddUnderline(scene.Underline{Thickness: 6, Wavy: 1, Bounds: [4]float32{20, 150, 160, 18}, ContentMask: [4]float32{50, 150, 60, 9}, Color: blue})
		}},
		{"color_sprites", func(s *scene.Scene) {
			backdrop(s)
			s.Atlases[scene.AtlasPolychrome] = scene.AtlasState{Size: 1024, Generation: 1}
			s.Uploads = append(s.Uploads, scene.AtlasUpload{Kind: scene.AtlasPolychrome, X: 100, Y: 200, W: 64, H: 64, Pixels: photo(64, 64)})
			at := [4]float32{100, 200, 64, 64}
			s.AddPolychromeSprite(scene.PolychromeSprite{Opacity: 1, Bounds: [4]float32{20, 20, 64, 64}, ContentMask: full, AtlasBounds: at})
			s.AddPolychromeSprite(scene.PolychromeSprite{Opacity: 0.5, Bounds: [4]float32{60, 60, 128, 128}, ContentMask: [4]float32{0, 0, 170, 200}, AtlasBounds: at})
		}},
		{"image_corners", func(s *scene.Scene) {
			backdrop(s)
			s.ImageUploads = append(s.ImageUploads, scene.ImageUpload{Texture: 7, Width: 100, Height: 50, Pixels: photo(100, 50)})
			at := [4]float32{0, 0, 100, 50}
			s.AddPolychromeSprite(scene.PolychromeSprite{Opacity: 1, Texture: 7, Bounds: [4]float32{20, 20, 100, 50}, ContentMask: full, AtlasBounds: at, CornerRadii: [4]float32{0, 8, 16, 24}})
			s.AddPolychromeSprite(scene.PolychromeSprite{Opacity: 0.5, Texture: 7, Bounds: [4]float32{20, 90, 160, 90}, ContentMask: full, AtlasBounds: at, CornerRadii: [4]float32{45, 45, 45, 45}})
		}},
		{"path_tiles", func(s *scene.Scene) {
			backdrop(s)
			s.Atlases[scene.AtlasShapes] = scene.AtlasState{Size: 1024, Generation: 1}
			s.Uploads = append(s.Uploads, scene.AtlasUpload{Kind: scene.AtlasShapes, X: 8, Y: 8, W: 160, H: 160, Pixels: disc(160)})
			fill := scene.LinearGradient(90, blue, pink, 0, 1)
			for i := range 2 { // the left and right half
				x := float32(80 * i)
				s.AddPath(scene.Path{Bounds: [4]float32{20 + x, 20, 80, 160}, ContentMask: [4]float32{0, 0, 200, 150},
					AtlasBounds: [4]float32{8 + x, 8, 80, 160}, Background: fill, FillBounds: [4]float32{20, 20, 160, 160}})
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s scene.Scene
			c.draw(&s)
			checkImage(t, c.name, render(t, offscreen(t, 200, 200), &s))
		})
	}
}

// showImage draws an 8 by 8 image across the target.
func showImage(s *scene.Scene, texture uint32) {
	area := [4]float32{0, 0, 8, 8}
	s.AddPolychromeSprite(scene.PolychromeSprite{Opacity: 1, Texture: texture, Bounds: area, ContentMask: area, AtlasBounds: area})
}

func imageUpload(texture uint32, value byte) scene.ImageUpload {
	p := make([]byte, 8*8*4)
	for i := range p {
		p[i] = value
	}
	return scene.ImageUpload{Texture: texture, Width: 8, Height: 8, Pixels: p}
}

func TestImageLifetime(t *testing.T) {
	r := offscreen(t, 8, 8)
	var s scene.Scene
	s.ImageUploads = append(s.ImageUploads, imageUpload(1, 255), imageUpload(2, 100))
	showImage(&s, 1)
	if got := render(t, r, &s).NRGBAAt(4, 4).A; got != 255 {
		t.Errorf("alpha %d of the first image", got)
	}
	texture := r.images[1]
	texture.Send(objcrt.Sel("retain"))
	defer texture.Send(selRelease)

	s.Clear()
	s.ImageReleases = append(s.ImageReleases, 1, 99) // 99 never existed
	showImage(&s, 2)
	if got := render(t, r, &s).NRGBAAt(4, 4).A; got != 100 {
		t.Errorf("alpha %d of the second image", got)
	}
	for range 3 {
		s.Clear()
		render(t, r, &s)
	}
	if n := objc.Send[uint](texture, objcrt.Sel("retainCount")); n != 1 || len(r.images) != 1 {
		t.Errorf("a released texture has %d references, %d images remain", n, len(r.images))
	}
}

func TestLargeUpload(t *testing.T) {
	r := offscreen(t, 8, 8)
	const side = 2000
	pixels := bytes.Repeat([]byte{0, 0, 200, 200}, side*side)
	s := scene.Scene{ImageUploads: []scene.ImageUpload{{Texture: 1, Width: side, Height: side, Pixels: pixels}}}
	s.AddPolychromeSprite(scene.PolychromeSprite{Opacity: 1, Texture: 1, Bounds: [4]float32{0, 0, 8, 8}, ContentMask: [4]float32{0, 0, 8, 8}, AtlasBounds: [4]float32{side - 8, side - 8, 8, 8}})
	if got := render(t, r, &s).NRGBAAt(4, 4); got.A != 200 || got.R != 255 {
		t.Errorf("a pixel of the corner is %v", got)
	}
	for i := range r.frames {
		if n := r.frames[i].staging.size; n > maxStaging {
			t.Errorf("frame %d keeps %d bytes for uploads", i, n)
		}
	}
}

func TestImageUploadDuringFrames(t *testing.T) {
	r := offscreen(t, 8, 8)
	var s scene.Scene
	for i := uint32(1); i <= 100; i++ {
		s.Clear()
		s.ImageUploads = append(s.ImageUploads, imageUpload(i, byte(i)))
		if i > 1 {
			s.ImageReleases = append(s.ImageReleases, i-1)
		}
		showImage(&s, i)
		if err := r.Draw(&s); err != nil {
			t.Fatal(err)
		}
		if i%10 == 0 {
			if got := r.Pixels().NRGBAAt(4, 4).A; got != byte(i) {
				t.Errorf("frame %d shows alpha %d", i, got)
			}
		}
	}
	if len(r.images) != 1 {
		t.Errorf("%d images remain", len(r.images))
	}
}

func TestLostImages(t *testing.T) {
	r := offscreen(t, 8, 8)
	var s scene.Scene
	showImage(&s, 5)
	for range 2 {
		if err := r.Draw(&s); err != nil || s.AtlasLost || !slices.Equal(s.MissingImages, []uint32{5}) {
			t.Errorf("a missing image: error %v, atlas lost %v, missing %v", err, s.AtlasLost, s.MissingImages)
		}
	}
	for _, u := range []scene.ImageUpload{{Texture: 1, Width: 8, Height: 8, Pixels: make([]byte, 5)}, {Texture: 1, Width: 0, Height: 8}, {Texture: 1, Width: 1 << 20, Height: 1, Pixels: make([]byte, 4<<20)}, {Width: 8, Height: 8, Pixels: make([]byte, 256)}} {
		s = scene.Scene{ImageUploads: []scene.ImageUpload{u}}
		err := r.Draw(&s)
		if s.Clear(); err == nil || s.AtlasLost || !slices.Equal(s.MissingImages, []uint32{u.Texture}) {
			t.Errorf("an image of %d by %d with %d bytes: error %v, atlas lost %v, missing %v", u.Width, u.Height, len(u.Pixels), err, s.AtlasLost, s.MissingImages)
		}
	}
	s = scene.Scene{}
	showImage(&s, 0)
	if err := r.Draw(&s); err == nil {
		t.Error("color sprites without an atlas were accepted")
	}
}

func TestDestroyReleasesImages(t *testing.T) {
	r := offscreen(t, 8, 8)
	s := scene.Scene{ImageUploads: []scene.ImageUpload{imageUpload(1, 255)}}
	render(t, r, &s)
	texture := r.images[1]
	texture.Send(objcrt.Sel("retain"))
	defer texture.Send(selRelease)
	r.Destroy()
	// Metal lets go of a finished frame's textures on a thread of its own.
	references := func() uint { return objc.Send[uint](texture, objcrt.Sel("retainCount")) }
	for end := time.Now().Add(5 * time.Second); references() != 1 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	if n := references(); n != 1 {
		t.Errorf("%d references to the texture remain", n)
	}
}

// Glyphs and emoji take turns with the same texture slot.
func TestGlyphsAfterColorSprites(t *testing.T) {
	draw := func(emoji bool) uint8 {
		s := scene.Scene{Atlases: [scene.AtlasKinds]scene.AtlasState{{Size: 1024, Generation: 1}, {Size: 1024, Generation: 1}}}
		s.Uploads = append(s.Uploads,
			scene.AtlasUpload{Kind: scene.AtlasMonochrome, W: 8, H: 8, Pixels: bytes.Repeat([]byte{200}, 64)},
			scene.AtlasUpload{Kind: scene.AtlasPolychrome, W: 8, H: 8, Pixels: imageUpload(1, 50).Pixels})
		area, all := [4]float32{0, 0, 8, 8}, [4]float32{0, 0, 16, 8}
		if emoji {
			s.AddPolychromeSprite(scene.PolychromeSprite{Opacity: 1, Bounds: area, ContentMask: all, AtlasBounds: area})
		}
		s.AddMonochromeSprite(scene.MonochromeSprite{Bounds: [4]float32{4, 0, 8, 8}, ContentMask: all, AtlasBounds: area, Color: black})
		return render(t, offscreen(t, 16, 8), &s).NRGBAAt(10, 4).A
	}
	if alone, after := draw(false), draw(true); alone != after || alone == 0 {
		t.Errorf("a glyph has alpha %d alone and %d after an emoji", alone, after)
	}
}

func TestFailedFrameLosesImages(t *testing.T) {
	r := offscreen(t, 8, 8)
	s := scene.Scene{ImageUploads: []scene.ImageUpload{imageUpload(3, 255)}}
	render(t, r, &s)
	s.Clear()
	r.fail(errors.New("the GPU failed"))
	if err := r.Draw(&s); err == nil || !slices.Equal(s.MissingImages, []uint32{3}) {
		t.Errorf("error %v, missing images %v", err, s.MissingImages)
	}
}
