package text

import (
	"os"
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// Arial maps some spaces to glyphs whose outline has no area.
func TestGlyphWithoutArea(t *testing.T) {
	data, err := os.ReadFile("/System/Library/Fonts/Supplemental/Arial.ttf")
	if err != nil {
		t.Skip("this machine has no Arial")
	}
	f, err := ParseFont(data)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSystem()
	l := s.Shape("a\u2009b\u00a0c", Style{Font: f, Size: 20})
	if len(l.glyphs) != 3 {
		t.Errorf("%d glyphs to draw, want 3", len(l.glyphs))
	}
	var sc scene.Scene
	frame(s.NewAtlas(), &sc, 2, l)
	for _, u := range sc.Uploads {
		if len(u.Pixels) == 0 || len(u.Pixels) != int(u.W*u.H) {
			t.Errorf("upload of %dx%d has %d bytes", u.W, u.H, len(u.Pixels))
		}
	}
}

func TestBlankBitmapIsNotUploaded(t *testing.T) {
	s, f := NewSystem(), DefaultFont()
	space, _ := f.font.NominalGlyph(' ')
	l := &Line{size: 20, Width: 10, glyphs: []glyph{{size: 20, face: s.face(f, WeightNormal), id: uint32(space)}}}
	var sc scene.Scene
	frame(s.NewAtlas(), &sc, 2, l)
	if len(sc.Uploads) != 0 || len(sc.MonochromeSprites) != 0 {
		t.Errorf("%d uploads and %d sprites for a blank glyph", len(sc.Uploads), len(sc.MonochromeSprites))
	}
}

func TestLongLine(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	one := float64(s.Shape(strings.Repeat("W", 1000), st).Width)
	l := s.Shape(strings.Repeat("W", 100_000), st)
	if r := float64(l.Width) / one; r < 99.9 || r > 100.1 {
		t.Errorf("100 times the text is %v times as wide", r)
	}
	if x := l.XForIndex(50_000); x < l.Width*0.49 || x > l.Width*0.51 {
		t.Errorf("the middle of the line is at %v of %v", x, l.Width)
	}
}

func TestLostAtlasIsUploadedAgain(t *testing.T) {
	s := NewSystem()
	a, l := s.NewAtlas(), s.Shape("việt", Style{Size: 20})
	var sc scene.Scene
	frame(a, &sc, 2, l)
	first := len(sc.Uploads)
	sc.AtlasLost = true
	frame(a, &sc, 2, l)
	if len(sc.Uploads) != first || sc.Atlases[scene.AtlasMonochrome].Generation != 2 || sc.AtlasLost {
		t.Errorf("%d uploads, want %d; state %+v; lost %v", len(sc.Uploads), first, sc.Atlases[scene.AtlasMonochrome], sc.AtlasLost)
	}
	frame(a, &sc, 2, l)
	if len(sc.Uploads) != 0 {
		t.Error("glyphs are uploaded on every frame")
	}
}

func TestScenesThatAreNotDrawn(t *testing.T) {
	s := NewSystem()
	l := s.Shape("việt", Style{Size: 20})
	build := func(a *Atlas, sc *scene.Scene) int {
		sc.Clear()
		a.Begin(sc, 2)
		a.Draw(l, 10, 400, black, page)
		return len(sc.Uploads)
	}
	var one, two scene.Scene
	for name, second := range map[string]*scene.Scene{"same scene": &one, "another scene": &two} {
		one, two = scene.Scene{}, scene.Scene{}
		a := s.NewAtlas()
		first := build(a, &one)
		if n := build(a, second); n != first {
			t.Errorf("%s: %d uploads after a scene that was not drawn, want %d", name, n, first)
		}
		second.Drawn = true
		if n := build(a, second); n != 0 {
			t.Errorf("%s: %d uploads after a scene that was drawn", name, n)
		}
	}
}
