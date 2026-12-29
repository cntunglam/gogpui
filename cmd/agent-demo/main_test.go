//go:build darwin

package main

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

func init() { runtime.LockOSThread() }

var onMain = make(chan func())

// AppKit works on the main thread only.
func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-onMain:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

type window struct {
	*gpuitest.Test[page]
	t *testing.T
}

// openPage shows the page without the controls of the Mac.
func openPage(t *testing.T) window {
	x := window{gpuitest.New(t, scene.Size{W: 1180, H: 760}, newPage), t}
	menus(x.App())
	x.Send(platform.FocusEvent{Focused: true})
	x.Step()
	return x
}

// script is an agent that says what a test passes to it.
type script struct {
	events chan Event
	ended  chan struct{}
}

func (x window) script(s *Session) *script {
	a := &script{make(chan Event), make(chan struct{})}
	s.agent = func(ctx context.Context, _ string, emit func(Event) bool) {
		defer close(a.ended)
		for {
			select {
			case e, ok := <-a.events:
				if !ok || !emit(e) {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}
	return a
}

// until draws until something is true.
func (x window) until(what string, ok func() bool) {
	x.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(50 * time.Microsecond) {
		if x.Step(); time.Now().After(deadline) {
			x.t.Fatalf("%s does not happen", what)
		}
	}
	x.Step()
}

func (s *Session) last() *entry { return s.entries[len(s.entries)-1] }

func (x window) say(s *Session, a *script, text string) {
	x.t.Helper()
	a.events <- Event{Text: text}
	x.until("the text "+text, func() bool { return strings.HasSuffix(s.last().text, text) })
}

func (x window) fresh() *Session {
	x.Key("cmd-n")
	x.Step()
	return x.Root().current
}

func TestSending(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	input := s.input.Read(x.App())
	if !input.FocusHandle().IsFocused(x.Window()) {
		t.Fatal("a new chat does not have the keyboard")
	}
	x.Click("send")
	x.Key("enter")
	if len(s.entries) != 0 || s.running() {
		t.Fatal("an empty box sends something")
	}
	x.Type("một")
	x.Edit(platform.InsertNewline) // what the system makes of Shift-Enter
	x.Type("hai")
	if v := input.Value(); v != "một\nhai" || s.running() {
		t.Fatalf("Shift-Enter leaves %q, running %v", v, s.running())
	}
	if x.Key("shift-enter") {
		t.Error("the binding of Enter takes Shift-Enter")
	}

	handler := x.Window().InputHandler()
	handler.SetMarked(nil, "ba", Range{Start: 2, End: 2})
	x.Key("enter")
	if _, on := handler.MarkedRange(); on || s.running() || input.Value() != "một\nhaiba" {
		t.Errorf("Enter during a composition: composing %v, running %v, %q", on, s.running(), input.Value())
	}

	x.Key("enter")
	if !s.running() || s.entries[0].text != "một\nhaiba" || input.Value() != "" || s.title != "một haiba" {
		t.Fatalf("Enter does not send: running %v, %q, title %q", s.running(), input.Value(), s.title)
	}
	x.Type("next")
	x.Key("enter")
	if len(s.entries) != 1 || input.Value() != "next" {
		t.Errorf("Enter during a reply leaves %q", input.Value())
	}
	x.say(s, a, "hello")
	x.Click("send") // which is Stop now
	<-a.ended
	if s.running() || s.last().text != "Stopped" || s.entries[1].text != "hello" {
		t.Errorf("Stop leaves running %v, %q", s.running(), s.last().text)
	}
	x.RunUntilParked()

	a = x.script(s)
	x.Click("send")
	if !s.running() || s.last().text != "next" {
		t.Error("the button does not send")
	}
	x.Key("escape")
	if <-a.ended; s.running() {
		t.Error("Escape does not stop the reply")
	}
}

func TestReplyEnds(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit("go")
	a.events <- Event{Tool: &Tool{Name: "Read"}}
	x.until("a running tool", func() bool { return s.last().kind == toolEntry && !s.last().tool.Done })
	a.events <- Event{Tool: &Tool{Name: "Read", Output: "abc", Done: true}}
	x.until("a result", func() bool { return s.last().tool.Done })
	x.Click("tool")
	if !s.last().open {
		t.Error("the card does not open")
	}
	x.Bounds("output")
	x.Click("tool")
	if s.last().open {
		t.Error("the card does not close")
	}
	x.say(s, a, "**a")
	x.say(s, a, "** b")
	if len(s.entries) != 3 || s.last().text != "**a** b" || !s.last().growing {
		t.Fatalf("%d entries, the last is %+v", len(s.entries), s.last())
	}
	close(a.events)
	x.until("the end", func() bool { return !s.running() })
	if s.last().growing || s.unread {
		t.Errorf("after the end: growing %v, unread %v", s.last().growing, s.unread)
	}
	x.Click("entry/2", "copy")
	if c := x.Platform().ReadClipboard(); c != "**a** b" {
		t.Errorf("the button copies %q", c)
	}
}

// The button below a reply copies all of its text, and stands there once.
func TestCopiesTheAnswer(t *testing.T) {
	x := openPage(t)
	s := x.Root().current
	x.RunUntilParked()
	x.Click("entry/5", "copy")
	want := strings.TrimSpace(s.entries[3].text) + "\n\n" + strings.TrimSpace(s.entries[5].text)
	if c := x.Platform().ReadClipboard(); c != want {
		t.Errorf("the button copies %q", c)
	}
	s.list.ScrollTo(ListOffset{})
	x.RunUntilParked()
	x.Click("entry/0", "copy")
	if c := x.Platform().ReadClipboard(); c != s.entries[0].text {
		t.Errorf("the button of the question copies %q", c)
	}
	ends := func() (out []int) {
		for i := range s.entries {
			if s.endsAnswer(i) {
				out = append(out, i)
			}
		}
		return out
	}
	if e := ends(); !slices.Equal(e, []int{5}) {
		t.Errorf("replies end at %v", e)
	}

	a := x.script(s)
	s.Submit("More")
	x.say(s, a, "a")
	if e := ends(); !slices.Equal(e, []int{5}) {
		t.Errorf("while the next one arrives, replies end at %v", e)
	}
	s.Stop()
	if e := ends(); !slices.Equal(e, []int{5, 8}) || s.answer(s.entries[8]) != "a" {
		t.Errorf("after a stop, replies end at %v", e)
	}
	b := x.script(s)
	s.Submit("Again")
	x.say(s, b, "\n\n")
	s.Stop()
	if e := ends(); !slices.Equal(e, []int{5, 8}) {
		t.Errorf("with a reply without text, replies end at %v", e)
	}
	s.add(&entry{kind: toolEntry})
	s.add(&entry{kind: textEntry, text: "\n    code\n\nDone\n"})
	if c := s.answer(s.last()); c != "    code\n\nDone" {
		t.Errorf("a reply that starts without text is copied as %q", c)
	}
}

func TestFollowsTheEnd(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit("go")
	line := func(i int) string { return fmt.Sprintf("Paragraph %d\n\n", i) }
	for i := range 60 {
		x.say(s, a, line(i))
	}
	if !s.list.AtEnd() || !s.list.Following() {
		t.Fatal("the list does not follow the reply")
	}
	b := s.list.Bounds()
	middle := scene.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	x.Scroll(middle, scene.Point{Y: 300})
	offset, _ := s.list.PixelOffset()
	for i := range 20 {
		x.say(s, a, line(60+i))
	}
	if now, _ := s.list.PixelOffset(); now != offset || s.list.AtEnd() {
		t.Errorf("the reply moved the text from %v to %v while the user reads", offset, now)
	}
	x.Click("end")
	x.Step()
	x.say(s, a, line(90))
	if !s.list.AtEnd() {
		t.Error("the button does not go to the end")
	}
	x.Scroll(middle, scene.Point{Y: 100})
	x.Scroll(middle, scene.Point{Y: -500})
	x.say(s, a, line(91))
	if !s.list.AtEnd() {
		t.Error("the list does not follow again at its end")
	}
	s.Stop()
	x.Scroll(middle, scene.Point{Y: 300})
	x.script(s)
	s.Submit("again")
	if x.Step(); !s.list.AtEnd() {
		t.Error("a new message is not shown")
	}
	s.Stop()
}

func TestTwoReplies(t *testing.T) {
	x := openPage(t)
	first := x.fresh()
	a := x.script(first)
	first.Submit("one")
	second := x.fresh()
	b := x.script(second)
	second.Submit("two")
	x.say(first, a, "from the first")
	x.say(second, b, "from the second")
	x.say(first, a, " and more")
	if first.last().text != "from the first and more" || second.last().text != "from the second" {
		t.Errorf("the sessions say %q and %q", first.last().text, second.last().text)
	}
	close(a.events)
	x.until("the end", func() bool { return !first.running() })
	if !first.unread || second.unread || !second.running() {
		t.Errorf("unread %v and %v, running %v", first.unread, second.unread, second.running())
	}
	x.Key("ctrl-shift-tab")
	if x.Root().current != first || first.unread {
		t.Error("the other tab does not open")
	}
	second.Stop()
}

func TestClosingEndsReplies(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit("go")
	x.say(s, a, "text")
	x.Key("cmd-w")
	select {
	case <-a.ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the agent still runs")
	}
	x.RunUntilParked()
	p := x.Root()
	if s.running() || len(p.tabs) != 2 || p.current == s || len(p.sessions) != 5 {
		t.Errorf("running %v, %d tabs, %d sessions", s.running(), len(p.tabs), len(p.sessions))
	}
	x.Key("cmd-w")
	x.Key("cmd-w")
	if p.current != nil || len(p.tabs) != 0 {
		t.Error("the last tab does not close")
	}
	x.Click("start")
	if p.current == nil {
		t.Error("the button starts no chat")
	}
	x.Click("list", "row/2")
	if p.current.title != "Plan the release" || len(p.tabs) != 2 {
		t.Error("the sidebar does not open a session")
	}
}

func TestSelectionStaysWhileGrowing(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit("go")
	x.say(s, a, "Hello **world**, this")
	b := x.Bounds("entry/1", "text")
	at := scene.Point{X: b.X + 3, Y: b.Y + 8}
	for n := 1; n <= 2; n++ {
		x.Send(platform.MouseEvent{Kind: platform.MouseDown, Position: at, ClickCount: n})
		x.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: at, ClickCount: n})
	}
	x.say(s, a, " grows.\n\n```go\nfunc f() {}\n")
	x.Key("cmd-c")
	if c := x.Platform().ReadClipboard(); c != "Hello" {
		t.Errorf("the selection is %q", c)
	}
	s.Stop()
}

func TestSelectingWhileTheReplyGrows(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit("go")
	x.say(s, a, strings.Repeat("Paragraph with words in it\n\n", 40)+"The last line has words")
	b := x.Bounds("messages", "rows")
	at := scene.Point{X: x.Bounds("entry/1", "text").X + 2, Y: b.Y + b.H - 30}
	mouse := func(kind platform.MouseKind) {
		x.Send(platform.MouseEvent{Kind: kind, Position: at, ClickCount: 1})
		x.Step()
	}
	mouse(platform.MouseDown)
	for range 20 {
		at.X += 6
		mouse(platform.MouseDrag)
		x.say(s, a, "\n\nsome words here.")
	}
	mouse(platform.MouseUp)
	x.Key("cmd-c")
	if c := x.Platform().ReadClipboard(); c == "" || strings.Contains(c, "\n") {
		t.Errorf("a drag in one line copies %q", c)
	}
	if s.list.Following() {
		t.Error("the selected text moves away")
	}
	s.Stop()
}

func TestFocusAfterClicks(t *testing.T) {
	x := openPage(t)
	p := x.Root()
	for _, i := range []int{1, 0} {
		x.Click(fmt.Sprint("tab/", i))
		x.Step()
		x.Type("abc")
		if got := p.current.input.Read(x.App()).Value(); p.current != p.tabs[i] || got != "abc" {
			t.Errorf("after a click on tab %d, typing gives %q", i, got)
		}
	}
	x.Click("review")
	x.Step()
	x.Key("down")
	if p.current.review.current != 1 {
		t.Error("the arrow keys do not move through the changed files")
	}
	x.Click("tab/1")
	x.Step()
	if x.Type("d"); p.current.input.Read(x.App()).Value() != "abcd" {
		t.Error("after a click on a tab beside the changes, typing does not reach the message box")
	}
	x.Click("tab/0")
	x.Step()
	x.Key("cmd-2")
	x.Step()
	if x.Key("down"); p.current.review.current != 2 {
		t.Error("after Cmd-2, the arrow keys do not move through the changed files")
	}
}

func TestFocusAfterCommands(t *testing.T) {
	x := openPage(t)
	p := x.Root()
	x.Click("row/0")
	x.Step()
	x.Key("cmd-2")
	x.Step()
	if x.Key("down"); !p.changes || p.current.review.current != 1 {
		t.Error("after Cmd-2, the arrow keys do not move through the changed files")
	}
	x.Click("tab/1")
	x.Step()
	p.current.list.ScrollBy(-500)
	x.Step()
	x.Click("end")
	x.Step()
	if x.Type("a"); !p.current.list.AtEnd() || p.current.input.Read(x.App()).Value() != "a" {
		t.Error("after a jump to the end, typing does not reach the message box")
	}
}

func TestFocusOfTheSidebar(t *testing.T) {
	x := openPage(t)
	p := x.Root()
	x.Click("row/1")
	x.Step()
	x.Key("down")
	x.Step()
	if x.Key("down"); p.current != p.sessions[3] {
		t.Error("the arrow keys do not stay in the sidebar")
	}
	x.Window().DispatchAction(toggleSidebar{})
	x.Step()
	x.Step()
	if x.Type("a"); p.current.input.Read(x.App()).Value() != "a" {
		t.Error("without the sidebar, typing does not reach the message box")
	}
}

func TestSelectingInAShortChat(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit("go")
	x.say(s, a, "Hello world and more words")
	b := x.Bounds("entry/1", "text")
	for i := range 5 {
		kind := platform.MouseDrag
		if i == 0 {
			kind = platform.MouseDown
		}
		x.Send(platform.MouseEvent{Kind: kind, Position: scene.Point{X: b.X + 2 + 10*float32(i), Y: b.Y + 8}, ClickCount: 1})
		x.say(s, a, "\n\nnext paragraph")
	}
	if now := x.Bounds("entry/1", "text"); now.Y != b.Y {
		t.Errorf("the text moves from %v to %v", b.Y, now.Y)
	}
	x.Send(platform.MouseEvent{Kind: platform.MouseUp, Position: scene.Point{X: b.X + 42, Y: b.Y + 8}, ClickCount: 1})
	x.Key("cmd-c")
	if c := x.Platform().ReadClipboard(); c == "" || !strings.HasPrefix("Hello world", c) {
		t.Errorf("a drag in one line copies %q", c)
	}
	s.Stop()
}

func TestMenuClosesForAnotherSession(t *testing.T) {
	for _, key := range []string{"cmd-n", "ctrl-tab", "cmd-w"} {
		x := openPage(t)
		x.Click("composer", "model")
		x.Step()
		x.Key(key)
		for range 3 {
			x.Step()
		}
		if _, err := x.Window().FindElement(ElementID{Name: "popover"}); err == nil {
			t.Errorf("%s leaves the menu open", key)
		}
		if x.Type("a"); x.Root().current.input.Read(x.App()).Value() != "a" {
			t.Errorf("%s: the message box does not have the keyboard", key)
		}
	}
}

func TestModelMenu(t *testing.T) {
	x := openPage(t)
	x.Click("composer", "model")
	x.Key("down")
	x.Key("enter")
	if s := x.Root().current; s.model != 0 {
		t.Errorf("the model is %s", models[s.model])
	}
}

func TestReview(t *testing.T) {
	x := openPage(t)
	x.Click("review")
	x.RunUntilParked()
	p := x.Root()
	r := p.current.review
	if !p.changes {
		t.Fatal("the changes are not shown")
	}
	x.Bounds("old")
	left := x.Bounds("new")
	x.Click("accept")
	if r.files[0].decision != accepted || r.files[0].Old != composeOld {
		t.Error("Accept does not mark the file")
	}
	x.Click("accept")
	x.Click("reject")
	if r.files[0].decision != rejected {
		t.Error("Reject does not mark the file")
	}

	side := scene.Point{X: left.X + 50, Y: left.Y + 50}
	x.Resize(scene.Size{W: 1180, H: 760}, 1)
	x.Scroll(side, scene.Point{X: -60})
	x.Click("review", "row/3") // the long file
	x.RunUntilParked()
	f := r.files[3]
	x.Scroll(scene.Point{X: left.X + 50, Y: left.Y + 50}, scene.Point{Y: -4000})
	x.Step()
	if a, b := f.old.scroll.Offset(), f.new.scroll.Offset(); a != b || a < 3900 {
		t.Errorf("the columns are at %v and %v", a, b)
	}
	at := scene.Point{X: left.X + 100, Y: left.Y + 25}
	x.Down(at)
	x.Drag(scene.Point{X: at.X + 60, Y: at.Y + 2*lineHeight})
	x.Up(scene.Point{X: at.X + 60, Y: at.Y + 2*lineHeight})
	x.Key("cmd-c")
	c := strings.Split(x.Platform().ReadClipboard(), "\n")
	if len(c) != 3 || !strings.Contains(f.New, strings.Join(c, "\n")) {
		t.Errorf("the selection of three lines is %q", c)
	}

	x.Click("layout")
	x.Bounds("both/3")
	x.Click("layout")
	x.Resize(scene.Size{W: 900, H: 600}, 1)
	x.Step()
	x.Bounds("both/3") // there is no room for two columns
	x.Key("cmd-1")
	if p.changes {
		t.Error("the chat is not shown")
	}
}

func TestColumns(t *testing.T) {
	r := newReview([]Change{{Path: "a.txt", Old: "same\nviệt\r\ngone\nx", New: "same\nViệt\nx\n"}})
	f := r.files[0]
	if f.added != 2 || f.removed != 3 {
		t.Errorf("+%d −%d", f.added, f.removed)
	}
	x := openPage(t)
	f.open(x.Window(), x.App())
	x.RunUntilParked()
	if f.old.text != "same\nviệt\ngone\nx\n" || f.new.text != "same\nViệt\nx\n" || f.both.text != "same\nviệt\ngone\nx\nViệt\nx\n" {
		t.Errorf("the columns are %q, %q, and %q", f.old.text, f.new.text, f.both.text)
	}
	var gaps int
	for _, l := range f.new.lines {
		if l.kind == edited {
			gaps++
		}
	}
	if len(f.old.lines) != len(f.new.lines) || gaps != 1 {
		t.Errorf("%d and %d lines, %d gaps", len(f.old.lines), len(f.new.lines), gaps)
	}
	f = newReview([]Change{{Path: "a.txt", Old: "x", New: "x\n"}}).files[0]
	f.open(x.Window(), x.App())
	if a, b := f.old.lines[0].note, f.new.lines[0].note; a != "no line break" || b != "LF" {
		t.Errorf("the line breaks are shown as %q and %q", a, b)
	}
	x.RunUntilParked()
}

func TestAgent(t *testing.T) {
	before := pace
	pace = 0
	defer func() { pace = before }()
	var text strings.Builder
	var tools, files int
	runAgent(context.Background(), "a *b* `c`", func(e Event) bool {
		text.WriteString(e.Text)
		if e.Tool != nil && e.Tool.Done {
			tools++
		}
		files += len(e.Changes)
		return true
	})
	if s := text.String(); !strings.Contains(s, `**a \*b\* \`+"`c\\`**") || !strings.HasSuffix(s, closing) || tools != 3 || files != 4 {
		t.Errorf("%d tools, %d files, %q", tools, files, s)
	}
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	runAgent(ctx, "x", func(Event) bool {
		if n++; n == 3 {
			cancel()
		}
		return ctx.Err() == nil
	})
	if n != 3 {
		t.Errorf("%d events after the end", n-3)
	}
}

// The screens consist of the library's components.
func TestNoElements(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			if f, ok := d.(*ast.FuncDecl); ok && f.Recv != nil && (f.Name.Name == "RequestLayout" || f.Name.Name == "Paint") {
				t.Errorf("%s is a method of an element", f.Name.Name)
			}
		}
	}
}

func TestWindow(t *testing.T) {
	done := make(chan struct{})
	onMain <- func() {
		defer close(done)
		p := platform.NewTestPlatform()
		var root *page
		if err := NewApp(p).Run(func(cx *App) {
			e, err := open(cx, WindowOptions{})
			if err != nil {
				t.Error(err)
				return
			}
			root = e.Read(cx)
		}); err != nil {
			t.Error(err)
		}
		if root == nil {
			return
		}
		p.Send(platform.FocusEvent{Focused: true})
		p.Step()
		glass := len(p.LastScene().NativeViews)
		p.ChooseMenuItem("View", "Toggle Sidebar")
		if p.Step(); len(p.LastScene().NativeViews) != glass-1 {
			t.Error("the sidebar does not close")
		}
		p.ChooseMenuItem("View", "Changes")
		if p.Step(); !root.changes {
			t.Error("the menu does not show the changes")
		}
		ended := make(chan struct{})
		s := root.current
		s.agent = func(ctx context.Context, _ string, _ func(Event) bool) { <-ctx.Done(); close(ended) }
		s.Submit("go")
		root.window.Close()
		p.Step()
		select {
		case <-ended:
		case <-time.After(10 * time.Second):
			t.Error("the agent still runs after the window closed")
		}
	}
	<-done
}

func TestSessionDetails(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit(strings.Repeat("việt nam 🇻🇳 ", 1000))
	if n := len([]rune(s.title)); n < 60 || n > 90 || !strings.HasSuffix(s.title, "…") {
		t.Errorf("the title has %d letters: %q", n, s.title)
	}
	a.events <- Event{Tool: &Tool{ID: 1, Name: "A"}}
	a.events <- Event{Tool: &Tool{ID: 2, Name: "B"}}
	x.say(s, a, "between")
	a.events <- Event{Tool: &Tool{ID: 1, Name: "A", Output: "a", Done: true}}
	x.until("the result", func() bool { return s.entries[1].tool.Done })
	if len(s.entries) != 4 || s.entries[2].tool.Done {
		t.Errorf("%d entries", len(s.entries))
	}
	x.Key("ctrl-shift-tab")
	x.Root().close(2)
	if s.entries[1].tool.Stopped || !s.entries[2].tool.Stopped {
		t.Error("the wrong tool is stopped")
	}
	if s.unread || !s.entries[2].tool.Done {
		t.Errorf("after closing the tab: unread %v, tool done %v", s.unread, s.entries[2].tool.Done)
	}
	for address, want := range map[string]bool{
		"https://a.b": true, "http://a.b": true, "mailto:a@b.c": true, "HTTPS://a.b": true,
		"file:///System/Applications/Calculator.app": false, "x-apple.systempreferences:": false, "a": false, "%": false,
	} {
		if opens(address) != want {
			t.Errorf("%s opens: %v", address, !want)
		}
	}
}

func TestEscapeInTheMenu(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	x.script(s)
	s.Submit("go")
	x.Step()
	x.Click("composer", "model")
	x.Bounds("popover")
	x.Key("escape")
	if _, err := x.Window().FindElement(ElementID{Name: "popover"}); err == nil || !s.running() {
		t.Errorf("Escape leaves the menu open: %v, the reply runs: %v", err == nil, s.running())
	}
	x.Key("escape")
	if s.running() {
		t.Error("a second Escape does not stop the reply")
	}
}

func TestLongLines(t *testing.T) {
	x := openPage(t)
	x.UseInstalledFonts()
	open := func(c Change) *fileDiff {
		s := x.Root().current
		s.review = newReview([]Change{c, {Path: "b.txt", New: "short\n"}})
		x.Root().changes = true
		x.Root().redraw()
		x.RunUntilParked()
		return s.review.files[0]
	}
	for _, other := range []string{strings.Repeat("ệ", 100), strings.Repeat("─", 80), strings.Repeat("👨‍👩‍👧‍👦", 20), strings.Repeat("“…”", 40), strings.Repeat("﷽", 100)} {
		f := open(Change{Path: "a.txt", New: other + "\n" + strings.Repeat("m", 180) + "\n"})
		style := text.Style{Size: codeSize, Family: f.new.theme.MonoFont}
		for i, l := range f.new.lines {
			need := numberWidth + signWidth + x.Window().TextSystem().Shape(l.shown, style).Width
			if f.new.width < need {
				t.Errorf("beside %.12q the column is %v wide, line %d needs %v", other, f.new.width, i, need)
			}
		}
	}
	for s, want := range map[string]int{"abc": 3, "ệ": 1, "e\u0302\u0323": 1, "漢": 2, "\t": 4, "👨‍👩‍👧‍👦": 2, "👋🏽": 2, "🇻🇳": 2, "─": 1, "⚠️": 2, "1️⃣": 2, "👨‍❤️‍👨": 2} {
		if got, _ := columns(s); got != want {
			t.Errorf("%q has %d columns, want %d", s, got, want)
		}
	}
	f := open(Change{Path: "a.txt", New: strings.Repeat(strings.Repeat("m", 95)+"\n", 9) + strings.Repeat("★", 90) + "\n"})
	if need := x.Window().TextSystem().Shape(strings.Repeat("★", 90), text.Style{Size: codeSize, Family: f.new.theme.MonoFont}).Width; f.new.width < numberWidth+signWidth+need {
		t.Errorf("the column is %v wide, the symbols are %v", f.new.width, need)
	}
	for _, wide := range []string{strings.Repeat("አ", 100), strings.Repeat("Ⓡ", 100), strings.Repeat("⟹", 100)} {
		f = open(Change{Path: "a.txt", New: strings.Repeat(strings.Repeat("ệ", 110)+"\n", 9) + strings.Repeat(strings.Repeat("─", 110)+"\n", 9) + wide + "\n"})
		if need := x.Window().TextSystem().Shape(wide, text.Style{Size: codeSize, Family: f.new.theme.MonoFont}).Width; f.new.width < numberWidth+signWidth+need {
			t.Errorf("the column is %v wide, %.3q needs %v", f.new.width, wide, need)
		}
	}
	f = open(Change{Path: "a.txt", New: strings.Repeat("m", 250) + "\n"})
	b := x.Bounds("new/0")
	x.Scroll(scene.Point{X: b.X + 50, Y: b.Y + 50}, scene.Point{X: -400})
	number := func() float32 { return f.new.scroll.Bounds().X }
	if number() != b.X-400 {
		t.Errorf("the code is at %v, its view at %v", number(), b.X)
	}
	x.Click("review", "row/1")
	if other := x.Root().current.review.files[1]; other.new.scroll.Bounds().X != b.X {
		t.Error("another file starts scrolled to the side")
	}

	start := time.Now()
	f = open(Change{Path: "a.txt", New: strings.Repeat("việt ", 400_000) + "\n" + strings.Repeat("a\n", 20_000)})
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a long line takes %v", took)
	}
	if l := f.new.lines[0]; len(l.shown) > maxShown || l.note == "" || len(f.new.text) != len(f.New) {
		t.Errorf("%d bytes are shown, note %q, %d can be copied", len(l.shown), l.note, len(f.new.text))
	}
}

func TestSmallestWindow(t *testing.T) {
	x := openPage(t)
	x.Resize(scene.Size{W: 640, H: 420}, 1)
	x.Click("review")
	x.RunUntilParked()
	if b := x.Bounds("accept"); b.X+b.W > 640 {
		t.Errorf("the button is at %v", b)
	}
}

func TestTitles(t *testing.T) {
	for prompt, want := range map[string]string{
		"a  b\nc":                             "a b c",
		"a" + strings.Repeat(" ", 3000) + "b": "a…",
		strings.Repeat("x", 80):               strings.Repeat("x", 80),
		strings.Repeat("x", 81):               strings.Repeat("x", 80) + "…",
	} {
		if got := titleOf(prompt); got != want {
			t.Errorf("%.20q has the title %q, want %q", prompt, got, want)
		}
	}
	if got := titleOf("x" + strings.Repeat("👨‍👩‍👧‍👦", 90)); strings.ReplaceAll(got, "👨‍👩‍👧‍👦", "") != "x…" {
		t.Errorf("a title that is cut ends with %q", got[max(len(got)-8, 0):])
	}
}

func TestNewChangesWhileReviewing(t *testing.T) {
	x := openPage(t)
	s := x.fresh()
	a := x.script(s)
	s.Submit("go")
	a.events <- Event{Changes: []Change{{Path: "a", New: "a\n"}}}
	x.until("the first changes", func() bool { return s.review != nil })
	first := s.review
	x.Window().DispatchAction(showChanges{})
	x.Step()
	a.events <- Event{Changes: []Change{{Path: "b", New: "b\n"}}}
	x.until("the second changes", func() bool { return len(s.entries) == 3 })
	x.Click("accept")
	if s.review != first || first.files[0].decision != accepted {
		t.Error("new changes replace those that the user looks at")
	}
	x.Window().DispatchAction(showChat{})
	x.Step()
	x.Window().DispatchAction(showChanges{})
	x.Step()
	if s.review == first || s.review.files[0].Path != "b" {
		t.Error("the review does not open with the last changes")
	}
}

func TestLooksOfChangedLines(t *testing.T) {
	x := openPage(t)
	s := x.Root().current
	s.review = newReview([]Change{{Path: "a.go", Old: "func first() int { return 1 }\nvar a = 1\n", New: "func other() int { return 1 }\nentirely different words\n"}})
	x.Root().changes = true
	x.Root().redraw()
	x.RunUntilParked()
	c := s.review.files[0].new
	marked, colors := "", map[Color]bool{}
	at := 0
	for _, r := range c.lines[0].runs {
		if r.Background != (Color{}) {
			marked += c.lines[0].shown[at : at+r.Len]
		}
		colors[r.Color] = true
		at += r.Len
	}
	if marked != "other" || len(colors) < 3 {
		t.Errorf("%q is marked, in %d colors", marked, len(colors))
	}
	for _, r := range c.lines[1].runs {
		if r.Background != (Color{}) {
			t.Error("a line with little in common has a mark")
		}
	}
}

func TestMeasure(t *testing.T) {
	for _, what := range []string{"chat", "diff", "reply"} {
		x := openPage(t)
		if err := x.Root().measure(what); err != nil {
			t.Fatal(err)
		}
		p := x.Root()
		place := func() string {
			if f := p.current.review; what == "diff" && f.files[3].new != nil {
				return fmt.Sprint(f.files[3].new.scroll.Offset(), f.files[3].both.scroll.Offset())
			}
			return fmt.Sprint(p.current.list.Top(), len(p.current.entries), len(p.current.last().text))
		}
		x.Step()
		x.Step()
		before := place()
		x.until("a change in "+what, func() bool { return place() != before })
		switch what {
		case "diff":
			f := p.current.review.files[3]
			f.new.scroll.SetOffset(math.Inf(1))
			x.Step()
			if x.Step(); f.new.scroll.Offset() > 100 {
				t.Errorf("after the end the diff is at %v", f.new.scroll.Offset())
			}
		case "reply":
			for range 200 {
				p.current.add(&entry{kind: textEntry, text: "a"})
			}
			if x.Step(); len(p.current.entries) > 130 || p.current.list.Count() != len(p.current.entries) || !p.current.list.AtEnd() {
				t.Errorf("%d messages stay in %d rows", len(p.current.entries), p.current.list.Count())
			}
		}
		p.stopAll()
	}
	if p := openPage(t).Root(); p.measure("nothing") == nil {
		t.Error("an unknown name is accepted")
	}
}
