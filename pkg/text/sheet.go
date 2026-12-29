package text

import (
	"cmp"
	"slices"

	"github.com/cntunglam/gogpui/pkg/scene"
)

const minShelf = 8 // smallest leftover height worth keeping

// sheet is one square texture of an atlas.
type sheet struct {
	atlas      *Atlas
	kind       scene.AtlasKind
	depth      int // bytes per pixel
	limit      int // largest side
	size       int // side in pixels
	generation uint32
	entries    map[glyphKey]*glyphEntry
	shelves    []*shelf // from top to bottom, without gaps
	bottom     int      // first row below the shelves
	starved    bool     // the frame needs memory that other windows have
}

type glyphEntry struct {
	key  glyphKey
	x, y int
	bitmap
	shelf   *shelf
	counted uint64 // the last frame that counted its pixels
}

// shelf is a row of glyphs that is reused as a whole.
type shelf struct {
	y, h, x int // x is the first free column
	used    uint64
	glyphs  []*glyphEntry
}

func (s *sheet) clear() {
	clear(s.entries)
	s.shelves, s.bottom = nil, 0
}

// resize changes the size of the texture, which loses its content.
func (s *sheet) resize(size int) {
	s.atlas.system.atlasBytes += (size*size - s.size*s.size) * s.depth
	s.size = size
	s.generation++
}

// renew asks for a new texture and uploads every glyph into it.
func (s *sheet) renew() {
	s.generation++
	s.uploadAll()
}

func (s *sheet) uploadAll() {
	s.publish()
	for _, sh := range s.shelves {
		for _, e := range sh.glyphs {
			s.upload(e)
		}
	}
}

func (s *sheet) publish() {
	s.atlas.scene.Atlases[s.kind] = scene.AtlasState{Size: uint32(s.size), Generation: s.generation}
}

// add finds a place for a bitmap and uploads it. It returns nil if there is none.
func (s *sheet) add(key glyphKey, b bitmap) *glyphEntry {
	sh := s.place(b.w+1, b.h+1)
	if sh == nil {
		return nil
	}
	e := &glyphEntry{key: key, bitmap: b}
	s.put(e, sh)
	s.upload(e)
	return e
}

func (s *sheet) upload(e *glyphEntry) {
	sc := s.atlas.scene
	sc.Uploads = append(sc.Uploads, scene.AtlasUpload{
		Kind: s.kind,
		X:    uint32(e.x), Y: uint32(e.y), W: uint32(e.w + 1), H: uint32(e.h + 1), Pixels: e.pixels,
	})
}

// place returns a shelf with room for w by h pixels.
func (s *sheet) place(w, h int) *shelf {
	if w > s.limit || h > s.limit {
		return nil
	}
	for {
		if sh := s.free(w, h); sh != nil {
			return sh
		}
		if s.kind == scene.AtlasShapes && w <= s.size { // moving shapes leave many old tiles
			if sh := s.evict(h, s.atlas.frame-1); sh != nil {
				return sh
			}
		}
		if !s.grow(false) {
			break
		}
	}
	if w <= s.size {
		if sh := s.evict(h, s.atlas.frame); sh != nil {
			return sh
		}
	}
	for s.grow(true) {
		if sh := s.free(w, h); sh != nil {
			return sh
		}
	}
	return nil
}

// free returns a shelf with room that needs no other glyph to go.
func (s *sheet) free(w, h int) *shelf {
	if sh := s.shelfWithRoom(w, h, h+h/4); sh != nil {
		return sh
	}
	if w <= s.size && s.bottom+h <= s.size {
		sh := &shelf{y: s.bottom, h: h}
		s.shelves = append(s.shelves, sh)
		s.bottom += h
		return sh
	}
	return s.shelfWithRoom(w, h, s.size)
}

func (s *sheet) shelfWithRoom(w, h, tallest int) *shelf {
	for _, sh := range s.shelves {
		if sh.h >= h && sh.h <= tallest && sh.x+w <= s.size {
			return sh
		}
	}
	return nil
}

// grow doubles the texture if the budget allows it. With reclaim it takes memory
// from other windows.
func (s *sheet) grow(reclaim bool) bool {
	size := max(2*s.size, minAtlasSize)
	if size > s.limit {
		return false
	}
	system, added := s.atlas.system, (size*size-s.size*s.size)*s.depth
	first := s.size == 0 && s.depth == 1 // a window without text or shapes is useless
	if system.atlasBytes+added > maxAtlasBytes && !((reclaim || first) && system.reclaim(added, s.atlas)) && !first {
		s.starved = s.starved || reclaim
		return false
	}
	s.resize(size)
	s.uploadAll()
	return true
}

// shrink halves the texture if the glyphs of the last frame fit with room to
// spare. They have to be drawn and uploaded again.
func (s *sheet) shrink() bool {
	size := s.spare()
	if size == s.size {
		return false
	}
	s.clear()
	s.resize(size)
	return true
}

// spare returns the size that shrink would choose.
func (s *sheet) spare() int {
	rows, widest := 0, 0
	for _, sh := range s.shelves {
		if sh.used == s.atlas.frame {
			rows += sh.h
			for _, e := range sh.glyphs {
				widest = max(widest, e.w+1)
			}
		}
	}
	size := s.size / 2
	switch {
	case rows == 0:
		return 0
	case size < minAtlasSize || widest > size || 2*rows*5/4 > size,
		s.kind == scene.AtlasShapes && s.atlas.demand > sharpRoom(size),
		s.kind == scene.AtlasMonochrome && s.atlas.icons > sharpRoom(size):
		return s.size
	}
	return size
}

// repack moves the tiles that the last frame showed together, at the resolution
// of the next one if they are finer, and forgets the others.
func (s *sheet) repack() {
	var kept []*glyphEntry
	for _, e := range s.entries {
		if e.counted == s.atlas.frame {
			for tileLevel(e.key) < s.atlas.level {
				e.bitmap = halve(e.bitmap)
				e.key.sub++
			}
			kept = append(kept, e)
		}
	}
	slices.SortFunc(kept, func(a, b *glyphEntry) int { return cmp.Or(b.h-a.h, a.y-b.y, a.x-b.x) })
	s.clear()
	for _, e := range kept {
		if s.entries[e.key] != nil {
			continue
		}
		if sh := s.free(e.w+1, e.h+1); sh != nil {
			sh.used = s.atlas.frame
			s.put(e, sh)
		}
	}
	s.renew()
}

// put gives a glyph the next columns of a shelf.
func (s *sheet) put(e *glyphEntry, sh *shelf) {
	e.x, e.y, e.shelf = sh.x, sh.y, sh
	sh.x += e.w + 1
	sh.glyphs = append(sh.glyphs, e)
	s.entries[e.key] = e
}

// evict frees h rows from neighboring shelves that the current frame does not
// use. It picks the rows whose last use is the oldest.
func (s *sheet) evict(h int, frame uint64) *shelf {
	first, last, oldest := -1, 0, frame
	for i := range s.shelves {
		rows, used := 0, uint64(0)
		for j := i; j < len(s.shelves) && s.shelves[j].used < oldest; j++ {
			rows += s.shelves[j].h
			used = max(used, s.shelves[j].used)
			if j == len(s.shelves)-1 {
				rows += s.size - s.bottom
			}
			if rows >= h {
				first, last, oldest = i, j, used
				break
			}
		}
	}
	if first < 0 {
		return nil
	}
	free := &shelf{y: s.shelves[first].y}
	for _, sh := range s.shelves[first : last+1] {
		free.h += sh.h
		for _, e := range sh.glyphs {
			delete(s.entries, e.key)
		}
	}
	if last == len(s.shelves)-1 {
		free.h += s.size - s.bottom
		s.bottom = s.size
	}
	replacement := []*shelf{free}
	if rest := free.h - h; rest >= minShelf {
		free.h = h
		replacement = append(replacement, &shelf{y: free.y + h, h: rest})
	}
	s.shelves = slices.Replace(s.shelves, first, last+1, replacement...)
	return free
}
