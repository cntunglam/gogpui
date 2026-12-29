package text

import (
	"log/slog"
	"math"
	"slices"

	"github.com/go-text/typesetting/font"

	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	minAtlasSize  = 1024
	maxAtlasSize  = 4096
	maxColorSize  = 2048
	maxAtlasBytes = 64 << 20 // shared by the atlases of one System, which each get minAtlasSize for text and shapes
	subpixels     = 4        // horizontal positions rasterized per pixel
)

// Atlas places one window's glyphs in its atlas textures.
type Atlas struct {
	system  *System
	scene   *scene.Scene
	sprites []scene.MonochromeSprite // reused by draw
	scale   float32
	frame   uint64
	glyphs  sheet // without a texture until a glyph is drawn, like color
	color   sheet // for emoji
	tiles   sheet // for shapes
	paths   map[pathKey]*pathEntry
	pathCap int // the size of paths at which to forget unused ones
	pathID  uint32
	raster  rasterizer
	icons   int  // pixels that the icons of the frame take
	shapes  int  // and its tiles
	demand  int  // and its tiles if they had their full resolution
	level   int  // the resolution of the frame's tiles
	refined int  // tiles that got a higher resolution in this frame
	pending bool // some tiles can get a higher resolution
	trying  int  // the resolution of a tile that is drawn again for a higher one
	stuck   bool // such a tile found no place, so others wait until the need changes
	need    int  // demand of the frame before the last one
	missing bool // some tiles are not drawn
	coarse  bool // some tiles have a lower resolution than the frame
	tidied  bool // the tiles were moved together for the current need
	packed  int  // rows that the tiles left unused after they were moved together
	moved   bool // they were moved together for this frame
	onReset func()
	warned  bool
	closed  bool
}

type glyphKey struct{ font, glyph, size, sub uint32 }

// NewAtlas returns the atlas for a window. Close it with the window.
func (s *System) NewAtlas() *Atlas {
	a := &Atlas{system: s}
	a.glyphs = sheet{atlas: a, kind: scene.AtlasMonochrome, depth: 1, limit: maxAtlasSize, entries: map[glyphKey]*glyphEntry{}}
	a.color = sheet{atlas: a, kind: scene.AtlasPolychrome, depth: 4, limit: maxColorSize, entries: map[glyphKey]*glyphEntry{}}
	a.tiles = sheet{atlas: a, kind: scene.AtlasShapes, depth: 1, limit: maxAtlasSize, entries: map[glyphKey]*glyphEntry{}}
	s.atlases = append(s.atlases, a)
	return a
}

// AtlasBytes returns the texture memory of all open atlases.
func (s *System) AtlasBytes() int { return s.atlasBytes }

// OnReset calls f when another window has taken memory that this one did not
// need for its last frame, or no longer needs memory that this one lacks. The
// window should draw again.
func (a *Atlas) OnReset(f func()) { a.onReset = f }

// Close gives the atlas's memory back to the shared budget.
func (a *Atlas) Close() {
	if !a.closed {
		a.closed = true
		for _, sh := range a.sheets() {
			sh.resize(0)
		}
		s := a.system
		s.atlases = slices.DeleteFunc(s.atlases, func(b *Atlas) bool { return a == b })
		a.wakeStarved()
	}
}

func (a *Atlas) sheets() [3]*sheet { return [...]*sheet{&a.color, &a.tiles, &a.glyphs} }

// wakeStarved tells the other windows that lack memory that there is some.
func (a *Atlas) wakeStarved() {
	for _, b := range a.system.atlases {
		if b != a && b.starved() {
			for _, sh := range b.sheets() {
				sh.starved = false
			}
			if b.onReset != nil {
				b.onReset()
			}
		}
	}
}

func (a *Atlas) starved() bool { return a.color.starved || a.tiles.starved || a.glyphs.starved }

func (a *Atlas) canSpare() bool {
	return a.color.spare() < a.color.size || a.tiles.spare() < a.tiles.size || a.glyphs.spare() < a.glyphs.size
}

// End finishes a frame. It reports whether another one would look better.
func (a *Atlas) End() bool {
	for _, b := range a.system.atlases {
		if b != a && b.starved() && a.canSpare() {
			a.wakeStarved()
			break
		}
	}
	return a.pending || a.missing && !a.moved || a.coarse && a.gaps() || a.untidy() || a.tiles.size > 0 && a.nextLevel() != a.level
}

// reclaim takes memory from windows whose last frame needs less than they have,
// until bytes more fit into the budget.
func (s *System) reclaim(bytes int, from *Atlas) bool {
	for _, a := range s.atlases {
		if a == from {
			continue
		}
		reset := false
		for _, sh := range a.sheets() {
			for s.atlasBytes+bytes > maxAtlasBytes && sh.shrink() {
				reset = true
			}
		}
		if reset && a.onReset != nil {
			a.onReset()
		}
	}
	return s.atlasBytes+bytes <= maxAtlasBytes
}

// Begin starts a frame that draws into sc, at scale physical pixels per point.
// Draw each scene before the next Begin: glyphs of a scene that was not drawn
// are uploaded again.
func (a *Atlas) Begin(sc *scene.Scene, scale float32) {
	a.system.beginFrame()
	if scale != a.scale {
		for _, sh := range a.sheets() {
			sh.clear()
		}
		clear(a.paths)
		a.scale = scale
	}
	// Uploads can be lost with the scene of the frame before.
	last := a.scene
	lost := sc.AtlasLost
	if last != nil && last != sc {
		lost = lost || last.AtlasLost || len(last.Uploads) > 0 && !last.Drawn
		last.AtlasLost = false
	}
	sc.AtlasLost = false
	a.scene = sc
	for _, sh := range a.sheets() {
		sh.starved = false
		if lost {
			sh.renew()
		}
		sh.publish()
	}
	a.planTiles()
	a.frame++
	a.icons, a.shapes, a.demand, a.refined, a.pending, a.missing, a.coarse = 0, 0, 0, 0, false, false, false
}

// Draw adds l to the scene. Positions are in points, color is premultiplied RGBA.
func (a *Atlas) Draw(l *Line, x, baseline float32, color [4]float32, mask scene.Bounds) {
	a.draw(l, x, baseline, mask, func(glyph) [4]float32 { return color })
}

// DrawRuns adds a line of a paragraph to the scene, in the colors of the runs
// that the paragraph was made from.
func (a *Atlas) DrawRuns(p *Paragraph, line int, runs []Run, x, baseline float32, mask scene.Bounds) {
	if len(runs) == 0 {
		return
	}
	row := p.rows[line]
	i, start := 0, 0 // the run of the last glyph, and its first byte
	a.draw(p.Lines[line], x, baseline, mask, func(g glyph) [4]float32 {
		at := row.at + min(int(g.at), max(row.atEnd-row.at-1, 0))
		for i > 0 && at < start {
			i--
			start -= max(runs[i].Len, 0)
		}
		for i < len(runs)-1 && at-start >= max(runs[i].Len, 0) {
			start += max(runs[i].Len, 0)
			i++
		}
		return runs[i].Color
	})
}

func (a *Atlas) draw(l *Line, x, baseline float32, mask scene.Bounds, color func(glyph) [4]float32) {
	// Glyphs can reach past the line's box, by less than the font size in practice.
	reach := l.size
	box := scene.Bounds{X: x - reach, Y: baseline - l.Ascent - reach, W: l.Width + 2*reach, H: l.Ascent + l.Descent + 2*reach}
	if box.Intersect(mask) == (scene.Bounds{}) {
		return
	}
	clip := [4]float32{mask.X * a.scale, mask.Y * a.scale, mask.W * a.scale, mask.H * a.scale}
	a.sprites = a.sprites[:0]
	for _, g := range l.glyphs {
		if g.face.emoji != nil {
			a.drawEmoji(g, x, baseline, clip, color(g)[3])
			continue
		}
		column := int(math.Floor(float64((x+g.x)*a.scale*subpixels) + 0.5))
		row := int(math.Floor(float64((baseline+g.y)*a.scale) + 0.5))
		e := a.entry(g, uint32(column&(subpixels-1)))
		if e == nil {
			continue
		}
		w, h := float32(e.w), float32(e.h)
		a.sprites = append(a.sprites, scene.MonochromeSprite{
			Bounds:      [4]float32{float32(column>>2 + e.left), float32(row + e.top), w, h},
			ContentMask: clip,
			AtlasBounds: [4]float32{float32(e.x), float32(e.y), w, h},
			Color:       color(g),
		})
	}
	a.scene.AddMonochromeSprites(a.sprites)
}

func (a *Atlas) drawEmoji(g glyph, x, baseline float32, clip [4]float32, opacity float32) {
	e := a.entry(g, 0)
	if e == nil {
		return
	}
	round := func(v float32) float32 { return float32(math.Floor(float64(v*a.scale) + 0.5)) }
	side := float32(math.Ceil(float64(g.size * a.scale)))
	a.scene.AddPolychromeSprite(scene.PolychromeSprite{
		Bounds:      [4]float32{round(x + g.x), round(baseline+g.y) - side, side, side},
		ContentMask: clip,
		AtlasBounds: [4]float32{float32(e.x), float32(e.y), float32(e.w), float32(e.h)},
		Opacity:     opacity,
	})
}

// entry returns a glyph's place in the atlas, or nil if it is blank or there is
// no room for it.
func (a *Atlas) entry(g glyph, sub uint32) *glyphEntry {
	if g.face.emoji != nil && *g.face.ink(font.GID(g.id)) == inkNone {
		return nil
	}
	key := glyphKey{g.face.id, g.id, math.Float32bits(g.size * a.scale), sub}
	target := &a.glyphs
	if g.face.emoji != nil {
		target = &a.color
	}
	e := target.entries[key]
	if e == nil {
		var b bitmap
		if g.face.emoji != nil {
			b = g.face.emoji.bitmap(g.id, g.size*a.scale)
		} else {
			b = rasterize(g.face, g.id, g.size*a.scale, float32(sub)/subpixels)
		}
		if b.w == 0 || b.h == 0 {
			*g.face.ink(font.GID(g.id)) = inkNone
			return nil
		}
		if e = target.add(key, b); e == nil {
			a.full()
			return nil
		}
	}
	e.shelf.used = a.frame
	return e
}

// full reports once that something is not drawn.
func (a *Atlas) full() {
	if !a.warned {
		a.warned = true
		slog.Warn("text: the glyph atlas is full, some text or shapes are not drawn")
	}
}
