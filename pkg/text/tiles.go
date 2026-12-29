package text

import (
	"maps"
	"math"

	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	tileSize   = 120       // a multiple of 1<<maxLevel
	maxLevel   = 3         // of tiles at a lower resolution, which halves with each level
	pathSteps  = 8         // positions rasterized per pixel, in both directions
	pathFont   = 1<<32 - 1 // of glyphKeys that belong to paths
	maxReach   = 1e9       // pixels from a path's origin that can be drawn
	maxRefined = 128       // tiles that a frame draws again at a higher resolution
)

// rasterizer holds the memory for drawing shapes.
type rasterizer struct {
	outliner
	canvas
	grid grid
}

type pathKey struct {
	hash       [2]uint64
	subX, subY uint8
}

// pathEntry is what an atlas knows about a shape at one position within a pixel.
type pathEntry struct {
	id     uint32
	used   uint64 // the last frame that drew it
	bounds box    // in pixels from the origin
	plain  map[[2]int]plainTile
	areas  map[[2]int]tileArea
}

// tileArea is the part of a tile that has a bitmap.
type tileArea struct{ x, y, w, h int }

// plainTile is a tile without a bitmap of its own.
type plainTile uint8

const (
	tileBlank plainTile = iota + 1
	tileSolid
)

// DrawPath adds a shape to the scene. The mask is in points.
func (a *Atlas) DrawPath(p *Path, background scene.Background, mask scene.Bounds) {
	x, y := math.Floor(float64(p.x*a.scale)*pathSteps+0.5), math.Floor(float64(p.y*a.scale)*pathSteps+0.5)
	left, top := math.Floor(x/pathSteps), math.Floor(y/pathSteps)
	key := pathKey{p.hash, uint8(x - left*pathSteps), uint8(y - top*pathSteps)}
	var edges []pathEdge
	e := a.paths[key]
	if e == nil {
		edges = a.raster.outline(p.shape, a.scale)
		e = a.addPath(key, edges)
	}
	e.used = a.frame
	if !e.bounds.some() {
		return
	}
	clip := box{float64(mask.X * a.scale), float64(mask.Y * a.scale), float64((mask.X + mask.W) * a.scale), float64((mask.Y + mask.H) * a.scale)}
	x0, y0 := math.Floor(e.bounds.x0), math.Floor(e.bounds.y0)
	x1, y1 := math.Ceil(e.bounds.x1), math.Ceil(e.bounds.y1)
	seen := box{max(clip.x0-left, x0), max(clip.y0-top, y0), min(clip.x1-left, x1), min(clip.y1-top, y1)}
	if !seen.some() {
		return
	}
	sprite := scene.Path{
		ContentMask: [4]float32{float32(clip.x0), float32(clip.y0), float32(clip.x1 - clip.x0), float32(clip.y1 - clip.y0)},
		Background:  background,
		FillBounds: [4]float32{
			float32(left + e.bounds.x0), float32(top + e.bounds.y0),
			float32(e.bounds.x1 - e.bounds.x0), float32(e.bounds.y1 - e.bounds.y0),
		},
	}
	first := func(from, to float64) int { return int((to - from) / tileSize) }
	last := func(from, to float64) int { return int(math.Ceil((to-from)/tileSize)) - 1 }
	sorted := false
	for row := first(y0, seen.y0); row <= last(y0, seen.y1); row++ {
		for column := first(x0, seen.x0); column <= last(x0, seen.x1); column++ {
			at := [2]int{column, row}
			tx, ty := x0+float64(column*tileSize), y0+float64(row*tileSize)
			w, h := int(min(x1-tx, tileSize)), int(min(y1-ty, tileSize))
			g, level := a.tile(e, at)
			if g == nil && e.plain[at] == 0 {
				if !sorted {
					if edges == nil {
						edges = a.raster.outline(p.shape, a.scale)
					}
					a.raster.grid.reset(edges, x0-float64(key.subX)/pathSteps, y0-float64(key.subY)/pathSteps,
						[2]int{first(x0, seen.x0), first(y0, seen.y0)}, [2]int{last(x0, seen.x1), last(y0, seen.y1)})
					sorted = true
				}
				g, level = a.drawTile(e, at, p.rule, w, h)
			}
			if g == nil {
				continue
			}
			g.shelf.used = a.frame
			a.coarse = a.coarse || level > a.level && e.plain[at] == 0
			area := tileArea{}
			if e.plain[at] != tileSolid {
				area = e.areas[at]
				tx, ty, w, h = tx+float64(area.x), ty+float64(area.y), area.w, area.h
			}
			sprite.Bounds = [4]float32{float32(left + tx), float32(top + ty), float32(w), float32(h)}
			sprite.AtlasBounds = [4]float32{float32(g.x), float32(g.y), float32(w), float32(h)}
			switch {
			case e.plain[at] == tileSolid:
				sprite.AtlasBounds[2], sprite.AtlasBounds[3] = 1, 1
			default:
				part := float32(int(1) << level)
				sprite.AtlasBounds[2], sprite.AtlasBounds[3] = float32(w)/part, float32(h)/part
				if g.counted != a.frame {
					g.counted = a.frame
					a.shapes += (g.w + 1) * g.shelf.h
					a.demand += (area.w + 1) * (area.h + 1)
				}
			}
			a.scene.AddPath(sprite)
		}
	}
}

func (a *Atlas) addPath(key pathKey, edges []pathEdge) *pathEntry {
	if len(a.paths) >= a.pathCap {
		maps.DeleteFunc(a.paths, func(_ pathKey, e *pathEntry) bool { return e.used+1 < a.frame })
		a.pathCap = 2*len(a.paths) + 64
	}
	if a.paths == nil {
		a.paths = map[pathKey]*pathEntry{}
	}
	a.pathID++
	b := boundsOf(edges)
	if b.some() {
		dx, dy := float64(key.subX)/pathSteps, float64(key.subY)/pathSteps
		b = box{max(b.x0+dx, -maxReach), max(b.y0+dy, -maxReach), min(b.x1+dx, maxReach), min(b.y1+dy, maxReach)}
	}
	e := &pathEntry{id: a.pathID, bounds: b}
	a.paths[key] = e
	return e
}

func tileKey(e *pathEntry, at [2]int, level int) glyphKey {
	return glyphKey{pathFont, e.id, uint32(at[0]), uint32(at[1])<<2 | uint32(level)}
}

func tileLevel(k glyphKey) int { return int(k.sub & 3) }

// tile returns the place of a tile that the atlas has at a resolution that suits
// the frame.
func (a *Atlas) tile(e *pathEntry, at [2]int) (g *glyphEntry, level int) {
	switch e.plain[at] {
	case tileBlank:
		return nil, 0
	case tileSolid:
		key := glyphKey{font: pathFont}
		if g = a.tiles.entries[key]; g == nil {
			if g = a.tiles.add(key, bitmap{w: 1, h: 1, pixels: []byte{255, 0, 0, 0}}); g == nil {
				a.missing = true
				a.full()
			}
		}
		return g, 0
	}
	if g = a.tiles.entries[tileKey(e, at, a.level)]; g != nil {
		return g, a.level
	}
	for level = a.level - 1; level >= 0; level-- {
		if finer := a.tiles.entries[tileKey(e, at, level)]; finer != nil {
			return a.addTile(e, at, finer.bitmap, level)
		}
	}
	for level = a.level + 1; level <= maxLevel; level++ {
		if g = a.tiles.entries[tileKey(e, at, level)]; g != nil {
			area := e.areas[at]
			if a.stuck || g.counted == a.frame || a.fittingLevel(area.w*area.h) >= level {
				return g, level
			}
			if a.refined == maxRefined {
				a.pending = true
				return g, level
			}
			a.refined++
			a.trying = level
			return nil, 0
		}
	}
	return nil, 0
}

// drawTile rasterizes a tile of the shape in the grid.
func (a *Atlas) drawTile(e *pathEntry, at [2]int, rule FillRule, w, h int) (g *glyphEntry, level int) {
	c := &a.raster.canvas
	c.reset(w, h)
	a.raster.grid.draw(c, at[0], at[1])
	v, plain := c.plain(rule)
	blank, solid := plain && v == 0, plain && v == 255
	var b bitmap
	if !blank && !solid {
		b = bitmap{w: w, h: h, pixels: make([]byte, (w+1)*(h+1))}
		blank, solid = c.coverage(rule, b.pixels, w+1)
	}
	if blank || solid {
		if e.plain == nil {
			e.plain = map[[2]int]plainTile{}
		}
		if e.plain[at] = tileBlank; solid {
			e.plain[at] = tileSolid
		}
		return a.tile(e, at)
	}
	area, b := crop(b)
	if e.areas == nil {
		e.areas = map[[2]int]tileArea{}
	}
	e.areas[at] = area
	g, level = a.addTile(e, at, b, 0)
	if a.trying > 0 && (g == nil || level >= a.trying) {
		a.stuck = true
	}
	a.trying = 0
	if g == nil {
		a.demand += (area.w + 1) * (area.h + 1)
		a.missing = true
		a.full()
	}
	return g, level
}

// addTile places the bitmap of a tile, which has the resolution of a level, at
// that of the frame or a lower one for which there is room.
func (a *Atlas) addTile(e *pathEntry, at [2]int, b bitmap, level int) (*glyphEntry, int) {
	area := e.areas[at]
	for want := a.fittingLevel(area.w * area.h); want <= maxLevel; want++ {
		for ; level < want; level++ {
			b = halve(b)
		}
		key := tileKey(e, at, level)
		g := a.tiles.entries[key]
		if g == nil {
			g = a.tiles.add(key, b)
		}
		if g != nil {
			return g, level
		}
	}
	return nil, 0
}

// sharpRoom returns how many pixels of an atlas are meant for shapes, or icons, at
// their full resolution. The rest makes up for gaps and changes.
func sharpRoom(size int) int { return size * size * 9 / 16 }

// levelRoom returns how much of the room others may take for a bitmap to be shown
// at half the resolution to the power of level. Each level leaves some for the next.
func levelRoom(room, level int) int { return room - room>>(level+2) }

// fittingLevel returns the resolution at which the frame has room for one more tile.
func (a *Atlas) fittingLevel(area int) int {
	for level := a.level; level < maxLevel; level++ {
		for {
			if a.shapes+area>>(2*level) <= levelRoom(a.tiles.size*a.tiles.size, level-a.level) {
				return level
			}
			if !a.tiles.grow(true) {
				break
			}
		}
	}
	return maxLevel
}

// iconFits reports whether the frame has room for an icon at a resolution that is
// halved so many times. Letters get the rest of the atlas.
func (a *Atlas) iconFits(area, halved int) bool {
	for a.icons+area > levelRoom(a.glyphs.size*a.glyphs.size*3/4, halved) {
		if !a.glyphs.grow(true) {
			return false
		}
	}
	return true
}

// nextLevel returns the resolution at which all tiles of the last frame fit.
func (a *Atlas) nextLevel() int {
	sharp := sharpRoom(a.tiles.size)
	level := 0
	for level < maxLevel && a.demand>>(2*level) > sharp {
		level++
	}
	if level < a.level && a.demand>>(2*level) > sharp*7/8 { // keep it when the need varies
		return level + 1
	}
	return level
}

// planTiles prepares the atlas for shapes like those of the last frame.
func (a *Atlas) planTiles() {
	s := &a.tiles
	gaps, level, size := a.gaps(), a.level, s.size
	for a.demand > sharpRoom(s.size) && s.grow(true) {
	}
	a.level = a.nextLevel()
	changed := a.level != level || s.size != size || a.demand != a.need
	a.need = a.demand
	a.moved = gaps || a.missing && !a.moved || !changed && a.untidy()
	if changed {
		a.tidied = false
	}
	if a.moved {
		s.repack()
		a.tidied = !changed
	}
	if a.moved || changed {
		a.stuck = false
	}
}

// gaps reports whether tiles have left much more room unused than when they were
// moved together.
func (a *Atlas) gaps() bool {
	s, rows := &a.tiles, 0
	for _, sh := range s.shelves {
		if sh.used == a.frame {
			rows += sh.h
		}
	}
	unused := rows - a.shapes/max(s.size, 1)
	if a.moved {
		a.packed = unused
	}
	return rows > s.size*3/4 && unused > a.packed+s.size/8
}

// untidy reports whether moving the tiles together can make room for those with a
// lower resolution than the frame's. That is tried once for the same need.
func (a *Atlas) untidy() bool { return a.coarse && !a.pending && !a.tidied }

// crop cuts off the blank edges of a tile, in steps that every resolution can show.
func crop(b bitmap) (tileArea, bitmap) {
	x0, y0, x1, y1 := b.w, b.h, 0, 0
	for y := range b.h {
		row := b.pixels[y*(b.w+1):][:b.w]
		first := 0
		for first < b.w && row[first] == 0 {
			first++
		}
		if first == b.w {
			continue
		}
		last := b.w
		for row[last-1] == 0 {
			last--
		}
		x0, x1, y0, y1 = min(x0, first), max(x1, last), min(y0, y), y+1
	}
	const step = 1 << maxLevel
	x0, y0 = x0/step*step, y0/step*step
	x1, y1 = min((x1+step-1)/step*step, b.w), min((y1+step-1)/step*step, b.h)
	area := tileArea{x0, y0, x1 - x0, y1 - y0}
	if area.w == b.w && area.h == b.h {
		return area, b
	}
	small := bitmap{w: area.w, h: area.h, pixels: make([]byte, (area.w+1)*(area.h+1))}
	for y := range area.h {
		copy(small.pixels[y*(area.w+1):][:area.w], b.pixels[(y0+y)*(b.w+1)+x0:])
	}
	return area, small
}

// halve returns a bitmap at half its size.
func halve(b bitmap) bitmap {
	s := bitmap{w: (b.w + 1) / 2, h: (b.h + 1) / 2}
	s.pixels = make([]byte, (s.w+1)*(s.h+1))
	for y := range s.h {
		for x := range s.w {
			sum, n := 0, 0
			for v := 2 * y; v < min(2*y+2, b.h); v++ {
				for u := 2 * x; u < min(2*x+2, b.w); u++ {
					sum += int(b.pixels[v*(b.w+1)+u])
					n++
				}
			}
			s.pixels[y*(s.w+1)+x] = byte((sum + n/2) / n)
		}
	}
	return s
}
