package scene

import (
	"cmp"
	"iter"
	"math"
	"slices"
)

// Kind identifies a primitive type. Primitives that share an order never
// overlap and are drawn in Kind order.
type Kind uint8

const (
	KindShadow Kind = iota
	KindQuad
	KindPath
	KindUnderline
	KindMonochromeSprite
	KindPolychromeSprite
	KindNativeView
	kindCount
)

// Batch is a run of primitives of one kind that a single draw call can cover.
type Batch struct {
	Kind       Kind
	Texture    uint32 // for KindPolychromeSprite
	Start, End int    // range in the slice for Kind, after Batches has sorted it
}

const (
	gridSide = 64 // cells per side; the grid repeats beyond its last cell
	cellSize = 64 // pixels
	maxCell  = 1 << 20
)

// overlapGrid finds the highest order beneath a new primitive.
type overlapGrid struct {
	heads   []int32 // index+1 of each cell's newest entry, 0 when empty
	entries []gridEntry
}

type gridEntry struct {
	bounds Bounds
	order  uint32
	next   int32
}

func (g *overlapGrid) reset() {
	clear(g.heads)
	g.entries = g.entries[:0]
}

// cells returns the first and last cell that a span of positions touches.
func cells(from, length float32) (first, last int) {
	cell := func(v float32) int { return int(math.Floor(float64(min(max(v/cellSize, -maxCell), maxCell)))) }
	first, last = cell(from), cell(from+length)
	return first, min(last, first+gridSide-1)
}

func (g *overlapGrid) head(x, y int) *int32 {
	return &g.heads[(y&(gridSide-1))*gridSide+x&(gridSide-1)]
}

// place returns the order for a primitive covering b and records it.
func (g *overlapGrid) place(b Bounds) uint32 {
	if g.heads == nil {
		g.heads = make([]int32, gridSide*gridSide)
	}
	x0, x1 := cells(b.X, b.W)
	y0, y1 := cells(b.Y, b.H)
	order := uint32(0)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for i := *g.head(x, y); i != 0; {
				e := &g.entries[i-1]
				if e.order >= order && b.X < e.bounds.X+e.bounds.W && e.bounds.X < b.X+b.W &&
					b.Y < e.bounds.Y+e.bounds.H && e.bounds.Y < b.Y+b.H {
					order = e.order + 1
				}
				i = e.next
			}
		}
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			head := g.head(x, y)
			g.entries = append(g.entries, gridEntry{b, order, *head})
			*head = int32(len(g.entries))
		}
	}
	return order
}

// order assigns a paint order, or reports false if nothing would be visible.
func (s *Scene) order(b Bounds, mask [4]float32) (uint32, bool) {
	b = b.Intersect(fromArray(mask))
	if b == (Bounds{}) {
		return 0, false
	}
	return s.grid.place(b), true
}

// fitRadii limits corner radii to what fits in bounds.
func fitRadii(radii *[4]float32, bounds [4]float32) {
	limit := min(bounds[2], bounds[3]) / 2
	for i, r := range radii {
		radii[i] = max(min(r, limit), 0)
	}
}

// AddShadow adds a shadow above everything it overlaps.
func (s *Scene) AddShadow(p Shadow) {
	extent := fromArray(p.Bounds).grow(3 * p.BlurRadius)
	if p.Inset != 0 {
		extent = fromArray(p.ShapeBounds)
	}
	if o, ok := s.order(extent, p.ContentMask); ok {
		p.Order = o
		fitRadii(&p.CornerRadii, p.Bounds)
		fitRadii(&p.ShapeCornerRadii, p.ShapeBounds)
		s.Shadows = append(s.Shadows, p)
	}
}

// AddQuad adds a quad above everything it overlaps.
func (s *Scene) AddQuad(p Quad) {
	if o, ok := s.order(fromArray(p.Bounds), p.ContentMask); ok {
		p.Order = o
		fitRadii(&p.CornerRadii, p.Bounds)
		s.Quads = append(s.Quads, p)
	}
}

// AddPath adds a path tile above everything it overlaps.
func (s *Scene) AddPath(p Path) {
	if o, ok := s.order(fromArray(p.Bounds), p.ContentMask); ok {
		p.Order = o
		s.Paths = append(s.Paths, p)
	}
}

// AddUnderline adds an underline above everything it overlaps.
func (s *Scene) AddUnderline(p Underline) {
	if o, ok := s.order(fromArray(p.Bounds), p.ContentMask); ok {
		p.Order = o
		s.Underlines = append(s.Underlines, p)
	}
}

// AddMonochromeSprite adds a sprite above everything it overlaps. A zero
// Transform means the identity.
func (s *Scene) AddMonochromeSprite(p MonochromeSprite) {
	b := fromArray(p.Bounds)
	if p.Transform == ([4]float32{}) {
		p.Transform = [4]float32{1, 0, 0, 1}
	}
	if p.Transform != ([4]float32{1, 0, 0, 1}) {
		m := p.Transform
		w := abs(m[0])*b.W + abs(m[2])*b.H
		h := abs(m[1])*b.W + abs(m[3])*b.H
		b = Bounds{b.X + (b.W-w)/2, b.Y + (b.H-h)/2, w, h}
	}
	b.X += p.Translation[0]
	b.Y += p.Translation[1]
	s.AddMovingSprite(p, b)
}

// AddMovingSprite adds a sprite above everything in the area that it moves in. It
// reports whether the area can be seen.
func (s *Scene) AddMovingSprite(p MonochromeSprite, area Bounds) bool {
	o, ok := s.order(area, p.ContentMask)
	if ok {
		p.Order = o
		s.MonochromeSprites = append(s.MonochromeSprites, p)
	}
	return ok
}

// AddMonochromeSprites adds sprites that form one object, such as a line of text,
// above everything that the object overlaps. The sprites share a ContentMask and
// have no transform.
func (s *Scene) AddMonochromeSprites(ps []MonochromeSprite) {
	var all Bounds
	first := len(s.MonochromeSprites)
	for i := range ps {
		b := fromArray(ps[i].Bounds).Intersect(fromArray(ps[i].ContentMask))
		if b == (Bounds{}) {
			continue
		}
		if len(s.MonochromeSprites) == first {
			all = b
		} else {
			x, y := min(all.X, b.X), min(all.Y, b.Y)
			all = Bounds{x, y, max(all.X+all.W, b.X+b.W) - x, max(all.Y+all.H, b.Y+b.H) - y}
		}
		s.MonochromeSprites = append(s.MonochromeSprites, ps[i])
	}
	added := s.MonochromeSprites[first:]
	if len(added) == 0 {
		return
	}
	order := s.grid.place(all)
	for i := range added {
		added[i].Order, added[i].Transform = order, [4]float32{1, 0, 0, 1}
	}
}

// AddPolychromeSprite adds a sprite above everything it overlaps.
func (s *Scene) AddPolychromeSprite(p PolychromeSprite) {
	if o, ok := s.order(fromArray(p.Bounds), p.ContentMask); ok {
		p.Order = o
		s.PolychromeSprites = append(s.PolychromeSprites, p)
	}
}

// AddNativeView erases everything beneath the view's visible bounds.
func (s *Scene) AddNativeView(p NativeView) {
	if o, ok := s.order(fromArray(p.Bounds), p.ContentMask); ok {
		p.Order = o
		s.NativeViews = append(s.NativeViews, p)
	}
}

func abs(v float32) float32 { return float32(math.Abs(float64(v))) }

func sortByOrder[T any](p []T, order func(T) uint32) {
	for i := 1; i < len(p); i++ {
		if order(p[i]) < order(p[i-1]) {
			slices.SortStableFunc(p, func(a, b T) int { return cmp.Compare(order(a), order(b)) })
			return
		}
	}
}

func (s *Scene) sort() {
	sortByOrder(s.Shadows, func(p Shadow) uint32 { return p.Order })
	sortByOrder(s.Quads, func(p Quad) uint32 { return p.Order })
	sortByOrder(s.Paths, func(p Path) uint32 { return p.Order })
	sortByOrder(s.Underlines, func(p Underline) uint32 { return p.Order })
	sortByOrder(s.MonochromeSprites, func(p MonochromeSprite) uint32 { return p.Order })
	sortByOrder(s.PolychromeSprites, func(p PolychromeSprite) uint32 { return p.Order })
	sortByOrder(s.NativeViews, func(p NativeView) uint32 { return p.Order })
}

const noKey = math.MaxUint64

// key orders primitive i of kind k against other kinds, or returns noKey past the end.
func (s *Scene) key(k Kind, i int) uint64 {
	var o uint32
	switch {
	case k == KindShadow && i < len(s.Shadows):
		o = s.Shadows[i].Order
	case k == KindQuad && i < len(s.Quads):
		o = s.Quads[i].Order
	case k == KindPath && i < len(s.Paths):
		o = s.Paths[i].Order
	case k == KindUnderline && i < len(s.Underlines):
		o = s.Underlines[i].Order
	case k == KindMonochromeSprite && i < len(s.MonochromeSprites):
		o = s.MonochromeSprites[i].Order
	case k == KindPolychromeSprite && i < len(s.PolychromeSprites):
		o = s.PolychromeSprites[i].Order
	case k == KindNativeView && i < len(s.NativeViews):
		o = s.NativeViews[i].Order
	default:
		return noKey
	}
	return uint64(o)<<8 | uint64(k)
}

// Batches sorts the scene's primitives and yields them in paint order.
func (s *Scene) Batches() iter.Seq[Batch] {
	return func(yield func(Batch) bool) {
		s.sort()
		var next [kindCount]int
		for {
			first, limit := uint64(noKey), uint64(noKey)
			for k := range kindCount {
				if key := s.key(k, next[k]); key < first {
					first, limit = key, first
				} else if key < limit {
					limit = key
				}
			}
			if first == noKey {
				return
			}
			b := Batch{Kind: Kind(first & 0xff)}
			b.Start = next[b.Kind]
			b.End = b.Start + 1
			if b.Kind == KindPolychromeSprite {
				b.Texture = s.PolychromeSprites[b.Start].Texture
			}
			for s.key(b.Kind, b.End) < limit &&
				(b.Kind != KindPolychromeSprite || s.PolychromeSprites[b.End].Texture == b.Texture) {
				b.End++
			}
			next[b.Kind] = b.End
			if !yield(b) {
				return
			}
		}
	}
}
