package text

import (
	"bytes"
	"encoding/binary"
	"io"
	"log/slog"
	"os"
	"sync"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// variedFont reads how weights change the glyphs of a variable font, one glyph at
// a time. These changes take most of the memory of a parsed font. Damage in the changes
// of one glyph affects only that glyph.
type variedFont struct {
	file                   io.ReaderAt
	glyf, loca, gvar, hmtx section
	glyphs                 int
	metrics                int  // glyphs with an own advance in hmtx
	longLoca, longGvar     bool // the size of offsets
	changes                int64
	head, hhea, fvar       []byte
	shared                 []byte // tuples used by several glyphs
	sharedCount, axes      uint16
	warn                   sync.Once
}

// section is the place of a table in a file.
type section struct{ at, size int64 }

func (s section) read(file io.ReaderAt, at, n int64) ([]byte, bool) {
	if at < 0 || n < 0 || at+n > s.size {
		return nil, false
	}
	b := make([]byte, n)
	if n == 0 {
		return b, true
	}
	got, _ := file.ReadAt(b, s.at+at)
	return b, got == len(b)
}

const (
	maxTables     = 256
	maxSmallTable = 1 << 16 // of a table that is kept
	gvarHeader    = 20
)

// openVaried returns nil for fonts that the parser reads in full. gvarTag is the
// place of the tag that hides the changes from the parser.
func openVaried(file io.ReaderAt, size int64) (v *variedFont, gvarTag int64, hvar section) {
	be := binary.BigEndian
	all := section{0, size}
	intro, ok := all.read(file, 0, 12)
	if !ok || opentype.Tag(be.Uint32(intro)) != opentype.TrueType {
		return nil, 0, section{}
	}
	n := int64(be.Uint16(intro[4:]))
	directory, ok := all.read(file, 12, 16*n)
	if !ok || n > maxTables {
		return nil, 0, section{}
	}
	places := map[string]section{}
	for i := int64(0); i < n; i++ {
		e := directory[16*i:]
		s := section{int64(be.Uint32(e[8:])), int64(be.Uint32(e[12:]))}
		if s.at+s.size > size {
			return nil, 0, section{}
		}
		tag := string(e[:4])
		if _, twice := places[tag]; twice {
			return nil, 0, section{}
		}
		places[tag] = s
		if tag == "gvar" {
			gvarTag = 12 + 16*i
		}
	}
	// Without HVAR, widths follow from the changes, and without GPOS the places of
	// accents do.
	for _, tag := range []string{"gvar", "glyf", "loca", "hmtx", "head", "hhea", "maxp", "fvar", "HVAR", "GPOS"} {
		if places[tag].size == 0 {
			return nil, 0, section{}
		}
	}
	if places["CFF "].size+places["CFF2"].size != 0 {
		return nil, 0, section{}
	}
	small := func(tag string, least int64) []byte {
		if s := places[tag]; s.size >= least && s.size <= maxSmallTable {
			b, _ := s.read(file, 0, s.size)
			return b
		}
		return nil
	}
	v = &variedFont{
		file: file, glyf: places["glyf"], loca: places["loca"], gvar: places["gvar"], hmtx: places["hmtx"],
		head: small("head", 54), hhea: small("hhea", 36), fvar: small("fvar", 16),
	}
	maxp := small("maxp", 6)
	g, ok := v.gvar.read(file, 0, gvarHeader)
	if v.head == nil || v.hhea == nil || v.fvar == nil || maxp == nil || !ok {
		return nil, 0, section{}
	}
	v.glyphs, v.metrics = int(be.Uint16(maxp[4:])), int(be.Uint16(v.hhea[34:]))
	v.longLoca, v.longGvar = be.Uint16(v.head[50:]) == 1, be.Uint16(g[14:])&1 != 0
	v.axes, v.sharedCount, v.changes = be.Uint16(g[4:]), be.Uint16(g[6:]), int64(be.Uint32(g[16:]))
	v.shared, ok = v.gvar.read(file, int64(be.Uint32(g[8:])), 2*int64(v.axes)*int64(v.sharedCount))
	if !ok || int(be.Uint16(g[12:])) != v.glyphs || v.axes != be.Uint16(v.fvar[8:]) {
		return nil, 0, section{}
	}
	if !v.rises(v.loca, 0, v.longLoca, v.glyf.size) || !v.rises(v.gvar, gvarHeader, v.longGvar, v.gvar.size-v.changes) ||
		v.metrics > v.glyphs || v.hmtx.size < 4*int64(v.metrics)+2*int64(v.glyphs-v.metrics) {
		return nil, 0, section{}
	}
	be.PutUint16(v.head[50:], 1) // long offsets in the fonts that outline builds
	return v, gvarTag, places["HVAR"]
}

// rises reports whether a list of offsets divides a table into parts that do not
// overlap, which limits what a glyph with many components can read.
func (v *variedFont) rises(offsets section, first int64, long bool, size int64) bool {
	width := int64(2)
	if long {
		width = 4
	}
	b, ok := offsets.read(v.file, first, width*int64(v.glyphs+1))
	if !ok {
		return false
	}
	last := int64(0)
	for ; len(b) > 0; b = b[width:] {
		at := offset(b, long)
		if at < last || at > size {
			return false
		}
		last = at
	}
	return true
}

// offset reads a place in a table. Short ones count pairs of bytes.
func offset(b []byte, long bool) int64 {
	if long {
		return int64(binary.BigEndian.Uint32(b))
	}
	return 2 * int64(binary.BigEndian.Uint16(b))
}

// complete reports whether the parser needs the changes for nothing but outlines.
func (v *variedFont) complete(f *font.Font, hvar section) bool {
	b, ok := hvar.read(v.file, 0, hvar.size)
	if _, _, err := tables.ParseHVAR(b); !ok || err != nil || f.GPOS.Lookups == nil {
		return false
	}
	// The shaper places Hebrew marks by outlines if the font has no rules for them.
	if _, hebrew := f.NominalGlyph('א'); hebrew {
		return f.GPOS.FindScript(opentype.MustNewTag("hebr")) >= 0
	}
	return true
}

// part returns the bytes of a glyph in a table that a list of offsets divides.
func (v *variedFont) part(table section, base int64, offsets section, first int64, long bool, id int) ([]byte, bool) {
	width := int64(2)
	if long {
		width = 4
	}
	b, ok := offsets.read(v.file, first+width*int64(id), 2*width)
	if !ok {
		return nil, false
	}
	start, end := offset(b, long), offset(b[width:], long)
	return table.read(v.file, base+start, end-start)
}

// metric returns the advance and the left side of a glyph in the form of hmtx.
func (v *variedFont) metric(id int) []byte {
	out := make([]byte, 4)
	if v.metrics == 0 {
		return out
	}
	if id < v.metrics {
		if b, ok := v.hmtx.read(v.file, 4*int64(id), 4); ok {
			return b
		}
		return out
	}
	if b, ok := v.hmtx.read(v.file, 4*int64(v.metrics-1), 2); ok {
		copy(out, b)
	}
	if b, ok := v.hmtx.read(v.file, 4*int64(v.metrics)+2*int64(id-v.metrics), 2); ok {
		copy(out[2:], b)
	}
	return out
}

// components calls f with the place of each glyph number in a composite glyph.
func components(glyph []byte, f func(number []byte)) {
	const (
		words, scale, more, twoScales, matrix = 1, 8, 0x20, 0x40, 0x80
		header                                = 10
	)
	be := binary.BigEndian
	if len(glyph) < header || int16(be.Uint16(glyph)) >= 0 {
		return
	}
	for glyph = glyph[header:]; len(glyph) >= 4; {
		flags := be.Uint16(glyph)
		f(glyph[2:4])
		n := 6
		if flags&words != 0 {
			n += 2
		}
		switch {
		case flags&scale != 0:
			n += 2
		case flags&twoScales != 0:
			n += 4
		case flags&matrix != 0:
			n += 8
		}
		if flags&more == 0 || n > len(glyph) {
			return
		}
		glyph = glyph[n:]
	}
}

// outline returns a glyph at a place on the axes. It lets the parser read a font
// that has only this glyph and its components.
func (v *variedFont) outline(id font.GID, coords []font.VarCoord) (font.GlyphOutline, bool) {
	be := binary.BigEndian
	if int(id) >= v.glyphs {
		return font.GlyphOutline{}, false
	}
	var glyf, hmtx, changes []byte
	loca, offsets := make([]byte, 4), make([]byte, 4)
	ids, numbers := []int{int(id)}, map[int]uint16{int(id): 0}
	for i := 0; i < len(ids); i++ {
		glyph, ok := v.part(v.glyf, 0, v.loca, 0, v.longLoca, ids[i])
		change, changed := v.part(v.gvar, v.changes, v.gvar, gvarHeader, v.longGvar, ids[i])
		if !ok || !changed {
			return font.GlyphOutline{}, false
		}
		components(glyph, func(number []byte) {
			old := int(be.Uint16(number))
			if old >= v.glyphs {
				be.PutUint16(number, 0xffff)
				return
			}
			short, known := numbers[old]
			if !known {
				short = uint16(len(ids))
				numbers[old] = short
				ids = append(ids, old)
			}
			be.PutUint16(number, short)
		})
		glyf, changes, hmtx = append(glyf, glyph...), append(changes, change...), append(hmtx, v.metric(ids[i])...)
		loca, offsets = be.AppendUint32(loca, uint32(len(glyf))), be.AppendUint32(offsets, uint32(len(changes)))
	}

	n := uint16(len(ids))
	first := uint32(gvarHeader + len(offsets))
	gvar := be.AppendUint32(nil, 1<<16)
	gvar = be.AppendUint16(be.AppendUint16(gvar, v.axes), v.sharedCount)
	gvar = be.AppendUint16(be.AppendUint32(gvar, first), n)
	gvar = be.AppendUint32(be.AppendUint16(gvar, 1), first+uint32(len(v.shared)))
	gvar = append(append(append(gvar, offsets...), v.shared...), changes...)
	hhea := bytes.Clone(v.hhea)
	be.PutUint16(hhea[34:], n)
	table := func(tag string, content []byte) opentype.Table {
		return opentype.Table{Tag: opentype.MustNewTag(tag), Content: content}
	}
	parsed, err := font.ParseTTF(bytes.NewReader(opentype.WriteOpentype([]opentype.Table{
		table("cmap", emptyCmap), table("fvar", v.fvar), table("glyf", glyf), table("gvar", gvar), table("head", v.head),
		table("hhea", hhea), table("hmtx", hmtx), table("loca", loca), table("maxp", be.AppendUint16([]byte{0, 0, 0x50, 0}, n)),
	}, opentype.TrueType)))
	if err != nil {
		return font.GlyphOutline{}, false
	}
	parsed.SetCoords(coords)
	return parsed.GlyphDataOutline(0)
}

// maxOutlines is how many shapes of glyphs a face keeps.
const maxOutlines = 64

// emptyCmap maps no characters.
var emptyCmap = []byte{
	0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12,
	0, 12, 0, 0, 0, 0, 0, 16, 0, 0, 0, 0, 0, 0, 0, 0,
}

// outline returns the shape of a glyph at the weight of the face.
func (fc *face) outline(id font.GID) (font.GlyphOutline, bool) {
	if fc.varied != nil {
		if o, ok := fc.outlines[id]; ok { // one glyph is drawn at several places in a pixel
			return o, true
		}
		if o, ok := fc.varied.outline(id, fc.Coords()); ok {
			if fc.outlines == nil {
				fc.outlines = map[font.GID]font.GlyphOutline{}
			} else if len(fc.outlines) >= maxOutlines {
				clear(fc.outlines)
			}
			fc.outlines[id] = o
			return o, true
		}
		fc.varied.warn.Do(func() { slog.Warn("text: cannot read the weights of a font") })
	}
	return fc.GlyphDataOutline(id)
}

// hidden is a font file with one tag blanked, so that the parser skips its table.
type hidden struct {
	io.ReaderAt
	tag int64
}

func (h hidden) ReadAt(b []byte, at int64) (int, error) {
	n, err := h.ReaderAt.ReadAt(b, at)
	for i := max(h.tag, at); i < min(h.tag+4, at+int64(n)); i++ {
		b[i-at] = 0
	}
	return n, err
}

// inMemory lets the parser use the tables in place.
type inMemory struct {
	*io.SectionReader
	data []byte
}

func (m inMemory) Slice(start, end int64) ([]byte, error) {
	if start < 0 || end < start || end > int64(len(m.data)) {
		return nil, io.ErrUnexpectedEOF
	}
	return m.data[start:end:end], nil
}

// parseVariable reads a variable font whose weights stay in the file. It returns nil
// for other fonts. data is the content of the file if it is in memory.
func parseVariable(file io.ReaderAt, size int64, data []byte) (*Font, error) {
	v, tag, hvar := openVaried(file, size)
	if v == nil {
		return nil, nil
	}
	fc, err := parseFace(hidden{file, tag}, size, data)
	if err != nil || !v.complete(fc.Font, hvar) {
		return nil, err
	}
	return &Font{font: fc.Font, varied: v}, nil
}

func parseFace(file io.ReaderAt, size int64, data []byte) (*font.Face, error) {
	r := io.NewSectionReader(file, 0, size)
	if data == nil {
		return font.ParseTTF(r)
	}
	return font.ParseTTF(inMemory{r, data})
}

// openVariable reads a variable font whose weights stay in the file. It returns
// nil for other fonts.
func openVariable(path string) *Font {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	if info, err := file.Stat(); err == nil {
		if f, err := parseVariable(file, info.Size(), nil); f != nil && err == nil {
			return f
		}
	}
	file.Close()
	return nil
}
