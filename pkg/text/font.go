// Package text shapes text and keeps rasterized glyphs in atlases.
package text

import (
	"bytes"
	"fmt"
	"slices"
	"unicode"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"golang.org/x/text/unicode/norm"
)

// Font is a parsed font file. It is safe for concurrent use.
type Font struct {
	font   *font.Font
	varied *variedFont // nil if the parsed font has everything
	family string      // set for fonts that the search does not name
	boost  float32     // factor for weights, or 0
}

// ParseFont reads a TrueType or OpenType font. The font keeps using data, which
// must not change afterwards.
func ParseFont(data []byte) (*Font, error) {
	file, size := bytes.NewReader(data), int64(len(data))
	if f, err := parseVariable(file, size, data); f != nil && err == nil {
		return f, nil
	}
	face, err := parseFace(file, size, data)
	if err != nil {
		return nil, fmt.Errorf("text: %w", err)
	}
	return &Font{font: face.Font}, nil
}

// Weight is the thickness of letters, from 1 to 1000.
type Weight uint16

const (
	WeightThin       Weight = 100
	WeightExtraLight Weight = 200
	WeightLight      Weight = 300
	WeightNormal     Weight = 400
	WeightMedium     Weight = 500
	WeightSemibold   Weight = 600
	WeightBold       Weight = 700
	WeightExtraBold  Weight = 800
	WeightBlack      Weight = 900
)

// Style selects how text is drawn. The zero values of the other fields mean
// Inter in normal weight.
type Style struct {
	Size   float32 // in points
	Family string  // a bundled or installed font family
	Font   *Font   // takes the place of Family
	Weight Weight
	Italic bool // not used with Font
}

// usable replaces values that cannot be drawn, and gives equal styles one form.
func (st Style) usable() Style {
	if !(st.Size > 0) {
		st.Size = 0
	}
	st.Size = min(st.Size, maxFontSize)
	if st.Weight == 0 {
		st.Weight = WeightNormal
	}
	st.Weight = min(st.Weight, 1000)
	if st.Font != nil {
		st.Family, st.Italic = "", false
	} else if st.Family == Inter {
		st.Family = ""
	}
	return st
}

// face is a font at one weight.
type face struct {
	*font.Face
	varied   *variedFont
	outlines map[font.GID]font.GlyphOutline // some of those that varied has read
	id       uint32                         // unique in its System
	drawn    []inkState                     // by glyph
	emoji    *emojiFont                     // nil for fonts with outlines
}

type inkState uint8

const (
	inkUnknown inkState = iota
	inkNone
	inkSome
)

// ink returns what is known about a glyph.
func (fc *face) ink(id font.GID) *inkState {
	if int(id) >= len(fc.drawn) {
		fc.drawn = append(fc.drawn, make([]inkState, int(id)+1-len(fc.drawn))...)
	}
	return &fc.drawn[id]
}

// draws reports whether the glyph of a character has anything to draw. Fonts can
// have pictures that this package does not support.
func (fc *face) draws(r rune) bool {
	id, ok := fc.NominalGlyph(r)
	return ok && (unicode.IsSpace(r) || fc.inked(id))
}

// inked reports whether a glyph has anything to draw. A picture counts until
// reading it has failed.
func (fc *face) inked(id font.GID) bool {
	known := fc.ink(id)
	if fc.emoji != nil {
		return *known != inkNone
	}
	if *known == inkUnknown {
		*known = inkNone
		if o, ok := fc.outline(id); ok {
			if _, _, _, _, visible := outlineBounds(&o); visible {
				*known = inkSome
			}
		}
	}
	return *known == inkSome
}

type faceKey struct {
	font   *font.Font
	weight Weight
}

var (
	weightAxis  = opentype.MustNewTag("wght")
	opticalAxis = opentype.MustNewTag("opsz")
)

const textOpticalSize = 14 // selects the drawing of letters for running text

// face returns a font at a weight, which matters only for variable fonts.
func (s *System) face(f *Font, w Weight) *face {
	key := faceKey{f.font, w}
	fc := s.faces[key]
	if fc == nil {
		s.nextFace++
		fc = &face{Face: font.NewFace(f.font), varied: f.varied, id: s.nextFace}
		value := float32(w)
		if f.boost > 0 {
			value *= f.boost
		}
		fc.SetVariations([]font.Variation{{Tag: weightAxis, Value: value}, {Tag: opticalAxis, Value: textOpticalSize}})
		s.faces[key] = fc
	}
	return fc
}

// has reports whether the face can draw all of the characters. Letters count in
// their composed form, which the shaper uses too.
func (fc *face) has(runes []rune) bool {
	if s := string(runes); !norm.NFC.IsNormalString(s) {
		runes = []rune(norm.NFC.String(s))
	}
	return !slices.ContainsFunc(runes, func(r rune) bool {
		if invisible(r) {
			return false
		}
		_, ok := fc.NominalGlyph(r)
		return !ok
	})
}

// control reports whether a character is a control code or a separator of lines,
// which have no glyph. A tab is as wide as tabSpaces spaces, the others take no
// space.
func control(r rune) bool { return r < ' ' || 0x7f <= r && r <= 0x9f || r == 0x2028 || r == 0x2029 }

const tabSpaces = 4

// invisible reports whether a character only affects its neighbors, or controls
// layout, so that a font needs no glyph for it.
func invisible(r rune) bool {
	switch {
	case control(r), r == 0xad, r == 0x34f, r == 0x61c, r == 0xfeff:
		return true
	case 0x200b <= r && r <= 0x200f, 0x202a <= r && r <= 0x202e, 0x2060 <= r && r <= 0x206f:
		return true
	case 0xfe00 <= r && r <= 0xfe0f, 0xe0000 <= r && r <= 0xe0fff:
		return true
	}
	return false
}
