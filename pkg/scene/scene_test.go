package scene

import (
	"reflect"
	"slices"
	"testing"
)

func TestPrimitiveLayout(t *testing.T) {
	for _, c := range []struct {
		v    any
		size uintptr
	}{
		{Background{}, 64}, {Quad{}, 160}, {Shadow{}, 112}, {Path{}, 144}, {Underline{}, 64},
		{MonochromeSprite{}, 112}, {PolychromeSprite{}, 80}, {NativeView{}, 64}, {ViewportUniforms{}, 32},
	} {
		typ := reflect.TypeOf(c.v)
		if typ.Size() != c.size {
			t.Errorf("%s size = %d, want %d", typ.Name(), typ.Size(), c.size)
		}
		for i := range typ.NumField() {
			if f := typ.Field(i); f.Type.Size() >= 16 && f.Offset%16 != 0 {
				t.Errorf("%s.%s offset = %d, want a multiple of 16", typ.Name(), f.Name, f.Offset)
			}
		}
	}
}

func TestClearKeepsAtlases(t *testing.T) {
	var s Scene
	s.Atlases[AtlasMonochrome] = AtlasState{Size: 1024, Generation: 3}
	s.AddQuad(quad(0, 0, 10, 10))
	s.Uploads = append(s.Uploads, AtlasUpload{W: 1, H: 1})
	s.Clear()
	if len(s.Quads) != 0 || cap(s.Quads) == 0 || len(s.Uploads) != 0 {
		t.Errorf("after Clear: %d quads (cap %d), %d uploads", len(s.Quads), cap(s.Quads), len(s.Uploads))
	}
	if want := (AtlasState{Size: 1024, Generation: 3}); s.Atlases[AtlasMonochrome] != want {
		t.Errorf("atlas = %+v, want %+v", s.Atlases[AtlasMonochrome], want)
	}
	s.AddQuad(quad(0, 0, 10, 10))
	if s.Quads[0].Order != 0 {
		t.Errorf("order after Clear = %d, want 0", s.Quads[0].Order)
	}
}

func TestClearKeepsWhatWasNotDrawn(t *testing.T) {
	s := Scene{ImageUploads: []ImageUpload{{Texture: 1}}, ImageReleases: []uint32{2}}
	s.Clear()
	if s.AtlasLost || len(s.ImageUploads) != 0 || len(s.ImageReleases) != 1 || !slices.Equal(s.MissingImages, []uint32{1}) {
		t.Errorf("not drawn: lost %v, %d uploads, %d releases, missing %v", s.AtlasLost, len(s.ImageUploads), len(s.ImageReleases), s.MissingImages)
	}
	s.Drawn = true
	s.Clear()
	if s.AtlasLost || len(s.ImageReleases) != 0 {
		t.Errorf("drawn: lost %v, %d releases", s.AtlasLost, len(s.ImageReleases))
	}
}
