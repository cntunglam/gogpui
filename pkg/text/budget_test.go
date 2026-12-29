package text

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestAtlasBudget(t *testing.T) {
	var logged strings.Builder
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(old)

	s := NewSystem()
	type window struct {
		*Atlas
		sc     scene.Scene
		resets int
	}
	open := func() *window {
		w := &window{Atlas: s.NewAtlas()}
		w.OnReset(func() { w.resets++ })
		return w
	}
	// Enough windows with large text take the whole budget.
	var windows []*window
	for range 6 {
		windows = append(windows, open())
	}
	draw := func(w *window, size float32) int {
		frame(w.Atlas, &w.sc, 1, s.Shape(letters, Style{Size: size}))
		if s.AtlasBytes() > maxAtlasBytes {
			t.Fatalf("%d bytes", s.AtlasBytes())
		}
		return len(w.sc.MonochromeSprites)
	}
	for i, w := range windows[:4] {
		for size := float32(200); size < 300; size += 4 { // old sizes fill the texture
			if draw(w, size) != len(letters) && i < 3 {
				t.Fatalf("window %d misses text at %v", i, size)
			}
		}
	}
	for _, w := range windows[:4] {
		draw(w, 20) // needs little, and keeps its large texture
	}
	before := s.AtlasBytes()
	if n := draw(windows[5], 600); n != len(letters) {
		t.Errorf("the new window shows %d letters while the others have %d bytes", n, before)
	}
	resets := 0
	for _, w := range windows[:5] {
		resets += w.resets
		if draw(w, 20) != len(letters) {
			t.Error("a window that gave memory back misses text")
		}
	}
	if resets == 0 {
		t.Error("no window was asked to draw again")
	}
	// A window that really needs its memory keeps it.
	for _, w := range windows {
		draw(w, 600)
	}
	for range 3 {
		for _, w := range windows {
			w.resets = 0
			draw(w, 600)
		}
	}
	for i, w := range windows {
		if w.resets != 0 {
			t.Errorf("window %d is reset again and again", i)
		}
	}
	for _, w := range windows {
		w.Close()
	}
	if n := strings.Count(logged.String(), "\n"); n == 0 || n > len(windows) {
		t.Errorf("%d warnings for %d windows", n, len(windows))
	}
	if s.AtlasBytes() != 0 {
		t.Errorf("%d bytes after closing", s.AtlasBytes())
	}
}
