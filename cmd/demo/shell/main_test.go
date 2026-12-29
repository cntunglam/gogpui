package main

import (
	"fmt"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func exists(x *gpuitest.Test[shell], id string) bool {
	_, err := x.Window().FindElement(ElementID{Name: id})
	return err == nil
}

func inside(in, out scene.Bounds) bool {
	const slack = 0.01
	return in.X >= out.X-slack && in.Y >= out.Y-slack &&
		in.X+in.W <= out.X+out.W+slack && in.Y+in.H <= out.Y+out.H+slack
}

// checkText fails if a glyph is cut off at the side or covers another glyph.
func checkText(t *testing.T, x *gpuitest.Test[shell]) {
	t.Helper()
	var shown [][4]float32
	width := x.Window().Size().W * x.Window().ScaleFactor()
	for _, s := range x.Scene().MonochromeSprites {
		b, m := s.Bounds, s.ContentMask
		if b[1] >= m[1]+m[3] || b[1]+b[3] <= m[1] {
			continue // scrolled out of view
		}
		if left, right := max(m[0], 0), min(m[0]+m[2], width); b[0] < left-1 || b[0]+b[2] > right+1 {
			t.Errorf("glyph %v is cut off by %v", b, m)
		}
		shown = append(shown, b)
	}
	if len(shown) == 0 {
		t.Error("no text")
	}
	for i, a := range shown {
		for _, b := range shown[:i] {
			w := min(a[0]+a[2], b[0]+b[2]) - max(a[0], b[0])
			h := min(a[1]+a[3], b[1]+b[3]) - max(a[1], b[1])
			if w > 0 && h > 0 && w*h > 0.3*min(a[2]*a[3], b[2]*b[3]) {
				t.Fatalf("glyphs %v and %v overlap", a, b)
			}
		}
	}
}

func TestShellSizes(t *testing.T) {
	for _, c := range []struct {
		width   float32
		columns int
		details bool
	}{{1200, 3, true}, {800, 2, true}, {799, 2, false}, {500, 1, false}} {
		t.Run(fmt.Sprint(c.width), func(t *testing.T) {
			x := gpuitest.New(t, scene.Size{W: c.width, H: 700}, newShell)
			window := scene.Bounds{W: c.width, H: 700}
			grid := x.Bounds("grid")
			columns := map[float32]bool{}
			var last scene.Bounds
			for i := range agents {
				b := x.Bounds("grid", fmt.Sprintf("card/%d", i))
				columns[b.X] = true
				if b.X < grid.X || b.X+b.W > grid.X+grid.W {
					t.Errorf("card %d at %v leaves the grid %v", i, b, grid)
				}
				if i > 0 && b.X < last.X+last.W && b.Y < last.Y+last.H {
					t.Errorf("card %d at %v covers the one before at %v", i, b, last)
				}
				last = b
			}
			if len(columns) != c.columns {
				t.Errorf("%d columns, want %d", len(columns), c.columns)
			}
			if exists(x, "details") != c.details {
				t.Errorf("details shown: %v, want %v", !c.details, c.details)
			}
			for _, id := range []string{"sidebar", "tabs", "grid", "status", "details"} {
				if id == "details" && !c.details {
					continue
				}
				if b := x.Bounds(id); !inside(b, window) || b.W < 1 || b.H < 1 {
					t.Errorf("%s at %v is not inside the window", id, b)
				}
			}
			checkText(t, x)
			x.Scroll(scene.Point{X: grid.X + 50, Y: grid.Y + 50}, scene.Point{Y: -1e6})
			if b := x.Bounds("grid", fmt.Sprintf("card/%d", len(agents)-1)); !inside(b, x.Bounds("grid")) {
				t.Errorf("the last card is at %v after scrolling to the end of %v", b, grid)
			}
			checkText(t, x)
		})
	}
}

func TestShellActions(t *testing.T) {
	x := gpuitest.New(t, size, newShell)
	x.Click("sidebar", "project/2")
	x.Click("tabs", "tab/1")
	x.Click("grid", "card/4")
	if s := x.Root(); s.project != 2 || s.tab != 1 || s.card != 4 {
		t.Errorf("project %d, tab %d, card %d", s.project, s.tab, s.card)
	}

	x.Click("menu")
	if !exists(x, "menu-list") {
		t.Fatal("the menu did not open")
	}
	checkMenu := x.Bounds("menu-list")
	if !inside(checkMenu, scene.Bounds{W: size.W, H: size.H}) {
		t.Errorf("the menu at %v leaves the window", checkMenu)
	}
	grid := x.Bounds("grid")
	x.Down(scene.Point{X: grid.X + 3, Y: grid.Y + 3})
	x.Up(scene.Point{X: grid.X + 3, Y: grid.Y + 3})
	if exists(x, "menu-list") {
		t.Error("a click outside left the menu open")
	}
	x.Click("menu")
	x.Click("menu-list", "sort")
	if exists(x, "menu-list") || !x.Root().byName {
		t.Errorf("after choosing: open %v, sorted by name %v", exists(x, "menu-list"), x.Root().byName)
	}

	if x.Key("cmd-b"); exists(x, "sidebar") {
		t.Error("cmd-b left the sidebar open")
	}
	if b := x.Bounds("tabs"); b.X != 0 {
		t.Errorf("the tabs start at %v without a sidebar", b.X)
	}
	if x.Key("cmd-b"); !exists(x, "sidebar") {
		t.Error("cmd-b did not bring the sidebar back")
	}

	before := len(x.Scene().MonochromeSprites)
	x.Hover("grid", "card/0")
	x.Advance(time.Second)
	if after := len(x.Scene().MonochromeSprites); after <= before {
		t.Error("no tooltip")
	}
}

func TestShellMenuNearTheEdge(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 500, H: 700}, newShell)
	x.Click("menu")
	menu := x.Bounds("menu-list")
	if right := menu.X + menu.W; right != 500-8 {
		t.Errorf("the menu ends at %v, want 8 points from the edge", right)
	}
	x.Root().card = 5
	entry, card := x.Bounds("menu-list", "sort"), x.Bounds("grid", "card/0")
	if y := entry.Y + entry.H/2; y < card.Y || y > card.Y+card.H {
		t.Fatalf("the entry at %v is not above the card at %v", entry, card)
	}
	x.Click("menu-list", "sort")
	if x.Root().card != 5 || exists(x, "menu-list") {
		t.Errorf("a click in the menu selected card %d", x.Root().card)
	}
}

func TestShellCardLooksHovered(t *testing.T) {
	x := gpuitest.New(t, size, newShell)
	count := func(c Color) (n int) {
		for _, q := range x.Scene().Quads {
			if q.Background.Color0 == c {
				n++
			}
		}
		return n
	}
	before := count(raised)
	if x.Hover("grid", "card/2"); count(raised) != before+1 {
		t.Error("the card under the mouse looks like the others")
	}
}
