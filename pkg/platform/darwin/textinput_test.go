//go:build darwin

package darwin

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// fakeDocument is a line of text whose characters are 10 points wide.
type fakeDocument struct {
	text     []uint16
	selected platform.Range
	marked   *platform.Range
}

func newDocument(s string) *fakeDocument {
	d := &fakeDocument{text: utf16.Encode([]rune(s))}
	d.selected = platform.Range{Start: len(d.text), End: len(d.text)}
	return d
}

func (d *fakeDocument) clamp(r platform.Range) platform.Range {
	r.Start = min(max(r.Start, 0), len(d.text))
	r.End = min(max(r.End, r.Start), len(d.text))
	return r
}

func (d *fakeDocument) splice(r *platform.Range, s string) platform.Range {
	at := d.selected
	if r != nil {
		at = d.clamp(*r)
	} else if d.marked != nil {
		at = *d.marked
	}
	new := utf16.Encode([]rune(s))
	d.text = slices.Replace(d.text, at.Start, at.End, new...)
	d.marked = nil
	return platform.Range{Start: at.Start, End: at.Start + len(new)}
}

func (d *fakeDocument) SelectedRange() platform.Range { return d.selected }
func (d *fakeDocument) MarkedRange() (platform.Range, bool) {
	if d.marked == nil {
		return platform.Range{}, false
	}
	return *d.marked, true
}
func (d *fakeDocument) Text(r platform.Range) (string, platform.Range) {
	r = d.clamp(r)
	return string(utf16.Decode(d.text[r.Start:r.End])), r
}
func (d *fakeDocument) Replace(r *platform.Range, s string) {
	n := d.splice(r, s)
	d.selected = platform.Range{Start: n.End, End: n.End}
}
func (d *fakeDocument) SetMarked(r *platform.Range, s string, sel platform.Range) {
	n := d.splice(r, s)
	if s != "" {
		d.marked = &n
	}
	d.selected = d.clamp(platform.Range{Start: n.Start + sel.Start, End: n.Start + sel.End})
}
func (d *fakeDocument) Unmark() { d.marked = nil }
func (d *fakeDocument) BoundsForRange(r platform.Range) scene.Bounds {
	return scene.Bounds{X: float32(r.Start) * 10, Y: 20, W: float32(r.End-r.Start) * 10, H: 15}
}
func (d *fakeDocument) IndexForPoint(p scene.Point) int { return int(p.X / 10) }
func (d *fakeDocument) String() string                  { return string(utf16.Decode(d.text)) }

func nsRange(start, length uint) objcrt.NSRange {
	return objcrt.NSRange{Location: start, Length: length}
}

var notFound = nsRange(objcrt.NSNotFound, 0)

func insert(w *Window, s string, r objcrt.NSRange) {
	w.view.Send(objcrt.Sel("insertText:replacementRange:"), objcrt.NSString(s), r)
}

// mark lets AppKit make the call: on Intel, purego passes the second range
// partly in a register, where the callee expects all of it on the stack.
func mark(w *Window, s string, sel, r objcrt.NSRange) {
	cmd, set, text := objcrt.Sel("setMarkedText:selectedRange:replacementRange:"), objcrt.Sel("setArgument:atIndex:"), objcrt.NSString(s)
	call := objcrt.Class("NSInvocation").Send(objcrt.Sel("invocationWithMethodSignature:"), w.view.Send(objcrt.Sel("methodSignatureForSelector:"), cmd))
	call.Send(objcrt.Sel("setSelector:"), cmd)
	call.Send(set, unsafe.Pointer(&text), 2)
	call.Send(set, unsafe.Pointer(&sel), 3)
	call.Send(set, unsafe.Pointer(&r), 4)
	call.Send(objcrt.Sel("invokeWithTarget:"), w.view)
}

func ask(w *Window, name string) objcrt.NSRange {
	return objc.Send[objcrt.NSRange](w.view, objcrt.Sel(name))
}

func TestInsertText(t *testing.T) {
	d := newDocument("viet")
	hidden(t, &handler{input: d}, func(w *Window, _ *fakeRenderer) {
		insert(w, "iệ", nsRange(1, 2))
		insert(w, "!", notFound)
		if d.String() != "việ!t" {
			t.Errorf("text = %q", d.String())
		}
		d.selected = platform.Range{Start: 0, End: len(d.text)}
		a := objcrt.Class("NSAttributedString").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithString:"), objcrt.NSString("đường 👍"))
		w.view.Send(objcrt.Sel("insertText:replacementRange:"), a, notFound)
		a.Send(objcrt.Sel("release"))
		if d.String() != "đường 👍" {
			t.Errorf("attributed text = %q", d.String())
		}
		insert(w, "x", nsRange(500, math.MaxUint64-600))
		insert(w, "", nsRange(0, 5))
		if d.String() != " 👍x" {
			t.Errorf("text after out-of-range calls = %q", d.String())
		}
	})
}

func TestMarkedTextClient(t *testing.T) {
	d := newDocument("ab")
	hidden(t, &handler{input: d}, func(w *Window, _ *fakeRenderer) {
		if ask(w, "markedRange") != notFound || ask(w, "selectedRange") != nsRange(2, 0) || objc.Send[bool](w.view, objcrt.Sel("hasMarkedText")) {
			t.Errorf("marked %v, selected %v", ask(w, "markedRange"), ask(w, "selectedRange"))
		}
		mark(w, "ê", nsRange(1, 0), notFound)
		mark(w, "ệ", nsRange(1, 0), notFound)
		if d.String() != "abệ" || ask(w, "markedRange") != nsRange(2, 1) || ask(w, "selectedRange") != nsRange(3, 0) || !objc.Send[bool](w.view, objcrt.Sel("hasMarkedText")) {
			t.Errorf("text %q, marked %v, selected %v", d.String(), ask(w, "markedRange"), ask(w, "selectedRange"))
		}
		w.view.Send(objcrt.Sel("unmarkText"))
		if d.String() != "abệ" || ask(w, "markedRange") != notFound {
			t.Errorf("after unmarkText: %q, %v", d.String(), ask(w, "markedRange"))
		}
		mark(w, "X", nsRange(0, 1), nsRange(0, 2))
		if d.String() != "Xệ" || ask(w, "selectedRange") != nsRange(0, 1) {
			t.Errorf("replacing while marking: %q, %v", d.String(), ask(w, "selectedRange"))
		}
	})
}

func TestSubstring(t *testing.T) {
	d := newDocument("việt đường")
	hidden(t, &handler{input: d}, func(w *Window, _ *fakeRenderer) {
		get := func(r objcrt.NSRange) (string, objcrt.NSRange, bool) {
			var actual objcrt.NSRange
			s := w.view.Send(objcrt.Sel("attributedSubstringForProposedRange:actualRange:"), r, &actual)
			return objcrt.GoString(s), actual, s != 0
		}
		if s, r, _ := get(nsRange(5, 3)); s != "đườ" || r != nsRange(5, 3) {
			t.Errorf("substring = %q, %v", s, r)
		}
		if s, r, _ := get(nsRange(8, 50)); s != "ng" || r != nsRange(8, 2) {
			t.Errorf("substring over the end = %q, %v", s, r)
		}
		for _, r := range []objcrt.NSRange{nsRange(99, 4), notFound, nsRange(3, 0)} {
			if s, _, ok := get(r); ok {
				t.Errorf("substring at %v = %q, want nil", r, s)
			}
		}
		if s := w.view.Send(objcrt.Sel("attributedSubstringForProposedRange:actualRange:"), nsRange(0, 1), uintptr(0)); objcrt.GoString(s) != "v" {
			t.Error("a null actualRange is not accepted")
		}
	})
}

func TestScreenCoordinates(t *testing.T) {
	d := newDocument("abcdef")
	hidden(t, &handler{input: d}, func(w *Window, _ *fakeRenderer) {
		w.window.Send(objcrt.Sel("setFrameOrigin:"), objcrt.CGPoint{X: 100, Y: 60})
		var actual objcrt.NSRange
		r := objc.Send[objcrt.CGRect](w.view, objcrt.Sel("firstRectForCharacterRange:actualRange:"), nsRange(2, 1), &actual)
		// The document's line spans 20 to 35 points from the top of a 200 point high view.
		if want := (objcrt.CGRect{X: 120, Y: 60 + 200 - 35, W: 10, H: 15}); r != want || actual != nsRange(2, 1) {
			t.Errorf("rect = %+v for %v, want %+v", r, actual, want)
		}
		if i := objc.Send[uint](w.view, objcrt.Sel("characterIndexForPoint:"), objcrt.CGPoint{X: 145, Y: 230}); i != 4 {
			t.Errorf("index = %d, want 4", i)
		}
	})
}

func TestWithoutTextField(t *testing.T) {
	h := &handler{}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		insert(w, "x", notFound)
		mark(w, "x", nsRange(0, 0), notFound)
		w.view.Send(objcrt.Sel("unmarkText"))
		if ask(w, "selectedRange") != notFound || ask(w, "markedRange") != notFound {
			t.Error("ranges exist without a text field")
		}
		w.interpretKeys = func(objc.ID) { t.Error("a key reached the input context without a text field") }
		w.view.Send(objcrt.Sel("keyDown:"), keyEvent(0, true, 0))
	})
}

func TestKeyOrder(t *testing.T) {
	d := newDocument("a")
	h := &handler{input: d}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		interpreted := 0
		w.interpretKeys = func(objc.ID) { interpreted++ }
		press := func(wantKeys, wantInterpreted int, when string) {
			t.Helper()
			h.events, interpreted = nil, 0
			w.view.Send(objcrt.Sel("keyDown:"), keyEvent(0, true, 0))
			if len(h.events) != wantKeys || interpreted != wantInterpreted {
				t.Errorf("%s: the handler saw %d keys and the input context %d, want %d and %d", when, len(h.events), interpreted, wantKeys, wantInterpreted)
			}
		}
		press(1, 1, "unhandled key")
		h.handled = true
		press(1, 0, "handled key")
		d.SetMarked(nil, "x", platform.Range{})
		press(0, 1, "marked text")

		h.events = nil
		w.view.Send(objcrt.Sel("doCommandBySelector:"), objcrt.Sel("deleteBackward:"))
		w.view.Send(objcrt.Sel("doCommandBySelector:"), objcrt.Sel("noop:"))
		if want := []platform.Event{platform.EditEvent{Command: platform.DeleteBackward}}; !slices.Equal(h.events, want) {
			t.Errorf("events = %v, want %v", h.events, want)
		}
	})
}

func TestEditCommands(t *testing.T) {
	h := &handler{input: newDocument("a")}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		for selector, want := range map[string]platform.EditCommand{
			"moveLeft:":                       platform.MoveLeft,
			"moveRight:":                      platform.MoveRight,
			"moveUp:":                         platform.MoveUp,
			"moveDownAndModifySelection:":     platform.MoveDown | platform.Selecting,
			"moveWordLeft:":                   platform.MoveWordLeft,
			"moveWordLeftAndModifySelection:": platform.MoveWordLeft | platform.Selecting,
			"moveWordRight:":                  platform.MoveWordRight,
			"moveToLeftEndOfLine:":            platform.MoveToLineLeft,
			"moveToRightEndOfLineAndModifySelection:":      platform.MoveToLineRight | platform.Selecting,
			"moveToBeginningOfParagraph:":                  platform.MoveToParagraphStart,
			"moveParagraphForwardAndModifySelection:":      platform.MoveToParagraphEnd | platform.Selecting,
			"moveToEndOfDocument:":                         platform.MoveToTextEnd,
			"moveToBeginningOfDocumentAndModifySelection:": platform.MoveToTextStart | platform.Selecting,
			"scrollToBeginningOfDocument:":                 platform.MoveToTextStart,
			"deleteWordBackward:":                          platform.DeleteWordBackward,
			"deleteWordForward:":                           platform.DeleteWordForward,
			"deleteToBeginningOfLine:":                     platform.DeleteToLineStart,
			"deleteToEndOfParagraph:":                      platform.DeleteToParagraphEnd,
			"insertNewline:":                               platform.InsertNewline,
			"insertNewlineIgnoringFieldEditor:":            platform.InsertLineBreak,
			"insertLineBreak:":                             platform.InsertLineBreak,
			"cancelOperation:":                             platform.Cancel,
		} {
			h.events = nil
			w.view.Send(objcrt.Sel("doCommandBySelector:"), objcrt.Sel(selector))
			if !slices.Equal(h.events, []platform.Event{platform.EditEvent{Command: want}}) {
				t.Errorf("%s sends %v, want command %d", selector, h.events, want)
			}
		}
	})
}

// The system turns keys into commands with its own bindings.
func TestKeysBecomeCommands(t *testing.T) {
	var got []platform.EditCommand
	recorder, err := objc.RegisterClass("GoGPUITestCommands", objc.GetClass("NSView"), nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("doCommandBySelector:"), Fn: func(_ objc.ID, _ objc.SEL, command objc.SEL) {
			c, ok := editCommands[command]
			if !ok {
				t.Errorf("%s is unknown", selectorName(command))
			}
			got = append(got, c)
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	maintest.Run(t, func() {
		view := objc.ID(recorder).Send(objcrt.Sel("new"))
		defer view.Send(objcrt.Sel("release"))
		const shift, control, option, command = 1 << 17, 1 << 18, 1 << 19, 1 << 20
		const arrows = 1<<21 | 1<<23 // set for arrow keys
		for _, c := range []struct {
			name string
			code uint16
			mods uint64
			want platform.EditCommand
		}{
			{"Option-Left", 123, option | arrows, platform.MoveWordLeft},
			{"Shift-Option-Right", 124, shift | option | arrows, platform.MoveWordRight | platform.Selecting},
			{"Command-Left", 123, command | arrows, platform.MoveToLineLeft},
			{"Shift-Command-Up", 126, shift | command | arrows, platform.MoveToTextStart | platform.Selecting},
			{"Option-Backspace", 51, option, platform.DeleteWordBackward},
			{"Command-Backspace", 51, command, platform.DeleteToLineStart},
			{"Control-A", 0, control, platform.MoveToParagraphStart},
			{"Control-K", 40, control, platform.DeleteToParagraphEnd},
			{"Home", 115, 1 << 23, platform.MoveToTextStart},
		} {
			got = nil
			view.Send(objcrt.Sel("interpretKeyEvents:"), objcrt.Class("NSArray").Send(objcrt.Sel("arrayWithObject:"), keyEvent(c.code, true, c.mods)))
			if !slices.Equal(got, []platform.EditCommand{c.want}) {
				t.Errorf("%s sends %v, want command %d", c.name, got, c.want)
			}
		}
	})
}

// asksWhileReplacing reports a caret that moved from inside Replace.
type asksWhileReplacing struct {
	*fakeDocument
	w *Window
}

func (a *asksWhileReplacing) Replace(r *platform.Range, s string) {
	a.fakeDocument.Replace(r, s)
	a.w.InvalidateCaret()
}

// endsComposition accepts unfinished text at once.
type endsComposition struct {
	*fakeDocument
	w *Window
}

func (e *endsComposition) SetMarked(r *platform.Range, s string, selected platform.Range) {
	e.fakeDocument.SetMarked(r, s, selected)
	e.Unmark()
	e.w.InvalidateCaret()
}

func TestCharacterPaletteExists(t *testing.T) {
	if !objc.Send[bool](objcrt.Class("NSApplication"), objcrt.Sel("instancesRespondToSelector:"), characterPalette) {
		t.Error("NSApplication does not know the selector")
	}
}

func TestEndedComposition(t *testing.T) {
	d := newDocument("")
	h := &handler{input: d}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		discarded := 0
		w.discardMarked = func() { discarded++ }
		mark := func() {
			w.view.Send(objcrt.Sel("setMarkedText:selectedRange:replacementRange:"), objc.ID(objc.GetClass("NSString")).Send(objcrt.Sel("stringWithUTF8String:"), "x"), nsRange(1, 0), notFound)
		}
		expect := func(when string, want int) {
			t.Helper()
			if w.InvalidateCaret(); discarded != want {
				t.Errorf("%s: discarded %d times, want %d", when, discarded, want)
			}
		}
		mark()
		expect("during the composition", 0)
		d.Unmark()
		expect("the handler ended it", 1)
		expect("already discarded", 1)
		mark()
		h.input = newDocument("") // the focus moved
		expect("another text field", 2)
		h.input = d
		mark()
		w.view.Send(objcrt.Sel("unmarkText"))
		expect("the input method ended it", 2)
		h.input = &endsComposition{d, w}
		if mark(); discarded != 3 {
			t.Errorf("the handler ended it at the first letter: discarded %d times", discarded)
		}
		h.input = &asksWhileReplacing{d, w}
		mark()
		if insert(w, "x", notFound); discarded != 3 {
			t.Error("text that the input method finished is discarded")
		}
	})
}

func TestInputContext(t *testing.T) {
	hidden(t, &handler{input: newDocument("")}, func(w *Window, _ *fakeRenderer) {
		if w.view.Send(objcrt.Sel("inputContext")) == 0 {
			t.Error("macOS gives the view no input context")
		}
	})
}

func TestTrace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	t.Setenv("GOGPUI_TRACE_INPUT", path)
	d := newDocument("vie")
	hidden(t, &handler{input: d}, func(w *Window, _ *fakeRenderer) {
		mark(w, "ệ", nsRange(1, 0), nsRange(2, 1))
		insert(w, "ệt", notFound)
		ask(w, "selectedRange")
		w.view.Send(objcrt.Sel("attributedSubstringForProposedRange:actualRange:"), nsRange(0, 3), uintptr(0))
		w.view.Send(objcrt.Sel("doCommandBySelector:"), objcrt.Sel("deleteBackward:"))
	})
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the trace holds typed text but has mode %v", info.Mode())
	}
	want := []traceEntry{
		{Call: "document", Text: "vie", Range: &[2]uint{3, 0}},
		{Call: "setMarkedText", Text: "ệ", Selected: &[2]uint{1, 0}, Range: &[2]uint{2, 1}},
		{Call: "insertText", Text: "ệt"},
		{Call: "selectedRange", Answer: &[2]uint{4, 0}},
		{Call: "attributedSubstring", Range: &[2]uint{0, 3}, Answer: &[2]uint{0, 3}, AnswerText: "việ"},
		{Call: "doCommand", Text: "deleteBackward:"},
	}
	if got := readTrace(t, path); !reflect.DeepEqual(got, want) {
		for _, e := range got {
			b, _ := json.Marshal(e)
			t.Logf("%s", b)
		}
		t.Errorf("%d entries differ from the %d expected", len(got), len(want))
	}
}

func readTrace(t *testing.T, path string) (entries []traceEntry) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var e traceEntry
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	return entries
}

// testdata/input/telex.jsonl records what Apple's Simple Telex keyboard calls while
// "việt đường" is typed into an empty text box.
func TestReplayTelex(t *testing.T) {
	want := readTrace(t, filepath.Join("testdata", "input", "telex.jsonl"))
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	d := newDocument("")
	hidden(t, &handler{input: d}, func(w *Window, _ *fakeRenderer) {
		w.tracePath = path
		at := func(r *[2]uint) objcrt.NSRange {
			if r == nil {
				return notFound
			}
			return nsRange(r[0], r[1])
		}
		for _, e := range want {
			switch e.Call {
			case "document": // written before the first call
			case "insertText":
				insert(w, e.Text, at(e.Range))
			case "selectedRange":
				ask(w, "selectedRange")
			case "hasMarkedText":
				objc.Send[bool](w.view, objcrt.Sel("hasMarkedText"))
			case "attributedSubstring":
				var actual objcrt.NSRange
				w.view.Send(objcrt.Sel("attributedSubstringForProposedRange:actualRange:"), at(e.Range), &actual)
			default:
				t.Errorf("the recording has an unknown call %q", e.Call)
			}
		}
	})
	if d.String() != "việt đường" {
		t.Errorf("text = %q", d.String())
	}
	got := readTrace(t, path)
	if len(got) != len(want) {
		t.Fatalf("%d calls, want %d", len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("call %d: got %+v, want %+v", i+1, got[i], want[i])
		}
	}
}
