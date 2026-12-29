package text

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"math"
	"os"
	"slices"
	"unicode"

	"github.com/go-text/typesetting/font"
	"golang.org/x/image/draw"
)

const (
	emojiPath      = "/System/Library/Fonts/Apple Color Emoji.ttc"
	maxEmojiTables = 32 << 20 // of the font apart from its pictures
	maxEmojiFile   = 4 << 20  // of one compressed picture
	maxEmojiPixels = 1024     // side of a picture
)

// isEmoji reports whether a grapheme asks for a color picture.
func isEmoji(grapheme []rune) bool {
	keycap := '0' <= grapheme[0] && grapheme[0] <= '9' || grapheme[0] == '#' || grapheme[0] == '*'
	found := false
	for _, r := range grapheme {
		switch {
		case r == 0xfe0e: // asks for text
			return false
		case r == 0x20e3, r == 0xfe0f && !keycap, r > 0x2000 && unicode.Is(emojiPresentation, r):
			found = true
		}
	}
	return found
}

// emojiMetrics returns the size at which macOS draws the picture for a font
// size, its advance, and the distance of its bottom edge below the baseline.
// Small pictures are larger than the text.
func emojiMetrics(size float32) (side, advance, below float32) {
	switch {
	case size <= 0:
		return 0, 0, 0
	case size <= 16:
		side, below = size*1.25, size*0.25
	case size < 24:
		side, below = 12+size/2, 6-size/8
	default:
		return size, size, size / 8
	}
	return side, side + 1, below
}

// emojiFont reads pictures from the file of a font when they are needed.
type emojiFont struct {
	file    io.ReaderAt
	sbix    int64    // offset in the file
	strikes []strike // from small to large
	warned  bool
}

// strike is the set of pictures of one size.
type strike struct {
	offset int64
	ppem   int
}

// openEmoji returns the color emoji font, or nil if there is none.
func (s *System) openEmoji() *face {
	if s.installed.search == searchOff {
		return nil
	}
	if s.emojiOpened {
		return s.emoji
	}
	s.emojiOpened = true
	file, err := os.Open(emojiPath)
	if err != nil {
		return nil
	}
	info, err := file.Stat()
	if err == nil {
		s.emoji, err = parseEmoji(file, info.Size())
	}
	if err != nil {
		slog.Warn("text: cannot read the emoji font", "error", err)
		file.Close()
		return nil
	}
	s.nextFace++
	s.emoji.id = s.nextFace
	return s.emoji
}

var errEmoji = errors.New("text: malformed emoji font")

// readAt returns n bytes of a file.
func readAt(r io.ReaderAt, at int64, n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := r.ReadAt(b, at); err != nil {
		return nil, fmt.Errorf("%w: %v", errEmoji, err)
	}
	return b, nil
}

// parseEmoji parses the first font of a file. The pictures take most of the file
// and stay on disk: the parser gets a copy of the other tables.
func parseEmoji(file io.ReaderAt, size int64) (*face, error) {
	be := binary.BigEndian
	head, err := readAt(file, 0, 16)
	if err != nil {
		return nil, err
	}
	var base int64
	if string(head[:4]) == "ttcf" {
		base = int64(be.Uint32(head[12:]))
	}
	head, err = readAt(file, base, 12)
	if err != nil {
		return nil, err
	}
	const entry = 16
	directory, err := readAt(file, base+12, entry*int(be.Uint16(head[4:])))
	if err != nil {
		return nil, err
	}
	e := &emojiFont{file: file}
	var kept, body []byte
	for ; len(directory) > 0; directory = directory[entry:] {
		at, n := int64(be.Uint32(directory[8:])), int64(be.Uint32(directory[12:]))
		if at+n > size {
			return nil, errEmoji
		}
		if string(directory[:4]) == "sbix" {
			e.sbix = at
			continue
		}
		if int64(len(body))+n > maxEmojiTables {
			return nil, errEmoji
		}
		table, err := readAt(file, at, int(n))
		if err != nil {
			return nil, err
		}
		kept = append(kept, directory[:entry]...)
		be.PutUint32(kept[len(kept)-8:], uint32(len(body)))
		body = append(body, table...)
		body = append(body, make([]byte, -len(body)&3)...)
	}
	if e.sbix == 0 {
		return nil, errEmoji
	}
	if err := e.readStrikes(); err != nil {
		return nil, err
	}
	be.PutUint16(head[4:], uint16(len(kept)/entry))
	for i := 0; i < len(kept); i += entry {
		be.PutUint32(kept[i+8:], be.Uint32(kept[i+8:])+uint32(len(head)+len(kept)))
	}
	parsed, err := font.ParseTTF(bytes.NewReader(slices.Concat(head, kept, body)))
	if err != nil {
		return nil, fmt.Errorf("text: %w", err)
	}
	return &face{Face: parsed, emoji: e}, nil
}

func (e *emojiFont) readStrikes() error {
	be := binary.BigEndian
	head, err := readAt(e.file, e.sbix, 8)
	if err != nil {
		return err
	}
	n := be.Uint32(head[4:])
	if n == 0 || n > 64 {
		return errEmoji
	}
	offsets, err := readAt(e.file, e.sbix+8, 4*int(n))
	if err != nil {
		return err
	}
	for ; len(offsets) > 0; offsets = offsets[4:] {
		at := e.sbix + int64(be.Uint32(offsets))
		b, err := readAt(e.file, at, 2)
		if err != nil {
			return err
		}
		if ppem := int(be.Uint16(b)); ppem > 0 {
			e.strikes = append(e.strikes, strike{at, ppem})
		}
	}
	if len(e.strikes) == 0 {
		return errEmoji
	}
	slices.SortFunc(e.strikes, func(a, b strike) int { return a.ppem - b.ppem })
	return nil
}

// picture returns the picture of a glyph for a size in physical pixels: the next
// larger one, or the largest. It returns nil if there is none.
func (e *emojiFont) picture(id uint32, size float32) (image.Image, error) {
	for _, st := range e.strikes { // from small to large
		if float32(st.ppem) >= size {
			if img, err := e.read(st, id); img != nil || err != nil {
				return img, err
			}
		}
	}
	for _, st := range slices.Backward(e.strikes) {
		if float32(st.ppem) < size {
			if img, err := e.read(st, id); img != nil || err != nil {
				return img, err
			}
		}
	}
	return nil, nil
}

// read returns the picture of a glyph in a strike, or nil if it has none.
func (e *emojiFont) read(st strike, id uint32) (image.Image, error) {
	be := binary.BigEndian
	mirrored := false
	for range 3 { // a picture can refer to that of another glyph
		b, err := readAt(e.file, st.offset+4+4*int64(id), 8)
		if err != nil {
			return nil, err
		}
		start, end := int64(be.Uint32(b)), int64(be.Uint32(b[4:]))
		const header = 8 // two offsets and the format
		if end == start {
			return nil, nil
		}
		if end < start+header || end-start > maxEmojiFile {
			return nil, errEmoji
		}
		data, err := readAt(e.file, st.offset+start, int(end-start))
		if err != nil {
			return nil, err
		}
		format, data := string(data[4:header]), data[header:]
		if (format == "dupe" || format == "flip") && len(data) >= 2 {
			id = uint32(be.Uint16(data))
			mirrored = mirrored != (format == "flip")
			continue
		}
		if format != "png " {
			return nil, errEmoji
		}
		c, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("text: %w", err)
		}
		if c.Width > maxEmojiPixels || c.Height > maxEmojiPixels {
			return nil, errEmoji
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err == nil && mirrored {
			img = mirror(img)
		}
		return img, err
	}
	return nil, errEmoji
}

func mirror(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(b.Max.X-1-(x-b.Min.X), y, img.At(x, y))
		}
	}
	return out
}

// bitmap returns a square picture in premultiplied BGRA, at most size pixels
// wide, with an empty edge like that of a glyph.
func (e *emojiFont) bitmap(id uint32, size float32) bitmap {
	source, err := e.picture(id, size)
	if err != nil && !e.warned {
		e.warned = true
		slog.Warn("text: cannot read an emoji", "glyph", id, "error", err)
	}
	if source == nil {
		return bitmap{}
	}
	from := source.Bounds()
	side := max(min(int(math.Ceil(float64(size))), max(from.Dx(), from.Dy())), 1)
	w, h := side*from.Dx()/max(from.Dx(), from.Dy()), side*from.Dy()/max(from.Dx(), from.Dy())
	scaled := image.NewRGBA(image.Rect(0, 0, side+1, side+1))
	left, top := (side-w)/2, (side-h)/2
	draw.CatmullRom.Scale(scaled, image.Rect(left, top, left+w, top+h), source, from, draw.Src, nil)
	for p := scaled.Pix; len(p) > 0; p = p[4:] {
		p[0], p[2] = p[2], p[0]
	}
	return bitmap{w: side, h: side, pixels: scaled.Pix}
}
