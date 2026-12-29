package layout

// block stacks a node's children and returns the height of its content.
func (t *Tree) block(id LayoutID, b *box, place bool) float32 {
	y := float32(0)
	for _, c := range t.kids(id) {
		s := &t.nodes[c].style
		if s.Display == None {
			if place {
				t.hide(c)
			}
			continue
		}
		if s.Position == Absolute {
			if place { // where it would be if it took part
				t.nodes[c].rect = Rect{X: b.insets[3], Y: b.insets[0] + y}
			}
			continue
		}
		t.fitPicture(c, b.base)
		m := s.margins(b.inner[0])
		w := t.width(c, b.inner[0], b.inner[0]-m[1]-m[3], true)
		s = &t.nodes[c].style
		h := t.height(c, w, b.base, place)
		y += m[0]
		if place {
			x := m[3]
			if free := b.inner[0] - w - m[1] - m[3]; free > 0 && s.autoMargin(3) {
				if s.autoMargin(1) {
					free /= 2
				}
				x += free
			}
			dx, dy := s.shift(b.base)
			t.put(c, b.insets[3]+x+dx, b.insets[0]+y+dy, w, h)
		}
		y += h + m[2]
	}
	return max(y, 0)
}

// absolutes places a node's absolute children in its padding box. Block and flex
// layout have already stored where each child goes without insets.
func (t *Tree) absolutes(id LayoutID, b *box) {
	border := t.nodes[id].style.Border
	padding := [2]float32{or(border[3], 0), or(border[0], 0)}
	edge := [2]float32{b.size[0] - or(border[1], 0), b.size[1] - or(border[2], 0)}
	for _, c := range t.kids(id) {
		s := &t.nodes[c].style
		if s.Position != Absolute || s.Display == None {
			continue
		}
		static, origin := [2]float32{t.nodes[c].rect.X, t.nodes[c].rect.Y}, padding
		area := [2]float32{max(edge[0]-origin[0], 0), max(edge[1]-origin[1], 0)}
		if r := t.nodes[c].rect; t.nodes[id].style.Display == Grid {
			origin = static
			area = [2]float32{or(r.W, max(edge[0]-origin[0], 0)), or(r.H, max(edge[1]-origin[1], 0))}
		}
		m, e := s.margins(area[0]), s.insets(area[0])
		start := [2]float32{s.Inset[3].resolve(area[0]), s.Inset[0].resolve(area[1])}
		end := [2]float32{s.Inset[1].resolve(area[0]), s.Inset[2].resolve(area[1])}
		before, after := [2]float32{m[3], m[0]}, [2]float32{m[1], m[2]}
		both := [2]bool{isKnown(start[0]) && isKnown(end[0]), isKnown(start[1]) && isKnown(end[1])}

		room := area[0] - or(start[0], 0) - or(end[0], 0) - m[1] - m[3]
		if s.isPicture() && !isKnown(real(t.nodes[c].asked)) {
			switch {
			case both[0]:
			case both[1] && !isKnown(s.fixed(1, area[1], 0)):
				s.Size[0] = Px(s.pictureWidth(s.limit(area[1]-start[1]-end[1]-m[0]-m[2], 1, area[1], e[0]+e[2]), e))
			default:
				t.fitPicture(c, area)
			}
		}
		w := t.width(c, area[0], room, both[0])
		var h float32
		if both[1] && !isKnown(s.fixed(1, area[1], 0)) {
			h = s.limit(max(area[1]-start[1]-end[1]-m[0]-m[2], 0), 1, area[1], e[0]+e[2])
			t.arrange(c, w, h, area[0], true, true)
		} else {
			h = t.height(c, w, area, true)
		}

		s = &t.nodes[c].style
		size := [2]float32{w, h}
		sides := [2][2]int{{3, 1}, {0, 2}}
		var at [2]float32
		for axis := range at {
			switch {
			case both[axis]:
				at[axis] = origin[axis] + start[axis] + before[axis]
				free := area[axis] - start[axis] - end[axis] - size[axis] - before[axis] - after[axis]
				if first, last := s.autoMargin(sides[axis][0]), s.autoMargin(sides[axis][1]); first && last {
					at[axis] += max(free/2, 0)
				} else if first {
					at[axis] += max(free, 0)
				}
			case isKnown(start[axis]):
				at[axis] = origin[axis] + start[axis] + before[axis]
			case isKnown(end[axis]):
				at[axis] = origin[axis] + area[axis] - end[axis] - after[axis] - size[axis]
			default:
				at[axis] = static[axis] + before[axis]
				if t.nodes[id].style.Display == Grid && axis == 1 {
					at[axis] += t.staticGrid(id, c, area[1], size[axis], before[axis], after[axis])
				}
				if t.nodes[id].style.Display == Flex {
					at[axis] = t.staticFlex(id, c, b, axis, size[axis], before[axis], after[axis])
				}
			}
		}
		t.put(c, at[0], at[1], w, h)
	}
}
