//go:build darwin

package metal

import (
	"math"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

func bounds(a [4]float32) scene.Bounds { return scene.Bounds{X: a[0], Y: a[1], W: a[2], H: a[3]} }

func TestRenderSprites(t *testing.T) {
	st := text.Style{Size: 32}
	system := text.NewSystem()
	for _, c := range []struct {
		name string
		draw func(s *scene.Scene, a *text.Atlas)
	}{
		{"text_vietnamese", func(s *scene.Scene, a *text.Atlas) {
			backdrop(s)
			a.Draw(system.Shape("việt đường", st), 16, 100, black, bounds(full))
		}},
		{"text_clipped", func(s *scene.Scene, a *text.Atlas) {
			backdrop(s)
			a.Draw(system.Shape("việt đường", st), 16, 100, blue, scene.Bounds{X: 30, Y: 80, W: 100, H: 12})
		}},
		{"text_under_popover", func(s *scene.Scene, a *text.Atlas) {
			backdrop(s)
			a.Draw(system.Shape("việt đường", st), 16, 100, black, bounds(full))
			s.AddQuad(scene.Quad{Bounds: [4]float32{60, 60, 80, 80}, ContentMask: full, Background: scene.Solid(blue), CornerRadii: [4]float32{10, 10, 10, 10}})
			a.Draw(system.Shape("đè", st), 75, 110, white, bounds(full))
		}},
		{"sprite_rotated", func(s *scene.Scene, a *text.Atlas) {
			backdrop(s)
			// Rasterize a glyph, then draw it by hand with a transform.
			var scratch scene.Scene
			a.Begin(&scratch, 1)
			a.Draw(system.Shape("R", text.Style{Size: 150}), 50, 150, black, bounds(full))
			p := scratch.MonochromeSprites[0]
			s.Uploads, s.Atlases = append(s.Uploads, scratch.Uploads...), scratch.Atlases
			r := float32(math.Sqrt2 / 2)
			p.Bounds[0], p.Bounds[1] = 100-p.Bounds[2]/2, 100-p.Bounds[3]/2
			p.Transform, p.Translation = [4]float32{r, r, -r, r}, [2]float32{10, 0}
			p.ContentMask = [4]float32{0, 0, 200, 120}
			s.AddMonochromeSprite(p)
		}},
		{"native_view_erase", func(s *scene.Scene, a *text.Atlas) {
			backdrop(s)
			s.AddNativeView(scene.NativeView{ID: 1, Bounds: [4]float32{40, 40, 120, 120}, ContentMask: [4]float32{0, 0, 140, 200}})
			s.AddQuad(scene.Quad{Bounds: [4]float32{40, 40, 60, 120}, ContentMask: full, Background: scene.Solid(blue)})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, a := offscreen(t, 200, 200), system.NewAtlas()
			defer a.Close()
			var s scene.Scene
			a.Begin(&s, 1)
			c.draw(&s, a)
			img := render(t, r, &s)
			if c.name == "native_view_erase" {
				for x, alpha := range map[int]uint8{30: 255, 70: 255, 120: 0, 139: 0, 140: 255} {
					if got := img.NRGBAAt(x, 100).A; got != alpha {
						t.Errorf("alpha at x=%d is %d, want %d", x, got, alpha)
					}
				}
			}
			checkImage(t, c.name, img)
		})
	}
}

// swatch draws an 8 by 8 atlas area across the target.
func swatch(s *scene.Scene) {
	s.Atlases[scene.AtlasMonochrome] = scene.AtlasState{Size: 1024, Generation: 1}
	s.AddMonochromeSprite(scene.MonochromeSprite{Bounds: [4]float32{0, 0, 8, 8}, ContentMask: full, AtlasBounds: [4]float32{16, 16, 8, 8}, Color: white})
}

func upload(s *scene.Scene, pixels []byte, value byte) {
	for i := range pixels {
		pixels[i] = value
	}
	s.Uploads = append(s.Uploads, scene.AtlasUpload{X: 16, Y: 16, W: 8, H: 8, Pixels: pixels})
}

func TestUploadDuringFrames(t *testing.T) {
	r := offscreen(t, 8, 8)
	var s scene.Scene
	pixels := make([]byte, 64)
	original := r.target
	var targets [100]objc.ID
	for i := range targets {
		var err error
		if targets[i], err = r.newTarget(8, 8); err != nil {
			t.Fatal(err)
		}
		r.target = targets[i]
		s.Clear()
		upload(&s, pixels, byte(i+1))
		swatch(&s)
		if err := r.Draw(&s); err != nil {
			t.Fatal(err)
		}
	}
	for i, target := range targets {
		r.target = target
		img := r.Pixels()
		for _, at := range [][2]int{{0, 0}, {4, 4}, {7, 7}} {
			if got := img.NRGBAAt(at[0], at[1]).A; got != byte(i+1) {
				t.Errorf("frame %d shows %d at %v, want %d", i, got, at, i+1)
			}
		}
		target.Send(selRelease)
	}
	r.target = original
}

func TestUploadsWithoutDrawable(t *testing.T) {
	r := offscreen(t, 8, 8)
	var s scene.Scene
	target := r.target
	r.target = 0
	for range 10 {
		s.Clear()
		upload(&s, make([]byte, 64), 200)
		swatch(&s)
		if err := r.Draw(&s); err != nil {
			t.Fatal(err)
		}
	}
	r.target = target
	s.Clear()
	swatch(&s)
	if got := render(t, r, &s).NRGBAAt(4, 4).A; got != 200 {
		t.Errorf("alpha = %d, want the 200 uploaded without a drawable", got)
	}
}

func TestAtlasGeneration(t *testing.T) {
	r := offscreen(t, 8, 8)
	var s scene.Scene
	upload(&s, make([]byte, 64), 90)
	swatch(&s)
	render(t, r, &s)
	first := r.atlases[scene.AtlasMonochrome].texture

	s.Clear()
	upload(&s, make([]byte, 64), 170)
	swatch(&s)
	s.Atlases[scene.AtlasMonochrome] = scene.AtlasState{Size: 2048, Generation: 2}
	if got := render(t, r, &s).NRGBAAt(4, 4).A; got != 170 {
		t.Errorf("alpha = %d, want 170", got)
	}
	if now := r.atlases[scene.AtlasMonochrome].texture; now == first || objc.Send[uint](now, selWidth) != 2048 {
		t.Error("the texture was not created again")
	}
}

func TestSpritesNeedAtlas(t *testing.T) {
	r := offscreen(t, 8, 8)
	var s scene.Scene
	swatch(&s)
	s.Atlases = [scene.AtlasKinds]scene.AtlasState{}
	if err := r.Draw(&s); err == nil {
		t.Error("sprites without an atlas were accepted")
	}
	s.Clear()
	if err := r.Draw(&s); err != nil {
		t.Errorf("the next frame failed: %v", err)
	}
}
