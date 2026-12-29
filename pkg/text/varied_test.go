package text

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"os"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
)

const systemFontPath = "/System/Library/Fonts/SFNS.ttf"

func readSystemFont(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(systemFontPath)
	if err != nil {
		t.Skip("this machine has no variable system font")
	}
	return data
}

func atWeight(f *font.Font, w Weight) *font.Face {
	fc := font.NewFace(f)
	fc.SetVariations([]font.Variation{{Tag: weightAxis, Value: float32(w)}, {Tag: opticalAxis, Value: textOpticalSize}})
	return fc
}

// Every glyph has the outline and the width that the whole font gives it.
func TestVariedOutlines(t *testing.T) {
	fonts := map[string][]byte{"Inter": interData, "Inter Italic": interItalicData}
	if data, err := os.ReadFile(systemFontPath); err == nil {
		fonts["system"] = data
	}
	for name, data := range fonts {
		whole, err := font.ParseTTF(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		f, err := ParseFont(data)
		if err != nil {
			t.Fatal(err)
		}
		if f.varied == nil {
			t.Fatalf("%s: the weights are loaded with the font", name)
		}
		for _, w := range []Weight{WeightThin, WeightNormal, WeightBold} {
			want, got := atWeight(whole.Font, w), atWeight(f.font, w)
			changed, plain := 0, atWeight(f.font, w)
			for id := range font.GID(f.varied.glyphs) {
				a, _ := want.GlyphDataOutline(id)
				b, ok := f.varied.outline(id, got.Coords())
				if !ok || !reflect.DeepEqual(a.Segments, b.Segments) {
					t.Fatalf("%s: weight %d changes glyph %d", name, w, id)
				}
				if x, y := want.HorizontalAdvance(id), got.HorizontalAdvance(id); x != y {
					t.Fatalf("%s: glyph %d of weight %d is %v wide, want %v", name, id, w, y, x)
				}
				if c, _ := plain.GlyphDataOutline(id); !reflect.DeepEqual(a.Segments, c.Segments) {
					changed++
				}
			}
			if changed == 0 && w != WeightNormal {
				t.Errorf("%s: weight %d changes no glyph", name, w)
			}
		}
	}
}

// The installed system font takes little memory, and draws in the weight asked for.
func TestInstalledVariableFont(t *testing.T) {
	data := readSystemFont(t)
	s := installedSystem(t)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	line := s.Shape("Tiếng Việt", Style{Size: 20, Family: "System Font", Weight: WeightBold})
	s.Shape("a", Style{Size: 20, Family: " "}) // no font has this name
	runtime.GC()
	runtime.ReadMemStats(&after)
	fc := line.glyphs[0].face
	if fc.varied == nil {
		t.Fatal("the weights are loaded with the font")
	}
	if n := int64(after.HeapAlloc) - int64(before.HeapAlloc); n > 6<<20 {
		t.Errorf("the system font takes %d bytes", n)
	}
	whole, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	want := &face{Face: atWeight(whole.Font, WeightBold)}
	for _, g := range line.glyphs {
		if a, b := rasterize(want, g.id, 40, 0), rasterize(g.face, g.id, 40, 0); !reflect.DeepEqual(a, b) {
			t.Errorf("glyph %d differs from the one of the whole font", g.id)
		}
	}
	runtime.KeepAlive(s)
}

// Fonts are chosen as if no variable font had been opened by itself.
func TestVariableFontsKeepChoice(t *testing.T) {
	s, other := installedSystem(t), installedSystem(t)
	for _, family := range []string{"System Font", "SF Arabic", "SF Hebrew", "New York", "Menlo"} {
		other.installed.opened[font.NormalizeFamily(family)] = true
	}
	varied := 0
	for _, family := range []string{"System Font", "New York", "Menlo", " ", ""} {
		for _, st := range []Style{{Size: 20, Family: family}, {Size: 20, Family: family, Weight: WeightBold}, {Size: 20, Family: family, Italic: true}} {
			for _, text := range []string{"a", "漢", "한", "ไ", "→", "∑", "سلام", "שלום"} {
				a, b := s.Shape(text, st), other.Shape(text, st)
				if len(a.glyphs) != len(b.glyphs) || a.Width != b.Width {
					t.Fatalf("%q in %+v is %v wide, want %v", text, st, a.Width, b.Width)
				}
				for i := range a.glyphs {
					x, y := a.glyphs[i], b.glyphs[i]
					if s.fontMap().FontLocation(x.face.Font) != other.fontMap().FontLocation(y.face.Font) || x.id != y.id || x.x != y.x || x.y != y.y {
						t.Errorf("%q in %+v: glyph %d differs", text, st, i)
					}
					if x.face.varied != nil && y.face.varied == nil {
						varied++
					}
				}
			}
		}
	}
	if varied == 0 {
		t.Skip("this machine has no variable system font")
	}
}

type fontTable struct {
	tag  string
	data []byte
}

func tablesOf(data []byte) (out []fontTable) {
	be := binary.BigEndian
	for i := range int(be.Uint16(data[4:])) {
		e := data[12+16*i:]
		out = append(out, fontTable{string(e[:4]), slices.Clone(data[be.Uint32(e[8:]):][:be.Uint32(e[12:])])})
	}
	return out
}

func buildFont(all []fontTable) []byte {
	var out []opentype.Table
	for _, t := range all {
		out = append(out, opentype.Table{Tag: opentype.MustNewTag(t.tag), Content: t.data})
	}
	return opentype.WriteOpentype(out, opentype.TrueType)
}

// changed returns Inter with one table changed, or without it if f is nil.
func changed(tag string, f func(b []byte) []byte) []byte {
	var out []fontTable
	for _, t := range tablesOf(interData) {
		if t.tag == tag {
			if f == nil {
				continue
			}
			t.data = f(t.data)
		}
		out = append(out, t)
	}
	return buildFont(out)
}

// Fonts whose widths, accents, or outlines need the whole table are read in full, and
// a damaged one looks as the parser alone reads it.
func TestFontsReadInFull(t *testing.T) {
	be := binary.BigEndian
	ones := func(b []byte) []byte { return bytes.Repeat([]byte{0xff}, len(b)) }
	noHebrew := tablesOf(interData)
	for i := range noHebrew {
		if noHebrew[i].tag == "cmap" { // the first letter of the alphabet becomes alef
			noHebrew[i].data = []byte{0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12, 0, 12, 0, 0, 0, 0, 0, 28, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 5, 0xd0, 0, 0, 5, 0xd1, 0, 0, 0, 2}
		}
	}
	for name, data := range map[string][]byte{
		"no HVAR": changed("HVAR", nil), "no GPOS": changed("GPOS", nil), "no hmtx": changed("hmtx", nil),
		"bad HVAR": changed("HVAR", ones), "bad GPOS": changed("GPOS", ones), "bad loca": changed("loca", ones), "bad fvar": changed("fvar", ones),
		"Hebrew without rules": buildFont(noHebrew),
		"with CFF":             buildFont(append([]fontTable{{"CFF ", []byte{1, 0, 4, 1}}}, tablesOf(interData)...)),
		"two gvar":             buildFont(append(tablesOf(interData), fontTable{"gvar", make([]byte, 40)})),
		"short hmtx":           changed("hmtx", func(b []byte) []byte { return b[:len(b)-2] }),
		"last loca":            changed("loca", func(b []byte) []byte { be.PutUint32(b[len(b)-4:], 1<<30); return b }),
		"falling loca":         changed("loca", func(b []byte) []byte { be.PutUint32(b[40:], 1<<16); return b }),
		"falling gvar":         changed("gvar", func(b []byte) []byte { be.PutUint32(b[gvarHeader+40:], 1<<18); return b }),
		"other axes":           changed("gvar", func(b []byte) []byte { b[5]++; return b }),
		"other glyphs":         changed("gvar", func(b []byte) []byte { b[13]++; return b }),
	} {
		f, err := ParseFont(data)
		if err != nil {
			continue
		}
		if f.varied != nil {
			t.Errorf("%s: the weights stay in the file", name)
		}
		whole, err := font.ParseTTF(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for id := range font.GID(100) {
			a, _ := atWeight(whole.Font, WeightBold).GlyphDataOutline(id)
			b, _ := atWeight(f.font, WeightBold).GlyphDataOutline(id)
			if !reflect.DeepEqual(a.Segments, b.Segments) {
				t.Fatalf("%s: glyph %d differs", name, id)
			}
		}
	}
}

// Composite glyphs find their components, however these are scaled.
func TestVariedComponents(t *testing.T) {
	const (
		words, xy, more, scale, twoScales, matrix = 1, 2, 0x20, 8, 0x40, 0x80
	)
	be := binary.BigEndian
	all := tablesOf(interData)
	table := func(tag string) *fontTable {
		return &all[slices.IndexFunc(all, func(t fontTable) bool { return t.tag == tag })]
	}
	loca, glyf := table("loca"), table("glyf")
	if be.Uint16(table("head").data[50:]) != 1 {
		t.Skip("the bundled font has short offsets")
	}
	last := len(loca.data)/4 - 2
	composite := make([]byte, 10)
	be.PutUint16(composite, 0xffff)
	add := func(flags, id uint16, rest ...byte) {
		composite = append(be.AppendUint16(be.AppendUint16(composite, flags), id), rest...)
	}
	a, _ := DefaultFont().font.NominalGlyph('a')
	b, _ := DefaultFont().font.NominalGlyph('ế')
	composite = composite[:10]
	add(xy|more|scale, uint16(a), 10, 20, 0x20, 0)
	head := composite
	composite = nil
	add(xy|more|words|twoScales, uint16(b), 1, 0, 0, 30, 0x30, 0, 0x50, 0)
	add(xy|more|matrix, uint16(a), 5, 5, 0x40, 0, 0x10, 0, 0, 0, 0x40, 0)
	add(xy|more, 0xfff0, 0, 0)
	add(xy, uint16(b), 90, 0)
	composite = append(head, composite...)
	start := be.Uint32(loca.data[4*last:])
	glyf.data = append(glyf.data[:start:start], composite...)
	be.PutUint32(loca.data[4*last+4:], uint32(len(glyf.data)))
	data := buildFont(all)
	whole, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	f, err := ParseFont(data)
	if err != nil || f.varied == nil {
		t.Fatalf("the font is read in full: %v", err)
	}
	fc := atWeight(whole.Font, WeightBold)
	want, _ := fc.GlyphDataOutline(font.GID(last))
	got, ok := f.varied.outline(font.GID(last), fc.Coords())
	if single, _ := fc.GlyphDataOutline(a); len(want.Segments) < 4*len(single.Segments) {
		t.Fatalf("the parser finds %d segments", len(want.Segments))
	}
	if !ok || !reflect.DeepEqual(got.Segments, want.Segments) {
		t.Errorf("%d segments, want %d", len(got.Segments), len(want.Segments))
	}
}

// A damaged glyph costs little, and does not stop the program.
func TestDamagedGlyphs(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for _, tag := range []string{"gvar", "glyf", "hmtx"} {
		for range 20 {
			f, err := ParseFont(changed(tag, func(b []byte) []byte {
				from := 0
				if tag == "gvar" {
					from = gvarHeader + 4*DefaultFont().varied.glyphs + 4
				}
				for range len(b) / 20 {
					b[from+random.IntN(len(b)-from)] = byte(random.Uint32())
				}
				return b
			}))
			if err != nil || f.varied == nil {
				t.Fatalf("damaged %s: the font is read in full: %v", tag, err)
			}
			coords := atWeight(f.font, WeightBold).Coords()
			for id := font.GID(0); int(id) < f.varied.glyphs; id += 13 {
				f.varied.outline(id, coords)
			}
		}
	}
}

func BenchmarkVariedOutline(b *testing.B) {
	f := DefaultFont()
	fc := atWeight(f.font, WeightBold)
	id, _ := fc.NominalGlyph('ệ')
	b.ReportAllocs()
	for b.Loop() {
		f.varied.outline(id, fc.Coords())
	}
}
