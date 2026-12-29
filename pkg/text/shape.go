package text

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"unicode/utf16"
	"unsafe"

	"github.com/go-text/typesetting/bidi"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/segmenter"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

const (
	maxCacheBytes = 8 << 20  // of shaped lines that no recent frame used, and of paragraphs
	maxGrowth     = 32 << 20 // of a cache between two frames, before it drops older results
	maxFontSize   = 1e5
	maxStyles     = 1024 // fonts, styles, and limits to remember
)

// System shapes text for every window and remembers recent results. It must be
// used from one goroutine at a time, together with its atlases.
type System struct {
	shaper     shaping.HarfbuzzShaper
	segments   segmenter.Segmenter
	bidi       bidi.Paragraph
	faces      map[faceKey]*face
	installed  installed
	fonts      int // changes with installed
	lines      cache[lineKey, *Line]
	paragraphs cache[paragraphKey, *Paragraph]
	growing    growing
	atlasBytes int // texture memory of all atlases
	atlases    []*Atlas

	emoji       *face
	emojiOpened bool
	nextFace    uint32 // the last face.id

	limits       []Limits // by limitsID, without widths
	limitsIDs    map[Limits]uint32
	lastLimits   uint32
	typefaces    []typeface // by typefaceID
	typefaceIDs  map[Style]typefaceID
	lastTypeface typefaceID

	// Reused memory.
	parts    []span
	breaks   []cut
	runBytes []byte
}

// beginFrame drops old results that exceed the cache size. Whatever the last
// frame of every window used stays, as long as the windows draw in turn.
func (s *System) beginFrame() {
	if max(len(s.faces), len(s.typefaces), len(s.limits)) > maxStyles {
		s.forget()
	}
	s.lines.frameDrawn(uint64(len(s.atlases)))
	s.paragraphs.frameDrawn(uint64(len(s.atlases)))
}

type lineKey struct {
	styled
	context
}

// NewSystem returns an empty System.
func NewSystem() *System {
	s := &System{}
	s.forget()
	return s
}

// Line is one shaped line of text. Lengths are in points. It is read-only.
type Line struct {
	Width, Ascent, Descent float32

	key    lineKey
	size   float32 // of the largest font
	glyphs []glyph // from left to right
	stops  []stop
	turns  bool // part of the text runs from right to left

	levels      []uint8 // of the stops except the last, if turns
	rightToLeft bool    // the main direction
}

type glyph struct {
	face *face
	id   uint32
	at   int32 // byte offset of its text
	size float32
	x, y float32 // from the start of the baseline, y down
}

// stop is a grapheme, or the end of the line.
type stop struct {
	index, at int32   // UTF-16 and byte offsets
	x, end    float32 // where the grapheme begins and ends in reading direction
}

// Shape lays out text on one line.
func (s *System) Shape(text string, st Style) *Line {
	s.refresh()
	return s.line(styled{text: text, font: s.fontOf(st)}, context{})
}

// ShapeWithin is Shape for a part of a paragraph, whose main direction it takes.
func (s *System) ShapeWithin(paragraph, part string, st Style) *Line {
	s.refresh()
	return s.line(styled{text: part, font: s.fontOf(st)}, contextOf(paragraph))
}

func (s *System) line(t styled, c context) *Line {
	key := lineKey{t, c}
	if l, ok := s.lines.get(key); ok {
		return l
	}
	var l *Line
	if len(key.text) >= minGrowing {
		l = s.longLine(key)
	} else {
		l = s.shape(key)
	}
	s.lines.put(key, l, l.bytes())
	return l
}

// bytes estimates the memory of a line.
func (l *Line) bytes() int {
	return 256 + len(l.key.text) + len(l.key.runs) + len(l.glyphs)*int(unsafe.Sizeof(glyph{})) + len(l.stops)*int(unsafe.Sizeof(stop{})) + len(l.levels)
}

// fit makes the line high enough for a font.
func (l *Line) fit(fc *face, size float32) {
	l.size = max(l.size, size)
	if m, ok := fc.FontHExtents(); ok {
		scale := size / float32(fc.Upem())
		l.Ascent, l.Descent = max(l.Ascent, m.Ascender*scale), max(l.Descent, -m.Descender*scale)
	}
}

func (s *System) fitFonts(l *Line) {
	l.fit(s.mainFace(l.key.font), l.key.font.size)
	for i := range l.key.runs.len() {
		_, f := l.key.runs.at(i)
		l.fit(s.mainFace(f), f.size)
	}
}

func (s *System) shape(key lineKey) *Line {
	runes := []rune(key.text)
	l := &Line{key: key}
	s.fitFonts(l)
	if len(runes) == 0 {
		l.stops = []stop{{}}
		return l
	}

	offsets, n := make([]int, len(runes)), 0
	for at := range key.text {
		offsets[n] = at
		n++
	}
	starts := make([]bool, len(runes)) // where graphemes begin
	s.segments.Init(runes)
	for it := s.segments.GraphemeIterator(); it.Next(); {
		starts[it.Grapheme().Offset] = true
	}
	c := key.context
	if c.base == directionAuto {
		c = contextOf(key.text)
	}
	levels := s.levels(runes, c.base)
	l.turns, l.rightToLeft = levels != nil, c.base == rightToLeft
	spans := s.spans(key.styled, runes, offsets, starts, levels, c.japanese)
	if l.turns {
		reorder(spans)
	}
	edges := make([]edge, len(runes))
	var pen float64 // in points
	for _, p := range spans {
		pen = s.shapeSpan(l, p, runes, offsets, starts, edges, pen)
	}
	l.Width = float32(pen)

	index := int32(0)
	for i, r := range runes {
		if starts[i] {
			st := stop{index, int32(offsets[i]), edges[i].left, edges[i].right}
			if levels != nil && levels[i]%2 == 1 {
				st.x, st.end = st.end, st.x
			}
			l.stops = append(l.stops, st)
			if levels != nil {
				l.levels = append(l.levels, levels[i])
			}
		}
		index += int32(utf16.RuneLen(r))
	}
	end := l.Width
	if c.base == rightToLeft {
		end = 0
	}
	l.stops = append(l.stops, stop{index, int32(len(key.text)), end, end})
	return l
}

// edge is the space of a grapheme on the line.
type edge struct {
	left, right float32
	set         bool
}

var english = language.NewLanguage("en")

// shapeSpan adds the glyphs of a span to l, stores the space of each grapheme at
// its first character, and returns the end of the span.
func (s *System) shapeSpan(l *Line, p span, runes []rune, offsets []int, starts []bool, edges []edge, from float64) float64 {
	d := di.DirectionLTR
	if p.level%2 == 1 {
		d = di.DirectionRTL
	}
	sc := p.script
	if !sc.Strong() {
		sc = language.Latin
	}
	// Shaping at the font's own scale keeps advances exact at small sizes.
	upem := p.face.Upem()
	out := s.shaper.ShapeNoExtents(shaping.Input{
		Text: runes, RunStart: p.start, RunEnd: p.end, Direction: d,
		Face: p.face.Face, Size: fixed.I(int(upem)), Script: sc, Language: english,
	})
	// Positions add up in float64, because long lines exceed the range of fixed.Int26_6.
	scale := float64(p.size) / float64(upem)
	units := func(v fixed.Int26_6) float64 { return float64(v) / 64 }
	size, below, margin := p.size, float32(0), float32(0)
	if p.face.emoji != nil {
		var advance float32
		size, advance, below = emojiMetrics(p.size)
		scale = float64(advance) / float64(upem) // each picture is one em wide
		margin = (advance - size) / 2
	}
	points := func(v float64) float32 { return float32(from + v*scale) }
	var pen float64
	for i := 0; i < len(out.Glyphs); {
		first, begin := out.Glyphs[i].TextIndex(), pen
		n := out.Glyphs[i].RunesCount()
		for ; i < len(out.Glyphs) && out.Glyphs[i].TextIndex() == first; i++ {
			g := &out.Glyphs[i]
			if control(runes[first]) {
				if space, ok := p.face.NominalGlyph(' '); ok && runes[first] == '\t' {
					pen += tabSpaces * float64(p.face.HorizontalAdvance(space))
				}
				continue
			}
			if p.face.inked(g.GlyphID) {
				l.glyphs = append(l.glyphs, glyph{
					p.face, uint32(g.GlyphID), int32(offsets[first]), size,
					points(pen+units(g.XOffset)) + margin, below - float32(units(g.YOffset)*scale),
				})
			}
			pen += units(g.Advance)
		}
		// Characters merged into one glyph share its width.
		graphemes, k := 0, 0
		for r := first; r < first+n; r++ {
			if starts[r] {
				graphemes++
			}
		}
		if graphemes == 0 { // the rest of a grapheme
			r := first
			for r > p.start && !starts[r] {
				r--
			}
			edges[r].include(points(begin), points(pen))
		}
		for r := first; r < first+n; r++ {
			if !starts[r] {
				continue
			}
			from := k
			if d == di.DirectionRTL {
				from = graphemes - 1 - k
			}
			share := (pen - begin) / float64(graphemes)
			edges[r].include(points(begin+share*float64(from)), points(begin+share*float64(from+1)))
			k++
		}
	}
	return from + pen*scale
}

func (e *edge) include(left, right float32) {
	if e.set {
		left, right = min(left, e.left), max(right, e.right)
	}
	*e = edge{left, right, true}
}

// strongScript returns the script of the first letter, or Common.
func strongScript(runes []rune) language.Script {
	for _, r := range runes {
		if sc := language.LookupScript(r); sc.Strong() {
			return sc
		}
	}
	return language.Common
}

// stopAt returns the number of the grapheme that contains a UTF-16 offset.
func (l *Line) stopAt(utf16 int) int {
	i := sort.Search(len(l.stops), func(i int) bool { return int(l.stops[i].index) > utf16 })
	return max(i-1, 0)
}

// stopAtByte returns the number of the grapheme that contains a byte offset.
func (l *Line) stopAtByte(at int) int {
	i := sort.Search(len(l.stops), func(i int) bool { return int(l.stops[i].at) > at })
	return max(i-1, 0)
}

// XForIndex returns the caret position for a UTF-16 offset. An offset inside a
// character gives that character's start.
func (l *Line) XForIndex(utf16 int) float32 { return l.stops[l.stopAt(utf16)].x }

// IndexForX returns the UTF-16 offset of the caret position nearest to x.
func (l *Line) IndexForX(x float32) int {
	if l.turns {
		return l.indexInTurns(x)
	}
	i := sort.Search(len(l.stops), func(i int) bool { return l.stops[i].x >= x })
	if i == len(l.stops) || i > 0 && x-l.stops[i-1].x < l.stops[i].x-x {
		i--
	}
	return int(l.stops[i].index)
}

// indexInTurns finds the grapheme under x, and then its nearer side.
func (l *Line) indexInTurns(x float32) int {
	last := len(l.stops) - 1
	best, distance := last, float32(math.Inf(1))
	for i, st := range l.stops[:last] {
		d := max(min(st.x, st.end)-x, x-max(st.x, st.end), 0)
		if d < distance {
			best, distance = i, d
		}
	}
	if st := l.stops[best]; best < last && abs(x-st.end) < abs(x-st.x) {
		best++
	}
	return int(l.stops[best].index)
}

func abs(v float32) float32 { return max(v, -v) }

// Interval is a horizontal part of a line, in points.
type Interval struct{ Left, Right float32 }

// Selection appends the parts of the line that show the text between two UTF-16
// offsets to out, from left to right.
func (l *Line) Selection(out []Interval, start, end int) []Interval {
	return l.intervals(out, l.stopAt(start), l.stopAt(end))
}

// intervals returns the space of the graphemes from first up to end.
func (l *Line) intervals(out []Interval, first, end int) []Interval {
	if first >= end {
		return out
	}
	if !l.turns {
		return append(out, Interval{l.stops[first].x, l.stops[end].x})
	}
	old := len(out)
	for _, st := range l.stops[first:end] {
		out = append(out, Interval{min(st.x, st.end), max(st.x, st.end)})
	}
	found := out[old:]
	slices.SortFunc(found, func(a, b Interval) int { return cmp.Compare(a.Left, b.Left) })
	n := 0
	for _, v := range found[1:] {
		if v.Left <= found[n].Right+roundingSlack {
			found[n].Right = max(found[n].Right, v.Right)
		} else {
			n++
			found[n] = v
		}
	}
	return out[:old+n+1]
}
