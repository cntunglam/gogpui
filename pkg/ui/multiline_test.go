package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// openLines returns a window whose input has several lines and the focus, with
// the caret at the end. The box is 200 points wide.
func openLines(t *testing.T, s string, low, high int) inputTest {
	t.Helper()
	x := openInputs(t, 1)
	x.input(0).Lines(low, high).SetValue(s, x.App())
	x.input(0).FocusHandle().Focus(x.Window())
	x.Step()
	x.Edit(platform.MoveToTextEnd)
	return x
}

func (x inputTest) shownRows() []string { return x.editor().rows.shown() }

func (x inputTest) height() float32 { return x.Bounds("input/0").H }

func TestLinesGrow(t *testing.T) {
	x := openLines(t, "", 2, 4)
	line := x.editor().look.LineHeight
	empty := x.height()
	if got := x.editor().bounds.H; got != 2*line {
		t.Fatalf("an empty input is %v high, want two lines of %v", got, line)
	}
	for i, want := range []float32{0, 1, 2, 2, 2} {
		x.Edit(platform.InsertNewline)
		if got := x.height() - empty; got != want*line {
			t.Errorf("after %d new lines it grew by %v", i+1, got)
		}
	}
	if c := x.at(6 - 1); c.Y < x.editor().bounds.Y || c.Y > x.editor().bounds.Y+x.editor().bounds.H || len(x.carets()) != 1 {
		t.Errorf("the caret is at %v, outside of the box", c)
	}
	x.input(0).SetValue("", x.App())
	if x.Step(); x.height() != empty || x.editor().scroll != 0 {
		t.Errorf("the empty input is %v high, scrolled by %v", x.height(), x.editor().scroll)
	}

	x = openLines(t, strings.Repeat("a\n", 9), 0, 0)
	if got := x.editor().bounds.H; got != 10*line {
		t.Errorf("without a limit, 10 lines are %v high", got)
	}
	x = openLines(t, "một hai ba bốn năm sáu bảy tám chín mười", 1, 5)
	rows := x.shownRows()
	if len(rows) < 2 || x.editor().bounds.H != float32(len(rows))*line {
		t.Errorf("%d rows are %v high", len(rows), x.editor().bounds.H)
	}
}

func TestNewLines(t *testing.T) {
	x := openLines(t, "", 1, 5)
	var sent []string
	x.input(0).OnSubmit(func(s string, _ *gpui.Window, _ *gpui.App) { sent = append(sent, s) })
	x.Type("a")
	x.Edit(platform.InsertNewline)
	x.Type("b")
	if x.expect("Enter", "a\nb|"); len(sent) > 0 {
		t.Errorf("Enter sends %q", sent)
	}

	x.App().BindKeys(gpui.Bind("enter", Submit{}, "TextInput"), gpui.Bind("alt-enter", NewLine{}, "TextInput"))
	x.Key("enter")
	x.expect("Enter that sends", "a\nb|")
	if !slices.Equal(sent, []string{"a\nb"}) {
		t.Errorf("Enter sends %q", sent)
	}
	if x.Key("shift-enter") {
		t.Error("the binding of Enter takes Shift-Enter")
	}
	x.Edit(platform.InsertNewline) // what the system makes of it
	x.Key("alt-enter")
	x.expect("other keys", "a\nb\n\n|")

	x.editor().SetMarked(nil, "に", gpui.Range{Start: 1, End: 1})
	x.Key("enter")
	x.expect("Enter during a composition", "a\nb\n\nに|")
	if _, on := x.editor().MarkedRange(); on || len(sent) != 1 {
		t.Errorf("composing %v, sent %q", on, sent)
	}

	x.input(0).ReadOnly(true)
	if x.Edit(platform.InsertNewline) {
		t.Error("an input that is only read takes Enter")
	}
	x.expect("read only", "a\nb\n\nに|")
}

func TestPasteLines(t *testing.T) {
	x := openLines(t, "", 1, 5)
	x.Platform().WriteClipboard("a\r\nb\rc\u2028d")
	x.Key("cmd-v")
	x.expect("pasted", "a\nb\nc\nd|")
	x.Key("cmd-z")
	x.expect("undone", "|")
}

func TestMoveByRow(t *testing.T) {
	x := openLines(t, "aaaaaaaa\nbb\ncccccccc", 1, 5)
	press := func(what string, want string, commands ...gpui.EditCommand) {
		t.Helper()
		for _, c := range commands {
			x.Edit(c)
		}
		x.expect(what, want)
	}
	press("up to a short row", "aaaaaaaa\nbb|\ncccccccc", platform.MoveUp)
	press("the place is kept", "aaaaaaaa|\nbb\ncccccccc", platform.MoveUp)
	press("up from the first row", "|aaaaaaaa\nbb\ncccccccc", platform.MoveUp)
	press("down again", "aaaaaaaa\nbb|\ncccccccc", platform.MoveDown)
	press("left", "aaaaaaaa\nb|b\ncccccccc", platform.MoveLeft)
	press("down after another movement", "aaaaaaaa\nbb\nc|ccccccc", platform.MoveDown)
	press("down from the last row", "aaaaaaaa\nbb\ncccccccc|", platform.MoveDown)
	press("selecting", "aaaaaaaa\nb|b\ncccccccc|", platform.MoveUp|platform.Selecting)
	press("up from a selection", "a|aaaaaaa\nbb\ncccccccc", platform.MoveUp)
	press("selecting down", "aa|aaaaaa\nbb|\ncccccccc", platform.MoveRight, platform.MoveRight|platform.Selecting, platform.MoveDown|platform.Selecting)
	press("selecting across the other end", "a|a|aaaaaa\nbb\ncccccccc", platform.MoveLeft|platform.Selecting, platform.MoveUp|platform.Selecting)
}

func TestMoveInWrappedRows(t *testing.T) {
	const s = "một hai ba bốn năm sáu bảy tám chín mười một hai ba"
	x := openLines(t, s, 1, 9)
	rows := x.shownRows()
	if len(rows) < 3 {
		t.Fatalf("rows %q", rows)
	}
	first, second := len(units(rows[0])), 0
	second = x.editor().rows.parts[0].start + int(x.editor().rows.parts[0].rows[1])
	u := units(s)
	place := func(i int) string { return string16(u[:i]) + "|" + string16(u[i:]) }
	x.clickAt(x.at(second+3), 1, 0)
	x.Edit(platform.MoveToLineLeft)
	x.expect("Cmd-Left", place(second))
	x.Edit(platform.MoveToLineRight)
	end := second + len(units(rows[1]))
	x.expect("Cmd-Right", place(end))
	x.Edit(platform.MoveToLineRight)
	x.expect("Cmd-Right again", place(end))
	x.Edit(platform.MoveUp)
	x.Edit(platform.MoveToLineEnd)
	x.expect("the end of the first row", place(first))
	x.Edit(platform.MoveDown)
	x.Edit(platform.MoveToLineRight)
	x.Edit(platform.DeleteToLineStart)
	x.expect("Cmd-Backspace", string16(u[:second])+"|"+string16(u[end:]))
	x.Key("cmd-z")
	x.expect("undo", place(end))
}

func string16(u []uint16) string { d := document{text: u}; return d.String() }

// A word that is wider than the box has places that belong to two rows.
func TestCaretAtTheEndOfASplitWord(t *testing.T) {
	x := openLines(t, strings.Repeat("a", 60), 1, 9)
	x.Edit(platform.MoveToTextStart)
	x.Edit(platform.MoveToLineRight)
	e := x.editor()
	end := e.doc.head
	c := e.caret(end)
	if e.caretRow() != 0 || c.X < e.bounds.X+e.bounds.W-20 || len(x.carets()) != 1 {
		t.Fatalf("Cmd-Right leads to row %d at %v", e.caretRow(), c)
	}
	x.Edit(platform.MoveToLineRight)
	if e.doc.head != end || e.caretRow() != 0 {
		t.Errorf("Cmd-Right again leads to %d in row %d", e.doc.head, e.caretRow())
	}
	x.Edit(platform.MoveDown)
	if e.doc.head != 2*end || e.caretRow() != 1 {
		t.Errorf("Down leads to %d in row %d", e.doc.head, e.caretRow())
	}
	x.Edit(platform.MoveUp)
	x.Edit(platform.MoveToLineLeft)
	if e.doc.head != 0 {
		t.Errorf("Cmd-Left leads to %d", e.doc.head)
	}
	x.clickAt(scene.Point{X: e.bounds.X + e.bounds.W - 1, Y: e.bounds.Y + 3}, 1, 0)
	if e.doc.head != end || e.caretRow() != 0 {
		t.Errorf("a click leads to %d in row %d", e.doc.head, e.caretRow())
	}
	x.Edit(platform.MoveRight)
	if e.doc.head != end+1 || e.caretRow() != 1 {
		t.Errorf("Right leads to %d in row %d", e.doc.head, e.caretRow())
	}
}

func TestDeleteInRows(t *testing.T) {
	x := openLines(t, "ab\ncd", 1, 5)
	x.Edit(platform.DeleteToLineStart)
	x.expect("to the start of the line", "ab\n|")
	x.Edit(platform.DeleteToLineStart)
	x.expect("the line break", "ab|")
	x.Key("cmd-z")
	x.Edit(platform.MoveToTextStart)
	x.Edit(platform.DeleteToParagraphEnd)
	x.Edit(platform.DeleteToParagraphEnd)
	x.expect("Ctrl-K twice", "|cd")
}

func TestMouseInRows(t *testing.T) {
	x := openLines(t, "một hai\nba bốn\nnăm", 5, 5)
	x.clickAt(right(x.at(9), 2), 2, 0)
	x.expect("a double click", "một hai\n|ba| bốn\nnăm")
	x.clickAt(right(x.at(9), 2), 3, 0)
	x.expect("a triple click", "một hai\n|ba bốn\n|năm")
	e := x.editor()
	x.clickAt(scene.Point{X: e.bounds.X + 2, Y: e.bounds.Y + e.bounds.H - 2}, 1, 0)
	x.expect("below the text", "một hai\nba bốn\nnăm|")
	x.clickAt(scene.Point{X: e.bounds.X + e.bounds.W - 2, Y: x.at(1).Y}, 1, 0)
	x.expect("behind a line", "một hai|\nba bốn\nnăm")
	x.clickAt(x.at(10), 1, gpui.ModShift)
	x.expect("a click with Shift", "một hai|\nba| bốn\nnăm")

	x.clickAt(x.at(4), 1, 0)
	x.Down(x.at(4))
	x.Drag(x.at(11))
	x.expect("dragging", "một |hai\nba |bốn\nnăm")
	x.Drag(scene.Point{X: e.bounds.X, Y: e.bounds.Y - 30})
	x.expect("dragging above", "|một |hai\nba bốn\nnăm")
	x.Drag(scene.Point{X: e.bounds.X, Y: e.bounds.Y + e.bounds.H + 30})
	x.expect("dragging below", "một |hai\nba bốn\nnăm|")
	x.Up(e.mouse)
}

func TestScrollInRows(t *testing.T) {
	x := openLines(t, strings.Repeat("dòng\n", 30), 1, 4)
	e := x.editor()
	line := e.look.LineHeight
	if e.scroll != 27*line {
		t.Fatalf("at the end it is scrolled by %v, want %v", e.scroll, 27*line)
	}
	x.Edit(platform.MoveUp)
	if e.scroll != 27*line {
		t.Errorf("a caret that can be seen scrolls to %v", e.scroll)
	}
	x.Edit(platform.MoveToTextStart)
	if e.scroll != 0 {
		t.Errorf("at the start it is scrolled by %v", e.scroll)
	}
	inside := scene.Point{X: e.bounds.X + 5, Y: e.bounds.Y + 5}
	x.Scroll(inside, scene.Point{Y: -50})
	if e.scroll != 50 || len(x.carets()) != 0 {
		t.Errorf("a swipe scrolls by %v with %d carets", e.scroll, len(x.carets()))
	}
	x.Type("x")
	if x.expect("typing", "x|"+strings.Repeat("dòng\n", 30)); e.scroll != 0 {
		t.Errorf("typing leaves it scrolled by %v", e.scroll)
	}

	x.Down(inside)
	x.Drag(scene.Point{X: e.bounds.X + 5, Y: e.bounds.Y + e.bounds.H + 5})
	before := e.doc.head
	for range 100 {
		x.Advance(dragScroll)
	}
	if e.doc.head != len(e.doc.text) || before == e.doc.head || e.scroll != e.overflow() {
		t.Errorf("dragging below leads from %d to %d of %d, scrolled by %v of %v", before, e.doc.head, len(e.doc.text), e.scroll, e.overflow())
	}
	x.Up(e.mouse)
	x.Window().Blur()
	if x.Step(); e.scroll != e.overflow() {
		t.Errorf("without the focus it is scrolled by %v", e.scroll)
	}
}

func TestFocusInRows(t *testing.T) {
	x := openInputs(t, 2)
	x.input(1).Lines(1, 5).SetValue("một\nhai", x.App())
	x.Click("input/0")
	x.Key("tab")
	if d := x.input(1).e.doc; !x.input(1).e.focused[0].hasFocus || d.selection != (selection{7, 7}) {
		t.Errorf("Tab changes the selection to %v", d.selection)
	}
}

func TestUndoInRows(t *testing.T) {
	x := openLines(t, strings.Repeat("a\n", 20), 1, 4)
	e := x.editor()
	x.Edit(platform.MoveToTextStart)
	x.Type("x")
	x.Edit(platform.MoveToTextEnd)
	x.Key("cmd-z")
	if x.expect("undo", "|"+strings.Repeat("a\n", 20)); e.scroll != 0 {
		t.Errorf("undo leaves the caret out of view, scrolled by %v", e.scroll)
	}
}

// Apple's Telex replaces letters of the word before the caret.
func TestTelexInTheMiddle(t *testing.T) {
	const before, after = "Tôi đang viết ", " cho bạn, một đoạn văn dài hơn một dòng.\nDòng cuối"
	x := openLines(t, before+after, 1, 9)
	e := x.editor()
	x.clickAt(x.at(len(units(before))), 1, 0)
	start := len(units(before))
	for _, k := range []struct{ replace, text string }{
		{"", "v"}, {"", "i"}, {"", "e"}, {"e", "ê"}, {"", "t"}, {"êt", "ệt"}, {"", " "},
		{"", "d"}, {"d", "đ"}, {"", "u"}, {"", "o"}, {"uo", "ươ"}, {"", "n"}, {"", "g"}, {"ương", "ường"},
	} {
		at := e.SelectedRange()
		e.Replace(&gpui.Range{Start: at.Start - len(units(k.replace)), End: at.End}, k.text)
		x.Step()
		b := e.BoundsForRange(e.SelectedRange())
		if b.X < e.bounds.X || b.X > e.bounds.X+e.bounds.W || b.Y < e.bounds.Y || b.Y+b.H > e.bounds.Y+e.bounds.H {
			t.Errorf("after %q the caret is at %v outside of %v", k.text, b, e.bounds)
		}
	}
	x.expect("typed in the middle", before+"việt đường|"+after)
	second := e.rows.rowOf(start+10, false)
	if b := e.BoundsForRange(gpui.Range{Start: start + 10, End: start + 10}); second != 1 || b.Y < e.bounds.Y+e.look.LineHeight {
		t.Errorf("the word is in row %d at %v", second, b)
	}
	x.Key("cmd-z")
	x.expect("undo", before+"việt |"+after)
}

func TestCompositionAcrossRows(t *testing.T) {
	x := openLines(t, "một hai ba bốn năm ", 1, 9)
	e := x.editor()
	e.SetMarked(nil, "にほんごにほんごにほんご", gpui.Range{Start: 12, End: 12})
	x.Step()
	if n := e.rows.count(); n < 2 || e.bounds.H != float32(n)*e.look.LineHeight {
		t.Errorf("%d rows are %v high", n, e.bounds.H)
	}
	if n := len(x.Scene().Underlines); n == 0 {
		t.Error("unfinished text has no line below it")
	}
	e.Unmark()
	x.Key("cmd-z")
	x.expect("undo", "một hai ba bốn năm |")
}

func TestSelectionAcrossRows(t *testing.T) {
	x := openLines(t, "aa\n\nbb", 1, 5)
	x.Key("cmd-a")
	e, scale := x.editor(), x.Window().ScaleFactor()
	quads := shownSelection(x.Scene())
	if len(quads) < 3 {
		t.Fatalf("%d parts are selected", len(quads))
	}
	area := float32(0)
	for _, q := range quads {
		area += q.Bounds[2] * q.Bounds[3] / scale / scale
	}
	last := e.rows.row(2).x(6)
	if want := (2*e.bounds.W + last) * e.look.LineHeight; area < want-20 || area > want+20 {
		t.Errorf("the selection covers %v, want %v", area, want)
	}
}

func TestLongTextInRows(t *testing.T) {
	paragraph := strings.Repeat("Người dùng gõ 😀 ", 12) + "\n"
	for _, s := range []string{strings.Repeat(paragraph, 1<<20/len(paragraph)), strings.Repeat("x", 100000)} {
		x := openLines(t, "", 1, 8)
		x.Platform().WriteClipboard(s)
		x.Key("cmd-v")
		if v := x.input(0).Value(); v != s {
			t.Fatalf("%d bytes arrive of %d", len(v), len(s))
		}
		x.Edit(platform.MoveUp)
		start := time.Now()
		const keys = 50
		for range keys {
			x.Type("a")
			x.Edit(platform.MoveLeft)
		}
		if per := time.Since(start) / (2 * keys); per > 16*time.Millisecond && !testing.Short() { // make test uses -short with the race detector
			t.Errorf("a key takes %v", per)
		}
		x.editor().rows.check(t)
	}
}

func TestLinesAndPassword(t *testing.T) {
	x := openLines(t, "", 1, 5)
	x.input(0).Password(true)
	x.Platform().WriteClipboard("a\nb")
	x.Key("cmd-v")
	if v := x.input(0).Value(); v != "a b" {
		t.Errorf("a password holds %q", v)
	}
}

func TestRightToLeftRows(t *testing.T) {
	x := openLines(t, "abc שלום\nשלום לכולם", 1, 5)
	e := x.editor()
	for _, c := range []struct {
		from    int
		command gpui.EditCommand
		want    int
	}{
		{0, platform.MoveToLineRight, 8}, {0, platform.MoveToLineEnd, 8}, {6, platform.MoveToLineLeft, 0},
		{12, platform.MoveToLineEnd, 19}, {12, platform.MoveToLineLeft, 19}, {12, platform.MoveToLineRight, 9}, {19, platform.MoveToLineStart, 9},
	} {
		e.doc.moveTo(c.from)
		if x.Edit(c.command); e.doc.head != c.want {
			t.Errorf("command %d leads from %d to %d, want %d", c.command, c.from, e.doc.head, c.want)
		}
	}
	x.clickAt(x.at(5), 1, 0)
	x.Edit(platform.MoveForward | platform.Selecting)
	x.Edit(platform.MoveForward | platform.Selecting)
	if n := len(shownSelection(x.Scene())); n != 1 {
		t.Errorf("a selection inside of a row has %d parts", n)
	}
	e.doc.moveTo(0)
	x.Edit(platform.DeleteToLineEnd)
	x.expect("delete to the end", "|\nשלום לכולם")
}

func TestSpacesAtTheEnd(t *testing.T) {
	const s = "một hai ba bốn năm sáu bảy tám"
	x := openLines(t, s, 1, 9)
	e := x.editor()
	if e.rows.count() < 2 {
		t.Fatal("the text has one row")
	}
	for i := range 3 {
		before := e.caret(e.doc.head).X
		x.Type(" ")
		if after := e.caret(e.doc.head).X; after < before+2 {
			t.Errorf("space %d moves the caret from %v to %v", i+1, before, after)
		}
	}
	end := len(e.doc.text)
	x.Edit(platform.MoveToLineStart)
	x.Edit(platform.MoveToLineEnd)
	x.expect("End", s+"   |")
	for i := end - 3; i <= end; i++ {
		x.clickAt(x.at(i), 1, 0)
		if e.doc.head != i {
			t.Errorf("a click at %d leads to %d", i, e.doc.head)
		}
	}
	x.Type(strings.Repeat(" ", 100))
	if c := e.caret(e.doc.head); c.X > e.bounds.X+e.bounds.W {
		t.Errorf("many spaces lead out of the box to %v", c.X)
	}
	x = openLines(t, "שלום לכולם שלום לכולם שלום לכולם ", 1, 9)
	e = x.editor()
	if c, letter := e.caret(e.doc.head).X, e.caret(e.doc.head-1).X; c > letter {
		t.Errorf("a space after text from right to left leads from %v to %v", letter, c)
	}
}

// pane shows one input in boxes of different widths.
type pane struct {
	in     gpui.Entity[TextInput]
	widths []gpui.Length
}

func (p *pane) Render(*gpui.Window, *gpui.Context[pane]) gpui.Element {
	d := gpui.Div().FlexCol().W(gpui.Px(301)).TextSize(16)
	for i, width := range p.widths {
		d.Child(gpui.Div().ID("box", i).W(width).Child(gpui.ViewOf(p.in)))
	}
	return d
}

func openPane(t *testing.T, s string, widths ...gpui.Length) (*gpuitest.Test[pane], *TextInput) {
	t.Helper()
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(_ *gpui.Window, cx *gpui.Context[pane]) pane {
		in := NewTextInput(cx.App)
		in.Read(cx.App).Lines(1, 0).SetValue(s, cx.App)
		return pane{in, widths}
	})
	x.Step()
	return x, x.Root().in.Read(x.App())
}

func fieldOf(in *TextInput) *field { return in.e.fields[0].Value() }

func TestRowsAtFractionalWidths(t *testing.T) {
	var s strings.Builder
	for i := range 40 {
		fmt.Fprintf(&s, "đoạn văn số %d có vài chữ để xuống dòng\n", i)
	}
	x, in := openPane(t, s.String(), gpui.Rel(1.0/3))
	for width := range 60 {
		x.Update(func(p *pane, cx *gpui.Context[pane]) { p.widths[0] = gpui.Rel(0.3 + float32(width)/171); cx.Notify() })
		x.Step()
		f := fieldOf(in)
		if want := float32(f.rows.count()) * f.look.LineHeight; abs(f.bounds.H-want) > 1 {
			t.Fatalf("%d rows are %v high at the width %v", f.rows.count(), f.bounds.H, f.bounds.W)
		}
	}
	f := fieldOf(in)
	layouts := slices.Clone(f.layouts)
	for _, l := range layouts {
		l.parts[0].rows = slices.Clone(l.parts[0].rows)
	}
	first := &f.rows.parts[0].rows[0]
	x.Window().Refresh()
	if x.Step(); &f.rows.parts[0].rows[0] != first || len(f.layouts) != len(layouts) {
		t.Error("a frame without a change wraps the text again")
	}
}

func TestRowsInTwoWidths(t *testing.T) {
	x, in := openPane(t, "một hai ba bốn năm sáu bảy tám chín mười", gpui.Px(300), gpui.Px(100))
	glyphs := func() int { return len(x.Scene().MonochromeSprites) }
	both := glyphs()
	in.FocusHandle().Focus(x.Window())
	in.Lines(1, 1)
	in.Lines(1, 4).SetValue(strings.Repeat("a\n", 50), x.App())
	x.Step()
	f := fieldOf(in)
	x.Edit(platform.MoveToTextStart)
	x.Scroll(scene.Point{X: f.bounds.X + 5, Y: f.bounds.Y + 5}, scene.Point{Y: -60})
	x.Step()
	if f.scroll != 60 {
		t.Errorf("a swipe over one of two boxes scrolls by %v", f.scroll)
	}
	in.Lines(1, 0).SetValue("một hai ba bốn năm sáu bảy tám chín mười", x.App())
	x.Window().Blur()
	x.Step()
	both = glyphs()
	x.Update(func(p *pane, cx *gpui.Context[pane]) { p.widths = p.widths[:1]; cx.Notify() })
	x.Step()
	if one := glyphs(); both != 2*one || one == 0 {
		t.Errorf("two boxes show %d letters, one shows %d", both, one)
	}
}

func TestSwitchingLinesInANarrowBox(t *testing.T) {
	for _, width := range []float32{0, 1, 10, 18} {
		x, in := openPane(t, "một hai", gpui.Px(width))
		for _, high := range []int{1, 5, 1, 0} {
			in.Lines(1, high)
			x.Window().Refresh()
			x.Step()
		}
	}
}

func TestRowsFollowTheirFonts(t *testing.T) {
	x := openInputs(t, 1)
	x.input(0).Lines(1, 0).SetValue(strings.Repeat("漢字かな交じり文です。", 12), x.App())
	x.Step()
	x.UseInstalledFonts()
	x.RunUntilParked()
	f := fieldOf(x.input(0))
	x.input(0).Lines(1, 5).SetValue(strings.Repeat("漢字かな交じり文です。\n", 30), x.App())
	x.App().UseBundledFonts()
	x.input(0).FocusHandle().Focus(x.Window())
	x.Step()
	x.Edit(platform.MoveToTextEnd)
	x.UseInstalledFonts()
	x.RunUntilParked()
	if c := f.caret(f.doc.head); c.Y < f.bounds.Y || c.Y > f.bounds.Y+f.bounds.H {
		t.Errorf("new fonts leave the caret at %v outside of %v", c, f.bounds)
	}
	x.input(0).Lines(1, 0)
	x.Window().Refresh()
	x.Step()
	anew := &wrapped{}
	anew.update(f.w.TextSystem(), f.look.Style, f.doc.text, f.rows.width)
	if n := anew.count(); f.rows.count() != n || f.bounds.H != float32(n)*f.look.LineHeight {
		t.Errorf("%d rows are %v high, want %d rows", f.rows.count(), f.bounds.H, n)
	}
}

func TestChangesByTheAppInRows(t *testing.T) {
	x := openLines(t, "aaaaaaaa\nbb\ncccccccc", 1, 5)
	x.Edit(platform.MoveUp)
	x.input(0).SetValue("aaaaaaaa\nbb\nccccccccc", x.App())
	if x.editor().memo != (caretMemo{}) {
		t.Error("SetValue keeps the column of Up and Down")
	}
	x.input(0).Lines(1, 1)
	if v := x.input(0).Value(); v != "aaaaaaaa bb ccccccccc" {
		t.Errorf("one line holds %q", v)
	}
	x.Window().Refresh()
	x.Step()
	x.Key("cmd-z")
	if v := x.input(0).Value(); strings.Contains(v, "\n") {
		t.Errorf("undo brings line breaks back: %q", v)
	}
}

// Arrows visit every place once, in both directions.
func TestArrowsVisitEveryPlace(t *testing.T) {
	for _, s := range []string{
		"một hai ba bốn năm    sáu bảy tám chín",
		"một hai ba bốn năm sáu bảy tám   ",
		"một hai\n\n  ba  \n",
		"שלום לכולם שלום    לכולם שלום לכולם   ",
	} {
		x := openLines(t, s, 1, 9)
		e := x.editor()
		n := len(e.doc.text)
		forward, back := platform.MoveRight, platform.MoveLeft
		if e.rows.row(0).RightToLeft() {
			forward, back = back, forward
		}
		x.Edit(platform.MoveToTextStart)
		for i := 1; i <= n; i++ {
			if x.Edit(forward); e.doc.head != i {
				t.Fatalf("%q: forward leads to %d, want %d", s, e.doc.head, i)
			}
		}
		for i := n - 1; i >= 0; i-- {
			if x.Edit(back); e.doc.head != i {
				t.Fatalf("%q: back leads to %d, want %d", s, e.doc.head, i)
			}
		}
	}
}

func TestSpacesInAlignedRows(t *testing.T) {
	for _, s := range []string{"một hai ba bốn năm sáu bảy tám", "שלום לכולם שלום לכולם שלום לכולם"} {
		for _, align := range []float32{0, 0.5, 1} {
			x := openLines(t, s, 1, 9)
			x.input(0).Style(func(box *gpui.DivElement) {
				switch align {
				case 0.5:
					box.TextCenter()
				case 1:
					box.TextRight()
				}
			})
			x.Window().Refresh()
			x.Step()
			e := x.editor()
			if e.look.Align != align {
				t.Fatalf("the alignment is %v, want %v", e.look.Align, align)
			}
			for range 80 {
				x.Type(" ")
				if c := e.caret(e.doc.head); c.X < e.bounds.X || c.X+c.W > e.bounds.X+e.bounds.W+0.01 || len(x.carets()) != 1 {
					t.Fatalf("%q, alignment %v: after %d units the caret is at %v outside of %v", s, align, e.doc.head, c, e.bounds)
				}
			}
			before := e.rows.row(e.caretRow()).Width
			if x.Type(" "); e.rows.row(e.caretRow()).Width <= before {
				t.Errorf("%q, alignment %v: a space does not count", s, align)
			}
		}
	}
}

func TestSpacesAndTabsBehindRows(t *testing.T) {
	x := openLines(t, "một hai ba bốn năm sáu bảy tám   \nx", 1, 9)
	x.Key("cmd-a")
	quads := shownSelection(x.Scene())
	for i, a := range quads {
		for _, b := range quads[:i] {
			if a.Bounds[0] < b.Bounds[0]+b.Bounds[2]-0.1 && b.Bounds[0] < a.Bounds[0]+a.Bounds[2]-0.1 && a.Bounds[1] < b.Bounds[1]+b.Bounds[3]-0.1 && b.Bounds[1] < a.Bounds[1]+a.Bounds[3]-0.1 {
				t.Errorf("%v and %v are drawn over each other", a.Bounds, b.Bounds)
			}
		}
	}

	x = openLines(t, "một hai ba bốn năm sáu bảy tám\t", 1, 9)
	e := x.editor()
	alone := e.caret(e.doc.head).X
	x.Type("i")
	x.Edit(platform.MoveLeft)
	if with := e.caret(e.doc.head).X; abs(with-alone) > 0.1 {
		t.Errorf("a tab leads to %v, and to %v with a letter behind it", alone, with)
	}

	x = openLines(t, "một hai ba bốn năm sáu bảy tám"+strings.Repeat(" ", 100000), 1, 9)
	e = x.editor()
	start := time.Now()
	e.indexAt(scene.Point{X: e.bounds.X + e.bounds.W, Y: e.bounds.Y + e.bounds.H - 5})
	if d := time.Since(start); d > 100*time.Millisecond && !testing.Short() { // make test uses -short with the race detector
		t.Errorf("a click behind many spaces takes %v", d)
	}
}

func TestOnlyRowsInTheWindowAreDrawn(t *testing.T) {
	x := openLines(t, strings.Repeat("aaaa\n", 2000), 1, 0)
	if n := len(x.Scene().MonochromeSprites); n == 0 || n > 200 {
		t.Errorf("%d letters are drawn", n)
	}
}

func TestUndoAfterChangingToOneLine(t *testing.T) {
	x := openLines(t, "", 1, 5)
	x.Type("a")
	x.Edit(platform.InsertNewline)
	x.Type("b")
	x.Edit(platform.MoveLeft)
	x.Edit(platform.DeleteBackward)
	x.input(0).Lines(1, 1)
	x.Window().Refresh()
	x.Step()
	x.Key("cmd-z")
	if v := x.input(0).Value(); v != "ab" {
		t.Errorf("undo leads to %q", v)
	}
}

// The last row starts with a word that runs against the paragraph.
func TestSpacesInMixedRows(t *testing.T) {
	for _, s := range []string{"một hai ba bốn năm שלום לכולם", "שלום לכולם שלום לכולם một hai ba"} {
		x := openLines(t, s, 1, 9)
		e := x.editor()
		if n := e.rows.count(); n < 2 {
			t.Fatalf("%q has %d rows", s, n)
		}
		for i := range 3 {
			// Between the caret and the start of the row, wherever the row is.
			length := func() float32 {
				r := e.rows.row(e.caretRow())
				if r.RightToLeft() {
					return r.Width - r.x(e.doc.head)
				}
				return r.x(e.doc.head)
			}
			before := length()
			if x.Type(" "); length() < before+1 {
				t.Errorf("%q: space %d leaves the caret %v behind the start of the row", s, i+1, before)
			}
		}
		end := e.doc.head
		if x.clickAt(x.at(end), 1, 0); e.doc.head != end {
			t.Errorf("%q: a click at %d leads to %d", s, end, e.doc.head)
		}
		// Every place is visited once on the way through the text.
		for _, right := range []bool{e.rows.row(0).RightToLeft(), !e.rows.row(0).RightToLeft()} {
			command, from := platform.MoveLeft, platform.MoveToTextEnd
			if right {
				command = platform.MoveRight
			}
			if right != e.rows.row(0).RightToLeft() {
				from = platform.MoveToTextStart
			}
			x.Edit(from)
			seen := map[int]bool{e.doc.head: true}
			for range 2 * end {
				before := e.doc.head
				if x.Edit(command); e.doc.head == before {
					break
				} else if seen[e.doc.head] {
					t.Fatalf("%q: arrows lead back to %d", s, e.doc.head)
				}
				seen[e.doc.head] = true
			}
			if len(seen) != end+1 {
				t.Errorf("%q: arrows visit %d places of %d", s, len(seen), end+1)
			}
		}
	}
}
