package main

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/text/width"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/markdown"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
	"github.com/cntunglam/gogpui/pkg/ui"
)

const (
	lineHeight  = 20
	codeSize    = 12
	numberWidth = 46
	signWidth   = 18
	twoColumns  = 700 // the least width for two files side by side
)

type decision uint8

const (
	undecided decision = iota
	accepted
	rejected
)

// review is a set of changed files that the user looks through.
type review struct {
	files   []*fileDiff
	list    *Entity[ui.List]
	current int
	single  bool // the user wants one column
}

type fileDiff struct {
	Change
	decision       decision
	added, removed int
	first          int // the first row of the first change, side by side

	// The columns of code, which are made when the file is shown. both has the lines of
	// the two files below each other.
	old, new, both *column
	offset         float64 // of old and new, which scroll together
}

func newReview(changes []Change) *review {
	r := &review{}
	for _, c := range changes {
		f := &fileDiff{Change: c}
		for _, l := range diffLines(c.Old, c.New) {
			f.removed += int(l.kind & removed)
			f.added += int(l.kind & added >> 1)
		}
		r.files = append(r.files, f)
	}
	return r
}

func (r *review) counts() (added, removed int) {
	for _, f := range r.files {
		added += f.added
		removed += f.removed
	}
	return added, removed
}

// column is a scrolling column of code whose text is selected together.
type column struct {
	both   bool // the lines have two numbers
	lines  []codeLine
	text   string    // of all lines, for the clipboard
	units  int       // of text
	widest [2][]wide // the lines that seem to need the most space, and those that could need the most
	width  float32
	scroll UniformListHandle
	colors [2]markdown.Code // of the old and the new file; empty until they are known
	theme  ui.Theme         // of width and the runs of the lines
	size   scene.Size
	part   ui.PartFunc
	rows   []Element

	// Made once, so that a frame creates none.
	build func(part ui.PartFunc) Element
	show  func(from, to int, w *Window, cx *App) []Element
}

type codeLine struct {
	kind     rowKind // same, removed, added, or edited for a gap beside a line of the other file
	old, new int     // numbers from 1, or 0
	numbers  [2]string
	text     string
	start    int    // in the column's text, in UTF-16 units
	part     [2]int // the bytes that differ from the line that it replaces
	shown    string // the start of text
	note     string // what else there is to say, such as the name of a line break
	runs     []TextRun
}

func newColumn() *column {
	c := &column{scroll: NewUniformListHandle()}
	c.show = c.showRows
	c.build = func(part ui.PartFunc) Element {
		c.part = part
		return UniformList("lines", len(c.lines), c.show).TrackScroll(c.scroll).W(Px(max(c.size.W, c.width))).H(Px(c.size.H))
	}
	return c
}

func (c *column) add(l codeLine, all *strings.Builder) {
	if l.kind != edited {
		s := strings.TrimSuffix(l.text, "\n")
		if s != l.text {
			s = strings.TrimSuffix(s, "\r")
		}
		l.text, l.start = s, c.units
		l.part[0], l.part[1] = min(l.part[0], len(s)), min(l.part[1], len(s))
		var rest int
		if l.shown, rest = shorten(s); rest > 0 {
			l.note = fmt.Sprintf("and %d more bytes", rest)
			l.part[0], l.part[1] = min(l.part[0], len(l.shown)), min(l.part[1], len(l.shown))
		}
		all.WriteString(s)
		all.WriteByte('\n')
		c.units += len(utf16.Encode([]rune(s))) + 1
	}
	for i, n := range [2]int{l.old, l.new} {
		if n > 0 {
			l.numbers[i] = strconv.Itoa(n)
		}
	}
	c.lines = append(c.lines, l)
	n, most := columns(l.shown)
	c.widest[0] = insertWide(c.widest[0], wide{len(c.lines) - 1, n}, 8)
	if most > n {
		c.widest[1] = insertWide(c.widest[1], wide{len(c.lines) - 1, most}, 100)
	}
}

// insertWide keeps the widest lines in order, up to a number of them.
func insertWide(to []wide, l wide, most int) []wide {
	at := sort.Search(len(to), func(i int) bool { return to[i].columns < l.columns })
	if at == most || l.columns == 0 {
		return to
	}
	to = slices.Insert(to, at, l)
	return to[:min(len(to), most)]
}

type wide struct{ line, columns int }

// columns estimates how wide a line is, in letters, and how wide it could be. Fonts for
// some letters and symbols do not keep to the grid.
func columns(s string) (n, most int) {
	joined, narrow := false, false
	for _, r := range s {
		add, could := 0, 0
		switch {
		case r == '\t':
			add, could = 4, 4
		case r < 0x300:
			add, could = 1, 1
		case r == '\ufe0f' && narrow: // which makes it an emoji
			add = 1
		case joined || r >= '🏻' && r <= '🏿' || unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf): // a part of the character before
		case unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic):
			add, could = 1, 1
		default:
			add, could = 1, 3
			if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
				add = 2
			}
		}
		n, most = n+add, most+could
		joined, narrow = r == '\u200d', add == 1
	}
	return n, most
}

// maxShown is how many bytes of a line are shown. The user still copies all of it.
const maxShown = 4000

func shorten(s string) (shown string, rest int) {
	if len(s) <= maxShown {
		return s, 0
	}
	at := maxShown
	for !between(s, at) {
		at--
	}
	return s[:at], len(s) - at
}

func lineBreak(s string) string {
	switch {
	case strings.HasSuffix(s, "\r\n"):
		return "CRLF"
	case strings.HasSuffix(s, "\n"):
		return "LF"
	}
	return "no line break"
}

// open makes the columns of a file, and finds the colors of its code in the background.
func (f *fileDiff) open(w *Window, cx *App) {
	if f.both != nil {
		return
	}
	f.old, f.new, f.both = newColumn(), newColumn(), newColumn()
	f.both.both = true
	var all [3]strings.Builder
	var block []row
	flush := func() {
		for _, r := range block {
			if r.old != "" {
				f.both.add(oldSide(r), &all[2])
			}
		}
		for _, r := range block {
			if r.new != "" {
				f.both.add(newSide(r), &all[2])
			}
		}
		block = block[:0]
	}
	f.first = -1
	for i, r := range diffLines(f.Old, f.New) {
		f.old.add(oldSide(r), &all[0])
		f.new.add(newSide(r), &all[1])
		if r.kind != same {
			block = append(block, r)
			if f.first < 0 {
				f.first = i
			}
			continue
		}
		flush()
		l := newSide(r)
		l.old = r.oldLine
		f.both.add(l, &all[2])
	}
	flush()
	for i, c := range []*column{f.old, f.new, f.both} {
		c.text = all[i].String()
		c.scroll.ScrollToItem(max(f.first-3, 0), ScrollTop)
	}
	f.offset = -1
	old, new, language := f.Old, f.New, path.Base(f.Path)
	cx.Spawn(func() {
		colors := [2]markdown.Code{markdown.Highlight(old, language), markdown.Highlight(new, language)}
		cx.Dispatch(func(*App) {
			for _, c := range []*column{f.old, f.new, f.both} {
				c.colors, c.theme = colors, ui.Theme{}
			}
			w.Refresh()
		})
	})
}

func oldSide(r row) codeLine {
	l := codeLine{kind: r.kind & removed, old: r.oldLine, text: r.old, part: r.oldPart}
	if r.kind == added {
		l.kind = edited
	}
	return l.compare(r.new, r)
}

func newSide(r row) codeLine {
	l := codeLine{kind: r.kind & added, new: r.newLine, text: r.new, part: r.newPart}
	if r.kind == removed {
		l.kind = edited
	}
	return l.compare(r.old, r)
}

// compare drops the mark of a line that has little in common with the one it replaces.
func (l codeLine) compare(other string, r row) codeLine {
	if r.kind != edited {
		return l
	}
	if l.part[1]-l.part[0] > len(l.text)*2/3 {
		l.part = [2]int{}
	}
	if strings.TrimRight(l.text, "\r\n") == strings.TrimRight(other, "\r\n") {
		l.note = lineBreak(l.text)
	}
	return l
}

// element returns the column with a height and a width of at least size.
func (c *column) element(id ElementID, size scene.Size, w *Window, cx *App) Element {
	c.size = size
	if t := ui.ThemeOf(cx); t != c.theme {
		c.theme = t
		for i := range c.lines {
			c.lines[i].runs = nil
		}
		c.width = 0
		if len(c.lines) > 0 {
			style := text.Style{Size: codeSize, Family: t.MonoFont}
			for _, l := range slices.Concat(c.widest[0], c.widest[1]) {
				c.width = max(c.width, w.TextSystem().Shape(c.lines[l.line].shown, style).Width)
			}
			c.width += 2*numberWidth + signWidth + 170
		}
	}
	return Div().ID(id.Name, id.Index).W(Px(size.W)).H(Px(size.H)).ShrinkNone().Flex().OverflowXScroll().Child(ui.SelectableParts("code", c.text, c.build))
}

func (c *column) showRows(from, to int, _ *Window, _ *App) []Element {
	c.rows = c.rows[:0]
	for i := from; i < to; i++ {
		c.rows = append(c.rows, c.row(&c.lines[i]))
	}
	return c.rows
}

func (c *column) row(l *codeLine) Element {
	t := &c.theme
	d := Div().WFull().H(Px(lineHeight)).Flex().ItemsCenter().NoWrap().FontFamily(t.MonoFont).TextSize(codeSize)
	sign, ink := "", t.Muted
	switch l.kind {
	case removed:
		sign, ink = "−", t.Removed
		d.Bg(t.Removed.Opacity(0.1))
	case added:
		sign, ink = "+", t.Added
		d.Bg(t.Added.Opacity(0.1))
	case edited:
		return d.Bg(t.Surface)
	}
	number := func(s string) {
		d.Child(Div().W(Px(numberWidth)).ShrinkNone().Pr(Px(8)).TextRight().TextColor(t.Muted).Child(Text(s)))
	}
	if c.both {
		number(l.numbers[0])
		number(l.numbers[1])
	} else {
		number(l.numbers[0] + l.numbers[1])
	}
	d.Child(Div().W(Px(signWidth)).ShrinkNone().TextCenter().TextColor(ink).Child(Text(sign)))
	if l.runs == nil && l.shown != "" {
		l.runs = c.runs(l, ink)
	}
	d.Child(c.part(l.start, l.shown, l.runs...))
	if l.note != "" {
		d.Child(Div().Ml(Px(10)).Px(Px(4)).Rounded(3).Bg(ink.Opacity(0.2)).TextColor(ink).TextSize(10).Child(Text(l.note)))
	}
	return d
}

// runs returns the colors of a line, with a mark behind the part that differs.
func (c *column) runs(l *codeLine, mark Color) []TextRun {
	code, n := c.colors[0], l.old
	if l.new > 0 {
		code, n = c.colors[1], l.new
	}
	all := []TextRun{{Len: len(l.shown)}}
	if n <= code.Lines() && code.Line(n-1) == l.text {
		all = code.Runs(n-1, c.theme)
	}
	if l.part[0] >= l.part[1] && len(l.shown) == len(l.text) {
		return all
	}
	var out []TextRun
	at := 0
	for _, r := range all {
		for end := min(at+r.Len, len(l.shown)); at < end; {
			next := end
			for _, edge := range l.part {
				if edge > at {
					next = min(next, edge)
				}
			}
			piece := r
			piece.Len = next - at
			if at >= l.part[0] && at < l.part[1] {
				piece.Background = mark.Opacity(0.28)
			}
			out = append(out, piece)
			at = next
		}
	}
	return out
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// fileList returns the list beside the changes.
func (r *review) fileList(p *page) Entity[ui.List] {
	if r.list == nil {
		list := ui.NewList(p.cx, len(r.files), func(i int, _ bool, _ *Window, _ *App) Element { return r.fileRow(i) })
		list.Read(p.cx).RowHeight(44).OnSelect(func(i int, _ *Window, _ *App) { r.current = i; p.redraw() })
		list.Read(p.cx).Select(r.current)
		r.list = &list
	}
	return *r.list
}

func (p *page) renderReview(r *review, w *Window, cx *App) Element {
	t := ui.ThemeOf(cx)
	f := r.files[r.current]
	f.open(w, cx)
	decide := func(d decision) func(*Window, *App) {
		return func(*Window, *App) {
			if f.decision == d {
				d = undecided
			}
			f.decision = d
			p.redraw()
		}
	}
	accept, reject := "Accept", "Reject"
	switch f.decision {
	case accepted:
		accept = "Accepted"
	case rejected:
		reject = "Rejected"
	}
	code := ContainerQuery(func(size scene.Size, w *Window, cx *App) Element {
		wide := size.W >= twoColumns
		view := scene.Size{W: size.W, H: size.H - 41}
		layout := "One column"
		if r.single {
			layout = "Side by side"
		}
		// Each file has its own place to the side.
		id := func(name string) ElementID { return ElementID{Name: name, Index: r.current} }
		header := Div().H(Px(40)).ShrinkNone().Flex().ItemsCenter().Gap(Px(8)).Px(Px(12)).
			Child(Div().Flex1().MinW(Px(0)).Truncate().FontSemibold().Child(Text(f.Path))).
			When(wide, func(d *DivElement) {
				d.Child(ui.Button("layout", layout).OnClick(func(*Window, *App) { r.single = !r.single; p.redraw() }))
			}).
			Child(ui.Button("reject", reject).OnClick(decide(rejected))).
			Child(ui.Button("accept", accept).Primary().OnClick(decide(accepted)))
		body := Div().Relative().Flex().H(Px(view.H)).WFull().BorderT(1).BorderColor(t.Border)
		if r.single || !wide {
			return Div().FlexCol().SizeFull().Child(header).
				Child(body.Child(f.both.element(id("both"), view, w, cx)).Child(ui.Scrollbar("bar", f.both.scroll)))
		}
		f.scrollTogether()
		half := scene.Size{W: (view.W - 1) / 2, H: view.H}
		return Div().FlexCol().SizeFull().Child(header).
			Child(body.Child(f.old.element(id("old"), half, w, cx)).
				Child(Div().W(Px(1)).HFull().Bg(t.Border)).
				Child(f.new.element(id("new"), half, w, cx)).
				Child(ui.Scrollbar("bar", f.new.scroll)))
	})
	return ui.SplitPane("review", ViewOf(r.fileList(p)), code).Start(0.24).Min(170, 320)
}

// scrollTogether moves the column that the user did not scroll to the place of the other.
func (f *fileDiff) scrollTogether() {
	from, to := f.new.scroll, f.old.scroll
	if f.old.scroll.Offset() != f.offset {
		from, to = to, from
	}
	if f.offset = from.Offset(); to.Offset() != f.offset {
		to.SetOffset(f.offset)
	}
}

func (r *review) fileRow(i int) Element {
	f := r.files[i]
	state := ""
	switch f.decision {
	case accepted:
		state = "accepted"
	case rejected:
		state = "rejected"
	}
	return Div().FlexCol().Flex1().MinW(Px(0)).
		Child(Div().Truncate().Child(Text(path.Base(f.Path)))).
		Child(Div().Flex().Gap(Px(6)).TextSize(11).
			Child(Text(fmt.Sprintf("+%d", f.added))).Child(Text(fmt.Sprintf("−%d", f.removed))).
			Child(Div().Opacity(0.7).Child(Text(state))))
}
