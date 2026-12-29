package layout

// item is a flex item while its container is computed. Sizes are outer sizes
// without margins.
type item struct {
	id         LayoutID
	base, size float32 // on the main axis
	padding    float32 // and border, on the main axis
	low, high  float32 // main size limits; low is unknown until it is needed
	cross      float32
	margin     [4]float32
	align      Align
	fills      bool // the width of a column
	definite   bool // the main size does not come from the content
	frozen     bool
}

type line struct {
	first, last int // range in Tree.items
	cross       float32
}

// sides lists the start and end edges of each axis in an Edges value.
var sides = [2][2]int{{3, 1}, {0, 2}}

func (i *item) margins(axis int) float32 { return i.margin[sides[axis][0]] + i.margin[sides[axis][1]] }

// flex arranges a flex container and returns the height of its content. The
// steps follow CSS Flexible Box Layout, section 9.
func (t *Tree) flex(id LayoutID, b *box, place bool) float32 {
	s := t.nodes[id].style
	main := 0
	if s.Direction == Column || s.Direction == ColumnReverse {
		main = 1
	}
	cross := 1 - main
	gap := [2]float32{max(or(s.Gap[0].resolve(b.inner[0]), 0), 0), max(or(s.Gap[1].resolve(b.base[1]), 0), 0)}

	firstItem, firstLine := len(t.items), len(t.lines)
	defer func() { t.items, t.lines = t.items[:firstItem], t.lines[:firstLine] }()

	for _, c := range t.kids(id) {
		k := &t.nodes[c].style
		if k.Display == None {
			if place {
				t.hide(c)
			}
			continue
		}
		if k.Position == Absolute {
			continue
		}
		align := k.Self
		if align == AlignNone {
			align = s.Items
		}
		if align == AlignNone {
			align = AlignStretch
		}
		t.fitPicture(c, b.base)
		it := item{id: c, margin: k.margins(b.inner[0]), align: align, low: unknown, high: unlimited}
		it.fills = align == AlignStretch && !s.Wrap && !k.autoMargin(1) && !k.autoMargin(3)
		t.baseSize(&it, &s, b, main)
		t.items = append(t.items, it)
	}
	items := t.items[firstItem:]

	// Lines.
	limit := b.inner[main]
	if !isKnown(limit) || !s.Wrap {
		limit = unlimited
	}
	start, used := 0, float32(0)
	for i := range items {
		need := items[i].size + items[i].margins(main)
		if i > start && used+gap[main]+need > limit+0.001 {
			t.lines = append(t.lines, line{first: start, last: i})
			start, used = i, 0
		}
		if i > start {
			used += gap[main]
		}
		used += need
	}
	t.lines = append(t.lines, line{first: start, last: len(items)})
	lines := t.lines[firstLine:]

	// Main sizes. Computing children can move t.items and t.lines, so both are
	// sliced again after every call that does.
	inner := b.inner[main]
	if !isKnown(inner) {
		inner = 0
		for _, l := range lines {
			inner = max(inner, lineLength(items[l.first:l.last], main, gap[main]))
		}
	}
	for i := range len(lines) {
		l := t.lines[firstLine+i]
		if isKnown(b.inner[main]) {
			t.flexLine(firstItem+l.first, firstItem+l.last, &s, b, main, inner-gap[main]*float32(max(l.last-l.first-1, 0)))
		}
	}

	// Cross sizes.
	single := !s.Wrap
	total := float32(0)
	for i := range len(lines) {
		l := t.lines[firstLine+i]
		size := float32(0)
		for k := firstItem + l.first; k < firstItem+l.last; k++ {
			it := t.items[k]
			if c := &t.nodes[it.id]; main == 1 && c.style.isPicture() && !isKnown(real(c.asked)) {
				c.style.Size[0] = Px(c.style.pictureWidth(it.size, c.style.insets(b.inner[0])))
			}
			it.cross = t.crossSize(&it, b, main)
			t.items[k].cross = it.cross
			size = max(size, it.cross+it.margins(cross))
		}
		if single && isKnown(b.inner[cross]) {
			size = b.inner[cross]
		}
		t.lines[firstLine+i].cross = size
		total += size
	}
	lines = t.lines[firstLine:]
	total += gap[cross] * float32(len(lines)-1)
	innerCross := or(b.inner[cross], total)

	content := s.Content
	if content == AlignNone {
		content = AlignStretch
	}
	if free := innerCross - total; !single && content == AlignStretch && free > 0 {
		for i := range lines {
			lines[i].cross += free / float32(len(lines))
		}
		total = innerCross
	}
	if place {
		at, between := distribute(content, innerCross-total, len(lines), false)
		for i := range len(lines) {
			t.placeLine(t.lines[firstLine+i], firstItem, &s, b, main, inner, innerCross, at, gap[main])
			at += t.lines[firstLine+i].cross + gap[cross] + between
		}
	}
	if main == 1 {
		return inner
	}
	return innerCross
}

// baseSize sets an item's main size before growing and shrinking.
func (t *Tree) baseSize(it *item, s *Style, b *box, main int) {
	k := &t.nodes[it.id].style
	e := k.insets(b.inner[0])
	floor := e[sides[main][0]] + e[sides[main][1]]
	parent := b.base[main]
	if v := k.Max[main].resolve(parent); isKnown(v) {
		it.high = max(v, floor)
	}
	if v := k.Min[main].resolve(parent); isKnown(v) {
		it.low = max(v, floor)
	} else if k.Clips[main] || imag(k.Min[main]) != 0 {
		it.low = floor
	}
	it.padding = floor
	explicit := k.Basis.resolve(parent)
	it.base = explicit
	if !isKnown(it.base) && imag(k.Basis) == 0 { // a percentage of nothing means the content
		it.base = k.Size[main].resolve(parent)
		if main == 0 && k.isPicture() && !isKnown(real(t.nodes[it.id].asked)) {
			it.base = t.pictureContent(it, b, main)
		}
	}
	if it.definite = isKnown(it.base); !it.definite {
		it.base = t.contentMain(it, b, main, preferred)
	}
	it.base = max(it.base, floor)
	// Only an explicit basis can be below the automatic minimum here.
	if isKnown(explicit) {
		t.setLow(it, b, main)
	}
	it.size = max(min(it.base, it.high), or(it.low, 0))
}

// contentMain returns the main size that an item's content asks for.
func (t *Tree) contentMain(it *item, b *box, main int, which contentWidth) float32 {
	if main == 0 {
		return t.natural(it.id, which) + it.padding
	}
	if t.nodes[it.id].style.isPicture() {
		return t.pictureContent(it, b, main)
	}
	return t.arrange(it.id, t.itemWidth(it, b), unknown, b.inner[0], false, false)
}

// itemWidth returns the width of an item in a column.
func (t *Tree) itemWidth(it *item, b *box) float32 {
	return t.width(it.id, b.inner[0], b.inner[0]-it.margin[1]-it.margin[3], it.fills)
}

// setLow computes the automatic minimum size.
func (t *Tree) setLow(it *item, b *box, main int) {
	if isKnown(it.low) {
		return
	}
	k := &t.nodes[it.id].style
	which := smallest
	if b.clips && t.nodes[it.id].measurer != nil { // the leaf has no style to hide what overflows
		which = shortest
	}
	low := float32(0)
	if t.nodes[it.id].style.isPicture() {
		low = t.pictureContent(it, b, main)
	} else {
		low = t.contentMain(it, b, main, which)
	}
	k = &t.nodes[it.id].style
	if v := k.Size[main].resolve(b.base[main]); isKnown(v) {
		low = min(low, max(v, 0))
	}
	e := k.insets(b.inner[0])
	it.low = max(min(low, it.high), e[sides[main][0]]+e[sides[main][1]])
}

// pictureContent returns the main size of a picture before the limits of that side:
// its natural one, or what follows from the other side if that is set or limited.
func (t *Tree) pictureContent(it *item, b *box, main int) float32 {
	n := &t.nodes[it.id]
	s := &n.style
	e := s.insets(b.inner[0])
	w := s.Natural.W + e[1] + e[3]
	if main == 1 {
		if isKnown(n.asked.resolve(b.base[0])) {
			w = s.fixed(0, b.base[0], e[1]+e[3])
		} else {
			w = s.limit(w, 0, b.base[0], e[1]+e[3])
		}
		return t.pictureHeight(it.id, w, b.inner[0])
	}
	h := s.fixed(1, b.base[1], e[0]+e[2])
	if !isKnown(h) {
		follows := t.pictureHeight(it.id, w, b.inner[0])
		if h = s.limit(follows, 1, b.base[1], e[0]+e[2]); h == follows {
			return w
		}
	}
	return s.pictureWidth(h, e)
}

func lineLength(items []item, main int, gap float32) float32 {
	sum := gap * float32(max(len(items)-1, 0))
	for i := range items {
		sum += items[i].size + items[i].margins(main)
	}
	return max(sum, 0)
}

// flexLine grows or shrinks the items in a range of Tree.items to fill space.
func (t *Tree) flexLine(first, last int, s *Style, b *box, main int, space float32) {
	sum := float32(0)
	for i := first; i < last; i++ {
		sum += t.items[i].size + t.items[i].margins(main)
	}
	grows := sum < space
	factor := func(it *item) float32 {
		if grows {
			return t.nodes[it.id].style.Grow
		}
		return t.nodes[it.id].style.Shrink
	}
	for i := first; i < last; i++ {
		it := t.items[i]
		if !grows {
			t.setLow(&it, b, main)
		}
		it.frozen = factor(&it) == 0 || grows && it.base > it.size || !grows && it.base < it.size
		t.items[i] = it
	}
	items := t.items[first:last]
	free := func() (space_, factors, scaled float32, open int) {
		space_ = space
		for i := range items {
			it := &items[i]
			space_ -= it.margins(main)
			if it.frozen {
				space_ -= it.size
				continue
			}
			space_ -= it.base
			f := factor(it)
			factors += f
			scaled += f * (it.base - it.padding)
			open++
		}
		return
	}
	initial, _, _, _ := free()
	for range items {
		left, factors, scaled, open := free()
		if open == 0 {
			return
		}
		if factors < 1 {
			if part := initial * factors; abs(part) < abs(left) {
				left = part
			}
		}
		violation := float32(0)
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			it.size = it.base
			if grows && factors > 0 {
				it.size += left * factor(it) / factors
			} else if !grows && scaled > 0 {
				it.size += left * factor(it) * (it.base - it.padding) / scaled
			}
			violation += it.limited() - it.size
		}
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			v := it.limited()
			change := v - it.size
			it.size = v
			it.frozen = violation == 0 || violation > 0 && change > 0 || violation < 0 && change < 0
		}
	}
}

func (i *item) limited() float32 { return max(min(i.size, i.high), or(i.low, 0)) }

func abs(v float32) float32 { return max(v, -v) }

// crossSize returns an item's cross size before stretching.
func (t *Tree) crossSize(it *item, b *box, main int) float32 {
	if main == 1 {
		return t.width(it.id, b.inner[0], b.inner[0]-it.margin[1]-it.margin[3], false)
	}
	return t.height(it.id, it.size, b.base, false)
}

// placeLine positions the items of one line whose cross position is at.
func (t *Tree) placeLine(l line, firstItem int, s *Style, b *box, main int, inner, innerCross, at, gap float32) {
	cross := 1 - main
	items := t.items[firstItem+l.first : firstItem+l.last]
	free := inner - lineLength(items, main, gap)
	autos := 0
	for i := range items {
		k := &t.nodes[items[i].id].style
		for _, side := range sides[main] {
			if k.autoMargin(side) {
				autos++
			}
		}
	}
	share := float32(0)
	reversed := s.Direction == RowReverse || s.Direction == ColumnReverse
	pos, between := float32(0), float32(0)
	if autos > 0 && free > 0 {
		share = free / float32(autos)
	} else {
		pos, between = distribute(s.Justify, free, len(items), reversed)
	}
	for i := l.first; i < l.last; i++ {
		it := t.items[firstItem+i]
		k := &t.nodes[it.id].style
		lead, trail := sides[main][0], sides[main][1]
		if reversed {
			lead, trail = trail, lead
		}
		pos += it.margin[lead]
		if k.autoMargin(lead) {
			pos += share
		}
		x := pos
		if reversed {
			x = inner - pos - it.size
		}
		pos += it.size + it.margin[trail] + gap + between
		if k.autoMargin(trail) {
			pos += share
		}

		before, after := sides[cross][0], sides[cross][1]
		autoBefore, autoAfter := k.autoMargin(before), k.autoMargin(after)
		e := k.insets(b.inner[0])
		stretched := it.align == AlignStretch && !autoBefore && !autoAfter && !isKnown(real(k.Size[cross])) && !k.isPicture()
		if stretched {
			it.cross = k.limit(l.cross-it.margins(cross), cross, b.base[cross], e[before]+e[after])
		}
		room := l.cross - it.cross - it.margins(cross)
		y := at + it.margin[before]
		switch {
		case autoBefore || autoAfter:
			if room = max(room, 0); autoBefore && autoAfter {
				y += room / 2
			} else if autoBefore {
				y += room
			}
		case it.align == AlignEnd:
			y += room
		case it.align == AlignCenter:
			y += room / 2
		}

		size, position := [2]float32{}, [2]float32{}
		size[main], size[cross] = it.size, it.cross
		position[main], position[cross] = x, y
		definite := isKnown(k.Size[1].resolve(b.base[1]))
		if main == 0 {
			definite = definite || stretched || k.isPicture()
		} else {
			definite = it.definite || isKnown(b.base[1])
		}
		t.arrange(it.id, size[0], size[1], b.inner[0], definite, true)
		dx, dy := t.nodes[it.id].style.shift(b.base)
		t.put(it.id, b.insets[3]+position[0]+dx, b.insets[0]+position[1]+dy, size[0], size[1])
	}
}

// distribute returns the space before the first of n items and the extra space
// between two items. AlignAround and AlignEvenly keep the left or top edge of items
// that do not fit in view, which is the far end of a reversed container.
func distribute(a Align, free float32, n int, reversed bool) (before, between float32) {
	if n == 0 {
		return 0, 0
	}
	switch a {
	case AlignEnd:
		return free, 0
	case AlignCenter:
		return free / 2, 0
	}
	if free <= 0 {
		if reversed && (a == AlignAround || a == AlignEvenly) {
			return free, 0
		}
		return 0, 0
	}
	switch a {
	case AlignBetween:
		if n > 1 {
			return 0, free / float32(n-1)
		}
	case AlignAround:
		between = free / float32(n)
		return between / 2, between
	case AlignEvenly:
		between = free / float32(n+1)
		return between, between
	}
	return 0, 0
}

// staticFlex returns where an absolute child without insets on an axis goes: as
// if it were the container's only item.
func (t *Tree) staticFlex(id, child LayoutID, b *box, axis int, size, before, after float32) float32 {
	s := &t.nodes[id].style
	main := 0
	if s.Direction == Column || s.Direction == ColumnReverse {
		main = 1
	}
	inner := [2]float32{b.inner[0], max(b.size[1]-b.insets[0]-b.insets[2], 0)}
	free := inner[axis] - size - before - after
	align := s.Justify
	if axis != main {
		if align = t.nodes[child].style.Self; align == AlignNone {
			align = s.Items
		}
	}
	if align == AlignAround || align == AlignEvenly {
		align = AlignCenter
	}
	at, _ := distribute(align, free, 1, false)
	if axis == main && (s.Direction == RowReverse || s.Direction == ColumnReverse) {
		at = free - at
	}
	return b.insets[sides[axis][0]] + before + at
}
