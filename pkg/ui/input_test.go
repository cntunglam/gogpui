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

// form is a window that only places inputs.
type form struct{ inputs []gpui.Entity[TextInput] }

func (f *form) Render(*gpui.Window, *gpui.Context[form]) gpui.Element {
	d := gpui.Div().FlexCol().P(gpui.Px(20)).Gap(gpui.Px(10)).TextSize(16)
	for i, in := range f.inputs {
		d.Child(gpui.Div().ID("input", i).W(gpui.Px(200)).Child(gpui.ViewOf(in)))
	}
	return d
}

type inputTest struct {
	*gpuitest.Test[form]
	t    *testing.T
	last *(*field) // the one that had the focus last
}

func openInputs(t *testing.T, n int) inputTest {
	t.Helper()
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(_ *gpui.Window, cx *gpui.Context[form]) (f form) {
		for range n {
			f.inputs = append(f.inputs, NewTextInput(cx.App))
		}
		return f
	})
	x.Send(platform.FocusEvent{Focused: true})
	return inputTest{x, t, new(*field)}
}

// openWith returns a window whose input has the focus and a text, with the caret
// at the end.
func openWith(t *testing.T, s string) inputTest {
	t.Helper()
	x := openInputs(t, 1)
	x.input(0).SetValue(s, x.App())
	x.input(0).FocusHandle().Focus(x.Window())
	x.Step()
	x.Edit(platform.MoveToTextEnd)
	return x
}

func (x inputTest) input(i int) *TextInput { return x.Root().inputs[i].Read(x.App()) }

// editor returns the first input as the window shows it, once it had the focus.
func (x inputTest) editor() *field {
	if on := x.input(0).e.focused; len(on) > 0 {
		*x.last = on[len(on)-1]
	}
	return *x.last
}

// expect checks the text with | at the ends of the selection.
func (x inputTest) expect(what, want string) {
	x.t.Helper()
	d := x.editor().doc
	r := d.selected()
	got := d.slice(gpui.Range{End: r.Start}) + "|"
	if r.Start < r.End {
		got += d.slice(r) + "|"
	}
	if got += d.slice(gpui.Range{Start: r.End, End: len(d.text)}); got != want {
		x.t.Errorf("%s: %q, want %q", what, got, want)
	}
}

// at returns the place of an offset in the text.
func (x inputTest) at(index int) scene.Point {
	b := x.editor().caret(index)
	return scene.Point{X: b.X, Y: b.Y + b.H/2}
}

func (x inputTest) mouse(kind platform.MouseKind, p scene.Point, clicks int, mods platform.Modifiers) {
	x.Send(platform.MouseEvent{Kind: kind, Position: p, ClickCount: clicks, Modifiers: mods})
}

func (x inputTest) clickAt(p scene.Point, clicks int, mods platform.Modifiers) {
	x.mouse(platform.MouseMove, p, 0, 0)
	for n := 1; n <= clicks; n++ {
		x.mouse(platform.MouseDown, p, n, mods)
		x.mouse(platform.MouseUp, p, n, mods)
	}
}

func right(p scene.Point, by float32) scene.Point { return scene.Point{X: p.X + by, Y: p.Y} }

func (x inputTest) carets() (found []scene.Quad) {
	scale := x.Window().ScaleFactor()
	for _, q := range x.Scene().Quads {
		if q.Bounds[2] <= 2*scale && q.Bounds[2] > 0 && q.Bounds[3] > 10*scale {
			found = append(found, q)
		}
	}
	return found
}

func TestInputTyping(t *testing.T) {
	x := openInputs(t, 1)
	x.Click("input/0")
	x.Type("Xin chào")
	x.expect("typing", "Xin chào|")
	if n := len(x.Scene().MonochromeSprites); n != 7 {
		t.Errorf("%d glyphs for 7 letters", n)
	}
	if x.input(0).Value() != "Xin chào" {
		t.Errorf("Value is %q", x.input(0).Value())
	}
	in := x.Platform().InputHandler()
	in.Replace(&platform.Range{Start: 4, End: 8}, "chÀo")
	x.expect("an input method replaces a word", "Xin chÀo|")
	in.SetMarked(nil, "nihon", platform.Range{Start: 5, End: 5})
	x.Step()
	if n := len(x.Scene().Underlines); n != 1 {
		t.Errorf("%d lines under unfinished text", n)
	}
	if r, ok := in.MarkedRange(); !ok || r != (platform.Range{Start: 8, End: 13}) {
		t.Errorf("the marked range is %v, %v", r, ok)
	}
	x.Send(platform.FocusEvent{})
	if _, ok := in.MarkedRange(); ok || x.input(0).Value() != "Xin chÀonihon" {
		t.Error("the composition goes on in an inactive window")
	}
}

func TestInputShortcuts(t *testing.T) {
	x := openWith(t, "one two")
	x.Key("cmd-a")
	x.expect("Command-A", "|one two|")
	x.Key("cmd-c")
	if s := x.Platform().ReadClipboard(); s != "one two" {
		t.Errorf("Command-C copies %q", s)
	}
	x.Edit(platform.MoveRight)
	x.Key("cmd-c")
	if s := x.Platform().ReadClipboard(); s != "one two" {
		t.Errorf("Command-C without a selection copies %q", s)
	}
	x.Platform().WriteClipboard(" a\nb")
	x.Key("cmd-v")
	x.expect("Command-V", "one two a b|")
	x.Edit(platform.MoveWordLeft | platform.Selecting)
	x.Key("cmd-x")
	x.expect("Command-X", "one two a |")
	if s := x.Platform().ReadClipboard(); s != "b" {
		t.Errorf("Command-X copies %q", s)
	}
	x.Key("cmd-z")
	x.expect("Command-Z", "one two a |b|")
	x.Key("cmd-z")
	x.expect("Command-Z", "one two|")
	x.Key("cmd-shift-z")
	x.expect("Shift-Command-Z", "one two a b|")
	x.Key("ctrl-cmd-space")
	if n := x.Platform().CharacterPalettes(); n != 1 {
		t.Errorf("the character palette opened %d times", n)
	}
}

func TestInputMovement(t *testing.T) {
	x := openWith(t, "one two three")
	for _, c := range []struct {
		command    platform.EditCommand
		want, with string // with Shift, from the same place
	}{
		{platform.MoveLeft, "one t|wo three", "one t|w|o three"},
		{platform.MoveRight, "one two| three", "one tw|o| three"},
		{platform.MoveWordLeft, "one |two three", "one |tw|o three"},
		{platform.MoveWordRight, "one two| three", "one tw|o| three"},
		{platform.MoveToLineStart, "|one two three", "|one tw|o three"},
		{platform.MoveToLineEnd, "one two three|", "one tw|o three|"},
		{platform.MoveToTextStart, "|one two three", "|one tw|o three"},
		{platform.MoveToTextEnd, "one two three|", "one tw|o three|"},
		{platform.MoveUp, "|one two three", "|one tw|o three"},
		{platform.MoveDown, "one two three|", "one tw|o three|"},
	} {
		x.editor().doc.moveTo(6)
		x.Edit(c.command)
		x.expect(fmt.Sprint("command ", c.command), c.want)
		x.editor().doc.moveTo(6)
		x.Edit(c.command | platform.Selecting)
		x.expect(fmt.Sprint("command with Shift ", c.command), c.with)
	}
	for command, want := range map[platform.EditCommand]string{
		platform.DeleteBackward: "one t|o three", platform.DeleteForward: "one tw| three",
		platform.DeleteWordBackward: "one |o three", platform.DeleteWordForward: "one tw| three",
		platform.DeleteToLineStart: "|o three", platform.DeleteToParagraphEnd: "one tw|",
	} {
		x.editor().doc.set("")
		x.editor().doc.set("one two three")
		x.editor().doc.moveTo(6)
		x.Edit(command)
		x.expect(fmt.Sprint("command ", command), want)
	}
}

func TestInputRightToLeft(t *testing.T) {
	x := openWith(t, "שלום ab")
	x.editor().doc.moveTo(2)
	from := x.at(2).X
	x.Edit(platform.MoveLeft)
	if d := x.editor().doc; d.head != 3 || x.at(d.head).X >= from {
		t.Errorf("the left arrow moves the caret to %d", d.head)
	}
	x.Edit(platform.MoveRight)
	x.Edit(platform.MoveRight)
	if d := x.editor().doc; d.head != 1 {
		t.Errorf("the right arrow moves the caret to %d", d.head)
	}
}

func TestInputMouse(t *testing.T) {
	x := openWith(t, "one two three")
	x.clickAt(right(x.at(5), 1), 1, 0)
	x.expect("a click", "one t|wo three")
	x.clickAt(right(x.at(9), 1), 1, platform.ModShift)
	x.expect("a click with Shift", "one t|wo t|hree")
	x.clickAt(right(x.at(7), -1), 2, 0) // the right half of the last letter
	x.expect("a double click", "one |two| three")
	x.clickAt(x.at(5), 3, 0)
	x.expect("a triple click", "|one two three|")

	x.mouse(platform.MouseDown, right(x.at(1), 1), 1, 0)
	x.mouse(platform.MouseDrag, right(x.at(6), -1), 1, 0)
	x.expect("dragging", "o|ne tw|o three")
	x.mouse(platform.MouseUp, x.at(6), 1, 0)
	x.mouse(platform.MouseDrag, x.at(9), 1, 0)
	x.expect("moving after dragging", "o|ne tw|o three")

	x.mouse(platform.MouseDown, right(x.at(5), 1), 1, 0)
	x.mouse(platform.MouseUp, right(x.at(5), 1), 1, 0)
	x.mouse(platform.MouseDown, right(x.at(5), 1), 2, 0)
	x.mouse(platform.MouseDrag, right(x.at(9), 1), 2, 0)
	x.expect("dragging after a double click", "one |two three|")
	x.mouse(platform.MouseUp, x.at(9), 2, 0)

	if c := x.Platform().Cursor(); c != platform.CursorText {
		t.Errorf("the mouse pointer is %d", c)
	}
	b := x.Bounds("input/0")
	x.clickAt(scene.Point{X: b.X + 2, Y: b.Y + 2}, 1, 0)
	x.expect("a click on the edge of the box", "|one two three")
}

func TestInputScrolls(t *testing.T) {
	x := openWith(t, strings.Repeat("many words ", 20))
	visible := func(what string) {
		t.Helper()
		e := x.editor()
		if c := e.caret(e.doc.head); c.X < e.bounds.X-0.01 || c.X+c.W > e.bounds.X+e.bounds.W+0.01 {
			t.Errorf("%s: the caret is at %v outside of %v", what, c, e.bounds)
		}
		if n := len(x.carets()); e.doc.anchor == e.doc.head && n != 1 {
			t.Errorf("%s: %d carets", what, n)
		}
	}
	visible("at the end")
	if x.editor().scroll < 500 {
		t.Errorf("scrolled by %v", x.editor().scroll)
	}
	x.Edit(platform.MoveToLineStart)
	visible("at the start")
	for range 40 {
		x.Edit(platform.MoveRight)
		visible("moving right")
	}
	x.Edit(platform.MoveToLineEnd)
	x.Edit(platform.DeleteToLineStart)
	visible("empty")
	if x.editor().scroll != 0 {
		t.Errorf("an empty input is scrolled by %v", x.editor().scroll)
	}

	x.input(0).SetValue(strings.Repeat("many words ", 20), x.App())
	x.Edit(platform.MoveToLineStart)
	b := x.editor().bounds
	x.mouse(platform.MouseDown, scene.Point{X: b.X + 5, Y: b.Y + 5}, 1, 0)
	x.mouse(platform.MouseDrag, scene.Point{X: b.X + b.W + 30, Y: b.Y + 5}, 1, 0)
	first := x.editor().doc.head
	for range 10 {
		x.Advance(dragScroll)
	}
	if head := x.editor().doc.head; head < first+20 {
		t.Errorf("holding the mouse past the edge moves the end from %d to %d", first, head)
	}
	visible("dragging past the edge")
	x.mouse(platform.MouseUp, scene.Point{X: b.X + b.W + 30, Y: b.Y + 5}, 1, 0)
	last := x.editor().doc.head
	x.Advance(time.Second)
	if x.editor().doc.head != last {
		t.Error("the selection grows after the button is up")
	}

	x.Scroll(scene.Point{X: b.X + 5, Y: b.Y + 5}, scene.Point{X: 1e6})
	if x.editor().scroll != 0 {
		t.Errorf("the wheel scrolls to %v", x.editor().scroll)
	}
}

func TestInputContextMenu(t *testing.T) {
	x := openWith(t, "one two")
	click := func(p scene.Point) {
		x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: p, ClickCount: 1})
		x.Send(platform.MouseEvent{Kind: platform.MouseUp, Button: 1, Position: p, ClickCount: 1})
	}
	enabled := func(want ...string) {
		t.Helper()
		if on := x.menuItems(); !slices.Equal(on, want) {
			t.Errorf("the menu offers %q, want %q", on, want)
		}
	}
	click(right(x.at(5), 1))
	x.expect("a right click", "one |two|")
	enabled("Cut", "Copy", "Paste", "Select All")
	if _, at := x.Platform().ContextMenu(); at != right(x.at(5), 1) {
		t.Errorf("the menu opens at %v", at)
	}
	x.ChooseMenuItem("Copy")
	if s := x.Platform().ReadClipboard(); s != "two" {
		t.Errorf("Copy copies %q", s)
	}
	x.Edit(platform.MoveToTextStart)
	click(x.at(1))
	x.ChooseMenuItem("Paste")
	x.expect("Paste", "two| two")
	click(x.at(1))
	x.ChooseMenuItem("Select All")
	x.expect("Select All", "|two two|")
	click(x.at(5))
	x.expect("a right click in the selection", "|two two|")
	x.ChooseMenuItem("Cut")
	x.expect("Cut", "|")
	click(x.at(0))
	enabled("Paste")
	x.Platform().CloseContextMenu(-1)
	x.input(0).SetValue("one", x.App())
	x.mouse(platform.MouseDown, x.at(1), 1, platform.ModControl)
	enabled("Cut", "Copy", "Paste", "Select All")
	x.Platform().CloseContextMenu(-1)
	x.input(0).ReadOnly(true)
	click(x.at(1))
	enabled("Copy", "Select All")
}

// menuItems returns the enabled items of the open context menu.
func (x inputTest) menuItems() (labels []string) {
	items, _ := x.Platform().ContextMenu()
	for _, item := range items {
		if !item.Disabled {
			labels = append(labels, item.Label)
		}
	}
	return labels
}

func TestInputOptions(t *testing.T) {
	x := openInputs(t, 1)
	in := x.input(0).Placeholder("Name")
	x.Window().Refresh()
	x.Step()
	if n := len(x.Scene().MonochromeSprites); n != 4 {
		t.Errorf("%d glyphs for the placeholder", n)
	}
	x.Click("input/0")
	x.Type("a")
	if n := len(x.Scene().MonochromeSprites); n != 1 {
		t.Errorf("%d glyphs for one letter", n)
	}
	in.MaxLength(3)
	x.Type("bcd")
	x.expect("the maximum length", "abc|")

	in.ReadOnly(true)
	x.Type("x")
	x.Edit(platform.DeleteBackward)
	x.Key("cmd-a")
	x.Key("cmd-x")
	x.expect("read-only", "|abc|")
	x.Key("cmd-c")
	if x.Platform().ReadClipboard() != "abc" {
		t.Error("read-only text cannot be copied")
	}
	x.Edit(platform.MoveRight)
	if n := len(x.carets()); n != 0 {
		t.Errorf("%d carets in read-only text", n)
	}

	in.ReadOnly(false).MaxLength(0).Password(true)
	in.SetValue("secret", x.App())
	x.Step()
	x.Key("cmd-a")
	x.Key("cmd-c")
	x.Key("cmd-x")
	if s := x.Platform().ReadClipboard(); s != "abc" || in.Value() != "secret" {
		t.Errorf("a password is copied as %q", s)
	}
	if s, _ := x.Platform().InputHandler().Text(platform.Range{End: 6}); s != "••••••" {
		t.Errorf("the system can read the password: %q", s)
	}
	x.Edit(platform.MoveRight)
	x.Type("é")
	x.Edit(platform.MoveLeft)
	x.Edit(platform.MoveLeft)
	x.expect("moving in a password", "secre|té")
	x.clickAt(x.at(2), 1, 0)
	x.expect("a click in a password", "se|creté")
	if dots := x.Scene().MonochromeSprites; len(dots) != 7 || dots[0].Bounds[3] != dots[6].Bounds[3] {
		t.Errorf("%d glyphs for the password", len(dots))
	}

	in.Disabled(true)
	x.Window().Refresh()
	x.Step()
	x.Type("x")
	x.Click("input/0")
	x.Key("cmd-a")
	if in.Value() != "secreté" || len(x.carets()) != 0 || x.Platform().InputHandler() != nil {
		t.Error("a disabled input reacts")
	}
}

func TestInputHandlers(t *testing.T) {
	x := openInputs(t, 2)
	var got []string
	expect := func(what string, want ...string) {
		t.Helper()
		x.RunUntilParked()
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
		got = nil
	}
	for i := range 2 {
		name := string(rune('a' + i))
		x.input(i).
			OnChange(func(s string, _ *gpui.Window, _ *gpui.App) { got = append(got, name+" change "+s) }).
			OnSubmit(func(s string, _ *gpui.Window, _ *gpui.App) { got = append(got, name+" submit "+s) }).
			OnFocus(func(*gpui.Window, *gpui.App) { got = append(got, name+" focus") }).
			OnBlur(func(*gpui.Window, *gpui.App) { got = append(got, name+" blur") })
	}
	x.Click("input/0")
	expect("a click", "a focus")
	x.Type("hi")
	x.Edit(platform.MoveLeft)
	expect("typing", "a change h", "a change hi")
	x.Key("cmd-z")
	x.Key("cmd-z")
	expect("undo", "a change ")
	x.Edit(platform.InsertNewline)
	expect("Enter", "a submit ")
	x.input(0).SetValue("by the app", x.App())
	expect("SetValue")
	x.Key("tab")
	expect("Tab", "a blur", "b focus")
	x.Key("shift-tab")
	expect("Shift-Tab", "b blur", "a focus")
	x.expect("Tab selects the text", "|by the app|")

	type send struct{}
	x.App().BindKeys(gpui.Bind("enter", send{}, "TextInput"))
	if x.Key("enter") {
		t.Error("an action without a handler counts as handled")
	}
	x.input(0).Style(func(d *gpui.DivElement) {
		d.OnAction(func(send, *gpui.Window, *gpui.App) { got = append(got, "send") })
	})
	x.Window().Refresh()
	x.Step()
	if !x.Key("enter") {
		t.Error("a key of the app does not replace Enter")
	}
	expect("a key of the app", "send")
}

func TestInputChangedByTheApp(t *testing.T) {
	x := openWith(t, "")
	in := x.input(0)
	in.OnChange(func(s string, _ *gpui.Window, cx *gpui.App) { in.SetValue(strings.ToUpper(s), cx) })
	x.Type("one")
	x.expect("a handler that changes the text", "ONE|")

	in.OnChange(nil)
	h := x.Platform().InputHandler()
	h.SetMarked(nil, "abc", platform.Range{Start: 3, End: 3})
	moves := x.Platform().CaretMoves()
	in.SetValue("new", x.App())
	if _, ok := h.MarkedRange(); ok || x.Platform().CaretMoves() == moves {
		t.Error("the input method does not learn that its text is gone")
	}
	x.Step()
	h.Replace(nil, "!")
	if in.Value() == "" {
		t.Error("typing fails after SetValue")
	}

	in.SetValue("one two three", x.App())
	x.Step()
	x.mouse(platform.MouseDown, x.at(8), 1, 0)
	x.mouse(platform.MouseDrag, x.at(12), 1, 0)
	in.SetValue("x", x.App())
	x.mouse(platform.MouseDrag, scene.Point{X: 0, Y: x.at(0).Y}, 1, 0)
	x.mouse(platform.MouseUp, scene.Point{X: 0, Y: 0}, 1, 0)
	if r := x.editor().doc.selected(); r.End > 1 {
		t.Errorf("the selection is %v in a text of one letter", r)
	}
	x.Key("cmd-z")
	if in.Value() != "x" {
		t.Errorf("undo restores %q", in.Value())
	}
}

func TestInputsUndoSeparately(t *testing.T) {
	x := openInputs(t, 2)
	for i := range 2 {
		x.Click(fmt.Sprintf("input/%d", i))
		x.Type("text")
	}
	x.Key("cmd-z")
	if a, b := x.input(0).Value(), x.input(1).Value(); a != "text" || b != "" {
		t.Errorf("the texts are %q and %q", a, b)
	}
}

func TestInputTypesInTheRightPlaceAfterTab(t *testing.T) {
	x := openInputs(t, 2)
	x.input(1).SetValue("old", x.App())
	x.Click("input/0")
	x.Platform().Send(platform.KeyEvent{Key: "tab", Down: true})
	x.Platform().InputHandler().Replace(nil, "n") // before the next frame
	x.Platform().InputHandler().Replace(nil, "ew")
	x.Step()
	if s := x.input(1).Value(); s != "new" {
		t.Errorf("typing right after Tab gives %q", s)
	}
}

func TestCaretBlinks(t *testing.T) {
	x := openWith(t, "a")
	carets := func(what string, want int) {
		t.Helper()
		x.RunUntilParked()
		if n := len(x.carets()); n != want {
			t.Errorf("%s: %d carets, want %d", what, n, want)
		}
	}
	carets("at first", 1)
	x.Advance(blink)
	carets("after a blink", 0)
	x.Advance(blink)
	carets("after another", 1)
	x.Advance(blink)
	x.Type("b")
	carets("after typing", 1)
	x.Advance(blink - 1)
	carets("soon after typing", 1)

	x.Send(platform.FocusEvent{})
	carets("in an inactive window", 0)
	if n := x.Platform().Timers(); n != 0 {
		t.Errorf("%d timers in an inactive window", n)
	}
	x.Send(platform.FocusEvent{Focused: true})
	carets("in an active window", 1)
	x.Key("cmd-a")
	carets("with a selection", 0)
	if n := x.Platform().Timers(); n != 0 {
		t.Errorf("%d timers with a selection", n)
	}
	x.Edit(platform.MoveRight)
	frames := 0
	for range 100 {
		x.Platform().Advance(20 * time.Millisecond)
		if x.Platform().Pending() {
			frames++
			x.RunUntilParked()
		}
	}
	if frames > 4 {
		t.Errorf("%d frames in two idle seconds", frames)
	}
}

func TestLongTextInAnInput(t *testing.T) {
	for _, s := range []string{strings.Repeat("Người dùng gõ 😀 ", 50000), strings.Repeat("x", 1<<20)} {
		x := openWith(t, "")
		x.Platform().WriteClipboard(s)
		x.Key("cmd-v")
		if v := x.input(0).Value(); v != s {
			t.Fatalf("%d bytes arrive of %d", len(v), len(s))
		}
		start := time.Now()
		const keys = 50
		for range keys {
			x.Type("a")
			x.Edit(platform.MoveLeft)
		}
		if per := time.Since(start) / (2 * keys); per > 16*time.Millisecond && !testing.Short() { // make test uses -short with the race detector
			t.Errorf("a key takes %v", per)
		}
		e := x.editor()
		if c := e.caret(e.doc.head); c.X < e.bounds.X || c.X > e.bounds.X+e.bounds.W || len(x.carets()) != 1 {
			t.Errorf("the caret is at %v outside of %v", c.X, e.bounds)
		}
		for i := 1; i < len(e.line.chunks); i++ {
			if a, b := e.line.chunks[i-1], e.line.chunks[i]; a.end != b.start || b.x != a.x+a.width || b.end <= b.start {
				t.Fatalf("chunks %+v and %+v do not fit together", a, b)
			}
		}
		whole := textLine{}
		whole.update(x.Window().TextSystem(), e.look.Style, e.doc.text)
		if w := whole.width(); w-e.line.width() > 1 || e.line.width()-w > 1 {
			t.Errorf("the width is %v after editing, %v anew", e.line.width(), w)
		}
	}
}

// An application that sets no menus has an Edit menu for its inputs.
func TestInputEditMenu(t *testing.T) {
	x := openWith(t, "việt nam")
	p := x.Platform()
	choose := func(label string, possible bool) {
		t.Helper()
		if p.ChooseMenuItem("Edit", label) != possible {
			t.Errorf("%s: possible %v", label, !possible)
		}
		x.Step()
	}
	choose("Select All", true)
	x.expect("select all", "|việt nam|")
	choose("Copy", true)
	choose("Cut", true)
	x.expect("cut", "|")
	choose("Paste", true)
	x.expect("paste", "việt nam|")
	choose("Undo", true)
	x.expect("undo", "|")
	choose("Redo", true)
	x.expect("redo", "việt nam|")
	x.Window().Blur()
	x.Step()
	choose("Copy", false)
}
