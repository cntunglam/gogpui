package text

import "container/list"

// cache keeps the entries that recent frames used, and older ones while they fit
// into maxCacheBytes. Growth by maxGrowth counts as a frame, for text that no
// window draws.
type cache[K comparable, V any] struct {
	entries map[K]*list.Element
	recent  list.List // of *cached[K, V], most recently used first
	bytes   int
	added   int // since the last trim, with a limit for each entry
	grown   int // the bytes added since the last trim
	between int // the bytes added since a window drew
	drawn   int // about the most of them in recent frames
	frame   uint64
}

type cached[K comparable, V any] struct {
	key   K
	value V
	bytes int
	frame uint64 // when it was last used
	gone  bool   // from the cache
}

func newCache[K comparable, V any]() cache[K, V] {
	return cache[K, V]{entries: map[K]*list.Element{}}
}

func (c *cache[K, V]) get(key K) (v V, ok bool) {
	e := c.entries[key]
	if e == nil {
		return v, false
	}
	return c.use(e.Value.(*cached[K, V]), e), true
}

func (c *cache[K, V]) use(entry *cached[K, V], e *list.Element) V {
	c.recent.MoveToFront(e)
	entry.frame = c.frame
	return entry.value
}

func (c *cache[K, V]) put(key K, v V, bytes int) {
	c.entries[key] = c.recent.PushFront(&cached[K, V]{key: key, value: v, bytes: bytes, frame: c.frame})
	c.bytes += bytes
	// A frame can use a few very large entries, which have to last until the next one.
	c.added += min(bytes, maxGrowth/16)
	c.between += bytes
	if c.grown += bytes; c.added > maxGrowth || c.grown > max(8*maxGrowth, 4*bytes, c.drawn) {
		c.trim(1)
	}
}

// frameDrawn trims the cache after a frame. What such a frame adds has room in the next
// ones, within reason.
func (c *cache[K, V]) frameDrawn(keep uint64) {
	c.drawn = min(max(c.between, c.drawn-c.drawn/64), 32*maxGrowth)
	c.between = 0
	c.trim(keep)
}

// trim starts the next frame and drops the oldest entries above the limit, except
// those used in the last keep frames.
func (c *cache[K, V]) trim(keep uint64) {
	c.frame++
	c.added, c.grown = 0, 0
	for c.bytes > maxCacheBytes {
		oldest := c.recent.Back()
		entry := oldest.Value.(*cached[K, V])
		if entry.frame+keep >= c.frame {
			return
		}
		c.recent.Remove(oldest)
		entry.gone = true
		delete(c.entries, entry.key)
		c.bytes -= entry.bytes
	}
}
