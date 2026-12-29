package ui

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/text"
)

// appkitFile holds what an NSTextView does; go test -record writes it.
const appkitFile = "testdata/appkit.jsonl"

type appkitRun struct {
	Text  string       `json:"text"`
	Caret int          `json:"caret"`
	Steps []appkitStep `json:"steps"`
}

type appkitStep struct {
	Command    string `json:"command"`
	Start, End int
	Text       string `json:"text"`
}

// appkitCommands maps AppKit's selectors to the model.
var appkitCommands = map[string]func(*document){
	"selectAll:": (*document).selectAll,
}

func init() {
	for name, m := range map[string]movement{
		"Left": {character, false}, "Right": {character, true}, "WordLeft": {word, false}, "WordRight": {word, true},
		"ToBeginningOfLine": {lineEdge, false}, "ToEndOfLine": {lineEdge, true},
		"ToBeginningOfDocument": {textEdge, false}, "ToEndOfDocument": {textEdge, true},
	} {
		appkitCommands["move"+name+":"] = func(d *document) { d.move(m, false) }
		appkitCommands["move"+name+"AndModifySelection:"] = func(d *document) { d.move(m, true) }
	}
	for name, m := range map[string]movement{
		"Backward": {character, false}, "Forward": {character, true}, "WordBackward": {word, false}, "WordForward": {word, true},
		"ToBeginningOfLine": {lineEdge, false}, "ToEndOfLine": {lineEdge, true},
	} {
		appkitCommands["delete"+name+":"] = func(d *document) { d.remove(m) }
	}
}

func documentWith(s string, caret int) *document {
	now := time.Unix(0, 0)
	d := &document{clock: func() time.Time { return now }}
	d.set(s)
	d.moveTo(caret)
	return d
}

func TestEditsLikeAppKit(t *testing.T) {
	f, err := os.Open(appkitFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	steps := 0
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var run appkitRun
		if err := json.Unmarshal(lines.Bytes(), &run); err != nil {
			t.Fatal(err)
		}
		d := documentWith(run.Text, run.Caret)
		for i, s := range run.Steps {
			before, was := d.String(), d.selection
			if start := d.selected().Start; s.Command == "moveToEndOfLine:" && start < d.selected().End && start == d.target(start, movement{lineEdge, true}) {
				break // the text view then stays in the line where the selection starts
			}
			appkitCommands[s.Command](d)
			if got := d.selected(); got != (gpui.Range{Start: s.Start, End: s.End}) || d.String() != s.Text {
				t.Errorf("step %d, %s at %v in %q:\n got %v in %q\nwant {%d %d} in %q", i, s.Command, was, before, got, d.String(), s.Start, s.End, s.Text)
				break
			}
			steps++
		}
	}
	if steps < 1000 && !t.Failed() {
		t.Errorf("only %d steps", steps)
	}
}

const family = "👨‍👩‍👧‍👦"

func TestMovement(t *testing.T) {
	const s = "xin chào, việt‑nam " + family + "!"
	stops := func(m movement, from int) (out []int) {
		d := documentWith(s, from)
		for last := -1; d.head != last; {
			last = d.head
			d.move(m, false)
			if d.head != last {
				out = append(out, d.head)
			}
		}
		return out
	}
	end := len(utf16.Encode([]rune(s)))
	for _, c := range []struct {
		m    movement
		from int
		want []int
	}{
		{movement{character, true}, 17, []int{18, 19, 30, 31}},
		{movement{character, false}, 31, []int{30, 19, 18, 17, 16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0}},
		{movement{word, true}, 0, []int{3, 8, 14, 18, 31}},
		{movement{word, false}, 31, []int{15, 10, 4, 0}},
		{movement{lineEdge, true}, 5, []int{31}},
		{movement{paragraphEdge, false}, 5, []int{0}},
		{movement{textEdge, true}, 5, []int{31}},
	} {
		if got := stops(c.m, c.from); !equal(got, c.want) || end != 31 {
			t.Errorf("%+v from %d: %v, want %v", c.m, c.from, got, c.want)
		}
	}
	for m, want := range map[movement]string{
		{character, false}: "xin chào, việt‑nam !",
		{word, false}:      "xin chào, việt‑nam !",
		{lineEdge, false}:  "!",
		{character, true}:  "xin chào, việt‑nam " + family,
	} {
		d := documentWith(s, 30)
		d.remove(m)
		if d.String() != want {
			t.Errorf("remove %+v leaves %q, want %q", m, d.String(), want)
		}
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPasteCleansText(t *testing.T) {
	for _, c := range []struct{ in, one, many string }{
		{"a\r\nb\tc", "a b\tc", "a\nb\tc"},
		{"a\n\nb\u2028c\rd\n", "a  b c d", "a\n\nb\nc\nd\n"},
		{"password\r\n", "password", "password\n"},
		{"a\x00\x1b[1mb", "a[1mb", "a[1mb"},
		{"broken \xff", "broken \ufffd", "broken \ufffd"},
	} {
		one, many := documentWith("", 0), documentWith("", 0)
		one.singleLine = true
		one.paste(c.in)
		many.paste(c.in)
		if one.String() != c.one || many.String() != c.many {
			t.Errorf("%q: %q and %q", c.in, one.String(), many.String())
		}
	}
}

func TestMaxLength(t *testing.T) {
	d := documentWith("", 0)
	d.maxLength = 5
	d.paste("ab" + family + "e\u0301" + family + "xyz")
	if want := "ab" + family + "e\u0301" + family; d.String() != want {
		t.Errorf("paste leaves %q", d.String())
	}
	d.insert("x")
	if d.revision != 1 || d.history.top().kind != single {
		t.Error("a letter that does not fit is an edit")
	}
	d.selectAll()
	d.insert("viet")
	d.mark(nil, "nihongo", gpui.Range{Start: 7, End: 7})
	if d.String() != "vietnihongo" {
		t.Errorf("a composition is cut to %q before it is finished", d.String())
	}
	d.unmark()
	if d.String() != "vietn" || d.head != 5 {
		t.Errorf("%q, caret at %d", d.String(), d.head)
	}
	d.replace(gpui.Range{Start: 2, End: 4}, "ệt")
	if d.String() != "việtn" {
		t.Errorf("an input method changes the word to %q", d.String())
	}
	d.mark(nil, "日本", gpui.Range{})
	d.insert("日本")
	if d.String() != "việtn" || d.composing {
		t.Errorf("a finished composition leaves %q", d.String())
	}
	d.set("1234567")
	if d.String() != "12345" {
		t.Errorf("set leaves %q", d.String())
	}
}

func TestSecret(t *testing.T) {
	d := documentWith("my secret words", 5)
	d.secret = true
	d.selectAll()
	if d.copy() != "" || d.cut() != "" || d.String() != "my secret words" {
		t.Error("a password can be copied or cut")
	}
	d.moveTo(5)
	d.move(movement{word, true}, false)
	right := d.head
	d.moveTo(5)
	d.move(movement{word, false}, false)
	if right != 15 || d.head != 0 {
		t.Errorf("moving by word shows the words: %d, %d", d.head, right)
	}
	if d.selectWord(5); d.selected() != (gpui.Range{End: 15}) {
		t.Errorf("a double click selects %v", d.selected())
	}
}

func TestReadOnly(t *testing.T) {
	d := documentWith("one two", 0)
	d.insert("zero ")
	d.undo()
	d.readOnly = true
	d.selectWord(5)
	d.insert("x")
	d.replace(gpui.Range{End: 1}, "x")
	d.mark(nil, "x", gpui.Range{})
	d.remove(movement{character, false})
	d.paste("x")
	if d.String() != "one two" || d.cut() != "" || d.undo() || d.redo() || d.copy() != "two" {
		t.Errorf("read-only text changes to %q", d.String())
	}
}

func TestClicksAndDragging(t *testing.T) {
	const s = "one two\nthree four\n\nfive"
	at := func(want string) int { return strings.Index(s, want) }
	d := documentWith(s, 0)
	check := func(what, want string, forward bool) {
		t.Helper()
		if got := d.slice(d.selected()); got != want || (d.head > d.anchor) != forward {
			t.Errorf("%s selects %q from %d to %d, want %q", what, got, d.anchor, d.head, want)
		}
	}
	d.moveTo(5)
	d.dragTo(9)
	check("dragging right", "wo\nt", true)
	d.dragTo(1)
	check("dragging back over the start", "ne t", false)
	d.selectWord(at("three") + 2)
	check("a double click", "three", true)
	d.dragTo(at("four") + 1)
	check("dragging on by words", "three four", true)
	d.dragTo(at("two") + 1)
	check("dragging back by words", "two\nthree", false)
	d.selectParagraph(at("two"))
	check("a triple click", "one two\n", true)
	d.dragTo(at("four"))
	check("dragging on by paragraphs", "one two\nthree four\n", true)
	d.selectParagraph(at("five"))
	check("a triple click in the last line", "five", true)
	d.selectWord(len(s))
	check("a double click behind the end", "five", true)
	d.moveTo(1)
	d.resume(6)
	d.dragTo(6)
	check("a click with Shift", "ne tw", true)

	empty := documentWith("", 0)
	empty.selectWord(0)
	empty.dragTo(5)
	empty.selectParagraph(3)
	if empty.selected() != (gpui.Range{}) {
		t.Errorf("an empty text has the selection %v", empty.selected())
	}
}

func TestSet(t *testing.T) {
	d := documentWith("one", 3)
	d.insert(" two")
	d.mark(nil, " ba", gpui.Range{Start: 3, End: 3})
	revision := d.revision
	d.set("one two ba")
	if !d.composing || d.revision != revision || len(d.history.done) == 0 {
		t.Error("setting the same text is a change")
	}
	d.set("ONE TWO BA!")
	if d.composing || d.head != 11 || d.undo() {
		t.Errorf("composing %v, caret at %d", d.composing, d.head)
	}
	d.selectWord(5)
	d.set("a" + family)
	if got := d.selected(); got != (gpui.Range{Start: 12, End: 12}) {
		t.Errorf("the selection is %v", got)
	}
	d.dragTo(0)
	d.set("")
	d.dragTo(3)
	if d.selected() != (gpui.Range{}) {
		t.Errorf("the selection is %v in an empty text", d.selected())
	}
}

func TestLongText(t *testing.T) {
	line := strings.Repeat("Người dùng gõ 😀 văn bản dài. ", 1<<15)
	d := documentWith(line, 1000)
	if len(line) < 1<<20 {
		t.Fatal("the text is too short")
	}
	for _, c := range []struct {
		name string
		f    func()
	}{
		{"typing", func() { d.insert("x") }},
		{"deleting a word", func() { d.remove(movement{word, false}) }},
		{"moving", func() { d.move(movement{word, true}, true) }},
		{"moving to the end", func() { d.move(movement{lineEdge, true}, false) }},
	} {
		if r := testing.Benchmark(func(b *testing.B) {
			for range b.N {
				c.f()
			}
		}); r.NsPerOp() > int64(5*time.Millisecond) {
			t.Errorf("%s takes %v", c.name, time.Duration(r.NsPerOp()))
		}
	}
}

func TestLongRunsWithoutWords(t *testing.T) {
	for _, s := range []string{"-", "😀", "🇻🇳", "\u0301", "ก", "a\u200d"} {
		d := documentWith(strings.Repeat(s, 5000), 0)
		d.maxLength = 6000
		start := time.Now()
		d.move(movement{word, true}, false)
		d.paste(strings.Repeat(s, 5000))
		if took := time.Since(start); took > time.Second && !testing.Short() { // make test uses -short with the race detector
			t.Errorf("%+q takes %v", s, took)
		}
	}
}

func FuzzDocument(f *testing.F) {
	f.Add("viet nam", []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, "e\u0301"+family, uint8(3))
	f.Fuzz(func(t *testing.T, start string, edits []byte, s string, limit uint8) {
		if len(edits) > 200 {
			return
		}
		d := documentWith(start, len(start)/2)
		d.maxLength, d.singleLine, d.secret = int(limit%32), limit&32 != 0, limit&64 != 0
		for i, e := range edits {
			edit(d, e, i*7+int(e), s)
			check(t, d)
		}
		for d.undo() {
			check(t, d)
		}
	})
}

// edit makes one of the possible changes to d.
func edit(d *document, which byte, n int, s string) {
	m := movement{unit(n % 5), n&8 != 0}
	r := gpui.Range{Start: n % 13, End: n%13 + n%5}
	switch which % 16 {
	case 0, 1, 2:
		d.insert(string([]rune("việt nam日😀")[n%10]))
	case 3:
		d.insert(s)
	case 4:
		d.replace(r, s)
	case 5:
		d.mark(nil, s, r)
	case 6:
		d.mark(&r, s, gpui.Range{Start: -1, End: n})
	case 7:
		d.unmark()
	case 8:
		d.move(m, n&16 != 0)
	case 9:
		d.remove(m)
	case 10:
		if at := n%40 - 3; n&16 != 0 {
			d.resume(at)
			d.dragTo(at)
		} else {
			d.moveTo(at)
		}
	case 11:
		d.paste(s)
	case 12:
		d.cut()
	case 13:
		d.undo()
	case 14:
		d.redo()
	case 15:
		d.selectAround(n%30, m.unit)
		d.dragTo(n % 17)
	}
}

func check(t *testing.T, d *document) {
	t.Helper()
	for _, at := range []int{d.anchor, d.head} {
		if at < 0 || at > len(d.text) {
			t.Fatalf("the caret is at %d in %q", at, d.String())
		}
		if start, _ := text.Grapheme(d.text, at); start != at && !d.composing {
			t.Fatalf("the caret at %d splits a character of %q", at, d.String())
		}
	}
	if d.composing && (d.marked.Start < 0 || d.marked.End > len(d.text) || d.marked.Start >= d.marked.End) {
		t.Fatalf("the unfinished text is at %v in %q", d.marked, d.String())
	}
}

func TestRangesFromInputMethods(t *testing.T) {
	d := documentWith("viet", 4)
	d.replace(gpui.Range{Start: 50, End: 99}, "!")
	if d.String() != "viet!" || d.head != 5 {
		t.Errorf("a range behind the end leaves %q", d.String())
	}
	for _, c := range []struct{ r, want gpui.Range }{
		{gpui.Range{Start: 5, End: 99}, gpui.Range{Start: 5, End: 6}},
		{gpui.Range{Start: 50, End: 99}, gpui.Range{Start: 6, End: 6}},
		{gpui.Range{Start: -4, End: -1}, gpui.Range{}},
		{gpui.Range{Start: 2, End: 4}, gpui.Range{Start: 1, End: 4}}, // starts inside of the emoji
		{gpui.Range{Start: 2, End: 2}, gpui.Range{Start: 1, End: 1}},
	} {
		if got := documentWith("ạ👍bcd", 0).clamp(c.r); got != c.want {
			t.Errorf("%v becomes %v, want %v", c.r, got, c.want)
		}
	}
}

func TestDraggingAfterAnEdit(t *testing.T) {
	d := documentWith("abc", 0)
	d.moveTo(1)
	d.replace(gpui.Range{End: 3}, "👍x")
	if d.dragTo(3); d.selected() != (gpui.Range{Start: 2, End: 3}) {
		t.Errorf("selected %v", d.selected())
	}
}
