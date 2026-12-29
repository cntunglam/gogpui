package ui

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

func (x inputTest) redraw() {
	x.Window().Refresh()
	x.Step()
}

// remove takes the inputs out of the window.
func (x inputTest) remove() []gpui.Entity[TextInput] {
	in := x.Root().inputs
	x.Root().inputs = nil
	x.redraw()
	x.RunUntilParked()
	return in
}

// shownSelection returns the boxes behind selected text.
func shownSelection(s *scene.Scene) (out []scene.Quad) {
	for _, q := range s.Quads {
		if a := q.Background.Color0[3]; a > 0.2 && a < 0.5 && q.Bounds[2] > 4 {
			out = append(out, q)
		}
	}
	return out
}

func TestInputInTwoWindows(t *testing.T) {
	x := openInputs(t, 1)
	in := x.Root().inputs[0]
	other, err := x.App().OpenWindow(gpui.WindowOptions{Size: scene.Size{W: 400, H: 300}}, func(*gpui.Window, *gpui.Context[form]) form {
		return form{inputs: []gpui.Entity[TextInput]{in}}
	})
	if err != nil {
		t.Fatal(err)
	}
	x.RunUntilParked()
	var got []string
	x.input(0).OnFocus(func(*gpui.Window, *gpui.App) { got = append(got, "focus") }).
		OnBlur(func(*gpui.Window, *gpui.App) { got = append(got, "blur") })
	x.Click("input/0") // events go to the newer window
	for _, r := range "hello" {
		x.Type(string(r))
		x.Window().Refresh()
		x.RunUntilParked()
	}
	x.expect("typing", "hello|")
	in.Read(x.App()).FocusHandle().Focus(x.Window())
	x.RunUntilParked()
	if on := x.input(0).e.focused; len(on) != 2 || on[0].w != other || on[1].w != x.Window() {
		t.Errorf("%d fields have the focus", len(on))
	}
	x.expect("the focus from the app", "|hello|")
	x.editor().doc.moveTo(2)
	for _, on := range []bool{true, false} {
		x.input(0).Disabled(on)
		other.Refresh()
		x.Window().Refresh()
		x.RunUntilParked()
	}
	x.expect("disabled for a while in both windows", "he|llo")
	got = got[:2]
	other.Close()
	x.RunUntilParked()
	if want := []string{"focus", "focus", "blur"}; !slices.Equal(got, want) {
		t.Errorf("handlers %q, want %q", got, want)
	}
	x.Edit(platform.MoveToTextEnd)
	x.Type("!")
	x.expect("typing after the other window closed", "hello!|")
}

func TestRemovedInput(t *testing.T) {
	x := openWith(t, "one two")
	var got []string
	x.input(0).OnFocus(func(*gpui.Window, *gpui.App) { got = append(got, "focus") }).
		OnBlur(func(*gpui.Window, *gpui.App) { got = append(got, "blur") })
	b := x.editor().bounds
	outside := scene.Point{X: b.X - 40, Y: b.Y + 5}
	x.mouse(platform.MouseDown, x.at(5), 1, 0)
	x.mouse(platform.MouseDrag, outside, 1, 0)
	in := x.remove()
	if n := x.Platform().Timers(); n != 0 || !slices.Equal(got, []string{"blur"}) {
		t.Errorf("%d timers and handlers %q after the input is gone", n, got)
	}
	x.mouse(platform.MouseUp, outside, 1, 0)

	x.Root().inputs = in
	x.redraw()
	x.RunUntilParked()
	if !slices.Equal(got, []string{"blur", "focus"}) {
		t.Errorf("handlers %q when it is back", got)
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: x.at(1), ClickCount: 1})
	in = x.remove()
	x.Root().inputs = in
	x.redraw()
	x.RunUntilParked()
	x.ChooseMenuItem("Cut")
	if v := x.input(0).Value(); v != "wo" { // what was dragged over is still selected
		t.Errorf("Cut leaves %q", v)
	}
	got = nil
	x.Window().Close()
	x.RunUntilParked()
	if !slices.Equal(got, []string{"blur"}) {
		t.Errorf("handlers %q when the window closes", got)
	}
}

func TestFocusHandlersInOrder(t *testing.T) {
	x := openInputs(t, 2)
	var got []string
	for i := range 2 {
		x.input(i).OnFocus(func(*gpui.Window, *gpui.App) { got = append(got, fmt.Sprint("focus ", i)) }).
			OnBlur(func(*gpui.Window, *gpui.App) { got = append(got, fmt.Sprint("blur ", i)) })
	}
	x.Click("input/0")
	tab := platform.KeyEvent{Key: "tab", Down: true}
	x.Platform().Send(tab)
	x.Platform().InputHandler().Replace(nil, "n") // all before the next frame
	x.Platform().Send(tab)
	x.RunUntilParked()
	if want := []string{"focus 0", "blur 0", "focus 1", "blur 1", "focus 0"}; !slices.Equal(got, want) {
		t.Errorf("handlers %q, want %q", got, want)
	}
}

func TestInputAcrossDirections(t *testing.T) {
	x := openWith(t, "ab שלום cd")
	walk := func(c platform.EditCommand, from int) (out []int) {
		x.editor().doc.moveTo(from)
		for range 11 {
			x.Edit(c)
			out = append(out, x.editor().doc.head)
		}
		return slices.Compact(out)
	}
	for _, c := range []struct {
		text    string
		command platform.EditCommand
		from    int
		want    []int
	}{ // as in an NSTextView
		{"ab שלום cd", platform.MoveLeft, 10, []int{9, 8, 7, 4, 5, 6, 3, 2, 1, 0}},
		{"ab שלום cd", platform.MoveRight, 0, []int{1, 2, 3, 6, 5, 4, 7, 8, 9, 10}},
		{"ab שלום cd", platform.MoveWordLeft, 10, []int{8, 3, 0}},
		{"ab שלום cd", platform.MoveForward, 0, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"ab שלום cd", platform.MoveToLineLeft, 5, []int{0}},
		{"שלום ab", platform.MoveLeft, 0, []int{1, 2, 3, 4, 5, 6, 7}},
		{"שלום ab", platform.MoveWordLeft, 0, []int{4, 7}},
		{"שלום ab", platform.MoveWordRight, 7, []int{5, 0}},
		{"שלום ab", platform.MoveWordForward, 0, []int{4, 7}},
		{"שלום ab", platform.MoveBackward, 7, []int{6, 5, 4, 3, 2, 1, 0}},
		{"שלום ab", platform.MoveToLineLeft, 2, []int{7}},
		{"שלום ab", platform.MoveToLineRight, 2, []int{0}},
	} {
		x.input(0).SetValue(c.text, x.App())
		if got := walk(c.command, c.from); !slices.Equal(got, c.want) {
			t.Errorf("command %d in %q from %d: %v, want %v", c.command, c.text, c.from, got, c.want)
		}
	}
	d := x.editor().doc
	d.anchor, d.head = 1, 3
	x.Edit(platform.MoveLeft)
	if d.head != 3 {
		t.Errorf("the left arrow collapses a selection to %d", d.head)
	}
	x.Edit(platform.MoveLeft | platform.Selecting)
	if r := d.selected(); r != (gpui.Range{Start: 3, End: 4}) {
		t.Errorf("Shift with the left arrow selects %v", r)
	}
}

func TestLongTextAcrossDirections(t *testing.T) {
	x := openWith(t, strings.Repeat("ab שלום ", 1000))
	d := x.editor().doc
	for d.head = 4090; d.head < 4110; {
		before := d.head
		d.anchor = before
		if x.Edit(platform.MoveRight); d.head != before+1 {
			t.Fatalf("the right arrow moves from %d to %d", before, d.head)
		}
	}
}

func TestShiftClick(t *testing.T) {
	x := openWith(t, "one two three four")
	double := func() { x.clickAt(right(x.at(5), 1), 2, 0) }
	double()
	x.clickAt(right(x.at(1), 1), 1, platform.ModShift)
	x.expect("before a double click", "|one two| three four")
	x.clickAt(right(x.at(10), 1), 1, platform.ModShift)
	x.expect("behind a double click", "one |two three| four")
	for _, c := range []struct {
		at   int
		want string
	}{
		{1, "o|ne two| three four"}, {10, "one |two th|ree four"}, {5, "one |t|wo three four"},
	} {
		x.editor().doc.selection, x.editor().doc.clicked = selection{4, 7}, false
		x.clickAt(right(x.at(c.at), 1), 1, platform.ModShift)
		x.expect("with a selection from the keyboard", c.want)
	}
	x.editor().doc.selection, x.editor().doc.clicked = selection{7, 4}, false
	x.clickAt(right(x.at(10), 1), 1, platform.ModShift)
	x.expect("behind a selection made backwards", "one |two th|ree four")
	x.mouse(platform.MouseDown, right(x.at(5), 1), 2, 0)
	x.mouse(platform.MouseDrag, right(x.at(13), -1), 2, 0)
	x.expect("dragging by words to the right half of a letter", "one |two three| four")
	x.mouse(platform.MouseUp, x.at(13), 2, 0)
	double()
	x.Edit(platform.MoveRight)
	x.clickAt(right(x.at(10), 1), 1, platform.ModShift)
	x.expect("after the caret moved", "one two| th|ree four")
}

func TestLimitOfLongTexts(t *testing.T) {
	d := documentWith("viet nam", 4)
	d.maxLength = 4
	d.replace(gpui.Range{Start: 1, End: 4}, "iệt")
	if d.String() != "việt nam" {
		t.Errorf("a new tone leaves %q", d.String())
	}
	d.insert("x")
	if d.String() != "việt nam" {
		t.Errorf("typing into a full text gives %q", d.String())
	}
	d = documentWith("abcdef", 0)
	d.maxLength, d.anchor, d.head = 3, 1, 2
	d.insert("XY")
	if d.String() != "aXcdef" {
		t.Errorf("replacing a letter gives %q", d.String())
	}
	d.anchor, d.head = 1, 2
	d.mark(nil, "nihon", gpui.Range{Start: 5, End: 5})
	d.unmark()
	if d.String() != "ancdef" {
		t.Errorf("a composition gives %q", d.String())
	}
}

func TestInputCompositionEnds(t *testing.T) {
	open := func(limit int) (inputTest, platform.PlatformInputHandler, *string) {
		x, said := openWith(t, "viet"), new(string)
		x.input(0).MaxLength(limit).OnChange(func(s string, _ *gpui.Window, _ *gpui.App) { *said = s })
		h := x.Platform().InputHandler()
		h.SetMarked(nil, "nihongo", platform.Range{Start: 7, End: 7})
		x.Step()
		return x, h, said
	}
	composing := func(h platform.PlatformInputHandler) bool { _, on := h.MarkedRange(); return on }

	x, h, said := open(5)
	x.clickAt(x.at(1), 1, 0)
	if x.input(0).Value() != "vietn" || *said != "vietn" || composing(h) {
		t.Errorf("after a click: %q, reported %q", x.input(0).Value(), *said)
	}

	x, h, said = open(5)
	in := x.input(0)
	in.OnChange(func(s string, _ *gpui.Window, cx *gpui.App) { in.SetValue(s, cx) })
	h.SetMarked(nil, "nihongoo", platform.Range{Start: 8, End: 8})
	if !composing(h) || in.Value() != "vietnihongoo" {
		t.Errorf("writing the text back leaves %q", in.Value())
	}

	x, h, said = open(5)
	moves := x.Platform().CaretMoves()
	x.input(0).ReadOnly(true)
	x.RunUntilParked()
	if composing(h) || *said != "vietn" || x.Platform().CaretMoves() == moves {
		t.Errorf("read-only during a composition: %v, reported %q", composing(h), *said)
	}

	x, h, said = open(5)
	x.input(0).Disabled(true)
	x.redraw()
	x.RunUntilParked()
	if composing(h) || *said != "vietn" {
		t.Errorf("disabled during a composition: %v, reported %q", composing(h), *said)
	}

	x, _, said = open(5)
	x.Window().Close()
	x.RunUntilParked()
	if *said != "vietn" {
		t.Errorf("closing the window during a composition reports %q", *said)
	}

	x, _, _ = open(5)
	sent := ""
	x.input(0).OnSubmit(func(s string, _ *gpui.Window, _ *gpui.App) { sent = s })
	x.Edit(platform.InsertNewline)
	if sent != "vietn" {
		t.Errorf("Enter sends %q", sent)
	}

	x, _, _ = open(5)
	x.input(0).OnSubmit(func(string, *gpui.Window, *gpui.App) {}).
		OnChange(func(string, *gpui.Window, *gpui.App) { x.input(0).OnSubmit(nil) })
	x.Edit(platform.InsertNewline)
	x.RunUntilParked()
}

func TestContextMenuWithoutTheFocus(t *testing.T) {
	x := openInputs(t, 2)
	x.input(0).SetValue("one two", x.App())
	x.Click("input/0")
	p := right(x.at(5), 1)
	x.Click("input/1")
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: p, ClickCount: 1})
	x.expect("a right click", "one |two|")
}

func TestInputLook(t *testing.T) {
	x := openWith(t, "one two")
	accent := ThemeOf(x.App()).Accent
	x.Key("cmd-a")
	marked := shownSelection(x.Scene())
	if len(marked) != 1 || marked[0].Background.Color0 == inScene(neutral) {
		t.Errorf("the selection is drawn as %v", marked)
	} else if w := marked[0].Bounds[2] / x.Window().ScaleFactor(); w < x.editor().line.width()-1 {
		t.Errorf("the selection is %v wide", w)
	}
	border := func() [4]float32 {
		b, scale := x.Bounds("input/0"), x.Window().ScaleFactor()
		for _, q := range x.Scene().Quads {
			if q.Bounds == [4]float32{b.X * scale, b.Y * scale, b.W * scale, b.H * scale} && q.BorderWidths[0] > 0 {
				return q.BorderColor
			}
		}
		return [4]float32{}
	}
	if border() != inScene(accent) {
		t.Errorf("the border with the focus is %v", border())
	}
	x.Send(platform.FocusEvent{})
	if marked := shownSelection(x.Scene()); len(marked) != 1 || marked[0].Background.Color0 != inScene(neutral) {
		t.Errorf("the selection in an inactive window is drawn as %v", marked)
	}
	x.Send(platform.FocusEvent{Focused: true})
	ink := x.Scene().MonochromeSprites[0].Color[3]
	x.input(0).Disabled(true)
	x.redraw()
	if a := x.Scene().MonochromeSprites[0].Color[3]; a > ink*0.6 || border() == inScene(accent) {
		t.Errorf("a disabled input has text of opacity %v", a)
	}
}

// inScene returns a color as the scene has it.
func inScene(c gpui.Color) [4]float32 { return [4]float32{c[0] * c[3], c[1] * c[3], c[2] * c[3], c[3]} }

func TestInputAlignment(t *testing.T) {
	x := openInputs(t, 1)
	x.input(0).Placeholder("abc").Style(func(d *gpui.DivElement) { d.TextRight() })
	x.Click("input/0")
	end := func() float32 {
		s := x.Scene().MonochromeSprites
		last := s[len(s)-1].Bounds
		return (last[0] + last[2]) / x.Window().ScaleFactor()
	}
	b := x.editor().bounds
	if d := b.X + b.W - end(); d < 0 || d > 5 {
		t.Errorf("the placeholder ends %v before the edge", d)
	}
	x.Type("abc")
	if d := b.X + b.W - end(); d < 0 || d > 5 {
		t.Errorf("the text ends %v before the edge", d)
	}
	x.clickAt(x.at(1), 1, 0)
	x.expect("a click in aligned text", "a|bc")
}

func TestInputMouseDetails(t *testing.T) {
	x := openWith(t, strings.Repeat("many words ", 20))
	e, b := x.editor(), x.editor().bounds
	left := scene.Point{X: b.X - 30, Y: b.Y + 5}
	x.mouse(platform.MouseDown, scene.Point{X: b.X + 50, Y: b.Y + 5}, 1, 0)
	x.mouse(platform.MouseDrag, left, 1, 0)
	before := e.scroll
	x.mouse(platform.MouseDrag, right(left, -1), 1, 0)
	if n := x.Platform().Timers(); n != 1 {
		t.Errorf("%d timers while dragging", n)
	}
	for range 5 {
		x.Advance(dragScroll)
	}
	if e.scroll >= before-10 {
		t.Errorf("dragging past the left edge scrolls from %v to %v", before, e.scroll)
	}
	x.mouse(platform.MouseMove, left, 0, 0) // the release was not reported
	at := e.doc.head
	x.Advance(time.Second)
	if e.doc.head != at {
		t.Error("the selection grows without a button")
	}

	inside := scene.Point{X: b.X + 5, Y: b.Y + 5}
	wheel := func(p, by scene.Point, precise bool) float32 {
		was := e.scroll
		x.Send(platform.ScrollEvent{Position: p, Delta: by, Precise: precise})
		return e.scroll - was
	}
	if d := wheel(inside, scene.Point{X: -10, Y: 3}, true); d != 10 {
		t.Errorf("scrolling by 10 points moves %v", d)
	}
	if d := wheel(inside, scene.Point{X: -1}, false); d != e.look.LineHeight {
		t.Errorf("scrolling by a line moves %v", d)
	}
	if d := wheel(inside, scene.Point{X: 3, Y: 10}, true); d != 0 {
		t.Errorf("scrolling down moves %v", d)
	}
	if d := wheel(scene.Point{X: b.X + 5, Y: 280}, scene.Point{X: 10}, true); d != 0 {
		t.Errorf("scrolling elsewhere moves %v", d)
	}
	if !x.Platform().Send(platform.ScrollEvent{Position: inside, Delta: scene.Point{X: 5}, Precise: true}) {
		t.Error("an outer element scrolls too")
	}

	x.input(0).FocusHandle().Focus(x.Window())
	x.Step()
	x.Window().Blur()
	x.Step()
	if e.scroll != 0 || e.dragging {
		t.Errorf("scrolled by %v without the focus", e.scroll)
	}
}

func TestHoldingTheMouseStill(t *testing.T) {
	x := openWith(t, "short")
	b := x.editor().bounds
	x.mouse(platform.MouseDown, x.at(3), 1, 0)
	x.mouse(platform.MouseDrag, scene.Point{X: b.X - 40, Y: b.Y + 5}, 1, 0)
	x.expect("dragging to the left", "|sho|rt")
	x.RunUntilParked()
	x.Advance(dragScroll)
	x.Advance(dragScroll)
	if n := x.Platform().Timers(); n != 0 {
		t.Errorf("%d timers although nothing moves", n)
	}
}

func TestPasswordDetails(t *testing.T) {
	x := openWith(t, "👍👍é👍")
	x.input(0).Password(true)
	x.redraw()
	if dots := x.Scene().MonochromeSprites; len(dots) != 4 || dots[0].Bounds[3] != dots[2].Bounds[3] || len(x.Scene().PolychromeSprites) != 0 {
		t.Errorf("%d glyphs that are not all dots", len(dots))
	}
	x.clickAt(x.at(4), 1, 0)
	x.expect("a click behind the second dot", "👍👍|é👍")
	x.Key("cmd-a")
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: x.at(2), ClickCount: 1})
	if on := x.menuItems(); !slices.Equal(on, []string{"Paste", "Select All"}) {
		t.Errorf("the menu offers %q", on)
	}
}

func TestInputForTheSystem(t *testing.T) {
	x := openWith(t, "one two")
	h := x.Platform().InputHandler()
	r := h.BoundsForRange(platform.Range{Start: 4, End: 7})
	if from, to := x.at(4).X, x.at(7).X; r.X != from || r.W != to-from || r.H < 10 {
		t.Errorf("the word is at %v, not from %v to %v", r, from, to)
	}
	x.input(0).ReadOnly(true)
	x.redraw()
	x.Platform().WriteClipboard("text")
	if x.Key("cmd-v"); x.Platform().ClipboardReads() != 0 {
		t.Error("pasting into read-only text reads the clipboard")
	}
	x.Key("ctrl-cmd-space")
	if n := x.Platform().CharacterPalettes(); n != 0 {
		t.Error("the character palette opens for read-only text")
	}
}

func TestDisabledInputKeepsItsPlace(t *testing.T) {
	x := openInputs(t, 3)
	x.Click("input/1")
	x.input(1).Disabled(true)
	x.redraw()
	x.Key("tab")
	if !x.input(2).FocusHandle().IsFocused(x.Window()) {
		t.Error("Tab does not go on from a disabled input")
	}
	x.Click("input/1")
	if x.input(1).FocusHandle().IsFocused(x.Window()) {
		t.Error("a click gives a disabled input the focus")
	}
	x.Key("shift-tab")
	if !x.input(0).FocusHandle().IsFocused(x.Window()) {
		t.Error("Shift-Tab stops at a disabled input")
	}
}

func TestLineFollowsItsFonts(t *testing.T) {
	x := openWith(t, strings.Repeat("words ", 1000))
	l := &x.editor().line
	want := l.width()
	l.chunks[0].width += 50 // as if a font had other widths before
	l.place()
	l.visible(0, 100, func(chunk, *text.Line) {})
	if l.width() != want || l.chunks[1].x != l.chunks[0].width {
		t.Errorf("the width stays %v, want %v", l.width(), want)
	}
}

func TestSelectableTextDetails(t *testing.T) {
	x := openChat(t)
	double := func() {
		x.mouse(platform.MouseDown, x.at("quick"), 2, 0)
		x.mouse(platform.MouseUp, x.at("quick"), 2, 0)
	}
	double()
	x.mouse(platform.MouseDown, x.at("over"), 1, platform.ModShift)
	x.mouse(platform.MouseUp, x.at("over"), 1, 0)
	x.copied("a click with Shift after a double click", "quick brown fox\njumps over")
	x.mouse(platform.MouseDrag, x.at("dog"), 1, 0)
	x.copied("moving after the release", "quick brown fox\njumps over")
	x.Key("cmd-a")
	x.mouse(platform.MouseDown, x.at("over"), 1, platform.ModShift)
	x.mouse(platform.MouseUp, x.at("over"), 1, 0)
	x.copied("a click with Shift after Command-A", "The quick brown fox\njumps ")

	x.Send(platform.FocusEvent{})
	if marked := shownSelection(x.Scene()); len(marked) == 0 || marked[0].Background.Color0 != inScene(neutral) {
		t.Errorf("the selection in an inactive window is drawn as %v", marked)
	}
	x.Send(platform.FocusEvent{Focused: true})
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: x.at("quick"), ClickCount: 1})
	x.Root().input.Read(x.App()).FocusHandle().Focus(x.Window())
	x.RunUntilParked()
	if len(shownSelection(x.Scene())) != 0 {
		t.Error("the selection stays without the focus")
	}
	x.Platform().WriteClipboard("before")
	x.ChooseMenuItem("Copy")
	if s := x.Platform().ReadClipboard(); s != "before" {
		t.Errorf("the menu copies %q without the focus", s)
	}
}

// rows is a list whose rows have their place as ID.
type rows struct {
	inputs []gpui.Entity[TextInput]
	prefix string
}

func (r *rows) Render(*gpui.Window, *gpui.Context[rows]) gpui.Element {
	d := gpui.Div().FlexCol().P(gpui.Px(20)).TextSize(16)
	for i, in := range r.inputs {
		d.Child(gpui.Div().ID(r.prefix, i).W(gpui.Px(200)).Child(gpui.ViewOf(in)))
	}
	return d
}

func TestInputMovesToAnotherRow(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(_ *gpui.Window, cx *gpui.Context[rows]) rows {
		return rows{[]gpui.Entity[TextInput]{NewTextInput(cx.App), NewTextInput(cx.App)}, "row"}
	})
	x.Send(platform.FocusEvent{Focused: true})
	e := x.Root().inputs[1].Read(x.App()).e
	x.Click("row/1")
	x.Type("one two")
	redraw := func() { x.Window().Refresh(); x.Step() }
	x.Root().inputs = x.Root().inputs[1:]
	redraw()
	if len(e.focused) != 1 || e.doc.head != 7 {
		t.Fatalf("%d fields have the focus, the caret is at %d", len(e.focused), e.doc.head)
	}
	f := e.focused[0]
	at := func(i int) scene.Point { b := f.caret(i); return scene.Point{X: b.X + 1, Y: b.Y + b.H/2} }
	send := func(kind platform.MouseKind, p scene.Point, button int) {
		x.Send(platform.MouseEvent{Kind: kind, Position: p, Button: button, ClickCount: 1})
	}
	send(platform.MouseDown, at(1), 0)
	x.Root().prefix = "line"
	redraw()
	send(platform.MouseDrag, at(5), 0)
	send(platform.MouseUp, at(5), 0)
	if r := e.doc.selected(); r != (gpui.Range{Start: 1, End: 5}) || len(shownSelection(x.Scene())) != 1 {
		t.Errorf("dragging selects %v", r)
	}
	send(platform.MouseDown, at(3), 1)
	x.Root().prefix = "item"
	redraw()
	x.ChooseMenuItem("Select All")
	if r := e.doc.selected(); r != (gpui.Range{End: 7}) {
		t.Errorf("the menu of a moved input selects %v", r)
	}
	x.Window().Blur()
	x.RunUntilParked()
	if len(e.focused) != 0 {
		t.Errorf("%d fields have the focus after it is gone", len(e.focused))
	}
}

func TestInputReturnsWithItsCaret(t *testing.T) {
	for name, hide := range map[string]func(x inputTest) (show func()){
		"missing": func(x inputTest) func() { in := x.remove(); return func() { x.Root().inputs = in } },
		"disabled": func(x inputTest) func() {
			x.input(0).Disabled(true)
			x.redraw()
			x.RunUntilParked()
			return func() { x.input(0).Disabled(false) }
		},
	} {
		x := openWith(t, "hello")
		hide(x)()
		x.redraw()
		x.RunUntilParked()
		x.Type("!")
		x.expect(name+" for a while", "hello!|")

		show := hide(x)
		x.Window().Blur()
		show()
		x.redraw()
		x.input(0).FocusHandle().Focus(x.Window())
		x.RunUntilParked()
		x.expect(name+", and then a new focus", "|hello!|")
	}
}

func TestCaretPlaceForInputMethods(t *testing.T) {
	x := openWith(t, "a text that fills the box ")
	f, h := x.editor(), x.Platform().InputHandler()
	h.SetMarked(nil, "nihongo", platform.Range{Start: 7, End: 7})
	b, moves := h.BoundsForRange(h.SelectedRange()), x.Platform().CaretMoves()
	if b.X < f.bounds.X || b.X > f.bounds.X+f.bounds.W {
		t.Errorf("before the frame the caret is at %v outside of %v", b, f.bounds)
	}
	x.RunUntilParked()
	if after := h.BoundsForRange(h.SelectedRange()); after != b {
		t.Errorf("the frame moves the caret from %v to %v", b, after)
	}
	x.Scroll(scene.Point{X: f.bounds.X + 5, Y: f.bounds.Y + 5}, scene.Point{X: 20})
	x.RunUntilParked()
	if x.Platform().CaretMoves() == moves {
		t.Error("the input method is not told about scrolling")
	}
}

func TestDraggingJustPastTheEdge(t *testing.T) {
	x := openWith(t, strings.Repeat("many words ", 20))
	for _, clicks := range []int{1, 2} {
		b := x.editor().bounds
		y := b.Y + 5
		x.Edit(platform.MoveToTextStart)
		x.mouse(platform.MouseDown, scene.Point{X: b.X + 50, Y: y}, clicks, 0)
		x.mouse(platform.MouseDrag, scene.Point{X: b.X + b.W + 1, Y: y}, clicks, 0)
		x.RunUntilParked()
		for range 250 {
			x.Advance(dragScroll)
		}
		if d := x.editor().doc; d.head != len(d.text) || x.Platform().Timers() != 0 {
			t.Errorf("%d clicks, past the right edge: the end is at %d of %d, %d timers", clicks, d.head, len(d.text), x.Platform().Timers())
		}
		x.mouse(platform.MouseDrag, scene.Point{X: b.X - 1, Y: y}, clicks, 0)
		for range 250 {
			x.Advance(dragScroll)
		}
		if d := x.editor().doc; d.head != 0 || x.Platform().Timers() != 0 {
			t.Errorf("%d clicks, past the left edge: the end is at %d, %d timers", clicks, d.head, x.Platform().Timers())
		}
		x.mouse(platform.MouseUp, scene.Point{X: b.X - 1, Y: y}, clicks, 0)
	}
}

func TestAlignmentFollowsTheFonts(t *testing.T) {
	x := openInputs(t, 1)
	x.input(0).Style(func(d *gpui.DivElement) { d.TextRight() }).SetValue("mmmm", x.App())
	x.Click("input/0")
	f := x.editor()
	first := func() float32 { return x.Scene().MonochromeSprites[0].Bounds[0] }
	want := first()
	f.line.chunks[0].width -= 20 // as if a font had other widths before
	x.redraw()
	if first() != want {
		t.Errorf("the text starts at %v, want %v", first(), want)
	}
}

func TestInputDuringACompositionTooLong(t *testing.T) {
	open := func() (inputTest, platform.PlatformInputHandler, *string) {
		x, said := openWith(t, "viet"), new(string)
		x.input(0).MaxLength(5).OnChange(func(s string, _ *gpui.Window, _ *gpui.App) { *said = s })
		return x, x.Platform().InputHandler(), said
	}
	mark := func(h platform.PlatformInputHandler) { h.SetMarked(nil, "nihongo", platform.Range{End: 7}) }

	x, h, said := open()
	x.mouse(platform.MouseDown, x.at(0), 1, 0)
	mark(h)
	x.mouse(platform.MouseDrag, x.at(1), 1, 0)
	if *said != x.input(0).Value() || x.editor().doc.composing {
		t.Errorf("dragging reports %q for %q", *said, x.input(0).Value())
	}

	x, h, _ = open()
	h.SetMarked(nil, "nihongo", platform.Range{Start: 7, End: 7})
	x.Edit(platform.MoveLeft)
	if _, on := h.MarkedRange(); on || x.input(0).Value() != "vietn" {
		t.Errorf("an arrow key leaves %q", x.input(0).Value())
	}

	x, h, _ = open()
	mark(h)
	x.Key("cmd-x")
	if s := x.Platform().ReadClipboard(); len(s)+len(x.input(0).Value()) != 5 {
		t.Errorf("cutting copies %q and leaves %q", s, x.input(0).Value())
	}

	x, h, _ = open()
	mark(h)
	sent := false
	x.input(0).OnChange(func(string, *gpui.Window, *gpui.App) { x.Window().Close() }).
		OnSubmit(func(string, *gpui.Window, *gpui.App) { sent = true })
	if h.(*field).Edit(platform.InsertNewline); sent {
		t.Error("a closed window submits")
	}
}

func TestShiftClickAfterTheKeyboardSelectsAWord(t *testing.T) {
	x := openWith(t, "one two three four")
	x.clickAt(right(x.at(5), 1), 2, 0)
	x.Edit(platform.MoveLeft)
	for range 3 {
		x.Edit(platform.MoveRight | platform.Selecting)
	}
	x.clickAt(right(x.at(9), 1), 1, platform.ModShift)
	x.expect("a click with Shift", "one |two t|hree four")
	x.clickAt(right(x.at(5), 1), 2, 0)
	x.Edit(platform.MoveRight | platform.Selecting)
	x.clickAt(right(x.at(9), 1), 1, platform.ModShift)
	x.expect("a click with Shift after Shift and an arrow", "one |two t|hree four")
}

func TestLongRightToLeftText(t *testing.T) {
	x := openWith(t, strings.Repeat("שלום עולם ", 500))
	d := x.editor().doc
	d.anchor, d.head = 4100, 4100
	if x.Edit(platform.MoveLeft); d.head != 4101 {
		t.Errorf("the left arrow moves from 4100 to %d", d.head)
	}
	if x.Edit(platform.MoveRight); d.head != 4100 {
		t.Errorf("the right arrow moves from 4101 to %d", d.head)
	}
}

func TestDraggingAcrossDirections(t *testing.T) {
	for _, c := range []struct {
		text       string
		right      bool
		clicks     int
		start, end int
	}{
		{"ab שלום", true, 1, 1, 7}, {"ab שלום", false, 1, 1, 0},
		{"שלום ab", false, 1, 1, 7}, {"שלום ab", true, 1, 1, 0},
		{strings.Repeat("ab שלום ", 40), true, 1, 1, 320},
		{strings.Repeat("שלום עולם ", 40), false, 2, 1, 400},
		{strings.Repeat("שלום עולם ", 40), true, 2, 396, 0},
	} {
		x := openWith(t, c.text)
		f := x.editor()
		f.doc.moveTo(c.start)
		x.editor().touch()
		x.Step()
		x.mouse(platform.MouseDown, x.at(c.start), c.clicks, 0)
		p := scene.Point{X: f.bounds.X - 1, Y: f.bounds.Y + 5}
		if c.right {
			p.X = f.bounds.X + f.bounds.W + 1
		}
		x.mouse(platform.MouseDrag, p, c.clicks, 0)
		for range 300 {
			x.Advance(dragScroll)
		}
		if f.doc.head != c.end || x.Platform().Timers() != 0 {
			t.Errorf("%.20q, right %v: the end is at %d, want %d, %d timers", c.text, c.right, f.doc.head, c.end, x.Platform().Timers())
		}
	}
}

func TestCaretStaysInTheBox(t *testing.T) {
	text := strings.Repeat("W", 24)
	for name, change := range map[string]func(x inputTest){
		"password shown": func(x inputTest) { x.input(0).Password(false) },
		"larger text":    func(x inputTest) { x.input(0).Style(func(d *gpui.DivElement) { d.TextSize(24) }) },
		"narrower box":   func(x inputTest) { x.input(0).Style(func(d *gpui.DivElement) { d.W(gpui.Px(90)) }) },
		"other widths": func(x inputTest) {
			l := &x.editor().line
			l.chunks[0].width -= 100 // as if a font had other widths before
			l.place()
		},
	} {
		x := openWith(t, "")
		x.input(0).Password(name == "password shown").SetValue(text, x.App())
		x.Edit(platform.MoveToTextEnd)
		change(x)
		x.redraw()
		x.RunUntilParked()
		if f, c := x.editor(), x.editor().caret(24); c.X < f.bounds.X || c.X+c.W > f.bounds.X+f.bounds.W+0.01 || len(x.carets()) != 1 {
			t.Errorf("%s: the caret is at %v outside of %v", name, c, f.bounds)
		}
		b := x.editor().bounds
		x.Scroll(scene.Point{X: b.X + 5, Y: b.Y + 5}, scene.Point{X: 1000})
		x.redraw()
		x.input(0).Style(func(d *gpui.DivElement) { d.TextSize(30).W(gpui.Px(b.W)).Px(gpui.Px(0)).Border(0) })
		x.redraw()
		if x.editor().scroll != 0 {
			t.Errorf("%s: larger text undoes the user's scrolling", name)
		}
	}
}

func TestWidthsChangeWhileDrawing(t *testing.T) {
	x := openWith(t, strings.Repeat("words ", 1500))
	x.Edit(platform.MoveToTextStart)
	f := x.editor()
	last := &f.line.chunks[len(f.line.chunks)-1]
	last.width -= 100 // as if a font had other widths before
	x.Edit(platform.MoveToTextEnd)
	x.RunUntilParked()
	if c := f.caret(f.doc.head); c.X < f.bounds.X || c.X+c.W > f.bounds.X+f.bounds.W+0.01 {
		t.Errorf("the caret is at %v outside of %v", c, f.bounds)
	}
}

// twice shows one input in two places.
type twice struct {
	input         gpui.Entity[TextInput]
	first, second bool
}

func (v *twice) Render(*gpui.Window, *gpui.Context[twice]) gpui.Element {
	d := gpui.Div().FlexCol().P(gpui.Px(20)).TextSize(16)
	if v.first {
		d.Child(gpui.Div().ID("first").W(gpui.Px(200)).Child(gpui.ViewOf(v.input)))
	}
	if v.second {
		d.Child(gpui.Div().ID("second").Ml(gpui.Px(50)).W(gpui.Px(200)).Child(gpui.ViewOf(v.input)))
	}
	return d
}

func TestInputTwiceInAWindow(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(_ *gpui.Window, cx *gpui.Context[twice]) twice {
		return twice{NewTextInput(cx.App), true, true}
	})
	x.Send(platform.FocusEvent{Focused: true})
	x.Click("first")
	x.Type("one two")
	e := x.Root().input.Read(x.App()).e
	b := x.Bounds("first")
	p := scene.Point{X: b.X + 9 + e.focused[0].line.xForIndex(4), Y: b.Y + 10} // behind the border and the padding
	x.Down(p)
	x.Up(p)
	if e.doc.head != 4 {
		t.Errorf("a click in the first one puts the caret at %d", e.doc.head)
	}
	x.Root().first = false
	x.Window().Refresh()
	x.RunUntilParked()
	x.Edit(platform.MoveToTextEnd)
	x.Type("!")
	f := e.focused[0]
	at := func(i int) scene.Point { c := f.caret(i); return scene.Point{X: c.X, Y: c.Y + c.H/2} }
	x.Down(at(1))
	x.Send(platform.MouseEvent{Kind: platform.MouseDrag, Position: at(4), ClickCount: 1})
	x.Up(at(4))
	if r := e.doc.selected(); r != (gpui.Range{Start: 1, End: 4}) || len(shownSelection(x.Scene())) != 1 {
		t.Errorf("dragging in the remaining one selects %v", r)
	}
	x.Window().Blur()
	x.RunUntilParked()
	if len(e.focused) != 0 {
		t.Errorf("%d fields have the focus after the blur", len(e.focused))
	}
}

func TestShiftClickAfterOtherChanges(t *testing.T) {
	for name, change := range map[string]func(x inputTest) (want string){
		"typing": func(x inputTest) string {
			x.Type("one")
			return "one o|ne t|hree four"
		},
		"undo": func(x inputTest) string {
			x.Edit(platform.MoveToTextEnd)
			x.Type("x")
			x.clickAt(right(x.at(5), 1), 2, 0)
			x.Key("cmd-z")
			return "one two t|hree four|"
		},
		"Command-A": func(x inputTest) string {
			x.Key("cmd-a")
			return "|one two t|hree four"
		},
	} {
		x := openWith(t, "one two three four")
		x.clickAt(right(x.at(5), 1), 2, 0)
		want := change(x)
		if name == "typing" {
			x.editor().doc.selection = selection{5, 5}
		}
		x.clickAt(right(x.at(9), 1), 1, platform.ModShift)
		x.expect("a click with Shift after "+name, want)
	}
}

func TestEndedDrag(t *testing.T) {
	x := openWith(t, "viet")
	x.input(0).MaxLength(5).OnChange(func(string, *gpui.Window, *gpui.App) { x.Window().Blur() })
	x.mouse(platform.MouseDown, x.at(0), 1, 0)
	x.Platform().InputHandler().(*field).doc.mark(nil, "nihongo", gpui.Range{Start: 7, End: 7})
	before := x.editor()
	x.mouse(platform.MouseDrag, x.at(3), 1, 0)
	if d := before.doc; d.anchor != d.head {
		t.Errorf("a drag that lost the focus selects %v", d.selected())
	}
}

func TestInputMethodLearnsThatTheInputIsGone(t *testing.T) {
	x := openWith(t, "one")
	x.RunUntilParked()
	moves := x.Platform().CaretMoves()
	x.remove()
	if x.Platform().CaretMoves() == moves {
		t.Error("the input method is not told")
	}
}

func TestFocusInAnotherWindowDuringAComposition(t *testing.T) {
	x := openWith(t, "")
	in, said := x.Root().inputs[0], ""
	x.input(0).MaxLength(5).OnChange(func(s string, _ *gpui.Window, _ *gpui.App) { said = s })
	x.Platform().InputHandler().SetMarked(nil, "nihongo", platform.Range{Start: 7, End: 7})
	other, err := x.App().OpenWindow(gpui.WindowOptions{Size: scene.Size{W: 400, H: 300}}, func(*gpui.Window, *gpui.Context[form]) form {
		return form{inputs: []gpui.Entity[TextInput]{in}}
	})
	if err != nil {
		t.Fatal(err)
	}
	x.RunUntilParked()
	in.Read(x.App()).FocusHandle().Focus(other)
	x.RunUntilParked()
	if v := x.input(0).Value(); v != "nihon" || said != v {
		t.Errorf("the text is %q, reported %q", v, said)
	}
}

func TestScrollingBackFromTheEnd(t *testing.T) {
	x := openWith(t, strings.Repeat("many words ", 20))
	f := x.editor()
	p := scene.Point{X: f.bounds.X + 5, Y: f.bounds.Y + 5}
	x.Platform().Send(platform.ScrollEvent{Position: p, Delta: scene.Point{X: 5000}, Precise: true})
	x.Platform().Send(platform.ScrollEvent{Position: p, Delta: scene.Point{X: -50}, Precise: true}) // before the next frame
	if f.scroll != 50 {
		t.Errorf("scrolled to %v, want 50", f.scroll)
	}
}

func TestChunksStayLarge(t *testing.T) {
	x := openWith(t, strings.Repeat("many words ", 9000))
	f := x.editor()
	for i := len(f.line.chunks) - 1; i >= 0; i-- {
		if c := f.line.chunks[min(i, len(f.line.chunks)-1)]; c.end-c.start > 100 {
			f.doc.replace(gpui.Range{Start: c.start + 30, End: c.end - 30}, "x")
			f.layout()
		}
	}
	if n, most := len(f.line.chunks), 3*len(f.doc.text)/maxChunk; n > most {
		t.Errorf("%d chunks, want at most %d", n, most)
	}
}

// popover holds an input and a text, in a box that closes on a click outside.
type popover struct {
	input  gpui.Entity[TextInput]
	closed bool
	rows   int // right clicks on the element around
}

func (p *popover) Render(*gpui.Window, *gpui.Context[popover]) gpui.Element {
	d := gpui.Div().SizeFull().TextSize(16)
	if p.closed {
		return d
	}
	return d.Child(gpui.Deferred(gpui.Div().ID("popover").Absolute().Left(gpui.Px(50)).Top(gpui.Px(50)).W(gpui.Px(200)).
		OnMouseDownOut(func(_ gpui.MouseEvent, w *gpui.Window, _ *gpui.App) { p.closed = true; w.Refresh() }).
		OnMouseDown(1, func(gpui.MouseEvent, *gpui.Window, *gpui.App) { p.rows++ }).
		Child(gpui.ViewOf(p.input)).
		Child(SelectableText("text", "some words"))))
}

func TestMenuInAPopover(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(_ *gpui.Window, cx *gpui.Context[popover]) popover {
		return popover{input: NewTextInput(cx.App)}
	})
	x.Send(platform.FocusEvent{Focused: true})
	x.Platform().WriteClipboard("pasted")
	open := func(id string) {
		b := x.Bounds(id)
		p := scene.Point{X: b.X + 12, Y: b.Y + b.H/2}
		x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: p, ClickCount: 1})
		x.Send(platform.MouseEvent{Kind: platform.MouseUp, Button: 1, Position: p, ClickCount: 1})
	}
	open("text-input")
	x.ChooseMenuItem("Paste")
	p := x.Root()
	if v := p.input.Read(x.App()).Value(); p.closed || v != "pasted" {
		t.Errorf("Paste gives %q, closed %v", v, p.closed)
	}
	open("text")
	x.ChooseMenuItem("Copy")
	if s := x.Platform().ReadClipboard(); p.closed || s != "some" {
		t.Errorf("Copy copies %q, closed %v", s, p.closed)
	}
	if p.rows != 0 {
		t.Errorf("the element around received %d right clicks", p.rows)
	}
}

func TestClosedWindowsAreForgotten(t *testing.T) {
	x := openInputs(t, 1)
	in := x.Root().inputs[0]
	for range 3 {
		other, err := x.App().OpenWindow(gpui.WindowOptions{Size: scene.Size{W: 400, H: 300}}, func(*gpui.Window, *gpui.Context[form]) form {
			return form{inputs: []gpui.Entity[TextInput]{in}}
		})
		if err != nil {
			t.Fatal(err)
		}
		x.RunUntilParked()
		x.input(0).FocusHandle().Focus(other)
		x.RunUntilParked()
		other.Close()
		x.RunUntilParked()
	}
	for range 3 {
		runtime.GC()
	}
	x.input(0).FocusHandle().Focus(x.Window())
	x.Step()
	x.Window().Blur()
	x.Step()
	if n := len(x.input(0).e.away); n > 2 { // the newest closed window may still be reachable
		t.Errorf("%d windows remembered", n)
	}
}

func TestOtherButtons(t *testing.T) {
	x := openInputs(t, 2)
	x.input(1).SetValue("one", x.App())
	press := func(button int) {
		b := x.Bounds("input/1")
		p := scene.Point{X: b.X + 15, Y: b.Y + b.H/2}
		x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: button, Position: p, ClickCount: 1})
		x.Send(platform.MouseEvent{Kind: platform.MouseUp, Button: button, Position: p, ClickCount: 1})
	}
	x.Click("input/0")
	press(2)
	if !x.input(0).FocusHandle().IsFocused(x.Window()) {
		t.Error("the middle button moves the focus")
	}
	x.input(1).Disabled(true)
	x.redraw()
	for button := range 3 {
		if press(button); !x.input(0).FocusHandle().IsFocused(x.Window()) {
			t.Errorf("button %d gives a disabled input the focus", button)
		}
	}
}

func TestRightClickAfterTab(t *testing.T) {
	x := openInputs(t, 2)
	x.input(0).SetValue("one two three", x.App())
	x.Key("tab")
	x.expect("Tab", "|one two three|")
	p := right(x.at(5), 1)
	x.Key("tab")
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: p, ClickCount: 1})
	x.expect("a right click", "one |two| three")
}

func TestCaretAfterTheSystemAsksForIt(t *testing.T) {
	x := openWith(t, strings.Repeat("W", 40))
	f, h := x.editor(), x.Platform().InputHandler()
	x.Scroll(scene.Point{X: f.bounds.X + 5, Y: f.bounds.Y + 5}, scene.Point{X: 1000})
	x.input(0).OnChange(func(string, *gpui.Window, *gpui.App) {
		x.input(0).Style(func(d *gpui.DivElement) { d.TextSize(24) })
	})
	h.Replace(nil, "a")
	h.BoundsForRange(h.SelectedRange())
	x.RunUntilParked()
	if c := f.caret(f.doc.head); c.X < f.bounds.X || c.X+c.W > f.bounds.X+f.bounds.W+0.01 {
		t.Errorf("the caret is at %v outside of %v", c, f.bounds)
	}
}

func TestShorterTextWithoutTheFocus(t *testing.T) {
	x := openInputs(t, 1)
	x.input(0).SetValue(strings.Repeat("many words ", 20), x.App())
	x.Step()
	b := x.Bounds("input/0")
	x.Scroll(scene.Point{X: b.X + 15, Y: b.Y + 10}, scene.Point{X: -500})
	x.input(0).SetValue("one", x.App())
	x.Step()
	if s := x.Scene().MonochromeSprites; len(s) != 3 || s[0].Bounds[0] < b.X*x.Window().ScaleFactor() {
		t.Errorf("%d glyphs of a text of three letters", len(s))
	}
}

func TestMenuOfAnInputThatChanges(t *testing.T) {
	x := openInputs(t, 2)
	in := x.input(0)
	in.SetValue("one two", x.App())
	x.Click("input/0")
	open := func() {
		x.Edit(platform.MoveToTextEnd)
		x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: right(x.at(5), 1), ClickCount: 1})
	}
	open()
	in.Disabled(true)
	x.redraw()
	x.ChooseMenuItem("Cut")
	in.Disabled(false)
	x.redraw()
	open()
	in.ReadOnly(true)
	x.ChooseMenuItem("Paste")
	in.ReadOnly(false)
	open()
	x.input(1).FocusHandle().Focus(x.Window())
	x.Step()
	x.ChooseMenuItem("Cut")
	if v := in.Value(); v != "one two" {
		t.Errorf("the menu changes the text to %q", v)
	}
}
