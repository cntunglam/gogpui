package text

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
)

var (
	black = [4]float32{0, 0, 0, 1}
	page  = scene.Bounds{W: 100000, H: 100000}
)

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// frame builds a scene after the one before it was drawn.
func frame(a *Atlas, sc *scene.Scene, scale float32, lines ...*Line) {
	sc.Drawn = true
	sc.Clear()
	a.Begin(sc, scale)
	for i, l := range lines {
		a.Draw(l, 10, float32(i+1)*400, black, page)
	}
}

func TestAtlasUploadsOnce(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	a, l := s.NewAtlas(), s.Shape("việt đường", st)
	var sc scene.Scene
	frame(a, &sc, 2, l)
	if len(sc.Uploads) == 0 || len(sc.MonochromeSprites) != 9 {
		t.Fatalf("%d uploads, %d sprites, want some and 9", len(sc.Uploads), len(sc.MonochromeSprites))
	}
	if sc.Atlases[scene.AtlasMonochrome] != (scene.AtlasState{Size: 1024, Generation: 1}) {
		t.Errorf("atlas state = %+v", sc.Atlases[scene.AtlasMonochrome])
	}
	for _, u := range sc.Uploads {
		if len(u.Pixels) != int(u.W*u.H) || !bytes.ContainsFunc(u.Pixels, func(r rune) bool { return r != 0 }) {
			t.Errorf("upload %dx%d has %d bytes or is blank", u.W, u.H, len(u.Pixels))
		}
	}
	first := sc.MonochromeSprites[0]
	frame(a, &sc, 2, l)
	if len(sc.Uploads) != 0 {
		t.Errorf("%d uploads in the second frame", len(sc.Uploads))
	}
	if sc.MonochromeSprites[0] != first {
		t.Error("the second frame drew a different sprite")
	}
	for _, p := range sc.MonochromeSprites {
		for _, v := range p.Bounds {
			if v != float32(int(v)) {
				t.Fatalf("sprite bounds %v are not whole pixels", p.Bounds)
			}
		}
	}
}

// overlapping reports two live glyphs sharing atlas pixels.
func overlapping(a *Atlas) string {
	var all []*glyphEntry
	for _, e := range a.glyphs.entries {
		all = append(all, e)
	}
	for i, p := range all {
		if p.x+p.w >= a.glyphs.size || p.y+p.h >= a.glyphs.size {
			return fmt.Sprintf("%+v leaves the %d atlas", *p, a.glyphs.size)
		}
		for _, q := range all[:i] {
			if p.x <= q.x+q.w && q.x <= p.x+p.w && p.y <= q.y+q.h && q.y <= p.y+p.h {
				return fmt.Sprintf("%d,%d %dx%d and %d,%d %dx%d", p.x, p.y, p.w, p.h, q.x, q.y, q.w, q.h)
			}
		}
	}
	return ""
}

func TestAtlasGrowth(t *testing.T) {
	s, f := NewSystem(), DefaultFont()
	a := s.NewAtlas()
	var sc scene.Scene
	small := s.Shape(letters, Style{Font: f, Size: 20})
	frame(a, &sc, 1, small)
	before := map[glyphKey][2]int{}
	for k, e := range a.glyphs.entries {
		before[k] = [2]int{e.x, e.y}
	}
	sc.Drawn = true
	sc.Clear()
	a.Begin(&sc, 1)
	for size := float32(40); a.glyphs.size == 1024; size += 10 {
		a.Draw(s.Shape(letters, Style{Font: f, Size: size}), 0, 200, black, page)
	}
	if want := (scene.AtlasState{Size: 2048, Generation: 2}); sc.Atlases[scene.AtlasMonochrome] != want {
		t.Errorf("atlas state = %+v, want %+v", sc.Atlases[scene.AtlasMonochrome], want)
	}
	uploaded := map[[2]int]bool{}
	for _, u := range sc.Uploads {
		uploaded[[2]int{int(u.X), int(u.Y)}] = true
	}
	for k, at := range before {
		if e := a.glyphs.entries[k]; e == nil || [2]int{e.x, e.y} != at || !uploaded[at] {
			t.Errorf("glyph %d moved from %v or was not uploaded again", k.glyph, at)
		}
	}
	if o := overlapping(a); o != "" {
		t.Error("glyphs overlap: " + o)
	}
	if s.atlasBytes != 2048*2048 {
		t.Errorf("atlas bytes = %d", s.atlasBytes)
	}
	a.Close()
	a.Close()
	if s.atlasBytes != 0 {
		t.Errorf("atlas bytes after Close = %d", s.atlasBytes)
	}
}

func TestAtlasEviction(t *testing.T) {
	var logged strings.Builder
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(old)

	s, f := NewSystem(), DefaultFont()
	a := s.NewAtlas()
	var sc scene.Scene
	kept := s.Shape("Kept", Style{Font: f, Size: 300})
	size := float32(200)
	for a.glyphs.size < 4096 || a.glyphs.bottom+500 < a.glyphs.size {
		frame(a, &sc, 1, kept, s.Shape(letters, Style{Font: f, Size: size}))
		size++
	}
	for range 6 {
		frame(a, &sc, 1, kept, s.Shape(letters, Style{Font: f, Size: size}))
		if o := overlapping(a); o != "" {
			t.Fatal("glyphs overlap: " + o)
		}
		if n := len(sc.MonochromeSprites); n != len(kept.glyphs)+len(letters) {
			t.Fatalf("%d sprites drawn, some are missing", n)
		}
		size++
	}
	if a.glyphs.size != 4096 || logged.Len() != 0 {
		t.Errorf("size %d, log %q", a.glyphs.size, logged.String())
	}

	sc.Clear()
	a.Begin(&sc, 1)
	for i := range 40 {
		a.Draw(s.Shape(letters, Style{Font: f, Size: 500 + float32(i)}), 0, 600, black, page)
	}
	if o := overlapping(a); o != "" {
		t.Error("glyphs overlap: " + o)
	}
	if n := strings.Count(logged.String(), "\n"); n != 1 {
		t.Errorf("logged %d times, want once: %s", n, logged.String())
	}
	frame(a, &sc, 1, kept)
	if len(sc.MonochromeSprites) != 4 {
		t.Error("text is missing after a frame that did not fit")
	}
}

func TestEvictionOrder(t *testing.T) {
	for _, c := range []struct {
		name  string
		used  []uint64 // of shelves 100 pixels high that fill the atlas
		h     int
		wantY int // -1 when nothing can be freed
		left  int // shelves afterwards
	}{
		{"oldest", []uint64{5, 2, 3, 9}, 100, 100, 4},
		{"remainder kept", []uint64{5, 2, 3, 9}, 60, 100, 5},
		{"neighbors merged", []uint64{1, 9, 4, 5, 2, 3}, 200, 400, 5},
		{"current frame kept", []uint64{9, 9, 9}, 50, -1, 3},
		{"no room between used rows", []uint64{1, 9, 1, 9}, 150, -1, 4},
	} {
		a := &sheet{size: len(c.used) * 100, bottom: len(c.used) * 100, entries: map[glyphKey]*glyphEntry{}}
		for i, u := range c.used {
			key := glyphKey{glyph: uint32(i)}
			e := &glyphEntry{key: key}
			a.entries[key] = e
			a.shelves = append(a.shelves, &shelf{y: i * 100, h: 100, x: 10, used: u, glyphs: []*glyphEntry{e}})
		}
		got := -1
		if sh := a.evict(c.h, 9); sh != nil {
			got = sh.y
			if sh.h < c.h || sh.x != 0 || a.entries[glyphKey{glyph: uint32(sh.y / 100)}] != nil {
				t.Errorf("%s: freed shelf %+v is not empty", c.name, sh)
			}
		}
		if got != c.wantY || len(a.shelves) != c.left {
			t.Errorf("%s: freed row %d, %d shelves; want %d, %d", c.name, got, len(a.shelves), c.wantY, c.left)
		}
		y := 0
		for _, sh := range a.shelves {
			if sh.y != y {
				t.Errorf("%s: gap or overlap at row %d", c.name, y)
			}
			y += sh.h
		}
	}
}

func TestAtlasBudgetIsShared(t *testing.T) {
	s, f := NewSystem(), DefaultFont()
	s.atlasBytes = maxAtlasBytes - 2<<20
	a := s.NewAtlas()
	var sc scene.Scene
	for size := float32(100); size < 160; size++ {
		frame(a, &sc, 1, s.Shape(letters[:20], Style{Font: f, Size: size}))
		if len(sc.MonochromeSprites) != 20 {
			t.Fatalf("%d sprites at size %v", len(sc.MonochromeSprites), size)
		}
	}
	if a.glyphs.size != 1024 {
		t.Errorf("atlas grew to %d past the shared limit", a.glyphs.size)
	}
}

func TestScaleChange(t *testing.T) {
	s := NewSystem()
	a, l := s.NewAtlas(), s.Shape("abc", Style{Size: 20})
	var sc scene.Scene
	frame(a, &sc, 2, l)
	large := sc.MonochromeSprites[0].Bounds
	frame(a, &sc, 1, l)
	small := sc.MonochromeSprites[0].Bounds
	if len(a.glyphs.entries) != 3 || len(sc.Uploads) != 3 {
		t.Errorf("%d glyphs kept, %d uploads, want 3 and 3", len(a.glyphs.entries), len(sc.Uploads))
	}
	if r := small[3] / large[3]; r < 0.4 || r > 0.65 {
		t.Errorf("heights %v then %v, want about half", large[3], small[3])
	}
}

func TestTwoAtlases(t *testing.T) {
	s := NewSystem()
	a, b, l := s.NewAtlas(), s.NewAtlas(), s.Shape("abc", Style{Size: 20})
	var sa, sb scene.Scene
	frame(a, &sa, 2, l)
	frame(b, &sb, 2, l)
	if len(sa.Uploads) != 3 || len(sb.Uploads) != 3 {
		t.Errorf("uploads = %d and %d, want 3 and 3", len(sa.Uploads), len(sb.Uploads))
	}
}

func TestDrawOutsideMask(t *testing.T) {
	s := NewSystem()
	a, l := s.NewAtlas(), s.Shape("abc", Style{Size: 20})
	var sc scene.Scene
	a.Begin(&sc, 2)
	a.Draw(l, 10, 500, black, scene.Bounds{W: 100, H: 100})
	if len(sc.MonochromeSprites) != 0 || len(sc.Uploads) != 0 {
		t.Errorf("%d sprites, %d uploads for hidden text", len(sc.MonochromeSprites), len(sc.Uploads))
	}
}

func BenchmarkDrawCards(b *testing.B) {
	s, f := NewSystem(), DefaultFont()
	a := s.NewAtlas()
	var sc scene.Scene
	title, body := Style{Font: f, Size: 11}, Style{Font: f, Size: 9}
	draw := func() {
		sc.Clear()
		a.Begin(&sc, 2)
		for i := range 600 {
			x, y := float32(i%30)*42, float32(i/30)*39
			a.Draw(s.Shape(names[i], title), x+4, y+12, black, page)
			a.Draw(s.Shape(numbers[i], body), x+4, y+24, black, page)
			a.Draw(s.Shape("running", body), x+4, y+34, black, page)
		}
	}
	draw()
	b.ReportAllocs()
	for b.Loop() {
		draw()
	}
	b.ReportMetric(float64(len(sc.MonochromeSprites)), "glyphs")
}

var names, numbers = func() (n, m [600]string) {
	for i := range n {
		n[i], m[i] = fmt.Sprintf("Card %d", i), fmt.Sprintf("%d%%", i%100)
	}
	return
}()
