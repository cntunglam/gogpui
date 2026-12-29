package ui

import (
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const message = "The quick brown fox\njumps over the lazy dog and runs away"

type chat struct {
	text  string
	runs  []gpui.TextRun
	input gpui.Entity[TextInput]
}

func (c *chat) Render(*gpui.Window, *gpui.Context[chat]) gpui.Element {
	return gpui.Div().FlexCol().ItemsStart().P(gpui.Px(20)).TextSize(16).W(gpui.Px(200)).
		Child(SelectableText("message", c.text, c.runs...)).
		Child(SelectableText("other", "Another message")).
		Child(gpui.Div().ID("input").WFull().Child(gpui.ViewOf(c.input)))
}

type chatTest struct {
	*gpuitest.Test[chat]
	t *testing.T
}

func openChat(t *testing.T) chatTest {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(_ *gpui.Window, cx *gpui.Context[chat]) chat {
		return chat{message, []gpui.TextRun{{Len: 4}, {Len: 5, Weight: gpui.WeightBold, Color: gpui.Red}}, NewTextInput(cx.App)}
	})
	x.Send(platform.FocusEvent{Focused: true})
	return chatTest{x, t}
}

// at returns the middle of the letter where a part of the message starts, from
// how the text is laid out at its place.
func (x chatTest) at(part string) scene.Point {
	var t *gpui.TextElement
	b := x.Bounds("message")
	gpuitest.New(x.t, scene.Size{W: 400, H: 300}, func(*gpui.Window, *gpui.Context[probe]) probe {
		return probe{func() gpui.Element {
			t = gpui.StyledText(x.Root().text, x.Root().runs...)
			return t
		}, b}
	})
	p := t.LayoutInfo().PositionForIndex(strings.Index(x.Root().text, part))
	return scene.Point{X: p.X + 2, Y: p.Y + 8}
}

type probe struct {
	build func() gpui.Element
	b     scene.Bounds
}

func (p *probe) Render(*gpui.Window, *gpui.Context[probe]) gpui.Element {
	return gpui.Div().Absolute().Left(gpui.Px(p.b.X)).Top(gpui.Px(p.b.Y)).W(gpui.Px(p.b.W)).TextSize(16).Child(p.build())
}

func (x chatTest) mouse(kind platform.MouseKind, p scene.Point, clicks int, mods platform.Modifiers) {
	x.Send(platform.MouseEvent{Kind: kind, Position: p, ClickCount: clicks, Modifiers: mods})
}

func (x chatTest) copied(what, want string) {
	x.t.Helper()
	x.Platform().WriteClipboard("")
	x.Key("cmd-c")
	if s := x.Platform().ReadClipboard(); s != want {
		x.t.Errorf("%s: %q is copied, want %q", what, s, want)
	}
}

func TestSelectableText(t *testing.T) {
	x := openChat(t)
	x.mouse(platform.MouseDown, x.at("uick"), 1, 0)
	x.mouse(platform.MouseDrag, x.at("azy"), 1, 0)
	x.mouse(platform.MouseUp, x.at("azy"), 1, 0)
	x.copied("dragging over lines", "uick brown fox\njumps over the l")
	marked := 0
	for _, q := range x.Scene().Quads {
		if q.Background.Color0[3] > 0 && q.Background.Color0[3] < 0.5 {
			marked++
		}
	}
	if marked != 2 {
		t.Errorf("%d boxes behind the selected lines", marked)
	}
	x.mouse(platform.MouseDown, x.at("runs"), 1, platform.ModShift)
	x.mouse(platform.MouseUp, x.at("runs"), 1, 0)
	x.copied("a click with Shift", "uick brown fox\njumps over the lazy dog and ")
	x.mouse(platform.MouseDown, x.at("over"), 2, 0)
	x.copied("a double click", "over")
	x.mouse(platform.MouseDrag, x.at("azy"), 2, 0)
	x.copied("dragging on by words", "over the lazy")
	x.mouse(platform.MouseUp, x.at("azy"), 2, 0)
	x.mouse(platform.MouseDown, x.at("quick"), 3, 0)
	x.mouse(platform.MouseUp, x.at("quick"), 3, 0)
	x.copied("a triple click", "The quick brown fox\n")
	x.Key("cmd-a")
	x.copied("Command-A", message)
	if c := x.Platform().Cursor(); c != platform.CursorText {
		t.Errorf("the mouse pointer is %d", c)
	}

	x.Root().text += ", and more"
	x.Window().Refresh()
	x.Step()
	x.copied("after the text has grown", message)
	x.Root().text = "short"
	x.Window().Refresh()
	x.Step()
	x.copied("after the text has shrunk", "short")
}

func TestSelectableTextFocus(t *testing.T) {
	x := openChat(t)
	x.Click("input")
	x.Type("typed")
	x.mouse(platform.MouseDown, x.at("quick"), 2, 0)
	x.mouse(platform.MouseUp, x.at("quick"), 2, 0)
	x.copied("a double click", "quick")
	b := x.Bounds("other")
	x.mouse(platform.MouseDown, scene.Point{X: b.X + 5, Y: b.Y + 5}, 2, 0)
	x.mouse(platform.MouseUp, scene.Point{X: b.X + 5, Y: b.Y + 5}, 2, 0)
	x.copied("a double click in another text", "Another")
	x.Click("input")
	x.copied("the input without a selection", "")
	if s := x.Root().input.Read(x.App()).Value(); s != "typed" {
		t.Errorf("the input has the text %q", s)
	}
}

func TestSelectableTextMenu(t *testing.T) {
	x := openChat(t)
	p := x.at("brown")
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: p, ClickCount: 1})
	x.Send(platform.MouseEvent{Kind: platform.MouseUp, Button: 1, Position: p, ClickCount: 1})
	if _, at := x.Platform().ContextMenu(); at != p {
		t.Errorf("the menu opens at %v, not at %v", at, p)
	}
	x.ChooseMenuItem("Copy")
	if s := x.Platform().ReadClipboard(); s != "brown" {
		t.Errorf("the menu copies %q", s)
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: p, ClickCount: 1})
	x.ChooseMenuItem("Select All")
	x.copied("Select All", message)

	empty := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(*gpui.Window, *gpui.Context[probe]) probe {
		return probe{func() gpui.Element { return SelectableText("empty", "") }, scene.Bounds{X: 20, Y: 20, W: 200, H: 50}}
	})
	empty.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: scene.Point{X: 30, Y: 25}, ClickCount: 1})
	items, _ := empty.Platform().ContextMenu()
	if len(items) != 2 || !items[0].Disabled || !items[1].Disabled {
		t.Errorf("the menu of an empty text offers %v", items)
	}
}

// A message can be dragged by its edge, and its text can still be selected.
type draggable struct{}

func (*draggable) Render(*gpui.Window, *gpui.Context[draggable]) gpui.Element {
	return gpui.Div().ItemsStart().Child(gpui.Div().ID("card").P(gpui.Px(20)).TextSize(16).
		OnDrag("card", func(string, scene.Point, *gpui.Window, *gpui.App) gpui.Element { return gpui.Div().Size(5) }).
		Child(SelectableText("text", "some words to select")))
}

func TestSelectInDraggable(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(*gpui.Window, *gpui.Context[draggable]) draggable { return draggable{} })
	b := x.Bounds("text")
	for _, c := range []struct {
		from  scene.Point
		drags bool
	}{{scene.Point{X: b.X + 1, Y: b.Y + 8}, false}, {scene.Point{X: b.X - 10, Y: b.Y + 8}, true}} {
		to := scene.Point{X: b.X + b.W - 1, Y: b.Y + 8}
		x.Platform().WriteClipboard("")
		x.Move(c.from)
		x.Down(c.from)
		x.Drag(to)
		if _, drags := x.Window().Dragging[string](); drags != c.drags {
			t.Errorf("from %v: dragged %v", c.from, drags)
		}
		x.Up(to)
		if c.drags {
			continue
		}
		if x.Key("cmd-c"); x.Platform().ReadClipboard() != "some words to select" {
			t.Errorf("copied %q", x.Platform().ReadClipboard())
		}
	}
}

const letter = "Title\n\nSome words\n\n• one\n• two"

type parts struct {
	text   string
	opened []string
	shown  []*gpui.TextLayout
}

func (p *parts) Render(*gpui.Window, *gpui.Context[parts]) gpui.Element {
	return gpui.Div().P(gpui.Px(20)).TextSize(16).W(gpui.Px(300)).Child(SelectableParts("letter", p.text, func(part PartFunc) gpui.Element {
		row := func(mark string, e gpui.Element) gpui.Element {
			return gpui.Div().Flex().Gap(gpui.Px(10)).Child(gpui.Text(mark)).Child(e)
		}
		return gpui.Div().FlexCol().Gap(gpui.Px(20)).
			Child(gpui.Div().ID("title").Child(part(0, "Title"))).
			Child(gpui.Div().ID("words").Child(part(7, "Some words", gpui.TextRun{Len: 4, Weight: gpui.WeightBold}))).
			Child(gpui.Div().ID("one").Child(row("•", part(21, "one")))).
			Child(gpui.Div().ID("two").Child(row("•", part(27, "two"))))
	}).Links(func(url string, _ *gpui.Window, _ *gpui.App) { p.opened = append(p.opened, url) }, Link{12, 17, "https://example.com"}))
}

func TestSelectableParts(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(*gpui.Window, *gpui.Context[parts]) parts { return parts{text: letter} })
	x.Send(platform.FocusEvent{Focused: true})
	copied := func(what, want string) {
		t.Helper()
		x.Platform().WriteClipboard("")
		if x.Key("cmd-c"); x.Platform().ReadClipboard() != want {
			t.Errorf("%s: %q is copied, want %q", what, x.Platform().ReadClipboard(), want)
		}
	}
	drag := func(from, to scene.Point) { x.Down(from); x.Drag(to); x.Up(to) }
	title, words, two := x.Bounds("title"), x.Bounds("words"), x.Bounds("two")
	drag(scene.Point{X: title.X, Y: title.Y + 5}, scene.Point{X: two.X + two.W, Y: two.Y + 5})
	copied("dragging over everything", letter)
	drag(scene.Point{X: two.X + two.W - 1, Y: two.Y + two.H - 1}, scene.Point{X: words.X, Y: words.Y + 5})
	copied("dragging up from the end", letter[7:])
	marked := 0
	for _, q := range x.Scene().Quads {
		if q.Background.Color0[3] > 0 && q.Background.Color0[3] < 0.5 {
			marked++
		}
	}
	if marked != 3 {
		t.Errorf("%d paragraphs are marked, want 3", marked)
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: scene.Point{X: words.X + 5, Y: words.Y + 5}, ClickCount: 3})
	copied("a triple click", "Some words\n")
	x.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: scene.Point{X: words.X + 5, Y: words.Y + 5}, ClickCount: 3})

	x.Root().text += "\n• three"
	x.Window().Refresh()
	x.Step()
	copied("after the text has grown", "Some words\n")
}

func TestLinks(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(*gpui.Window, *gpui.Context[parts]) parts { return parts{text: letter} })
	x.Send(platform.FocusEvent{Focused: true})
	b := x.Bounds("words")
	link, plain := scene.Point{X: b.X + 60, Y: b.Y + 8}, scene.Point{X: b.X + 5, Y: b.Y + 8}
	x.Move(plain)
	if c := x.Platform().Cursor(); c != platform.CursorText {
		t.Errorf("over text the pointer is %d", c)
	}
	x.Move(link)
	if c := x.Platform().Cursor(); c != platform.CursorPointingHand {
		t.Errorf("over a link the pointer is %d", c)
	}
	x.Down(plain)
	x.Up(plain)
	x.Down(link)
	x.Drag(plain)
	x.Up(plain)
	x.Down(plain)
	x.Drag(link)
	x.Up(link)
	if n := len(x.Root().opened); n != 0 {
		t.Errorf("selecting text opens %d links", n)
	}
	x.Down(link)
	if len(x.Root().opened) != 0 {
		t.Error("the press opens the link")
	}
	x.Up(link)
	if o := x.Root().opened; len(o) != 1 || o[0] != "https://example.com" {
		t.Errorf("a click opens %v", o)
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, Position: link, ClickCount: 1})
	x.ChooseMenuItem("Copy Link")
	if s := x.Platform().ReadClipboard(); s != "https://example.com" {
		t.Errorf("the menu copies %q", s)
	}
}

func TestLinksIn(t *testing.T) {
	s := textSelection{links: []Link{{Start: 0, End: 2}, {Start: 5, End: 8}, {Start: 8, End: 9}, {Start: 20, End: 30}}}
	for _, c := range []struct{ start, length, first, n int }{{0, 5, 0, 1}, {2, 3, 0, 0}, {2, 4, 5, 1}, {6, 3, 5, 2}, {25, 1, 20, 1}, {30, 9, 0, 0}} {
		got := s.linksIn(c.start, c.length)
		if len(got) != c.n || c.n > 0 && c.first != got[0].Start {
			t.Errorf("%d letters from %d: %v", c.length, c.start, got)
		}
	}
}
