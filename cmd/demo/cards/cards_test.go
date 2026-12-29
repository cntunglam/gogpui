package main

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func open(t testing.TB) *gpuitest.Test[cards] {
	return gpuitest.New(t, scene.Size{W: 1280, H: 800}, func(*gpui.Window, *gpui.Context[cards]) cards {
		return cards{clicked: -1}
	})
}

func TestCards(t *testing.T) {
	x := open(t)
	x.Root().frame = 22
	x.Step()
	var fills, bars []scene.Quad
	for _, q := range x.Scene().Quads {
		switch q.Background.Color0 {
		case cardColor:
			fills = append(fills, q)
		case barColor:
			bars = append(bars, q)
		}
	}
	var widths []float32 // of the bars that cover at least half a pixel
	for i := range count {
		if w := float32(36*value(23, i)) / 1000 * 2; w >= 0.5 {
			widths = append(widths, w)
		}
	}
	if len(fills) != count || len(bars) != len(widths) {
		t.Fatalf("%d cards and %d bars, want %d and %d", len(fills), len(bars), count, len(widths))
	}
	if b, want := x.Bounds("card/31"), (scene.Bounds{X: 42, Y: 39, W: 42, H: 39}); b != want {
		t.Errorf("card 31 is at %v, want %v", b, want)
	}
	for i, b := range bars { // whole pixels, so within half a pixel of the exact width
		if b.Bounds[2] < widths[i]-1 || b.Bounds[2] > widths[i]+1 {
			t.Errorf("bar %d is %v pixels wide, want %v", i, b.Bounds[2], widths[i])
		}
	}
	for _, i := range []int{0, 599} {
		glyphs, b := 0, fills[i].Bounds
		for _, p := range x.Scene().MonochromeSprites {
			if p.Bounds[0] >= b[0] && p.Bounds[0] < b[0]+b[2] && p.Bounds[1] >= b[1] && p.Bounds[1] < b[1]+b[3] {
				glyphs++
			}
		}
		if want := len(fmt.Sprintf("Item%d%d", i, value(23, i))); glyphs != want {
			t.Errorf("card %d shows %d glyphs, want %d", i, glyphs, want)
		}
	}
}

func TestHoverAndClick(t *testing.T) {
	x := open(t)
	x.Hover("card/31")
	hovered := 0
	for _, q := range x.Scene().Quads {
		if q.Background.Color0 == hoverColor {
			hovered++
		}
	}
	if hovered != 1 {
		t.Errorf("%d cards look hovered, want 1", hovered)
	}
	x.Click("card/599")
	if got := x.Root().clicked; got != 599 {
		t.Errorf("clicked %d, want 599", got)
	}
}

var sink string // keeps the compiler from removing string allocations

func TestAllocations(t *testing.T) {
	x := open(t)
	for range 1000 { // every value has been shaped and rasterized once
		x.Step()
	}
	frames := testing.AllocsPerRun(1000, x.Step)
	app := testing.AllocsPerRun(1000, func() {
		x.Root().frame++
		for i := range count {
			sink = title(i)
			sink = strconv.Itoa(value(x.Root().frame, i))
		}
	}) + count // and one click handler per card
	if n := frames - app; n >= 100 {
		t.Errorf("%v allocations per frame besides the app's %v", n, app)
	}
}

func BenchmarkCards(b *testing.B) {
	x := open(b)
	for range 1000 {
		x.Step()
	}
	b.ReportAllocs()
	for b.Loop() {
		x.Step()
	}
}
