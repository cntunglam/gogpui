package markdown

import (
	"slices"
	"strings"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/ui"
)

// Document is a Markdown text and its look. Keep one for each text, and use it on the
// UI thread. Nothing in the text is loaded or opened by itself: images show their
// description, and HTML shows as it is written.
type Document struct {
	given    string // the source with its own line breaks
	source   string
	plain    bool // the source is crowded
	repaired bool // the last block was parsed as if it were complete
	tops     []top
	done     int   // the number of blocks that are finished
	cut      int   // where the others start in source
	starts   []int // of tops in text, in UTF-16 units
	text     string
	links    []ui.Link

	onLink func(url string, w *gpui.Window, cx *gpui.App)
	view   view
}

// New returns an empty document.
func New() *Document { return &Document{} }

// Set replaces the text. If it only grew, the finished blocks stay as they are.
func (d *Document) Set(source string) { d.update(source, false) }

// Stream is Set for a text whose end is still arriving, such as the reply of a
// model. Styles that are open at the end apply already, and signs that may start
// something wait for what follows. Call Set with the finished text.
func (d *Document) Stream(source string) { d.update(source, true) }

// Text returns what the user reads, without the signs of Markdown. It is what
// selecting everything copies.
func (d *Document) Text() string { return d.text }

// OnLink sets the function that a click on a link calls. The address comes from the
// text, so check it before you open it.
func (d *Document) OnLink(f func(url string, w *gpui.Window, cx *gpui.App)) { d.onLink = f }

func (d *Document) update(source string, open bool) {
	if source == d.given && (open || !d.repaired) {
		d.setOpen(open)
		return
	}
	d.given = source
	if strings.Contains(source, "\r") {
		source = strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
	}
	if source == d.source && (open || !d.repaired) {
		d.setOpen(open)
		return
	}
	was := d.plain
	if d.plain = crowded(source); d.plain || was || defines(source) || !strings.HasPrefix(source, d.source) {
		d.done, d.cut = 0, 0
	}
	last := codes(d.tops[d.done:])
	d.source, d.repaired = source, false
	before := d.done
	rest := d.parse(source[d.cut:], d.cut)
	n, cut := finished(rest, source)
	d.tops = append(d.tops[:d.done:d.done], rest[:n]...)
	rest = rest[n:]
	if n > 0 {
		d.done, d.cut = d.done+n, cut
	}
	if tail := source[d.cut:]; open {
		inCode := len(rest) > 0 && lastCode(rest[len(rest)-1].block) != nil
		shown := trimPartialRune(tail)
		if !d.plain {
			shown = complete(tail, inCode)
		}
		if shown != tail {
			d.repaired = true
			rest = d.parse(shown, d.cut)
		}
	}
	d.tops = append(d.tops, rest...)
	keepColors(last, codes(d.tops[before:]))
	d.setOpen(open)
	d.join()
}

// finished returns how many blocks can not change when the source grows, and where
// the next one starts. A block ends where another one begins, but the last line of the
// source is not complete, and two complete lines are needed to begin a table. Only after
// an empty line does a line mean the same without the text before it.
func finished(tops []top, source string) (n, at int) {
	line := max(strings.LastIndexByte(source, '\n'), 0)
	line = strings.LastIndexByte(source[:line], '\n') + 1 // the start of the last complete one
	for i := len(tops) - 1; i > 0; i-- {
		if at := tops[i].at; at >= 0 && at < line && emptyLineBefore(source, at) {
			return i, at
		}
	}
	return 0, 0
}

func emptyLineBefore(source string, at int) bool {
	before := strings.TrimSuffix(source[:at], "\n")
	return strings.TrimSpace(before[strings.LastIndexByte(before, '\n')+1:]) == ""
}

func (d *Document) parse(source string, base int) []top {
	if d.plain {
		return parse(source, base, plainParser)
	}
	return parse(source, base, parser)
}

// setOpen tells the code at the end whether more of it arrives.
func (d *Document) setOpen(open bool) {
	if n := len(d.tops); n > 0 {
		if c := lastCode(d.tops[n-1].block); c != nil {
			c.open = open
		}
	}
}

// join builds the text and the links from the blocks.
func (d *Document) join() {
	var b strings.Builder
	d.starts, d.links = d.starts[:0], nil
	at := 0
	for i, t := range d.tops {
		if i > 0 {
			b.WriteString("\n\n")
			at += 2
		}
		d.starts = append(d.starts, at)
		for _, l := range t.links {
			d.links = append(d.links, ui.Link{Start: l.Start + at, End: l.End + at, URL: l.URL})
		}
		b.WriteString(t.text)
		at += t.units
	}
	d.text = b.String()
}

// keepColors gives code the colors that it had in the blocks before.
func keepColors(before, now []*codeText) {
	var grown []int
	for i, c := range now {
		same := func(o *codeText) bool { return o != nil && o.source == c.source && o.language == c.language }
		at := i
		if i >= len(before) || !same(before[i]) {
			at = slices.IndexFunc(before, same)
		}
		if at < 0 {
			grown = append(grown, i)
		} else if c.continues(before[at]) {
			before[at] = nil
		}
	}
	for _, i := range grown {
		if i < len(before) && before[i] != nil && now[i].continues(before[i]) {
			before[i] = nil
		}
	}
	for _, c := range before {
		if c != nil {
			c.colors.unused.Store(true)
		}
	}
}

// codes returns all code in blocks, in the order of the text.
func codes(tops []top) (all []*codeText) {
	var add func(b *block)
	add = func(b *block) {
		if b.kind == code {
			all = append(all, b.code)
		}
		for _, c := range b.children {
			add(c)
		}
	}
	for _, t := range tops {
		add(t.block)
	}
	return all
}

// lastCode returns the code at the end of a block, or nil.
func lastCode(b *block) *codeText {
	for b != nil {
		if b.kind == code {
			return b.code
		}
		if len(b.children) == 0 {
			return nil
		}
		b = b.children[len(b.children)-1]
	}
	return nil
}

// defines reports whether a source may have link references, which change the blocks
// before them.
func defines(source string) bool {
	for rest := source; ; {
		i := strings.Index(rest, "]:")
		if i < 0 {
			return false
		}
		line := rest[strings.LastIndexByte(rest[:i], '\n')+1 : i]
		if strings.HasPrefix(strings.TrimLeft(line, " \t>*+-0123456789.)"), "[") || !strings.Contains(line, "[") { // the label can have several lines
			return true
		}
		rest = rest[i+2:]
	}
}
