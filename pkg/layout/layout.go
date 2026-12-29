// Package layout computes the positions of boxes with the rules of CSS for
// blocks, flexbox, and grids. All boxes use border-box sizing.
package layout

// LayoutID identifies a node until the tree is reset.
type LayoutID uint32

// Size is a width and height in points.
type Size struct{ W, H float32 }

// Rect is a position and size in points.
type Rect struct{ X, Y, W, H float32 }

// Edges holds lengths for the top, right, bottom, and left.
type Edges [4]Length

// Display selects how a node arranges its children.
type Display uint8

const (
	Block Display = iota // from top to bottom; margins add up
	Flex
	Grid
	None // takes no space
)

// Position selects whether a node takes part in its parent's layout.
type Position uint8

const (
	Relative Position = iota
	Absolute
)

// Direction is the main axis of a flex container.
type Direction uint8

const (
	Row Direction = iota
	Column
	RowReverse
	ColumnReverse
)

// Align places items along an axis.
type Align uint8

const (
	AlignNone Align = iota // the CSS default
	AlignStart
	AlignEnd
	AlignCenter
	AlignStretch
	AlignBetween
	AlignAround
	AlignEvenly
)

// Style holds a node's layout properties. Two-element fields are horizontal,
// then vertical.
type Style struct {
	Display              Display
	Position             Position
	Direction            Direction
	Wrap                 bool
	Justify              Align
	Items, Self, Content Align
	Clips                [2]bool // overflow is clipped, so the automatic minimum size is 0
	Grow, Shrink         float32
	Basis                Length
	Size, Min, Max       [2]Length
	Margin               Edges
	Padding              Edges
	Inset                Edges // the distance from the parent's edges
	Border               [4]float32
	Gap                  [2]Length // between columns, between rows

	// Tracks holds the columns and the rows of a grid. Items that find no place in
	// them add automatic ones.
	Tracks [2][]TrackSize
	// Start is the column and row in which an item of a grid starts, from 1, or from
	// the end if negative. An item without one takes the next free place. Span is how
	// many it covers: at least 1, or WholeSpan.
	Start, Span [2]int16

	// Natural is the size of a picture, or zero. A width or height that is not set
	// follows from its proportions, and both from the size itself. The node is not
	// stretched, except between opposite insets.
	Natural Size

	noInsets, noMargins, noLimits bool // set by Tree
}

// DefaultStyle returns a block with automatic sizes.
func DefaultStyle() Style {
	a := Auto()
	return Style{Shrink: 1, Basis: a, Size: [2]Length{a, a}, Min: [2]Length{a, a}, Max: [2]Length{a, a}, Inset: Edges{a, a, a, a}}
}

// Measurer computes the size of a leaf's content. An unknown dimension of known
// is NaN. An available dimension is infinite for the preferred size, and 0 for
// the smallest.
type Measurer interface {
	Measure(known, available Size) Size
}

// Shortener is a Measurer whose content can get shorter than its smallest size
// where the space ends, like text with an ellipsis.
type Shortener interface {
	Measurer
	Shortest() float32 // in width
}

// contentWidth selects a width of a node's content.
type contentWidth uint8

const (
	smallest  contentWidth = iota // where nothing overflows
	preferred                     // without wrapping
	shortest                      // smallest, or less for a Shortener
)

// Tree holds nodes in arrays that it reuses after Reset.
type Tree struct {
	nodes    []node
	children []LayoutID
	items    []item // stack of the flex containers being computed
	lines    []line
	cells    []cell // likewise, of the grids
	tracks   []track
	filled   []int32 // the rows filled in each column of the grid being placed
	named    []int32 // the items of that grid whose row is given, by their first row
}

type node struct {
	style       Style
	asked       Length // the width of a picture, whose style gets the one that follows
	first, last int32  // range in Tree.children
	measurer    Measurer

	rect    Rect // relative to the parent
	bounds  Rect // relative to the root
	content Size

	natural  [3]float32 // by contentWidth
	known    [3]bool    // which of natural are set
	measured [4]measurement
	next     uint8
	placed   placement // the arrangement in effect
}

// placement holds the arguments of an arrangement.
type placement struct {
	w, h, parent  float32
	definite, set bool
}

// measurement remembers the height of a node's content at a size.
type measurement struct {
	w, h, parent, result float32
	set                  bool
}

// Reset removes all nodes.
func (t *Tree) Reset() {
	clear(t.nodes) // releases measurers
	t.nodes, t.children = t.nodes[:0], t.children[:0]
}

// Node adds a node with children that were added before. It copies both.
func (t *Tree) Node(s *Style, children []LayoutID) LayoutID {
	first := len(t.children)
	t.children = append(t.children, children...)
	return t.add(node{style: *s, first: int32(first), last: int32(len(t.children))})
}

// Leaf adds a node whose size comes from m.
func (t *Tree) Leaf(s *Style, m Measurer) LayoutID {
	return t.add(node{style: *s, measurer: m})
}

func (t *Tree) add(n node) LayoutID {
	n.asked = n.style.Size[0]
	n.style.Grow = weight(n.style.Grow)
	n.style.Shrink = weight(n.style.Shrink)
	s := &n.style
	s.noInsets = s.Padding == Edges{} && s.Border == [4]float32{}
	s.noMargins = s.Margin == Edges{}
	s.noLimits = !isKnown(real(s.Min[0])) && !isKnown(real(s.Min[1])) && !isKnown(real(s.Max[0])) && !isKnown(real(s.Max[1]))
	t.nodes = append(t.nodes, n)
	return LayoutID(len(t.nodes) - 1)
}

func weight(v float32) float32 {
	if v > 0 {
		return min(v, 1e6)
	}
	return 0
}

// Compute lays out root and everything below it. A block without a width fills
// the available width; other roots are as wide as their content allows.
func (t *Tree) Compute(root LayoutID, available Size) {
	n := &t.nodes[root]
	size := [2]float32{available.W, available.H}
	for i, v := range size {
		if v-v != 0 { // NaN or infinite
			size[i] = unknown
		}
	}
	if n.style.Display == None {
		t.hide(root)
		return
	}
	t.fitPicture(root, size)
	w := t.width(root, size[0], or(size[0], unlimited), n.style.Display == Block && isKnown(size[0]))
	h := t.height(root, w, size, true)
	n.rect = Rect{0, 0, w, h}
	t.toRoot(root, 0, 0)
}

// Bounds returns a node's box relative to the root.
func (t *Tree) Bounds(id LayoutID) Rect { return t.nodes[id].bounds }

// ContentSize returns the size of everything inside a node's border, including
// children that overflow it.
func (t *Tree) ContentSize(id LayoutID) Size { return t.nodes[id].content }

// Insets returns the borders and padding of a node, from the top clockwise.
func (t *Tree) Insets(id LayoutID) [4]float32 {
	n := &t.nodes[id]
	return n.style.insets(n.placed.parent)
}

func (t *Tree) toRoot(id LayoutID, x, y float32) {
	n := &t.nodes[id]
	n.bounds = Rect{n.rect.X + x, n.rect.Y + y, n.rect.W, n.rect.H}
	for _, c := range t.kids(id) {
		t.toRoot(c, n.bounds.X, n.bounds.Y)
	}
}

func (t *Tree) kids(id LayoutID) []LayoutID {
	n := &t.nodes[id]
	return t.children[n.first:n.last]
}

func (t *Tree) hide(id LayoutID) {
	n := &t.nodes[id]
	n.rect, n.bounds, n.content, n.placed = Rect{}, Rect{}, Size{}, placement{}
	for _, c := range t.kids(id) {
		t.hide(c)
	}
}

// insets returns the padding and border on each side. parent is the width of
// the parent's content.
func (s *Style) insets(parent float32) (e [4]float32) {
	if s.noInsets {
		return e
	}
	for i := range e {
		e[i] = max(or(s.Padding[i].resolve(parent), 0), 0) + min(max(or(s.Border[i], 0), 0), longest)
	}
	return e
}

func (s *Style) margins(parent float32) (e [4]float32) {
	if s.noMargins {
		return e
	}
	for i := range e {
		e[i] = or(s.Margin[i].resolve(parent), 0)
	}
	return e
}

func (s *Style) autoMargin(side int) bool { return !isKnown(real(s.Margin[side])) }

// limit applies the smallest and largest size on an axis. parent is the
// parent's content size on that axis, floor the node's padding and border.
func (s *Style) limit(v float32, axis int, parent, floor float32) float32 {
	if s.noLimits {
		return max(v, floor)
	}
	if m := s.Max[axis].resolve(parent); isKnown(m) {
		v = min(v, m)
	}
	if m := s.Min[axis].resolve(parent); isKnown(m) {
		v = max(v, m)
	}
	return max(v, floor)
}

// fixed returns the node's own size on an axis, or unknown.
func (s *Style) fixed(axis int, parent, floor float32) float32 {
	v := s.Size[axis].resolve(parent)
	if !isKnown(v) {
		return v
	}
	return s.limit(v, axis, parent, floor)
}

// width returns a node's outer width without margins. parent is the parent's
// content width or unknown; available is the space for the node, margins
// excluded. A node that fills takes all of it.
func (t *Tree) width(id LayoutID, parent, available float32, fills bool) float32 {
	s := &t.nodes[id].style
	e := s.insets(parent)
	floor := e[1] + e[3]
	if w := s.fixed(0, parent, floor); isKnown(w) {
		return w
	}
	available = max(available, 0)
	if fills {
		return s.limit(available, 0, parent, floor)
	}
	w := t.natural(id, preferred) + floor
	if w > available {
		w = max(t.natural(id, shortest)+floor, available)
	}
	return s.limit(w, 0, parent, floor)
}

// natural returns a width of a node's content.
func (t *Tree) natural(id LayoutID, which contentWidth) float32 {
	available := float32(0)
	if which == preferred {
		available = unlimited
	}
	n := &t.nodes[id]
	if n.known[which] {
		return n.natural[which]
	}
	s := &n.style
	w := float32(0)
	if short, ok := n.measurer.(Shortener); ok && which == shortest {
		w = clean(short.Shortest())
	} else if s.isPicture() {
		w = clean(s.Natural.W)
	} else if n.measurer == nil && s.Display == Grid {
		w = t.gridWidth(id, which)
	} else if n.measurer != nil {
		w = clean(n.measurer.Measure(Size{unknown, unknown}, Size{available, unlimited}).W)
	} else {
		adds := s.Display == Flex && (s.Direction == Row || s.Direction == RowReverse) && (which == preferred || !s.Wrap)
		gap, count := max(or(s.Gap[0].resolve(unknown), 0), 0), 0
		for _, c := range t.kids(id) {
			k := &t.nodes[c].style
			if k.Display == None || k.Position == Absolute {
				continue
			}
			v := t.contribution(c, which, adds)
			if adds {
				if count > 0 {
					w += gap
				}
				w += v
			} else {
				w = max(w, v)
			}
			count++
		}
	}
	w = min(max(w, 0), longest)
	n = &t.nodes[id]
	n.natural[which], n.known[which] = w, true
	return w
}

func (s *Style) isPicture() bool { return s.Natural.W > 0 && s.Natural.H > 0 }

// aspect returns the width of a picture for a height of 1.
func (s *Style) aspect() float32 { return min(max(s.Natural.W/s.Natural.H, 1e-6), 1e6) }

// pictureWidth returns the outer width that follows from an outer height.
func (s *Style) pictureWidth(h float32, insets [4]float32) float32 {
	return min(max(h-insets[0]-insets[2], 0)*s.aspect(), longest) + insets[1] + insets[3]
}

func isRelative(l Length) bool { return isKnown(real(l)) && imag(l) != 0 }

// fitPicture sets the width of a picture that has none of its own. parent is the
// parent's content size.
func (t *Tree) fitPicture(id LayoutID, parent [2]float32) {
	n := &t.nodes[id]
	s := &n.style
	if !s.isPicture() || isKnown(real(n.asked)) {
		return
	}
	e := s.insets(parent[0])
	x, y := e[1]+e[3], e[0]+e[2]
	w := s.limit(s.Natural.W+x, 0, parent[0], x)
	h := s.fixed(1, parent[1], y)
	if !isKnown(h) {
		follows := t.pictureHeight(id, w, parent[0])
		if h = s.limit(follows, 1, parent[1], y); h == follows {
			s.Size[0] = Px(w)
			return
		}
	}
	s.Size[0] = Px(s.pictureWidth(h, e))
}

// pictureHeight returns the outer height that follows from an outer width.
func (t *Tree) pictureHeight(id LayoutID, w, parent float32) float32 {
	s := &t.nodes[id].style
	e := s.insets(parent)
	return min(max(w-e[1]-e[3], 0)/s.aspect(), longest) + e[0] + e[2]
}

// contribution returns the width, with margins, that a child asks of a parent
// whose width depends on its children.
func (t *Tree) contribution(id LayoutID, which contentWidth, usesBasis bool) float32 {
	t.fitPicture(id, [2]float32{unknown, unknown})
	s := &t.nodes[id].style
	e, m := s.insets(unknown), s.margins(unknown)
	floor := e[1] + e[3]
	own := s.fixed(0, unknown, floor)
	w := own
	if s.isPicture() && which != preferred && (isRelative(t.nodes[id].asked) || isRelative(s.Max[0])) {
		w = floor // it can shrink with the parent
	} else if !isKnown(own) {
		w = t.natural(id, which) + floor
	}
	if basis := s.Basis.resolve(unknown); usesBasis && isKnown(basis) {
		if s.Grow == 0 {
			most := basis
			if !s.Clips[0] && !isKnown(real(s.Min[0])) { // the automatic minimum
				most = max(most, min(t.natural(id, smallest)+floor, or(own, unlimited)))
			}
			w = min(w, most)
		}
		if t.nodes[id].style.Shrink == 0 {
			w = max(w, basis)
		}
	}
	s = &t.nodes[id].style
	w = s.limit(w, 0, unknown, floor)
	return w + m[1] + m[3]
}

// height returns a node's outer height for its width. If place is set, it also
// arranges the node's children for that size.
func (t *Tree) height(id LayoutID, w float32, parent [2]float32, place bool) float32 {
	s := &t.nodes[id].style
	e := s.insets(parent[0])
	floor := e[0] + e[2]
	h := s.fixed(1, parent[1], floor)
	if isKnown(h) {
		if place {
			t.arrange(id, w, h, parent[0], true, true)
		}
		return h
	}
	if s.isPicture() {
		h = s.limit(t.pictureHeight(id, w, parent[0]), 1, parent[1], floor)
		if place {
			t.arrange(id, w, h, parent[0], true, true)
		}
		return h
	}
	natural := t.arrange(id, w, unknown, parent[0], false, false)
	h = s.limit(natural, 1, parent[1], floor)
	if place {
		t.arrange(id, w, h, parent[0], false, true)
	}
	return h
}

// arrange positions the children of a node with outer width w and outer height
// h, which may be unknown, and returns its height. Percentages of the children
// refer to h only if it is definite, which a height that follows from the content
// is not. Without place it only computes the height. parent is the width of the
// parent's content.
func (t *Tree) arrange(id LayoutID, w, h, parent float32, definite, place bool) float32 {
	n := &t.nodes[id]
	same := func(a, b float32) bool { return a == b || a != a && b != b }
	if place {
		if p := n.placed; p.set && p.w == w && same(p.h, h) && same(p.parent, parent) && p.definite == definite {
			return or(h, n.rect.H)
		}
		n.placed = placement{w, h, parent, definite, true}
	} else {
		if isKnown(h) {
			return h
		}
		for _, m := range n.measured {
			if m.set && m.w == w && same(m.h, h) && same(m.parent, parent) {
				return m.result
			}
		}
	}
	e := n.style.insets(parent)
	b := box{size: [2]float32{w, h}, insets: e, clips: n.style.Clips[0]}
	b.inner[0] = max(w-e[1]-e[3], 0)
	b.inner[1] = max(h-e[0]-e[2], 0)
	if !isKnown(h) {
		b.inner[1] = unknown
	}
	b.base = b.inner
	if !definite {
		b.base[1] = unknown
	}
	var content float32
	switch {
	case n.measurer != nil:
		if place || !isKnown(h) {
			m := n.measurer.Measure(Size{b.inner[0], unknown}, Size{b.inner[0], unlimited})
			content = clean(m.H)
		}
	case n.style.Display == Flex:
		content = t.flex(id, &b, place)
	case n.style.Display == Grid:
		content = t.grid(id, &b, place)
	default:
		content = t.block(id, &b, place)
	}
	result := min(content+e[0]+e[2], longest)
	if isKnown(h) {
		result = h
	}
	n = &t.nodes[id]
	n.measured[n.next] = measurement{w, h, parent, result, true}
	n.next = (n.next + 1) % uint8(len(n.measured))
	if place {
		n.rect.H = result // read back when the same arrangement is asked for again
		b.size[1] = result
		t.absolutes(id, &b)
		t.setContent(id, &b, content)
	}
	return result
}

// box is the size of the node being arranged.
type box struct {
	size   [2]float32 // outer
	inner  [2]float32 // content
	base   [2]float32 // the same, where percentages have it to refer to
	insets [4]float32
	clips  bool // on the left and right
}

func clean(v float32) float32 { return min(max(or(v, 0), 0), longest) }

// put stores a child's box, given its position in the parent's outer box.
func (t *Tree) put(id LayoutID, x, y, w, h float32) {
	bound := func(v float32) float32 { return min(max(v, -longest), longest) }
	t.nodes[id].rect = Rect{bound(x), bound(y), bound(w), bound(h)}
}

// shift returns how far relative insets move a child.
func (s *Style) shift(parent [2]float32) (x, y float32) {
	pick := func(start, end Length, size float32) float32 {
		if v := start.resolve(size); isKnown(v) {
			return v
		}
		return -or(end.resolve(size), 0)
	}
	return pick(s.Inset[3], s.Inset[1], parent[0]), pick(s.Inset[0], s.Inset[2], parent[1])
}

func (t *Tree) setContent(id LayoutID, b *box, height float32) {
	n := &t.nodes[id]
	left, top := or(n.style.Border[3], 0), or(n.style.Border[0], 0)
	padding := [2]float32{b.insets[1] - or(n.style.Border[1], 0), b.insets[2] - or(n.style.Border[2], 0)}
	size := Size{
		W: b.size[0] - left - or(n.style.Border[1], 0),
		H: b.size[1] - top - or(n.style.Border[2], 0),
	}
	if n.measurer != nil {
		size.H = max(size.H, b.insets[0]-top+height+padding[1])
	}
	for _, c := range t.kids(id) {
		k := &t.nodes[c]
		if k.style.Display == None {
			continue
		}
		right, bottom := k.rect.X+k.rect.W-left, k.rect.Y+k.rect.H-top
		if k.style.Position == Relative {
			m := k.style.margins(b.inner[0])
			right, bottom = right+m[1]+padding[0], bottom+m[2]+padding[1]
		}
		size.W, size.H = max(size.W, right), max(size.H, bottom)
	}
	n.content = Size{clean(size.W), clean(size.H)}
}
