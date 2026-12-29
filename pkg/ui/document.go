package ui

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/text"
)

// unit is how far a movement goes.
type unit uint8

const (
	character unit = iota
	word
	lineEdge
	paragraphEdge
	textEdge
)

type movement struct {
	unit    unit
	forward bool
}

// document is a text with a selection, unfinished text of an input method, and
// undo steps. Offsets count UTF-16 units.
type document struct {
	text      []uint16
	selection            // head is the end that moves
	marked    gpui.Range // unfinished text, if composing
	composing bool
	history   history
	revision  int // changes with the text

	origin  gpui.Range // what a click selected, and in which units dragging goes on
	drag    unit
	clicked bool // the selection comes from clicks and dragging
	room    int  // the limit of the text while composing, in characters

	singleLine, readOnly, secret bool
	maxLength                    int // in characters as a reader sees them; 0 means no limit
	clock                        func() time.Time
}

func newDocument() *document { return &document{clock: time.Now} }

func (d *document) String() string { return string(utf16.Decode(d.text)) }

func (d *document) selected() gpui.Range {
	return gpui.Range{Start: min(d.anchor, d.head), End: max(d.anchor, d.head)}
}

func (d *document) slice(r gpui.Range) string { return string(utf16.Decode(d.text[r.Start:r.End])) }

// clamp limits r to the document and to whole surrogate pairs.
func (d *document) clamp(r gpui.Range) gpui.Range {
	inside := func(i int) bool {
		return i > 0 && i < len(d.text) && utf16.DecodeRune(rune(d.text[i-1]), rune(d.text[i])) != unicode.ReplacementChar
	}
	r.Start = min(max(r.Start, 0), len(d.text))
	r.End = min(max(r.End, r.Start), len(d.text))
	empty := r.Start == r.End
	if inside(r.Start) {
		r.Start--
	}
	if empty {
		r.End = r.Start
	} else if inside(r.End) {
		r.End++
	}
	return r
}

// snap returns the end of the character that i is inside of, or i.
func (d *document) snap(i int) int {
	i = min(max(i, 0), len(d.text))
	if start, end := text.Grapheme(d.text, i); start < i {
		return end
	}
	return i
}

// clean prepares text from outside. Line breaks become \n, or a space if there
// is only one line, which also ignores breaks at the end.
func (d *document) clean(s string) []uint16 {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if d.singleLine {
		s = strings.TrimRight(s, "\n\v\f\r\u0085\u2028\u2029")
	}
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\v', '\f', '\r', 0x85, 0x2028, 0x2029:
			if d.singleLine {
				return ' '
			}
			return '\n'
		case '\t':
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return utf16.Encode([]rune(s))
}

// limit returns how many characters an edit may leave: a text that is already too
// long can keep its length.
func (d *document) limit() int {
	switch {
	case d.maxLength <= 0 || len(d.text) <= d.maxLength:
		return d.maxLength
	case d.composing:
		return max(d.room, d.maxLength)
	}
	return max(text.Graphemes(d.text), d.maxLength)
}

// fit cuts the end off added so that the text has at most limit characters after
// added replaces r. A limit of 0 means none.
func (d *document) fit(r gpui.Range, added []uint16, limit int) []uint16 {
	if limit <= 0 || len(d.text)-(r.End-r.Start)+len(added) <= limit {
		return added
	}
	for len(added) > 0 {
		over := text.Graphemes(slices.Concat(d.text[:r.Start], added, d.text[r.End:])) - limit
		if over <= 0 {
			break
		}
		added = text.CutGraphemes(added, text.Graphemes(added)-over)
	}
	return added
}

// splice replaces r and puts the caret behind the new text.
func (d *document) splice(r gpui.Range, added []uint16, kind editKind) {
	e := step{at: r.Start, old: slices.Clone(d.text[r.Start:r.End]), new: slices.Clone(added), before: d.selection, kind: kind, last: d.clock()}
	if !slices.Equal(e.old, e.new) {
		d.text = slices.Replace(d.text, r.Start, r.End, added...)
		d.revision++
	}
	d.clicked = false
	d.anchor = r.Start + len(added)
	if !d.composing {
		d.anchor = d.snap(d.anchor)
	}
	d.head = d.anchor
	e.after = d.selection
	d.history.add(e)
}

// insert types s in place of the selection or the unfinished text.
func (d *document) insert(s string) {
	if d.readOnly {
		return
	}
	r, kind, limit := d.selected(), typed, d.limit()
	if d.composing {
		r, kind, d.composing = d.marked, revised, false
	}
	d.splice(r, d.fit(r, d.clean(s), limit), kind)
}

// replace writes s over a range that an input method chose. A range that is not
// the selection holds letters of the word that is being typed.
func (d *document) replace(r gpui.Range, s string) {
	if d.readOnly {
		return
	}
	r = d.clamp(r)
	kind := revised
	if r == d.selected() && !d.composing {
		kind = typed
	}
	limit := d.limit()
	d.composing = false
	d.splice(r, d.fit(r, d.clean(s), limit), kind)
}

// mark shows unfinished text in place of r, the unfinished text before it, or the
// selection. selected is relative to s.
func (d *document) mark(r *gpui.Range, s string, selected gpui.Range) {
	if d.readOnly {
		return
	}
	at, kind := d.selected(), composed
	if d.composing {
		at, kind = d.marked, revised
	}
	if r != nil {
		if at = d.clamp(*r); at != d.selected() {
			kind = revised
		}
	}
	added := d.clean(s)
	d.room = d.limit()
	d.composing = len(added) > 0
	d.splice(at, added, kind)
	d.marked = gpui.Range{Start: at.Start, End: at.Start + len(added)}
	if d.composing {
		inside := d.clamp(gpui.Range{Start: at.Start + min(selected.Start, len(added)), End: at.Start + min(selected.End, len(added))})
		d.anchor, d.head = inside.Start, inside.End
		if s := d.history.top(); s != nil && !s.sealed {
			s.after = d.selection
		}
	}
}

// unmark accepts the unfinished text.
func (d *document) unmark() {
	if !d.composing {
		return
	}
	limit := d.limit()
	d.composing = false
	written := d.text[d.marked.Start:d.marked.End]
	if kept := d.fit(d.marked, written, limit); len(kept) < len(written) {
		d.splice(d.marked, slices.Clone(kept), revised)
	}
	d.anchor, d.head = d.snap(d.anchor), d.snap(d.head)
}

// settle ends what is being typed, before the selection changes in another way.
func (d *document) settle() {
	d.unmark()
	d.history.seal()
}

// target returns where a movement from an offset ends.
func (d *document) target(from int, m movement) int {
	u := m.unit
	if d.secret && u == word {
		u = textEdge
	}
	at := from
	switch u {
	case character:
		if m.forward {
			_, at = text.Grapheme(d.text, from)
		} else if from > 0 {
			at, _ = text.Grapheme(d.text, from-1)
		}
	case word:
		at = d.nextWord(from, m.forward, false)
	case lineEdge, paragraphEdge:
		for m.forward && at < len(d.text) && d.text[at] != '\n' {
			at++
		}
		for !m.forward && at > 0 && d.text[at-1] != '\n' {
			at--
		}
	default:
		if at = 0; m.forward {
			at = len(d.text)
		}
	}
	return at
}

// nextWord returns the far end of the next word. With symbols, an emoji or
// another symbol counts as a word, as it does for deleting on a Mac.
func (d *document) nextWord(at int, forward, symbols bool) int {
	for forward && at < len(d.text) || !forward && at > 0 {
		inside := at
		if !forward {
			inside--
		}
		start, end, letters := text.Word(d.text, inside)
		if at = start; forward {
			at = end
		}
		if letters || symbols && unicode.IsSymbol([]rune(d.slice(gpui.Range{Start: start, End: end}))[0]) {
			break
		}
	}
	return at
}

// move moves the caret, or with extend the end of the selection.
func (d *document) move(m movement, extend bool) {
	d.settle()
	d.clicked = false
	if extend {
		d.extend(d.target(d.head, m))
		return
	}
	r := d.selected()
	at := r.Start
	if m.forward {
		at = r.End
	}
	if m.unit != character || r.Start == r.End {
		at = d.target(at, m)
	}
	d.anchor, d.head = at, at
}

// extend moves the end of the selection for the keyboard.
func (d *document) extend(to int) {
	d.clicked = false
	if (d.head-d.anchor)*(to-d.anchor) < 0 { // past the other end: the selection grows
		d.anchor = d.head
	}
	d.head = to
}

// moveHead moves the caret to an offset, or with extend the end of the selection
// while its other end stays.
func (d *document) moveHead(to int, extend bool) {
	d.settle()
	d.clicked = false
	if d.head = to; !extend {
		d.anchor = to
	}
}

// moveTo puts the caret where the user clicks.
func (d *document) moveTo(at int) { d.selectAround(at, character) }

// resume lets dragTo go on from the last click. A selection that was made in
// another way grows to at.
func (d *document) resume(at int) {
	if d.clicked {
		return
	}
	far := d.anchor
	if r := d.selected(); at <= r.Start {
		far = r.End
	} else if at >= r.End {
		far = r.Start
	}
	d.origin, d.drag = gpui.Range{Start: far, End: far}, character
}

// remove deletes the selection, or if there is none the text up to where m ends.
func (d *document) remove(m movement) {
	if d.readOnly {
		return
	}
	d.unmark()
	to := d.target(d.head, m)
	if m.unit == word && !d.secret {
		to = d.nextWord(d.head, m.forward, true)
	}
	d.removeTo(to)
}

// removeTo deletes the selection, or if there is none the text up to an offset.
func (d *document) removeTo(to int) {
	if d.readOnly {
		return
	}
	d.unmark()
	r := d.selected()
	if r.Start == r.End {
		r = gpui.Range{Start: min(to, r.Start), End: max(to, r.End)}
	}
	d.splice(r, nil, deleted)
}

func (d *document) selectAll() {
	d.settle()
	d.anchor, d.head, d.clicked = 0, len(d.text), false
}

// around returns what a click with a unit selects at an offset.
func (d *document) around(at int, u unit) gpui.Range {
	switch {
	case u == character:
		at = d.snap(at)
		return gpui.Range{Start: at, End: at}
	case d.secret || len(d.text) == 0:
		return gpui.Range{End: len(d.text)}
	}
	at = min(max(at, 0), len(d.text))
	if u == word {
		start, end, _ := text.Word(d.text, min(at, len(d.text)-1))
		return gpui.Range{Start: start, End: end}
	}
	r := gpui.Range{Start: d.target(at, movement{paragraphEdge, false}), End: d.target(at, movement{paragraphEdge, true})}
	r.End = min(r.End+1, len(d.text)) // with its line break
	return r
}

func (d *document) selectAround(at int, u unit) {
	d.settle()
	d.origin, d.drag = d.around(at, u), u
	d.anchor, d.head = d.origin.Start, d.origin.End
	d.clicked = true
}

func (d *document) selectWord(at int) { d.selectAround(at, word) }

func (d *document) selectParagraph(at int) { d.selectAround(at, paragraphEdge) }

// dragTo selects from the last click to an offset, in the units of the click.
func (d *document) dragTo(at int) {
	d.settle()
	r := d.around(at, d.drag)
	start, end := d.snap(d.origin.Start), d.snap(d.origin.End) // the text can have changed since
	d.anchor, d.head = start, max(end, r.End)
	if r.Start < start {
		d.anchor, d.head = end, r.Start
	}
	d.clicked = true
}

func (d *document) copy() string {
	if d.secret {
		return ""
	}
	return d.slice(d.selected())
}

func (d *document) cut() string {
	d.settle()
	s := d.copy()
	if s == "" || d.readOnly {
		return ""
	}
	d.splice(d.selected(), nil, single)
	d.history.seal()
	return s
}

func (d *document) paste(s string) {
	if d.readOnly {
		return
	}
	d.settle()
	r := d.selected()
	d.splice(r, d.fit(r, d.clean(s), d.limit()), single)
	d.history.seal()
}

func (d *document) undo() bool {
	return d.walk(&d.history.done, &d.history.undone, func(s step) (int, []uint16, selection) { return s.end(), s.old, s.before })
}

func (d *document) redo() bool {
	return d.walk(&d.history.undone, &d.history.done, func(s step) (int, []uint16, selection) { return s.at + len(s.old), s.new, s.after })
}

func (d *document) walk(from, to *[]step, change func(step) (end int, text []uint16, sel selection)) bool {
	if d.readOnly {
		return false
	}
	d.settle()
	if len(*from) == 0 {
		return false
	}
	s := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	end, text, sel := change(s)
	d.text = slices.Replace(d.text, s.at, end, text...)
	d.anchor, d.head, d.clicked = d.snap(sel.anchor), d.snap(sel.head), false
	d.revision++
	*to = append(*to, s)
	d.history.seal()
	return true
}

// show replaces a text that is not edited, as it comes from the app. The
// selection stays where it is.
func (d *document) show(s string) {
	d.text = utf16.Encode([]rune(s))
	d.anchor, d.head = d.snap(d.anchor), d.snap(d.head)
}

// set replaces the whole text for the app, which ends composing and forgets the
// undo steps. The caret stays where it is, or at the end if it was there.
func (d *document) set(s string) {
	next := d.clean(s)
	if slices.Equal(next, d.text) { // also if it is too long
		return
	}
	if next = d.fit(gpui.Range{End: len(d.text)}, next, d.maxLength); slices.Equal(next, d.text) {
		return
	}
	atEnd := d.selected() == gpui.Range{Start: len(d.text), End: len(d.text)}
	d.text, d.composing = next, false
	d.revision++
	d.history.clear()
	if atEnd {
		d.anchor = len(next)
		d.head = d.anchor
	}
	d.anchor, d.head = d.snap(d.anchor), d.snap(d.head)
	d.origin, d.drag, d.clicked = gpui.Range{Start: d.anchor, End: d.anchor}, character, false
}
