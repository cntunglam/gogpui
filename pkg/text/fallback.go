package text

import (
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/language"
)

// preferred lists families that fit the look of the system, by script. Other
// installed fonts follow.
var preferred = map[language.Script][]string{
	language.Arabic:     {"SF Arabic", "Geeza Pro"},
	language.Bengali:    {"Kohinoor Bangla"},
	language.Devanagari: {"Kohinoor Devanagari"},
	language.Han:        {"PingFang SC", "Hiragino Sans GB", "Hiragino Sans"},
	language.Hangul:     {"Apple SD Gothic Neo"},
	language.Hebrew:     {"SF Hebrew", "Arial Hebrew"},
	language.Hiragana:   {"Hiragino Kaku Gothic ProN", "Hiragino Sans"},
	language.Katakana:   {"Hiragino Kaku Gothic ProN", "Hiragino Sans"},
	language.Tamil:      {"Tamil Sangam MN"},
	language.Telugu:     {"Kohinoor Telugu"},
	language.Thai:       {"Thonburi"},
}

// installed finds fonts of the operating system.
type installed struct {
	dir    string
	ready  func()
	search searchState
	result *atomic.Pointer[fontscan.FontMap] // set once by the search
	fonts  map[*font.Font]*Font
	opened map[string]bool // families that openFamily has seen
}

type searchState uint8

const (
	searchOff     searchState = iota // UseInstalledFonts was not called
	searchIdle                       // nothing needed a font yet
	searchRunning                    // text may show boxes
	searchDone
)

// UseInstalledFonts lets text use the fonts of the operating system. The first
// text that needs one starts a search in the background, which keeps its index in
// dir. Text drawn before its end shows Inter, with boxes for letters that Inter
// lacks. Then ready is called from another goroutine, and text drawn afterwards
// is complete.
func (s *System) UseInstalledFonts(dir string, ready func()) {
	s.installed = installed{
		dir: dir, ready: ready, search: searchIdle,
		result: new(atomic.Pointer[fontscan.FontMap]), fonts: map[*font.Font]*Font{}, opened: map[string]bool{},
	}
	s.fonts++
	s.forget()
}

var hideOnce sync.Once

// UseBundledFonts undoes UseInstalledFonts. Text shows only Inter, without emoji.
func (s *System) UseBundledFonts() {
	s.installed = installed{}
	s.fonts++
	s.forget()
}

// lastResortPath is a font that has a box for every character.
const lastResortPath = "/System/Library/Fonts/LastResort.otf"

// hideFonts keeps the search from finding the font of boxes, and from loading the
// emoji font, which emojiFont reads in small parts.
func hideFonts(dir string) {
	hideOnce.Do(func() {
		all, _ := fontscan.SystemFonts(quiet{}, dir) // shares its sets of characters with every FontMap
		for _, fp := range all {
			if fp.Location.File != emojiPath && fp.Location.File != lastResortPath {
				continue
			}
			for r := range rune(unicode.MaxRune + 1) {
				fp.Runes.Delete(r)
			}
		}
	})
}

type quiet struct{}

func (quiet) Printf(string, ...any) {}

// fontMap returns the installed fonts, or nil while they are not known.
func (s *System) fontMap() *fontscan.FontMap {
	in := &s.installed
	if in.search == searchIdle {
		in.search = searchRunning
		dir, ready, result := in.dir, in.ready, in.result
		go func() {
			m := fontscan.NewFontMap(quiet{})
			if err := m.UseSystemFonts(dir); err != nil {
				slog.Warn("text: cannot list the installed fonts", "error", err)
			}
			hideFonts(dir)
			result.Store(m)
			ready()
		}()
	}
	if in.result == nil {
		return nil
	}
	return in.result.Load()
}

// refresh forgets text that was shaped before the installed fonts were known.
func (s *System) refresh() {
	if s.installed.search == searchRunning && s.installed.result.Load() != nil {
		s.installed.search = searchDone
		s.fonts++
		s.forget()
	}
}

// Fonts returns a number that changes when the same text can look different, as
// installed fonts became known.
func (s *System) Fonts() int { s.refresh(); return s.fonts }

// Searching reports whether text was shaped that waits for installed fonts.
func (s *System) Searching() bool { return s.installed.search == searchRunning }

// forget drops everything that was derived from styles and texts.
func (s *System) forget() {
	s.lines = newCache[lineKey, *Line]()
	s.paragraphs = newCache[paragraphKey, *Paragraph]()
	s.growing = growing{}
	s.faces = map[faceKey]*face{}
	s.typefaces, s.typefaceIDs, s.lastTypeface = nil, map[Style]typefaceID{}, 0
	s.limits, s.limitsIDs = nil, map[Limits]uint32{}
}

func aspect(st Style) font.Aspect {
	a := font.Aspect{Style: font.StyleNormal, Weight: font.Weight(st.Weight), Stretch: font.StretchNormal}
	if st.Italic {
		a.Style = font.StyleItalic
	}
	return a
}

func (s *System) installedFace(f *font.Face, w Weight) *face {
	known := s.installed.fonts[f.Font]
	if known == nil {
		known = &Font{font: f.Font}
		s.installed.fonts[f.Font] = known
	}
	return s.face(known, w)
}

// findFace returns the face for a style.
func (s *System) findFace(st Style) *face {
	if st.Font != nil {
		return s.face(st.Font, st.Weight)
	}
	if st.Family != "" {
		if m := s.fontMap(); m != nil {
			if f := s.resolve(m, 'a', st, language.Latin, st.Family); f != nil {
				if s.familyOf(m, f.Font) == font.NormalizeFamily(st.Family) {
					return s.installedFace(f, st.Weight)
				}
			}
		}
	}
	return s.bundledFace(st)
}

// noCharacters stands in for the characters of a font.
type noCharacters struct{}

func (noCharacters) Iter() font.CmapIter          { return noCharacters{} }
func (noCharacters) Lookup(rune) (font.GID, bool) { return 0, false }
func (noCharacters) Next() bool                   { return false }
func (noCharacters) Char() (rune, font.GID)       { return 0, 0 }

// openFamily opens the variable fonts of a family before the search does, which
// loads all of their weights. Fonts that are found by their characters alone are
// loaded by the search.
func (s *System) openFamily(m *fontscan.FontMap, family string) {
	family = font.NormalizeFamily(family)
	if s.installed.opened[family] {
		return
	}
	s.installed.opened[family] = true
	for _, at := range m.FindSystemFonts(family) {
		loaded := func(f *font.Font) bool { return m.FontLocation(f) == at }
		if at.Index != 0 || slices.ContainsFunc(slices.Collect(maps.Keys(s.installed.fonts)), loaded) {
			continue
		}
		f := openVariable(at.File)
		if f == nil {
			continue
		}
		f.family = family
		s.installed.fonts[f.font] = f
		// The search finds the font at its place in the list of files. The entry that
		// AddFace appends has no family and no characters, so it is never chosen.
		characters := f.font.Cmap
		f.font.Cmap = noCharacters{}
		m.AddFace(font.NewFace(f.font), at, font.Description{
			Aspect: font.Aspect{Style: font.StyleNormal, Weight: font.WeightNormal, Stretch: font.StretchNormal},
		})
		f.font.Cmap = characters
	}
}

func (s *System) familyOf(m *fontscan.FontMap, f *font.Font) string {
	if known := s.installed.fonts[f]; known != nil && known.family != "" {
		return known.family
	}
	family, _ := m.FontMetadata(f)
	return family
}

// resolve returns an installed font with a character. Others follow the families.
func (s *System) resolve(m *fontscan.FontMap, r rune, st Style, sc language.Script, families ...string) *font.Face {
	for _, family := range families {
		s.openFamily(m, family)
	}
	m.SetScript(sc)
	m.SetQuery(fontscan.Query{Families: families, Aspect: aspect(st)})
	return m.ResolveFace(r)
}

func (s *System) bundledFace(st Style) *face {
	if st.Italic {
		return s.face(interItalic(), st.Weight)
	}
	return s.face(inter(), st.Weight)
}

// fallback returns a face that has the characters of a grapheme, which the face
// of the style lacks. sc is the script of the text around it. It returns nil if
// there is none.
func (s *System) fallback(grapheme []rune, st Style, sc language.Script, japanese bool) *face {
	if fc := s.bundledFace(st); fc.has(grapheme) {
		return fc
	}
	m := s.fontMap()
	if m == nil {
		return nil
	}
	look := sc
	if japanese && sc == language.Han {
		look = language.Hiragana
	}
	var families []string
	if st.Family != "" {
		families = append(families, st.Family) // which can lack Latin letters
	}
	families = append(families, preferred[look]...)
	if look != sc { // Chinese characters that Japanese fonts lack
		families = append(families, preferred[sc]...)
	}
	families = append(families, fontscan.SansSerif)
	for _, r := range grapheme {
		if invisible(r) {
			continue
		}
		if f := s.resolve(m, r, st, sc, families...); f != nil {
			if fc := s.installedFace(f, st.Weight); fc.has(grapheme) && fc.draws(r) {
				return fc
			}
		}
	}
	return s.emojiFor(grapheme)
}

// span is a part of a text that is shaped in one step.
type span struct {
	start, end int // in runes
	face       *face
	size       float32
	level      uint8 // odd from right to left
	script     language.Script
}

// emojiFor returns the color font if it has a picture for a grapheme, or nil.
func (s *System) emojiFor(grapheme []rune) *face {
	half := func(r rune) bool { return unicode.Is(unicode.Regional_Indicator, r) }
	if half(grapheme[0]) && !slices.ContainsFunc(grapheme[1:], half) {
		return nil // one letter of a flag
	}
	if fc := s.openEmoji(); fc != nil {
		if _, ok := fc.NominalGlyph(grapheme[0]); ok {
			return fc
		}
	}
	return nil
}

// plain reports whether a character belongs to Latin text, which includes
// Vietnamese, or to text of any script.
func plain(r rune) bool {
	return r < 0x250 || 0x300 <= r && r < 0x370 || 0x1e00 <= r && r < 0x1f00 || 0x2000 <= r && r < 0x2070
}

// scripts finds the script to which a sign belongs, such as a bracket.
type scripts struct {
	next   int // the first letter of another script than Latin after the last sign
	before language.Script
}

func (s *scripts) find(runes []rune, start, end int) language.Script {
	letter := func(r rune) language.Script {
		if sc := strongScript([]rune{r}); sc != language.Latin {
			return sc
		}
		return language.Common
	}
	if s.next < end {
		if s.next > 0 && s.next < start {
			s.before = letter(runes[s.next])
		}
		from := s.next
		for s.next = end; s.next < len(runes) && letter(runes[s.next]) == language.Common; s.next++ {
		}
		for i := start - 1; i >= from; i-- {
			if sc := letter(runes[i]); sc != language.Common {
				s.before = sc
				break
			}
		}
	}
	if s.next < len(runes) {
		return letter(runes[s.next])
	}
	if s.before != 0 {
		return s.before
	}
	if r := runes[start]; 0x3000 <= r && r <= 0x303f || 0xff00 <= r && r <= 0xffef {
		return language.Han
	}
	return language.Common
}

// spans divides a text into parts of one font, direction, and script, in logical
// order. starts marks where graphemes begin, offsets are the bytes of runes.
func (s *System) spans(t styled, runes []rune, offsets []int, starts []bool, levels []uint8, japanese bool) []span {
	out := s.parts[:0]
	if t.runs == "" && levels == nil && !slices.ContainsFunc(runes, func(r rune) bool { return !plain(r) }) {
		if main := s.mainFace(t.font); main.has(runes) {
			s.parts = append(out, span{0, len(runes), main, t.font.size, 0, language.Latin})
			return s.parts
		}
	}
	var fallback *face // the last one
	var around scripts
	font, fontEnd := t.fontAt(0)
	for i := 0; i < len(runes); {
		end := i + 1
		for end < len(runes) && !starts[end] {
			end++
		}
		if offsets[i] >= fontEnd {
			font, fontEnd = t.fontAt(offsets[i])
			fallback = nil
		}
		grapheme, main := runes[i:end], s.mainFace(font)
		p := span{i, end, main, font.size, 0, strongScript(runes[i:end])}
		if levels != nil {
			p.level = levels[i]
		}
		var emoji *face
		if isEmoji(grapheme) {
			emoji = s.emojiFor(grapheme)
		}
		if emoji != nil {
			p.face, p.script = emoji, language.Common
		} else if !main.has(grapheme) {
			if fallback == nil || !fallback.has(grapheme) {
				sc := p.script
				if sc == language.Common {
					sc = around.find(runes, i, end)
				}
				f := s.fallback(grapheme, s.typefaces[font.typeface].Style, sc, japanese)
				if f != nil && f.emoji != nil {
					p.face, p.script = f, language.Common
				} else if f != nil {
					fallback = f
				}
			}
			if p.face == main && fallback != nil && fallback.has(grapheme) {
				p.face = fallback
			}
		}
		if n := len(out); n > 0 {
			last := &out[n-1]
			joins := last.script == p.script || last.script == language.Common || p.script == language.Common
			if joins && last.face == p.face && last.size == p.size && last.level == p.level {
				last.end = end
				if last.script == language.Common {
					last.script = p.script
				}
				i = end
				continue
			}
		}
		out = append(out, p)
		i = end
	}
	s.parts = out
	return out
}
