package text

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestParseFontRejectsGarbage(t *testing.T) {
	if f, err := ParseFont([]byte("not a font")); err == nil || f != nil {
		t.Errorf("ParseFont = %v, %v", f, err)
	}
}

func TestVietnamese(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	const text = "Tiếng Việt đường ưỡẫợ"
	composed, decomposed := s.Shape(norm.NFC.String(text), st), s.Shape(norm.NFD.String(text), st)
	for _, l := range []*Line{composed, decomposed} {
		if len(l.glyphs) == 0 {
			t.Fatal("no glyphs")
		}
		for i, g := range l.glyphs {
			if g.id == 0 {
				t.Errorf("glyph %d is missing from the font", i)
			}
		}
	}
	if d := math.Abs(float64(composed.Width - decomposed.Width)); d > 0.01 {
		t.Errorf("widths %v and %v differ by %v", composed.Width, decomposed.Width, d)
	}
	// Every decomposed letter is one caret stop, plus the end of the text.
	if got, want := len(decomposed.stops), len(composed.stops); got != want {
		t.Errorf("%d caret stops when decomposed, want %d", got, want)
	}
}

func TestCaretPositions(t *testing.T) {
	l := NewSystem().Shape("a👍b", Style{Size: 14})
	if !(0 < l.XForIndex(1) && l.XForIndex(1) < l.XForIndex(3) && l.XForIndex(3) < l.Width) {
		t.Errorf("caret positions %v, %v do not increase within width %v", l.XForIndex(1), l.XForIndex(3), l.Width)
	}
	if l.XForIndex(2) != l.XForIndex(1) {
		t.Errorf("position inside a character = %v, want %v", l.XForIndex(2), l.XForIndex(1))
	}
	if l.XForIndex(4) != l.Width || l.XForIndex(99) != l.Width || l.XForIndex(-5) != 0 {
		t.Errorf("clamped positions = %v, %v, %v", l.XForIndex(4), l.XForIndex(99), l.XForIndex(-5))
	}
	seen := map[int]bool{}
	for x := float32(-5); x < l.Width+5; x += 0.25 {
		seen[l.IndexForX(x)] = true
	}
	if len(seen) != 4 || seen[2] {
		t.Errorf("indexes under the pointer = %v, want 0, 1, 3, 4", seen)
	}
}

func TestEmptyAndMissing(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	empty := s.Shape("", st)
	if empty.Width != 0 || empty.Ascent <= 0 || empty.Descent <= 0 || empty.XForIndex(0) != 0 || empty.IndexForX(10) != 0 {
		t.Errorf("empty line = %+v", empty)
	}
	missing := s.Shape("\uE001", st)
	if len(missing.glyphs) != 1 || missing.glyphs[0].id != 0 || missing.Width <= 0 {
		t.Fatalf("unmapped character = %+v, want one visible glyph 0", missing)
	}
	if b := rasterize(s.mainFace(s.fontOf(st)), 0, 28, 0); b.w == 0 || b.h == 0 {
		t.Error("the missing-glyph shape is empty")
	}
	if sp := s.Shape("a b", st); len(sp.glyphs) != 2 || sp.XForIndex(2) <= sp.XForIndex(1) {
		t.Errorf("a space must advance without drawing: %+v", sp)
	}
}

func TestShapeCache(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	var texts []string
	for i := range 1000 {
		texts = append(texts, fmt.Sprint(i))
	}
	for i := range 600 {
		texts = append(texts, fmt.Sprintf("Card %d", i))
	}
	for _, v := range texts {
		s.Shape(v, st)
	}
	if n := testing.AllocsPerRun(5, func() {
		for _, v := range texts {
			s.Shape(v, st)
		}
	}); n != 0 {
		t.Errorf("%v allocations for cached lines", n)
	}
	first, a := s.Shape("0", st), s.NewAtlas()
	for i := range 50000 {
		s.Shape(fmt.Sprintf("other %d", i), st)
		if i%100 == 0 {
			a.Begin(new(scene.Scene), 2)
			if s.Shape("0", st) != first {
				t.Fatal("a line in use was evicted")
			}
		}
	}
	if s.lines.bytes > 2*maxCacheBytes || s.lines.recent.Len() != len(s.lines.entries) || len(s.lines.entries) == 50001 {
		t.Errorf("%d lines with %d bytes and %d list entries kept", len(s.lines.entries), s.lines.bytes, s.lines.recent.Len())
	}
}

func TestCacheForgetsOldWidths(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	var b strings.Builder
	for i := range 4000 {
		fmt.Fprint(&b, i*7919%100000, " ")
	}
	long, a := b.String(), s.NewAtlas()
	var frame int // bytes that one frame needs
	for i := range 30 {
		s.Wrap(long, st, float32(300+i))
		a.Begin(new(scene.Scene), 2)
		if i == 1 {
			frame = s.lines.bytes + s.paragraphs.bytes
		}
	}
	if got := s.lines.bytes + s.paragraphs.bytes; got > 2*frame+2*maxCacheBytes {
		t.Errorf("%d bytes after many widths, one frame needs %d", got, frame)
	}
	for range 3 {
		a.Begin(new(scene.Scene), 2)
	}
	if got := s.lines.bytes + s.paragraphs.bytes; got > 2*maxCacheBytes {
		t.Errorf("%d bytes long after the text went away", got)
	}
}

func TestCacheKeepsWhatFramesUse(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	atlases := []*Atlas{s.NewAtlas(), s.NewAtlas()} // two windows that draw in turn
	frame := func(window int) (first *Paragraph) {
		for i := range 4000 {
			p := s.Wrap(fmt.Sprintf("window %d, row %d with some words", window, i), st, 90)
			if i == 0 {
				first = p
			}
		}
		atlases[window].Begin(new(scene.Scene), 2)
		return first
	}
	first := []*Paragraph{frame(0), frame(1)}
	if s.lines.bytes < maxCacheBytes {
		t.Fatal("the text fits the cache, so the test proves nothing")
	}
	for i := range 4 {
		if frame(i%2) != first[i%2] {
			t.Fatalf("frame %d shaped text again", i)
		}
	}
}

// The widths are Core Text's for the same font.
func TestKerning(t *testing.T) {
	s := NewSystem()
	for text, want := range map[string]float32{"Tab": 28.0625, "border, Tab": 86.65625, "tab_index: 2": 92.109375} {
		if got := s.Shape(text, Style{Size: 16}).Width; math.Abs(float64(got-want)) > 0.03 {
			t.Errorf("%q is %v wide, want %v", text, got, want)
		}
	}
}

func TestCacheIsLimitedWithoutFrames(t *testing.T) {
	const mb, set = 1 << 20, maxGrowth>>20 + 1 // so many entries count as a frame
	c := newCache[int, int]()
	fill := func(from int) {
		for i := range set {
			c.put(from+i, i, mb)
		}
	}
	has := func(from int) (n int) {
		for i := range set {
			if _, ok := c.entries[from+i]; ok {
				n++
			}
		}
		return n
	}
	fill(0)
	if n, frame := has(0), c.frame; n != set || frame != 1 {
		t.Errorf("%d of %d entries after frame %d", n, set, frame)
	}
	if c.put(-1, 0, mb); c.frame != 1 {
		t.Error("a small entry counted as a frame")
	}
	fill(set)
	if old, recent := has(0), has(set); old != 0 || recent != set || c.bytes != len(c.entries)*mb {
		t.Errorf("%d old and %d recent entries, %d bytes in %d entries", old, recent, c.bytes, len(c.entries))
	}
}
