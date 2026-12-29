package text

import (
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// A result that alone exceeds the growth of a frame is still there in the next one.
func TestCacheKeepsLargeEntries(t *testing.T) {
	c := newCache[int, int]()
	c.trim(1)
	c.put(1, 10, maxGrowth/2)
	c.put(2, 20, 2*maxGrowth)
	for frame := range 5 {
		c.trim(1)
		if _, ok := c.get(2); !ok {
			t.Fatalf("frame %d: the entry in use is gone", frame)
		}
	}
	for range 3 {
		c.trim(1)
	}
	if c.bytes != 0 || len(c.entries) != 0 {
		t.Errorf("%d unused entries with %d bytes stay", len(c.entries), c.bytes)
	}
}

func TestLongParagraphIsWrappedOnce(t *testing.T) {
	s, st := NewSystem(), Style{Size: 14}
	atlas := s.NewAtlas()
	long := strings.Repeat("some words in a very long paragraph ", 30_000)
	var last *Paragraph
	for frame := range 6 {
		p := s.Wrap(long, st, 500)
		s.Wrap("short", st, 500)
		if frame > 2 && p != last {
			t.Errorf("frame %d wraps the paragraph again", frame)
		}
		last = p
		atlas.Begin(new(scene.Scene), 2)
	}
	if s.paragraphs.bytes < maxGrowth {
		t.Errorf("%d bytes fit a frame, so the test proves nothing", s.paragraphs.bytes)
	}
}

func TestCacheLimitsLargeEntriesWithoutFrames(t *testing.T) {
	c := newCache[int, int]()
	for i := range 100 {
		c.put(i, i, 3*maxGrowth)
		if len(c.entries) > 10 {
			t.Fatalf("%d entries stay after %d", len(c.entries), i+1)
		}
	}
}

func TestCacheKeepsSeveralLargeEntries(t *testing.T) {
	c := newCache[int, int]()
	for frame := range 6 {
		for i := range 6 {
			if _, ok := c.get(i); !ok {
				if frame > 1 {
					t.Errorf("frame %d: entry %d is gone", frame, i)
				}
				c.put(i, i, 3*maxGrowth)
			}
		}
		c.frameDrawn(1)
	}
}

func TestCacheForgetsLargeFrames(t *testing.T) {
	c := newCache[int, int]()
	for i := range 40 {
		c.put(i, i, 3*maxGrowth)
	}
	c.frameDrawn(1)
	if c.drawn > 32*maxGrowth {
		t.Errorf("one frame makes room for %d MB", c.drawn>>20)
	}
	for range 600 {
		c.frameDrawn(1)
	}
	if c.drawn > maxGrowth {
		t.Errorf("room for %d MB long after a large frame", c.drawn>>20)
	}
}
