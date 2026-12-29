package scene

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

var everything = [4]float32{0, 0, 1 << 20, 1 << 20}

func quad(x, y, w, h float32) Quad {
	return Quad{Bounds: [4]float32{x, y, w, h}, ContentMask: everything}
}

func sprite(x, y, w, h float32) MonochromeSprite {
	return MonochromeSprite{Bounds: [4]float32{x, y, w, h}, ContentMask: everything}
}

func batches(s *Scene) []Batch { return slices.Collect(s.Batches()) }

func TestPopoverCoversText(t *testing.T) {
	var s Scene
	s.AddQuad(quad(0, 0, 100, 100))
	s.AddMonochromeSprite(sprite(10, 10, 20, 20))
	s.AddQuad(quad(5, 5, 50, 50))
	s.AddMonochromeSprite(sprite(12, 12, 10, 10))
	got := []uint32{s.Quads[0].Order, s.MonochromeSprites[0].Order, s.Quads[1].Order, s.MonochromeSprites[1].Order}
	if !slices.Equal(got, []uint32{0, 1, 2, 3}) {
		t.Errorf("orders = %v, want 0 1 2 3", got)
	}
	want := []Batch{
		{Kind: KindQuad, End: 1}, {Kind: KindMonochromeSprite, End: 1},
		{Kind: KindQuad, Start: 1, End: 2}, {Kind: KindMonochromeSprite, Start: 1, End: 2},
	}
	if b := batches(&s); !slices.Equal(b, want) {
		t.Errorf("batches = %+v, want %+v", b, want)
	}
}

func TestSpritesOfOneObjectShareAnOrder(t *testing.T) {
	var s Scene
	s.AddQuad(quad(0, 0, 100, 20))
	s.AddQuad(quad(30, 0, 5, 5))
	hidden := sprite(500, 0, 10, 10)
	hidden.ContentMask = [4]float32{0, 0, 100, 100}
	s.AddMonochromeSprites([]MonochromeSprite{hidden, sprite(0, 10, 10, 10), sprite(8, 0, 10, 10), sprite(40, 0, 10, 10)})
	s.AddQuad(quad(20, 12, 5, 5)) // between two glyphs, over the line
	if len(s.MonochromeSprites) != 3 {
		t.Fatalf("%d sprites, want the visible 3", len(s.MonochromeSprites))
	}
	for i, p := range s.MonochromeSprites {
		if p.Order != 2 || p.Transform != [4]float32{1, 0, 0, 1} {
			t.Errorf("sprite %d has order %d and transform %v", i, p.Order, p.Transform)
		}
	}
	if got := s.Quads[2].Order; got != 3 {
		t.Errorf("a quad over the line has order %d, want 3", got)
	}
	s.AddMonochromeSprites(nil)
}

func TestSeparateCardsShareBatches(t *testing.T) {
	var s Scene
	for i := range 600 {
		x, y := float32(i%30*84), float32(i/30*78)
		s.AddQuad(quad(x, y, 82, 76))
		s.AddMonochromeSprite(sprite(x+4, y+4, 20, 20))
	}
	want := []Batch{{Kind: KindQuad, End: 600}, {Kind: KindMonochromeSprite, End: 600}}
	if b := batches(&s); !slices.Equal(b, want) {
		t.Errorf("batches = %+v, want %+v", b, want)
	}
}

func TestClippedBoundsDecideOverlap(t *testing.T) {
	var s Scene
	a, b := quad(0, 0, 100, 100), quad(50, 0, 100, 100)
	a.ContentMask, b.ContentMask = [4]float32{0, 0, 60, 100}, [4]float32{60, 0, 100, 100}
	s.AddQuad(a)
	s.AddQuad(b)
	if s.Quads[0].Order != 0 || s.Quads[1].Order != 0 {
		t.Errorf("orders = %d, %d, want 0, 0", s.Quads[0].Order, s.Quads[1].Order)
	}
	hidden := quad(0, 0, 10, 10)
	hidden.ContentMask = [4]float32{20, 20, 10, 10}
	s.AddQuad(hidden)
	s.AddQuad(quad(5, 5, 0, 10))
	if len(s.Quads) != 2 {
		t.Errorf("%d quads, want invisible ones left out", len(s.Quads))
	}
}

func TestShadowBlurOverlaps(t *testing.T) {
	shadow := Shadow{Bounds: [4]float32{100, 100, 50, 50}, ContentMask: everything, BlurRadius: 10}
	for _, c := range []struct {
		gap                 float32
		quadAfter, shadowOn uint32
	}{{25, 1, 1}, {31, 0, 0}} {
		q := quad(150+c.gap, 100, 20, 20)
		var s Scene
		s.AddShadow(shadow)
		s.AddQuad(q)
		if got := s.Quads[0].Order; got != c.quadAfter {
			t.Errorf("gap %v: quad after shadow has order %d, want %d", c.gap, got, c.quadAfter)
		}
		s.Clear()
		s.AddQuad(q)
		s.AddShadow(shadow)
		if got := s.Shadows[0].Order; got != c.shadowOn {
			t.Errorf("gap %v: shadow after quad has order %d, want %d", c.gap, got, c.shadowOn)
		}
	}
	inset := shadow
	inset.Inset, inset.ShapeBounds = 1, [4]float32{100, 100, 50, 50}
	var s Scene
	s.AddQuad(quad(155, 100, 20, 20))
	s.AddShadow(inset)
	if got := s.Shadows[0].Order; got != 0 {
		t.Errorf("inset shadow beside a quad has order %d, want 0", got)
	}
}

func TestTransformedSpriteOverlaps(t *testing.T) {
	var s Scene
	s.AddQuad(quad(48, 0, 4, 4))
	wide := sprite(0, 20, 100, 4)
	wide.Transform = [4]float32{0, 1, -1, 0} // a quarter turn makes it tall
	s.AddMonochromeSprite(wide)
	if got := s.MonochromeSprites[0].Order; got != 1 {
		t.Errorf("rotated sprite order = %d, want 1", got)
	}
	s.AddMonochromeSprite(sprite(200, 200, 5, 5))
	if got := s.MonochromeSprites[1].Transform; got != [4]float32{1, 0, 0, 1} {
		t.Errorf("untransformed sprite has matrix %v, want identity", got)
	}
}

func TestNativeViewErasesOnlyEarlierContent(t *testing.T) {
	var s Scene
	s.AddQuad(quad(0, 0, 100, 100))
	s.AddNativeView(NativeView{ID: 7, Bounds: [4]float32{10, 10, 50, 50}, ContentMask: everything})
	s.AddQuad(quad(20, 20, 10, 10))
	want := []Batch{{Kind: KindQuad, End: 1}, {Kind: KindNativeView, End: 1}, {Kind: KindQuad, Start: 1, End: 2}}
	if b := batches(&s); !slices.Equal(b, want) {
		t.Errorf("batches = %+v, want %+v", b, want)
	}
}

func TestBatchesSortAndSplitByTexture(t *testing.T) {
	var s Scene
	s.AddQuad(quad(0, 0, 10, 10))
	s.AddQuad(quad(0, 0, 10, 10))
	s.AddQuad(quad(50, 50, 10, 10)) // order 0, added after order 1
	for i, tex := range []uint32{0, 0, 5} {
		s.AddPolychromeSprite(PolychromeSprite{Texture: tex, Bounds: [4]float32{float32(200 + i*20), 0, 10, 10}, ContentMask: everything})
	}
	want := []Batch{
		{Kind: KindQuad, End: 2},
		{Kind: KindPolychromeSprite, End: 2}, {Kind: KindPolychromeSprite, Texture: 5, Start: 2, End: 3},
		{Kind: KindQuad, Start: 2, End: 3},
	}
	if b := batches(&s); !slices.Equal(b, want) {
		t.Errorf("batches = %+v, want %+v", b, want)
	}
}

func BenchmarkOrder11000(b *testing.B) {
	var s Scene
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		s.Clear()
		for i := range 1000 {
			s.AddShadow(Shadow{Bounds: [4]float32{float32(i%40) * 64, float32(i/40) * 64, 30, 30}, ContentMask: everything, BlurRadius: 4})
		}
		for i := range 10000 {
			s.AddQuad(quad(float32(i%125)*20.48, float32(i/125)*20, 18, 18))
		}
		for range s.Batches() {
			n++
		}
	}
	if n == 0 {
		b.Fatal("no batches")
	}
}

func TestUnusualCoordinates(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	for name, q := range map[string]Quad{
		"NaN position":  quad(nan, 0, 10, 10),
		"NaN size":      quad(0, 0, 10, nan),
		"NaN mask":      {Bounds: [4]float32{0, 0, 10, 10}, ContentMask: [4]float32{0, nan, 5, 5}},
		"infinite mask": {Bounds: [4]float32{0, 0, 10, 10}, ContentMask: [4]float32{-inf, -inf, inf, inf}},
		"negative size": quad(50, 50, -10, 10),
	} {
		var s Scene
		s.AddQuad(q)
		if len(s.Quads) != 0 {
			t.Errorf("%s: the quad was kept", name)
		}
	}
	far := [4]float32{-1e30, -1e30, 2e30, 2e30}
	for name, b := range map[string][4]float32{
		"infinite size": {0, 0, inf, inf}, "huge": {1e29, 1e29, 1e28, 1e28}, "negative": {-5000, -300, 100, 100}, "wide": {-9000, 0, 90000, 5},
	} {
		var s Scene
		s.AddQuad(Quad{Bounds: b, ContentMask: far})
		s.AddQuad(Quad{Bounds: b, ContentMask: far})
		if len(s.Quads) != 2 || s.Quads[1].Order != 1 {
			t.Errorf("%s: overlapping quads = %+v", name, s.Quads)
		}
	}
}

func TestOverlapMatchesBruteForce(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var s Scene
	for range 2000 {
		s.AddQuad(quad(r.Float32()*7000, r.Float32()*5000, r.Float32()*300, r.Float32()*300))
	}
	for i, q := range s.Quads {
		want := uint32(0)
		for _, p := range s.Quads[:i] {
			if fromArray(p.Bounds).Intersect(fromArray(q.Bounds)) != (Bounds{}) {
				want = max(want, p.Order+1)
			}
		}
		if q.Order != want {
			t.Fatalf("quad %d has order %d, want %d", i, q.Order, want)
		}
	}
}

func TestCornerRadiiFitTheirShape(t *testing.T) {
	var s Scene
	q := quad(0, 0, 20, 100)
	q.CornerRadii = [4]float32{50, 5, 50, -1}
	s.AddQuad(q)
	if got := s.Quads[0].CornerRadii; got != [4]float32{10, 5, 10, 0} {
		t.Errorf("quad radii = %v", got)
	}
	s.AddShadow(Shadow{Bounds: [4]float32{0, 0, 20, 100}, ShapeBounds: [4]float32{0, 0, 40, 40}, ContentMask: everything,
		CornerRadii: [4]float32{50}, ShapeCornerRadii: [4]float32{50}})
	if p := s.Shadows[0]; p.CornerRadii[0] != 10 || p.ShapeCornerRadii[0] != 20 {
		t.Errorf("shadow radii = %v, %v", p.CornerRadii, p.ShapeCornerRadii)
	}
}

func BenchmarkOrderWideDisplay(b *testing.B) {
	var s Scene
	b.ReportAllocs()
	for b.Loop() {
		s.Clear()
		for i := range 10000 {
			s.AddQuad(quad(3500+float32(i%125)*20, float32(i/125)*20, 18, 18))
		}
	}
}
