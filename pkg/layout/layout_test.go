package layout

import (
	"math"
	"testing"
	"time"
)

var nan, inf = float32(math.NaN()), float32(math.Inf(1))

func styled(f func(s *Style)) *Style {
	s := DefaultStyle()
	f(&s)
	return &s
}

func finite(t *testing.T, tree *Tree) {
	t.Helper()
	for i := range tree.nodes {
		b := tree.Bounds(LayoutID(i))
		for _, v := range []float32{b.X, b.Y, b.W, b.H} {
			if v != v || math.IsInf(float64(v), 0) {
				t.Fatalf("node %d has bounds %v", i, b)
			}
		}
		if b.W < 0 || b.H < 0 {
			t.Fatalf("node %d has bounds %v", i, b)
		}
	}
}

func TestOddSizes(t *testing.T) {
	start := time.Now()
	odd := []Length{Px(0), Px(-20), Px(nan), Px(inf), Px(-inf), Px(1e9), Rel(0.5), Rel(nan), Rel(1e9), Auto()}
	var tree Tree
	for _, available := range []Size{{100, 100}, {0, 0}, {nan, nan}, {inf, inf}} {
		for _, display := range []Display{Block, Flex, Grid, None} {
			for _, v := range odd {
				tree.Reset()
				child := styled(func(s *Style) {
					s.Size, s.Min, s.Margin, s.Padding = [2]Length{v, v}, [2]Length{v, v}, Edges{v, v, v, v}, Edges{v, v, v, v}
					s.Grow, s.Shrink = real(v), imag(v)
				})
				max := styled(func(s *Style) { s.Max, s.Basis, s.Inset = [2]Length{v, v}, v, Edges{v, v, v, v} })
				abs := styled(func(s *Style) { s.Position, s.Inset, s.Size[0] = Absolute, Edges{v, v, v, v}, v })
				root := styled(func(s *Style) {
					s.Display, s.Gap, s.Wrap = display, [2]Length{v, v}, true
					s.Tracks = [2][]TrackSize{AppendTracks(nil, v, Fr(real(v)), Px(10)), AppendTracks(nil, Fr(1), v)}
				})
				kids := []LayoutID{tree.Node(child, nil), tree.Leaf(max, fixed{10, 10}), tree.Node(abs, nil)}
				tree.Compute(tree.Node(root, kids), available)
				finite(t, &tree)
			}
		}
	}

	tree.Reset()
	tree.Compute(tree.Node(styled(func(*Style) {}), nil), Size{})
	finite(t, &tree)

	tree.Reset()
	id := tree.Leaf(styled(func(*Style) {}), &wrapping{width: 500})
	for i := range 500 {
		id = tree.Node(styled(func(s *Style) {
			s.Display, s.Direction, s.Grow = Flex, Direction(i%2), 1
			s.Padding = Edges{Px(1), Px(1), Px(1), Px(1)}
		}), []LayoutID{id})
	}
	tree.Compute(id, Size{2000, 2000})
	finite(t, &tree)
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
}

// wrapping behaves like text of the given width that can break every 10 points,
// with lines 20 points high.
type wrapping struct {
	width float32
	calls [][2]Size
}

func (m *wrapping) Measure(known, available Size) Size {
	m.calls = append(m.calls, [2]Size{known, available})
	w := known.W
	if w != w {
		w = max(min(m.width, available.W), 10)
	}
	return Size{w, 20 * float32(math.Ceil(float64(m.width/max(w, 10))))}
}

func TestMeasure(t *testing.T) {
	for name, c := range map[string]struct {
		style *Style
		want  Rect
	}{
		"stretched": {styled(func(*Style) {}), Rect{0, 0, 100, 60}},
		"fixed":     {styled(func(s *Style) { s.Size[0] = Px(50) }), Rect{0, 0, 50, 100}},
		"padded":    {styled(func(s *Style) { s.Padding = Edges{Px(1), Px(25), Px(2), Px(25)} }), Rect{0, 0, 100, 103}},
		"limited":   {styled(func(s *Style) { s.Max[0] = Px(25) }), Rect{0, 0, 25, 200}},
	} {
		var tree Tree
		m := &wrapping{width: 250}
		id := tree.Leaf(c.style, m)
		tree.Compute(tree.Node(styled(func(s *Style) { s.Size[0] = Px(100) }), []LayoutID{id}), Size{100, 100})
		if got := tree.Bounds(id); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
		for _, call := range m.calls {
			if known, available := call[0], call[1]; known.H == known.H || known.W == known.W && known.W != available.W {
				t.Errorf("%s: measured with known %v, available %v", name, known, available)
			}
		}
	}

	// In a row, text shrinks to what is left and then wraps.
	var tree Tree
	m := &wrapping{width: 250}
	id := tree.Leaf(styled(func(*Style) {}), m)
	fixedItem := tree.Node(styled(func(s *Style) { s.Size, s.Shrink = [2]Length{Px(50), Px(10)}, 0 }), nil)
	row := tree.Node(styled(func(s *Style) { s.Display, s.Size[0], s.Items = Flex, Px(150), AlignStart }), []LayoutID{fixedItem, id})
	tree.Compute(row, Size{150, 500})
	if got, want := tree.Bounds(id), (Rect{50, 0, 100, 60}); got != want {
		t.Errorf("in a row: %v, want %v", got, want)
	}
	if got := tree.Bounds(row).H; got != 60 {
		t.Errorf("the row is %v high, want 60", got)
	}
}

func TestRootSize(t *testing.T) {
	leaf := func(tree *Tree) []LayoutID { return []LayoutID{tree.Leaf(styled(func(*Style) {}), fixed{30, 10})} }
	for _, c := range []struct {
		display   Display
		available Size
		want      Rect
	}{{Block, Size{200, 100}, Rect{0, 0, 200, 10}}, {Flex, Size{200, 100}, Rect{0, 0, 30, 10}}, {Block, Size{inf, inf}, Rect{0, 0, 30, 10}}, {Block, Size{nan, nan}, Rect{0, 0, 30, 10}}} {
		var tree Tree
		root := tree.Node(styled(func(s *Style) { s.Display = c.display }), leaf(&tree))
		tree.Compute(root, c.available)
		if got := tree.Bounds(root); got != c.want {
			t.Errorf("display %v in %v: %v, want %v", c.display, c.available, got, c.want)
		}
	}
}

func TestContentSize(t *testing.T) {
	var tree Tree
	a := tree.Leaf(styled(func(s *Style) { s.Size[0], s.Margin[2] = Px(400), Px(7) }), fixed{10, 300})
	b := tree.Leaf(styled(func(s *Style) { s.Position, s.Inset[3], s.Inset[0] = Absolute, Px(450), Px(0) }), fixed{10, 10})
	root := tree.Node(styled(func(s *Style) {
		s.Size, s.Clips = [2]Length{Px(100), Px(100)}, [2]bool{true, true}
		s.Padding, s.Border = Edges{Px(5), Px(5), Px(5), Px(5)}, [4]float32{1, 1, 1, 1}
	}), []LayoutID{a, b})
	tree.Compute(root, Size{100, 100})
	// Everything inside the border: padding, the children, and their margins.
	if got, want := tree.ContentSize(root), (Size{460, 317}); got != want {
		t.Errorf("content size = %v, want %v", got, want)
	}
}

// buildCards makes 1,000 nodes: rows of cards with a wrapping label and a bar.
func buildCards(tree *Tree, m *wrapping, ids, cards, rows []LayoutID) LayoutID {
	row := styled(func(s *Style) { s.Display, s.Gap = Flex, [2]Length{Px(4), Px(4)} })
	card := styled(func(s *Style) {
		s.Display, s.Direction, s.Grow, s.Basis = Flex, Column, 1, Px(0)
		s.Padding = Edges{Px(4), Px(4), Px(4), Px(4)}
	})
	label, bar := styled(func(*Style) {}), styled(func(s *Style) { s.Size = [2]Length{Rel(0.5), Px(2)} })
	for range 33 {
		cards = cards[:0]
		for range 10 {
			ids = append(ids[:0], tree.Leaf(label, m), tree.Node(bar, nil))
			cards = append(cards, tree.Node(card, ids))
		}
		rows = append(rows, tree.Node(row, cards))
	}
	return tree.Node(styled(func(s *Style) { s.Display, s.Direction = Flex, Column }), rows)
}

type quiet struct{}

func (quiet) Measure(known, _ Size) Size {
	if known.W != known.W {
		known.W = 60
	}
	return Size{known.W, 20}
}

func TestRepeatLayoutAllocations(t *testing.T) {
	var tree Tree
	label, box := DefaultStyle(), DefaultStyle()
	row := *styled(func(s *Style) { s.Display, s.Wrap = Flex, true })
	kids := make([]LayoutID, 0, 1000)
	run := func() {
		tree.Reset()
		kids = kids[:0]
		for range 333 {
			id := [1]LayoutID{tree.Leaf(&label, quiet{})}
			id[0] = tree.Node(&box, id[:])
			kids = append(kids, tree.Node(&box, id[:]))
		}
		tree.Compute(tree.Node(&row, kids), Size{1000, 1000})
	}
	run()
	if n := testing.AllocsPerRun(20, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestGridAgain(t *testing.T) {
	var tree Tree
	grid := styled(func(s *Style) {
		s.Display, s.Tracks[0] = Grid, AppendTracks(nil, Px(50), Fr(1), MinContent(), Auto())
	})
	cell, wide := styled(func(*Style) {}), styled(func(s *Style) { s.Span[0] = 2 })
	kids := make([]LayoutID, 0, 100)
	run := func() {
		tree.Reset()
		kids = kids[:0]
		for i := range 100 {
			inner := [2]LayoutID{tree.Leaf(cell, quiet{}), tree.Leaf(wide, quiet{})}
			id := [1]LayoutID{tree.Node(grid, inner[:])}
			if i%3 == 0 {
				kids = append(kids, tree.Node(wide, id[:]))
			} else {
				kids = append(kids, tree.Node(cell, id[:]))
			}
		}
		tree.Compute(tree.Node(grid, kids), Size{1000, 1000})
	}
	run()
	if n := testing.AllocsPerRun(20, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// Many items that cover several rows leave holes for the next ones.
func TestCrowdedGrid(t *testing.T) {
	var tree Tree
	grid := styled(func(s *Style) { s.Display, s.Tracks[0] = Grid, AppendTracks(nil, Repeat(12, Fr(1))) })
	var kids []LayoutID
	for i := range 2000 {
		kids = append(kids, tree.Leaf(styled(func(s *Style) { s.Span = [2]int16{int16(i%5 + 1), int16(i%7 + 1)} }), fixed{10, 10}))
	}
	start := time.Now()
	tree.Compute(tree.Node(grid, kids), Size{1000, 1000})
	if d := time.Since(start); d > time.Second && !testing.Short() {
		t.Errorf("took %v", d)
	}
	for i, a := range kids {
		for _, b := range kids[:i] {
			p, q := tree.Bounds(a), tree.Bounds(b)
			if p.X < q.X+q.W-0.01 && q.X < p.X+p.W-0.01 && p.Y < q.Y+q.H-0.01 && q.Y < p.Y+p.H-0.01 {
				t.Fatalf("items at %v and %v overlap", p, q)
			}
		}
	}
}

func BenchmarkLayout1000(b *testing.B) {
	var tree Tree
	b.ReportAllocs()
	ids, cards, rows := make([]LayoutID, 0, 4), make([]LayoutID, 0, 16), make([]LayoutID, 0, 64)
	m := &wrapping{width: 60}
	for b.Loop() {
		tree.Reset()
		m.calls = m.calls[:0]
		tree.Compute(buildCards(&tree, m, ids, cards, rows), Size{1000, 2000})
	}
}

func TestPictureWithOddProportions(t *testing.T) {
	for _, natural := range []Size{{1e-30, 1e30}, {1e30, 1e-30}} {
		for _, width := range []Length{Auto(), Px(0), Px(1e9), Rel(1)} {
			var tree Tree
			picture := tree.Leaf(styled(func(s *Style) { s.Natural, s.Size[0] = natural, width }), nil)
			after := tree.Leaf(styled(func(s *Style) { s.Size = [2]Length{Px(5), Px(5)} }), nil)
			tree.Compute(tree.Node(styled(func(s *Style) { s.Display, s.Direction = Flex, Column }), []LayoutID{picture, after}), Size{200, 200})
			finite(t, &tree)
		}
	}
}
