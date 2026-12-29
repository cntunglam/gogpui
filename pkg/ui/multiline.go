package ui

import (
	"math"
	"slices"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Submit calls the OnSubmit handler. An input with one line does so for Enter; in
// one with several lines, Enter adds a line until the app binds this action:
//
//	cx.BindKeys(gpui.Bind("enter", ui.Submit{}, "TextInput"))
type Submit struct{}

// NewLine adds a line to an input with several lines, as Enter does with Shift,
// Option, or Control if the app does not bind them.
type NewLine struct{}

// Lines makes the input as high as its text, from min to max lines. More text
// scrolls. A max of 0 means no limit. The default is one line, from which the
// text runs out sideways.
func (t *TextInput) Lines(min, max int) *TextInput {
	e := t.e
	if e.minRows = min; min < 1 {
		e.minRows = 1
	}
	if e.maxRows = max; max > 0 && max < e.minRows {
		e.maxRows = e.minRows
	}
	e.limitLines()
	return t
}

// limitLines turns line breaks into spaces if there is only one line.
func (e *editor) limitLines() {
	was := e.doc.singleLine
	if e.doc.singleLine = !e.multiple(); e.doc.singleLine && !was {
		e.doc.set(e.doc.String())
		e.doc.history.clear() // it can hold line breaks
	}
}

// multiple reports whether the input wraps its text.
func (e *editor) multiple() bool { return !e.doc.secret && (e.minRows > 1 || e.maxRows != 1) }

// caretMemo is what the last command remembers about the caret for the next one.
type caretMemo struct {
	atEnd bool // the caret is at the end of a row, not at the start of the next one
	up    bool // goal is set, by moving up or down
	goal  float32
}

// maxLayouts is for how many widths rows are kept. Layout can try several, and
// several elements can show the input.
const maxLayouts = 4

// wrapTo lays out the rows for a width of the box.
func (f *field) wrapTo(width float32) {
	i := slices.IndexFunc(f.layouts, func(l *wrapped) bool { return l.box == width })
	if i < 0 {
		if len(f.layouts) < maxLayouts {
			f.layouts = append(f.layouts, &wrapped{})
		}
		i = len(f.layouts) - 1
	}
	l, system := f.layouts[i], f.w.TextSystem()
	copy(f.layouts[1:], f.layouts[:i]) // the last used one comes first
	f.layouts[0], f.rows = l, l
	if len(l.parts) == 0 || l.box != width || l.revision != f.doc.revision || l.style != f.look.Style || l.system != system || l.fonts != system.Fonts() {
		l.update(system, f.look.Style, f.doc.text, max(width-caretWidth, 1))
		l.box, l.revision = width, f.doc.revision
	}
	f.shown = layoutKey{multiple: true, style: f.look.Style}
}

// wrapToBox lays out the rows for the box. Its width can be rounded, so the width
// that was measured for it counts.
func (f *field) wrapToBox() {
	for _, l := range f.layouts {
		if abs(l.box-f.bounds.W) < 1 {
			f.wrapTo(l.box)
			return
		}
	}
	f.wrapTo(f.bounds.W)
}

// Measure implements layout.Measurer for the text of an input with several lines.
func (f *field) Measure(known, available gpui.LayoutSize) gpui.LayoutSize {
	width := known.W
	if math.IsNaN(float64(width)) {
		width = available.W
	}
	if math.IsInf(float64(width), 0) || width <= 0 {
		return gpui.LayoutSize{H: float32(f.minRows) * f.look.LineHeight}
	}
	f.wrapTo(width)
	rows := max(f.rows.count(), f.minRows)
	if f.maxRows > 0 {
		rows = min(rows, f.maxRows)
	}
	return gpui.LayoutSize{W: width, H: float32(rows) * f.look.LineHeight}
}

// rowLeft returns where a row starts in the window. Spaces that do not fit run
// out of the box at the end of the row.
func (f *field) rowLeft(r row) float32 {
	free := f.bounds.W - r.Width - caretWidth
	if free < 0 && r.RightToLeft() {
		return f.bounds.X + free
	}
	return f.bounds.X + max(free, 0)*f.look.Align
}

// rowTop returns the upper edge of a row in the window, on a physical pixel.
func (f *field) rowTop(row int) float32 {
	return f.snap(f.bounds.Y + float32(row)*f.look.LineHeight - f.scroll)
}

func (f *field) snap(v float32) float32 {
	scale := f.w.ScaleFactor()
	return float32(math.Round(float64(v*scale))) / scale
}

// rowAt returns the row at a height in the window. outside is -1 above the first
// row and 1 below the last one.
func (f *field) rowAt(y float32) (row, outside int) {
	row = int(math.Floor(float64((y - f.bounds.Y + f.scroll) / f.look.LineHeight)))
	if last := f.rows.count() - 1; row > last {
		return last, 1
	}
	if row < 0 {
		return 0, -1
	}
	return row, 0
}

// indexAt returns the offset at a point, and whether it is at the end of a row.
func (f *field) indexAt(p scene.Point) (index int, atEnd bool) {
	f.layout()
	if !f.multiple() {
		return f.index(f.line.indexForX(p.X - f.left())), false
	}
	row, outside := f.rowAt(p.Y)
	if outside > 0 {
		return len(f.doc.text), false
	}
	return f.rows.index(row, p.X-f.rowLeft(f.rows.row(row)))
}

// caretRow returns the row that shows the caret.
func (f *field) caretRow() int { return f.rows.rowOf(f.doc.head, f.memo.atEnd) }

func (f *field) caretInRow(row, index int) scene.Bounds {
	l, r := f.w.TextSystem().Shape("", f.look.Style), f.rows.row(row)
	h := l.Ascent + l.Descent
	x := max(min(f.rowLeft(r)+r.x(index), f.bounds.X+f.bounds.W-caretWidth), f.bounds.X)
	return scene.Bounds{X: x, Y: f.rowTop(row) + (f.look.LineHeight-h)/2, W: caretWidth, H: h}
}

// followRow scrolls so that the row of the caret can be seen.
func (f *field) followRow() {
	top := float32(f.caretRow()) * f.look.LineHeight
	f.scroll = max(min(f.scroll, top), top+f.look.LineHeight-f.bounds.H)
}

// boundsInRows returns the place of the first row of a range.
func (f *field) boundsInRows(r gpui.Range) scene.Bounds {
	f.layout()
	row := f.rows.rowOf(r.Start, r.Start == r.End && r.Start == f.doc.head && f.memo.atEnd)
	b := f.caretInRow(row, r.Start)
	if r.End > r.Start {
		shown := f.rows.row(row)
		if parts := shown.selection(nil, r.Start, r.End); len(parts) > 0 {
			left := f.rowLeft(shown)
			b.X, b.W = left+parts[0].Left, parts[len(parts)-1].Right-parts[0].Left
		}
	}
	return b
}

// editRows does the commands that depend on the rows. It reports whether c is
// one of them.
func (f *field) editRows(c gpui.EditCommand) bool {
	extend := c&gpui.Selecting != 0
	forward := false
	switch c &^ gpui.Selecting {
	case gpui.MoveUp, gpui.MoveDown:
		f.moveRow(c&^gpui.Selecting == gpui.MoveDown, extend)
		return true
	case gpui.MoveToLineEnd, gpui.MoveToLineRight:
		forward = true
	case gpui.MoveToLineStart, gpui.MoveToLineLeft:
	case gpui.DeleteToLineStart, gpui.DeleteToLineEnd, gpui.DeleteToParagraphStart, gpui.DeleteToParagraphEnd:
		f.removeInRow(c)
		return true
	default:
		return false
	}
	n, _ := f.edge(forward, extend)
	row := f.rows.row(n)
	if side := c &^ gpui.Selecting; side == gpui.MoveToLineLeft || side == gpui.MoveToLineRight {
		forward = forward != row.RightToLeft()
	}
	to := row.start
	if forward {
		to = row.end
	}
	f.act(func() {
		if f.doc.settle(); extend {
			f.doc.extend(to)
		} else {
			f.doc.moveHead(to, false)
		}
		f.memo.atEnd = forward
	})
	return true
}

// edge returns the row and the offset from which a movement starts: the end of
// the selection in its direction, or with extend the end that moves.
func (f *field) edge(forward, extend bool) (row, index int) {
	f.accept()
	f.layout()
	index = f.doc.head
	if r := f.doc.selected(); !extend && r.Start < r.End {
		if index = r.Start; forward {
			index = r.End
		}
	}
	return f.rows.rowOf(index, index == f.doc.head && f.memo.atEnd), index
}

// moveRow moves the caret up or down, as near as possible to where the first of
// such movements began.
func (f *field) moveRow(down, extend bool) {
	row, from := f.edge(down, extend)
	memo := caretMemo{up: true, goal: f.memo.goal}
	if !f.memo.up {
		memo.goal = f.caretInRow(row, from).X
	}
	if row--; down {
		row += 2
	}
	to := 0
	switch {
	case row >= f.rows.count():
		to = len(f.doc.text)
	case row >= 0:
		to, memo.atEnd = f.rows.index(row, memo.goal-f.rowLeft(f.rows.row(row)))
	}
	f.act(func() {
		f.doc.moveHead(to, extend)
		f.memo = memo
	})
}

// removeInRow deletes the selection, or the text up to an edge of the row or the
// paragraph. At that edge it deletes the next character.
func (f *field) removeInRow(c gpui.EditCommand) {
	f.accept()
	f.layout()
	head := f.doc.head
	to := head
	switch row := f.rows.row(f.caretRow()); c {
	case gpui.DeleteToLineStart:
		to = min(row.start, head)
	case gpui.DeleteToLineEnd:
		to = max(row.end, head)
	default:
		to = f.doc.target(head, deletions[c])
	}
	if to == head {
		to = f.doc.target(head, movement{character, deletions[c].forward})
	}
	f.act(func() { f.doc.removeTo(to) })
}

// accept keeps unfinished text of an input method as it is.
func (f *field) accept() {
	if f.doc.composing {
		f.apply(f.doc.unmark)
	}
}

// newLine adds a line in place of the selection.
func (f *field) newLine() {
	if f.multiple() && !f.doc.readOnly {
		f.act(func() {
			f.doc.unmark()
			f.doc.insert("\n")
		})
	}
}

// submit calls the handler of the app. Unfinished text of an input method is
// only accepted.
func (f *field) submit() {
	if f.doc.composing {
		f.accept()
	} else if f.onSubmit != nil {
		f.onSubmit(f.doc.String(), f.w, f.cx)
	}
}

// seenRows returns the rows of which something is in the box and in the window.
func (f *field) seenRows() (first, last int) {
	first, _ = f.rowAt(max(f.bounds.Y, 0))
	last, _ = f.rowAt(min(f.bounds.Y+f.bounds.H, f.w.Size().H))
	return first, last
}

// paintRows draws the text, the selection behind it, and the line below
// unfinished text.
func (f *field) paintRows(w *gpui.Window, selection gpui.Color, ink gpui.Color) {
	b, d, height := f.bounds, f.doc, f.look.LineHeight
	if len(d.text) == 0 && f.placeholder != "" {
		p := w.TextSystem().Fit(f.placeholder, f.look.Style, text.Limits{Width: b.W, Lines: max(int(b.H/height+0.5), 1), Ellipsis: "…"})
		for i, l := range p.Lines {
			w.PaintText(l, b.X+max(b.W-l.Width-caretWidth, 0)*f.look.Align, baseline(scene.Bounds{Y: f.rowTop(i), H: height}, l), ink.Opacity(0.4))
		}
	}
	first, last := f.seenRows()
	r := d.selected()
	var parts []text.Interval
	for n := first; n <= last; n++ {
		row, top := f.rows.row(n), f.rowTop(n)
		left := f.rowLeft(row)
		if f.hasFocus && r.Start < r.End && r.End > row.start && (r.Start < row.end || r.Start == row.end && r.End > row.end) {
			bottom, x := f.rowTop(n+1), left+row.Width
			fill := func(x, width float32) {
				w.PaintQuad(gpui.Quad{Bounds: scene.Bounds{X: x, Y: top, W: width, H: bottom - top}, Fill: gpui.Solid(selection)})
			}
			parts = row.selection(parts[:0], r.Start, r.End)
			for _, v := range parts {
				fill(left+v.Left, v.Right-v.Left)
				x = max(x, left+v.Right)
			}
			if r.End > row.end && x < b.X+b.W && n+1 < f.rows.count() { // the line break
				fill(x, b.X+b.W-x)
			}
		}
		at := baseline(scene.Bounds{Y: top, H: height}, row.Line)
		w.PaintText(row.Line, left, at, ink)
		if d.composing {
			for _, v := range row.selection(nil, d.marked.Start, d.marked.End) {
				w.PaintTextLine(scene.Point{X: left + v.Left, Y: at + 2}, v.Right-v.Left, 1, ink, false)
			}
		}
	}
}
