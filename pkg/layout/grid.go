package layout

import "slices"

type trackKind uint8

const (
	trackFixed trackKind = iota // automatic if the length is
	trackShare
	trackSmallest
	trackLargest
	trackAuto
)

// Track describes columns or rows of a grid: a Length, or the result of Fr,
// MinContent, MaxContent, or Repeat. An automatic length is as large as the items
// ask for, and grows if the grid stretches its tracks.
type Track interface{ isTrack() }

// TrackSize is the size of one column or row.
type TrackSize struct {
	kind     trackKind
	repeated bool // stands for a number of tracks
	repeat   int32
	size     Length
	share    float32
}

func (Length) isTrack()    {}
func (TrackSize) isTrack() {}

// Fr returns a track that takes a share of the space that the other tracks leave,
// whatever its items ask for. It is minmax(0, 1fr) in CSS.
func Fr(share float32) Track { return TrackSize{kind: trackShare, share: weight(share)} }

// MinContent returns a track that is as small as its items allow.
func MinContent() Track { return TrackSize{kind: trackSmallest} }

// MaxContent returns a track that is as large as its items without wrapping.
func MaxContent() Track { return TrackSize{kind: trackLargest} }

// Repeat stands for n tracks like t.
func Repeat(n int, t Track) Track {
	s := trackSize(t)
	s.repeat = int32(min(min(max(n, 0), mostTracks)*s.count(), mostTracks))
	s.repeated = true
	return s
}

func (s TrackSize) count() int {
	if s.repeated {
		return int(s.repeat)
	}
	return 1
}

func trackSize(t Track) TrackSize {
	switch t := t.(type) {
	case Length:
		return TrackSize{size: t}
	case TrackSize:
		return t
	}
	return TrackSize{size: Auto()}
}

// AppendTracks appends the sizes of tracks to a slice.
func AppendTracks(to []TrackSize, tracks ...Track) []TrackSize {
	for _, t := range tracks {
		s := trackSize(t)
		n := min(s.count(), mostTracks-len(to))
		s.repeat, s.repeated = 0, false
		for range n {
			to = append(to, s)
		}
	}
	return to
}

// WholeSpan as a Style.Span lets an item reach from its start to the last of the
// tracks in Style.Tracks.
const WholeSpan = -1

// mostTracks limits the lines that an item can name.
const mostTracks = 10_000

// track is a column or row while its grid is computed.
type track struct {
	kind        trackKind
	share       float32
	base, limit float32 // limit is infinite while it is open
	more        float32 // planned for the items of one span
	part        float32 // the same, for one item
	touched     bool    // an item of this span asks for it
	open        bool    // its limit was infinite before the last step
	at          float32
}

// cell is an item of a grid while it is computed.
type cell struct {
	id          LayoutID
	start, span [2]int
	placed      bool
	named       bool // its row is given

	// What it asks for on the axis being computed, with margins.
	least, small, large float32
	size                [2]float32 // outer, without margins
}

func (c *cell) end(axis int) int { return c.start[axis] + c.span[axis] }

func overlap(a, b *cell) bool {
	return a.start[0] < b.end(0) && b.start[0] < a.end(0) && a.start[1] < b.end(1) && b.start[1] < a.end(1)
}

// placeCells appends the items of a grid to Tree.cells with their places, and
// returns the number of columns and rows. The steps follow CSS Grid Layout,
// section 8.5.
func (t *Tree) placeCells(id LayoutID) (count [2]int) {
	s := &t.nodes[id].style
	explicit := [2]int{min(len(s.Tracks[0]), mostTracks), min(len(s.Tracks[1]), mostTracks)}
	count = explicit
	first, highest := len(t.cells), 0 // highest is the largest number of rows of an item in Tree.named
	t.named = t.named[:0]
	for _, c := range t.kids(id) {
		k := &t.nodes[c].style
		if k.Display == None || k.Position == Absolute {
			continue
		}
		it := cell{id: c}
		for axis := range 2 {
			start, span := min(max(int(k.Start[axis]), -mostTracks), mostTracks), min(max(int(k.Span[axis]), WholeSpan), mostTracks)
			switch {
			case start > 0:
				start--
			case start < 0:
				start = max(explicit[axis]+1+start, 0)
			default:
				start = -1
			}
			if span == WholeSpan {
				start = max(start, 0)
				span = explicit[axis] - start
			}
			it.start[axis], it.span[axis] = start, max(span, 1)
			if start >= 0 {
				count[axis] = max(count[axis], start+it.span[axis])
			} else if axis == 0 {
				count[0] = max(count[0], it.span[0])
			}
		}
		it.named = it.start[1] >= 0
		it.placed = it.named && it.start[0] >= 0
		if it.named {
			t.named = append(t.named, int32(len(t.cells)-first))
			highest = max(highest, it.span[1])
		}
		t.cells = append(t.cells, it)
	}
	cells := t.cells[first:]
	count[0] = max(count[0], 1)

	// Items that name their row come before those that do not.
	slices.SortStableFunc(t.named, func(a, b int32) int { return cells[a].start[1] - cells[b].start[1] })
	from := func(row int) int { // the first of them that starts in a row or below it
		at, _ := slices.BinarySearchFunc(t.named, row, func(i int32, row int) int { return cells[i].start[1] - row })
		return at
	}
	free := func(it *cell) bool {
		for _, i := range t.named[from(it.start[1]-highest+1):] {
			o := &cells[i]
			if o.start[1] >= it.end(1) {
				break
			}
			if o != it && o.placed && overlap(it, o) {
				return false
			}
		}
		return true
	}
	for i := range cells {
		it := &cells[i]
		if it.placed || !it.named {
			continue
		}
		it.start[0] = 0
		for _, k := range t.named[from(it.start[1]):] {
			o := &cells[k]
			if int(k) >= i || o.start[1] != it.start[1] {
				break
			}
			if o.placed && t.nodes[o.id].style.Start[0] == 0 {
				it.start[0] = max(it.start[0], o.end(0))
			}
		}
		for !free(it) {
			it.start[0]++
		}
		it.placed = true
		count[0] = max(count[0], it.end(0))
	}

	// The others follow each other, so what they fill of a column has no gap below
	// the present row.
	firstFilled := len(t.filled)
	for range count[0] {
		t.filled = append(t.filled, 0)
	}
	filled := t.filled[firstFilled:]
	fits := func(it *cell) bool {
		for _, end := range filled[it.start[0]:it.end(0)] {
			if int(end) > it.start[1] {
				return false
			}
		}
		return len(t.named) == 0 || free(it)
	}
	column, row := 0, 0
	for i := range cells {
		it := &cells[i]
		if it.placed {
			continue
		}
		if it.start[0] >= 0 {
			if it.start[0] < column {
				row++
			}
			column = it.start[0]
			for it.start[1] = row; !fits(it); it.start[1]++ {
			}
		} else {
			for {
				if column+it.span[0] > count[0] {
					column = 0
					row++
				}
				it.start = [2]int{column, row}
				if fits(it) {
					break
				}
				column++
			}
		}
		it.placed = true
		column, row = it.end(0), it.start[1]
		for k := it.start[0]; k < it.end(0); k++ {
			filled[k] = int32(it.end(1))
		}
	}
	t.filled = t.filled[:firstFilled]
	for i := range cells {
		count[1] = max(count[1], cells[i].end(1))
	}
	return count
}

// addTracks appends count tracks to Tree.tracks. base is the grid's size that
// percentages refer to, or unknown.
func (t *Tree) addTracks(given []TrackSize, count int, base float32) {
	for i := range count {
		k := track{kind: trackAuto, limit: unlimited}
		if i < len(given) {
			k.kind, k.share = given[i].kind, given[i].share
			if k.kind == trackFixed {
				if v := given[i].size.resolve(base); isKnown(v) {
					k.base = max(v, 0)
					k.limit = k.base
				} else {
					k.kind = trackAuto
				}
			}
		}
		t.tracks = append(t.tracks, k)
	}
}

func (k *track) follows() bool { return k.kind != trackFixed && k.kind != trackShare } // its content

// sizeTracks computes the sizes of tracks from the items' contributions, along
// CSS Grid Layout, section 12. inner is the grid's inner size; if it is unknown,
// the tracks take what the items ask for, or as little as possible. They do so too
// if inner is not definite, and then only divide what is left of it.
func sizeTracks(tracks []track, cells []cell, axis int, inner, gap float32, definite bool, which contentWidth, stretch bool) {
	gaps := gap * float32(max(len(tracks)-1, 0))
	shares, spans := false, 1
	for i := range tracks {
		shares = shares || tracks[i].kind == trackShare
	}
	for i := range cells {
		c := &cells[i]
		spans = max(spans, c.span[axis])
		if c.span[axis] > 1 {
			continue
		}
		k := &tracks[c.start[axis]]
		switch k.kind {
		case trackAuto:
			k.base = max(k.base, c.least)
			k.more = max(k.more, c.large)
		case trackSmallest:
			k.base = max(k.base, c.small)
			k.more = max(k.more, c.small)
		case trackLargest:
			k.base = max(k.base, c.large)
			k.more = max(k.more, c.large)
		}
		if k.follows() {
			k.limit = max(k.more, k.base)
		}
	}
	for i := range tracks {
		tracks[i].more = 0
	}
	for span := 2; span <= spans; {
		next := spans + 1
		for i := range cells {
			if n := cells[i].span[axis]; n > span {
				next = min(next, n)
			}
		}
		spreadSpans(tracks, cells, axis, span, gap)
		span = next
	}
	used := gaps
	for i := range tracks {
		if k := &tracks[i]; k.limit == unlimited {
			k.limit = k.base
		}
		used += tracks[i].base
	}

	if definite {
		grow(tracks, inner-used)
	} else if which == preferred {
		for i := range tracks {
			tracks[i].base = max(tracks[i].base, tracks[i].limit)
		}
	}

	if shares {
		part := float32(0)
		if isKnown(inner) {
			part = sharePart(tracks, inner-gaps)
		} else if which == preferred {
			for i := range cells {
				c := &cells[i]
				covered := tracks[c.start[axis]:c.end(axis)]
				if slices.ContainsFunc(covered, func(k track) bool { return k.share > 0 }) {
					part = max(part, sharePart(covered, c.large-gap*float32(len(covered)-1)))
				}
			}
		}
		for i := range tracks {
			if k := &tracks[i]; k.kind == trackShare {
				k.base = part * k.share
			}
		}
	}

	if stretch && isKnown(inner) {
		space, count := inner-gaps, 0
		for i := range tracks {
			space -= tracks[i].base
			if tracks[i].kind == trackAuto {
				count++
			}
		}
		for i := range tracks {
			if space > 0 && tracks[i].kind == trackAuto {
				tracks[i].base += space / float32(count)
			}
		}
	}
}

// sharePart returns the size of one share when tracks fill a space.
func sharePart(tracks []track, space float32) float32 {
	sum := float32(0)
	for i := range tracks {
		if tracks[i].kind == trackShare {
			sum += tracks[i].share
		} else {
			space -= tracks[i].base
		}
	}
	return max(space, 0) / max(sum, 1)
}

// grow divides space equally among tracks, up to their limits.
func grow(tracks []track, space float32) {
	for space > 0 {
		open := 0
		least := unlimited
		for i := range tracks {
			if room := tracks[i].limit - tracks[i].base; room > 0 {
				open++
				least = min(least, room)
			}
		}
		if open == 0 {
			return
		}
		step := min(least, space/float32(open))
		if step <= 0 {
			return
		}
		for i := range tracks {
			if k := &tracks[i]; k.limit > k.base {
				if k.base += step; k.limit-k.base < 1e-3 {
					k.base = k.limit
				}
			}
		}
		space -= step * float32(open)
	}
}

// spreadSpans grows tracks for the items that cover a number of them.
func spreadSpans(tracks []track, cells []cell, axis, span int, gap float32) {
	spread := func(ask func(*cell) float32, affects func(*track) bool, limits bool) {
		for i := range cells {
			c := &cells[i]
			if c.span[axis] != span {
				continue
			}
			covered := tracks[c.start[axis]:c.end(axis)]
			space, count := ask(c)-gap*float32(span-1), 0
			for k := range covered {
				v := &covered[k]
				if v.kind == trackShare { // it takes what its items need by itself
					count = 0
					break
				}
				if limits && v.limit != unlimited {
					space -= v.limit
				} else {
					space -= v.base
				}
				if affects(v) {
					count++
				}
			}
			if count == 0 {
				continue
			}
			for k := range covered {
				covered[k].touched = covered[k].touched || affects(&covered[k])
			}
			if space <= 0 {
				continue
			}
			spreadSpace(covered, space, affects, limits)
		}
		for i := range tracks {
			k := &tracks[i]
			if !limits {
				k.base += k.more
			} else if k.touched {
				if k.limit == unlimited {
					k.limit, k.open = k.base, true
				}
				k.limit += k.more
			}
			k.more, k.touched = 0, false
			k.limit = max(k.limit, k.base)
		}
	}
	follows := (*track).follows
	spread(func(c *cell) float32 { return c.least }, follows, false)
	spread(func(c *cell) float32 { return c.small }, func(k *track) bool { return k.kind == trackSmallest || k.kind == trackLargest }, false)
	spread(func(c *cell) float32 { return c.large }, func(k *track) bool { return k.kind == trackLargest }, false)
	for i := range tracks {
		tracks[i].open = false
	}
	spread(func(c *cell) float32 { return c.small }, follows, true)
	spread(func(c *cell) float32 { return c.large }, func(k *track) bool { return k.kind == trackLargest || k.kind == trackAuto }, true)
}

// spreadSpace divides space among the covered tracks that it affects: first up to
// their limits, and then equally.
func spreadSpace(covered []track, space float32, affects func(*track) bool, limits bool) {
	for i := range covered {
		covered[i].part = 0
	}
	room := func(k *track) float32 {
		if !limits {
			return k.limit - k.base - k.part
		}
		if k.limit == unlimited || k.open {
			return unlimited
		}
		return 0
	}
	count := 0
	for space > 0 {
		least := unlimited
		count = 0
		for i := range covered {
			if k := &covered[i]; affects(k) {
				if r := room(k); r > 1e-3 {
					count++
					least = min(least, r)
				}
			}
		}
		if count == 0 {
			break
		}
		step := min(least, space/float32(count))
		for i := range covered {
			if k := &covered[i]; affects(k) && room(k) > 1e-3 {
				k.part += step
			}
		}
		if space -= step * float32(count); space < 1e-3 {
			space = 0
		}
	}
	if space > 0 {
		for i := range covered {
			if affects(&covered[i]) {
				count++
			}
		}
		for i := range covered {
			if k := &covered[i]; affects(k) {
				k.part += space / float32(count)
			}
		}
	}
	for i := range covered {
		covered[i].more = max(covered[i].more, covered[i].part)
	}
}

// length returns the size of tracks with the gaps between them.
func length(tracks []track, gap float32) float32 {
	sum := gap * float32(max(len(tracks)-1, 0))
	for i := range tracks {
		sum += tracks[i].base
	}
	return sum
}

// setPlaces computes where tracks start in a grid of a known inner size.
func setPlaces(tracks []track, align Align, inner, gap float32) {
	at, between := distribute(align, inner-length(tracks, gap), len(tracks), false)
	for i := range tracks {
		tracks[i].at = at
		at += tracks[i].base + gap + between
	}
}

// span returns the position and size of the tracks from start up to end, with
// everything between them.
func span(tracks []track, start, end int) (at, size float32) {
	last := &tracks[end-1]
	return tracks[start].at, last.at + last.base - tracks[start].at
}

func (s *Style) gridGap(axis int, inner float32) float32 {
	return max(or(s.Gap[axis].resolve(inner), 0), 0)
}

// gridColumns sizes the columns, which it appends to Tree.tracks, for the items
// from firstCell on.
func (t *Tree) gridColumns(id LayoutID, count, firstCell int, inner float32, which contentWidth) {
	for i := firstCell; i < len(t.cells); i++ {
		c := t.cells[i]
		c.small = max(t.contribution(c.id, smallest, false), 0)
		c.large = max(t.contribution(c.id, preferred, false), c.small)
		c.least = c.small
		if k := &t.nodes[c.id].style; k.Clips[0] && !isKnown(k.Size[0].resolve(unknown)) && !isKnown(k.Min[0].resolve(unknown)) {
			e, m := k.insets(unknown), k.margins(unknown)
			c.least = max(e[1]+e[3]+m[1]+m[3], 0)
		} else if v := k.Min[0].resolve(unknown); isKnown(v) && !isKnown(k.Size[0].resolve(unknown)) {
			e, m := k.insets(unknown), k.margins(unknown)
			c.least = min(max(max(v, e[1]+e[3])+m[1]+m[3], 0), c.small)
		}
		t.cells[i] = c
	}
	s := &t.nodes[id].style
	first := len(t.tracks)
	t.addTracks(s.Tracks[0], count, inner)
	stretch := s.Justify == AlignNone || s.Justify == AlignStretch
	sizeTracks(t.tracks[first:], t.cells[firstCell:], 0, inner, s.gridGap(0, inner), isKnown(inner), which, stretch)
}

// gridWidth returns a width of a grid's content.
func (t *Tree) gridWidth(id LayoutID, which contentWidth) float32 {
	firstCell, firstTrack := len(t.cells), len(t.tracks)
	count := t.placeCells(id)
	t.gridColumns(id, count[0], firstCell, unknown, which)
	w := length(t.tracks[firstTrack:], t.nodes[id].style.gridGap(0, unknown))
	t.cells, t.tracks = t.cells[:firstCell], t.tracks[:firstTrack]
	return w
}

// grid arranges a grid container and returns the height of its content.
func (t *Tree) grid(id LayoutID, b *box, place bool) float32 {
	firstCell, firstTrack := len(t.cells), len(t.tracks)
	defer func() { t.cells, t.tracks = t.cells[:firstCell], t.tracks[:firstTrack] }()
	count := t.placeCells(id)
	t.gridColumns(id, count[0], firstCell, b.inner[0], preferred)
	s := t.nodes[id].style
	gap := [2]float32{s.gridGap(0, b.inner[0]), s.gridGap(1, b.inner[1])}

	setPlaces(t.tracks[firstTrack:], s.Justify, b.inner[0], gap[0])

	for i := firstCell; i < len(t.cells); i++ {
		c := t.cells[i]
		_, width := span(t.tracks[firstTrack:], c.start[0], c.end(0))
		area := [2]float32{width, unknown}
		t.fitPicture(c.id, area)
		k := &t.nodes[c.id].style
		m := k.margins(area[0])
		fills := !k.autoMargin(1) && !k.autoMargin(3)
		c.size[0] = t.width(c.id, area[0], area[0]-m[1]-m[3], fills)
		h := t.height(c.id, c.size[0], area, false)
		c.small = max(h+m[0]+m[2], 0)
		c.large, c.least = c.small, c.small
		k = &t.nodes[c.id].style
		if !isKnown(k.Size[1].resolve(unknown)) && !k.isPicture() {
			e := k.insets(area[0])
			if v := k.Min[1].resolve(unknown); isKnown(v) {
				c.least = min(max(max(v, e[0]+e[2])+m[0]+m[2], 0), c.small)
			} else if k.Clips[1] {
				c.least = max(e[0]+e[2]+m[0]+m[2], 0)
			}
		}
		t.cells[i] = c
	}
	firstRow := len(t.tracks)
	stretch := s.Content == AlignNone || s.Content == AlignStretch
	sizeRows := func(definite bool) {
		t.tracks = t.tracks[:firstRow]
		t.addTracks(s.Tracks[1], count[1], b.inner[1]) // percentages refer even to a height that follows from the content
		sizeTracks(t.tracks[firstRow:], t.cells[firstCell:], 1, b.inner[1], gap[1], definite, preferred, stretch)
	}
	definite, shares := isKnown(b.base[1]), false
	for _, k := range s.Tracks[1] {
		definite = definite || k.kind == trackFixed && imag(k.size) != 0 && isKnown(b.inner[1])
		shares = shares || k.kind == trackShare
	}
	if shares && !definite && isKnown(b.inner[1]) {
		// The height counts as set where a limit changes it.
		inner := b.inner[1]
		b.inner[1] = unknown
		sizeRows(false)
		b.inner[1] = inner
		definite = abs(length(t.tracks[firstRow:], gap[1])-inner) > 0.01
	}
	sizeRows(definite)

	total := length(t.tracks[firstRow:], gap[1])
	if !place {
		return total
	}
	setPlaces(t.tracks[firstRow:], s.Content, or(b.inner[1], total), gap[1])
	for i := firstCell; i < len(t.cells); i++ {
		t.placeCell(t.cells[i], [2]int{firstTrack, firstRow}, &s, b)
	}
	for _, c := range t.kids(id) {
		switch k := &t.nodes[c]; {
		case k.style.Display == None:
			t.hide(c)
		case k.style.Position == Absolute:
			t.setArea(c, &s, b, [2][]track{t.tracks[firstTrack:firstRow], t.tracks[firstRow:]})
		}
	}
	return total
}

// placeCell positions an item in its area. first holds where the columns and rows
// start in Tree.tracks.
func (t *Tree) placeCell(c cell, first [2]int, s *Style, b *box) {
	var at, area [2]float32
	for axis := range 2 {
		at[axis], area[axis] = span(t.tracks[first[axis]:], c.start[axis], c.end(axis))
	}
	t.fitPicture(c.id, area)
	k := &t.nodes[c.id].style
	m, e := k.margins(area[0]), k.insets(area[0])
	w := t.width(c.id, area[0], area[0]-m[1]-m[3], !k.autoMargin(1) && !k.autoMargin(3))
	align := k.Self
	if align == AlignNone {
		align = s.Items
	}
	if align == AlignNone && k.isPicture() {
		align = AlignStart
	}
	autoMargins := k.autoMargin(0) || k.autoMargin(2)
	var h float32
	if (align == AlignNone || align == AlignStretch) && !autoMargins && !k.isPicture() && !isKnown(k.Size[1].resolve(area[1])) {
		h = k.limit(area[1]-m[0]-m[2], 1, area[1], e[0]+e[2])
		t.arrange(c.id, w, h, area[0], true, true)
	} else {
		h = t.height(c.id, w, area, true)
	}
	k = &t.nodes[c.id].style
	size := [2]float32{w, h}
	for axis := range 2 {
		before, after := sides[axis][0], sides[axis][1]
		free := area[axis] - size[axis] - m[before] - m[after]
		at[axis] += m[before]
		switch {
		case k.autoMargin(before) && k.autoMargin(after):
			at[axis] += max(free, 0) / 2
		case k.autoMargin(before):
			at[axis] += max(free, 0)
		case k.autoMargin(after) || axis == 0:
		case align == AlignEnd:
			at[axis] += free
		case align == AlignCenter:
			at[axis] += free / 2
		}
	}
	dx, dy := k.shift(area)
	t.put(c.id, b.insets[3]+at[0]+dx, b.insets[0]+at[1]+dy, w, h)
}

// setArea stores the area of an absolute child in its rect. A size that reaches to
// the edge of the grid's padding box is unknown. It follows CSS Grid Layout,
// section 9.
func (t *Tree) setArea(id LayoutID, grid *Style, b *box, tracks [2][]track) {
	n := &t.nodes[id]
	var at, size [2]float32
	for axis, tracks := range tracks {
		start, span, lines := int(n.style.Start[axis]), int(n.style.Span[axis]), len(tracks)
		explicit := min(len(grid.Tracks[axis]), mostTracks)
		first, last := noLine, noLine
		switch {
		case start > 0:
			first = start - 1
		case start < 0:
			first = explicit + 1 + start
		case span == WholeSpan:
			first = 0
		}
		if first != noLine && span == WholeSpan {
			if last = explicit; last <= first {
				last = noLine
			}
		} else if first != noLine && span > 0 {
			last = first + span
		}
		content := b.insets[sides[axis][0]]
		at[axis], size[axis] = or(grid.Border[sides[axis][0]], 0), unknown
		if first >= 0 && first <= lines {
			switch {
			case first < lines:
				at[axis] = content + tracks[first].at
			case lines > 0:
				at[axis] = content + tracks[lines-1].at + tracks[lines-1].base
			default:
				at[axis] = content
			}
		}
		if last >= 0 && last <= lines {
			end := content
			if last > 0 {
				end += tracks[last-1].at + tracks[last-1].base
			} else if lines > 0 {
				end += tracks[0].at
			}
			size[axis] = max(end-at[axis], 0)
		}
	}
	n.rect = Rect{at[0], at[1], size[0], size[1]}
}

// noLine is no line of a grid, however far it reaches.
const noLine = -1 << 30

// staticGrid returns how far an absolute child without insets moves down in the
// area of the grid, whose height is room.
func (t *Tree) staticGrid(id, child LayoutID, room, size, before, after float32) float32 {
	align := t.nodes[child].style.Self
	if align == AlignNone {
		align = t.nodes[id].style.Items
	}
	at, _ := distribute(align, room-size-before-after, 1, false)
	return at
}
