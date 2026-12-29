package text

import (
	"bytes"
	"encoding/binary"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/scene"
)

func emojiSystem(t testing.TB) *System {
	t.Helper()
	s := NewSystem()
	s.UseInstalledFonts(t.TempDir(), func() {})
	if s.openEmoji() == nil {
		t.Skip("this machine has no color emoji")
	}
	return s
}

func TestEmojiSequences(t *testing.T) {
	s := emojiSystem(t)
	for text, want := range map[string]int{
		"😀": 1, "👍🏽": 1, "👨‍👩‍👧‍👦": 1, "🇻🇳": 1, "❤️": 1, "1️⃣": 1, "🏴󠁧󠁢󠁥󠁮󠁧󠁿": 1, "☝🏽": 1, "😀😀": 2,
		"1": 0, "©": 0, "#": 0, "❤\ufe0e": 0, "việt": 0, "a\ufe0f": 0, "1\ufe0f": 0, "漢": 0,
	} {
		l, color := s.Shape(text, Style{Size: 20}), 0
		for _, g := range l.glyphs {
			if g.face.emoji != nil {
				color++
			}
		}
		if color != want || want > 0 && len(l.glyphs) != want {
			t.Errorf("%+q: %d color glyphs of %d, want %d", text, color, len(l.glyphs), want)
		}
	}
	l := s.Shape("a👍🏽b", Style{Size: 20})
	if len(l.stops) != 4 || l.stops[1].end-l.stops[1].x < 20 {
		t.Errorf("caret positions %v", l.stops)
	}
}

func TestDrawEmoji(t *testing.T) {
	s := emojiSystem(t)
	a := s.NewAtlas()
	defer a.Close()
	var sc scene.Scene
	const half = 0.5
	for _, size := range []float32{8, 16, 20, 24, 40, 200} {
		sc.Drawn = true
		sc.Clear()
		a.Begin(&sc, 2)
		a.Draw(s.Shape("😀", Style{Size: size}), 10, 300, [4]float32{0, 0, 0, half}, page)
		if len(sc.PolychromeSprites) != 1 || len(sc.MonochromeSprites) != 0 || len(sc.Uploads) != 1 {
			t.Fatalf("size %v: %d color sprites, %d others, %d uploads", size, len(sc.PolychromeSprites), len(sc.MonochromeSprites), len(sc.Uploads))
		}
		p, u := sc.PolychromeSprites[0], sc.Uploads[0]
		if p.Opacity != half || p.Bounds[2] != p.Bounds[3] || p.Bounds[2] < size*2 || p.Bounds[2] > size*2.5+1 {
			t.Errorf("size %v: opacity %v, bounds %v", size, p.Opacity, p.Bounds)
		}
		bottom := 600 - p.Bounds[1] - p.Bounds[3]
		if capital := s.Shape("H", Style{Size: size}).Ascent; bottom > -0.2*size || bottom < -size/2-1 || p.Bounds[3]+bottom < capital {
			t.Errorf("size %v: the bottom is %v above the baseline", size, bottom)
		}
		if u.Kind != scene.AtlasPolychrome || len(u.Pixels) != int(4*u.W*u.H) || p.AtlasBounds[2] > 160 {
			t.Errorf("size %v: upload %v of %dx%d, %d bytes", size, u.Kind, u.W, u.H, len(u.Pixels))
		}
	}
	frame(a, &sc, 2, s.Shape("😀", Style{Size: 40}))
	if len(sc.Uploads) != 0 {
		t.Error("an emoji is uploaded twice")
	}
}

// Some pictures are missing in some sizes, and some mirror another one.
func TestEveryEmojiHasPictures(t *testing.T) {
	s := emojiSystem(t)
	for _, text := range []string{"👨‍👩‍👧‍👦", "🚶", "🚶‍➡️", "👍🏽", "🇻🇳"} {
		id := s.Shape(text, Style{Size: 20}).glyphs[0].id
		for _, size := range []float32{1, 20, 26, 36, 40, 48, 52, 64, 100, 160, 400} {
			if b := s.emoji.emoji.bitmap(id, size); b.w == 0 {
				t.Errorf("%s has no picture at %v pixels", text, size)
			}
		}
	}
	left, right := s.Shape("🚶", Style{Size: 20}).glyphs[0], s.Shape("🚶‍➡️", Style{Size: 20}).glyphs
	if len(right) != 1 || right[0].id == left.id {
		t.Skip("this font has no walker to the right")
	}
	a, b := s.emoji.emoji.bitmap(left.id, 96), s.emoji.emoji.bitmap(right[0].id, 96)
	for y := range a.h {
		for x := range a.w {
			for c := range 4 {
				p, q := a.pixels[4*(y*(a.w+1)+x)+c], b.pixels[4*(y*(b.w+1)+b.w-1-x)+c]
				if p != q {
					t.Fatalf("the pictures are not mirrored at %d,%d: %d and %d", x, y, p, q)
				}
			}
		}
	}
}

func TestEmojiMemory(t *testing.T) {
	heap := func() int {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int(m.HeapAlloc)
	}
	NewSystem().Shape("a", normal) // loads Inter
	before := heap()
	s := emojiSystem(t)
	a := s.NewAtlas()
	var sc scene.Scene
	var text strings.Builder
	for r := rune(0x1f600); r < 0x1f600+50; r++ {
		text.WriteRune(r)
	}
	frame(a, &sc, 2, s.Shape(text.String(), Style{Size: 16}))
	if n := len(sc.PolychromeSprites); n != 50 {
		t.Fatalf("%d emoji", n)
	}
	if used := heap() - before; used > 10<<20 {
		t.Errorf("50 emoji use %d bytes of memory", used)
	}
	runtime.KeepAlive(s)
}

func BenchmarkNewEmoji(b *testing.B) {
	s := emojiSystem(b)
	id, _ := s.emoji.NominalGlyph('😀')
	for b.Loop() {
		s.emoji.emoji.bitmap(uint32(id), 40)
	}
}

func TestBrokenEmojiFont(t *testing.T) {
	file, err := os.ReadFile(emojiPath)
	if err != nil {
		t.Skip("this machine has no color emoji")
	}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	defer slog.SetDefault(old)
	size := int64(len(file))
	base := int64(binary.BigEndian.Uint32(file[12:]))
	for _, n := range []int{0, 3, 12, 16, int(base), int(base) + 12, int(base) + 100, 1 << 20, len(file) - 1} {
		if fc, err := parseEmoji(bytes.NewReader(file[:n]), int64(n)); err == nil {
			fc.emoji.bitmap(50, 40)
		}
	}
	good, err := parseEmoji(bytes.NewReader(file), size)
	if err != nil {
		t.Fatal(err)
	}
	// Offsets of a picture that lead anywhere.
	e := good.emoji
	nominal, _ := good.NominalGlyph('😀')
	id := uint32(nominal)
	at := e.strikes[3].offset + 4 + 4*int64(id)
	keep := bytes.Clone(file[at : at+8])
	for _, offsets := range [][2]uint32{{0, 4}, {100, 50}, {0xfffffff0, 0xffffffff}, {0, 0xffffffff}, {0, 1 << 20}} {
		binary.BigEndian.PutUint32(file[at:], offsets[0])
		binary.BigEndian.PutUint32(file[at+4:], offsets[1])
		if b := e.bitmap(id, 40); b.w != 0 {
			t.Errorf("offsets %v give a picture", offsets)
		}
	}
	copy(file[at:], keep)
	if b := e.bitmap(id, 40); b.w == 0 {
		t.Error("the picture is missing with its own offsets")
	}
	if b := e.bitmap(1<<31, 40); b.w != 0 {
		t.Error("a glyph beyond the end has a picture")
	}
}

func TestEmojiIsFastToOpen(t *testing.T) {
	s := NewSystem()
	s.UseInstalledFonts(t.TempDir(), func() {})
	start := time.Now()
	if s.openEmoji() == nil {
		t.Skip("this machine has no color emoji")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("opening the emoji font took %v", d)
	}
}
