package ui

import (
	"bufio"
	"encoding/json"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/cntunglam/gogpui/pkg/gpui"
)

// back undoes everything and returns the texts on the way.
func back(d *document) (texts []string) {
	for d.undo() {
		texts = append(texts, d.String())
	}
	return texts
}

func forth(d *document) (texts []string) {
	for d.redo() {
		texts = append(texts, d.String())
	}
	return texts
}

func expect(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

// timed returns an empty document and a way to let time pass.
func timed() (*document, func(time.Duration)) {
	d := documentWith("", 0)
	now := time.Unix(0, 0)
	d.clock = func() time.Time { return now }
	return d, func(t time.Duration) { now = now.Add(t) }
}

func TestUndoTelex(t *testing.T) {
	f, err := os.Open("../platform/darwin/testdata/input/telex.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	quick, _ := timed()
	slow, wait := timed()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var call struct {
			Call, Text string
			Range      *[2]int
		}
		if err := json.Unmarshal(lines.Bytes(), &call); err != nil {
			t.Fatal(err)
		}
		if call.Call != "insertText" {
			continue
		}
		for _, d := range []*document{quick, slow} {
			if call.Range == nil {
				d.insert(call.Text)
			} else {
				d.replace(gpui.Range{Start: call.Range[0], End: call.Range[0] + call.Range[1]}, call.Text)
			}
		}
		wait(3 * time.Second)
	}
	for _, d := range []*document{quick, slow} {
		if d.String() != "việt đường" {
			t.Fatalf("the text is %q", d.String())
		}
	}
	expect(t, "undo", back(quick), "việt ", "")
	expect(t, "redo", forth(quick), "việt ", "việt đường")
	expect(t, "undo after typing slowly", back(slow), "việt ", "việt", "")
}

func TestUndoComposition(t *testing.T) {
	d, _ := timed()
	for _, w := range []string{"việt", "đường"} {
		for i := range []rune(w) {
			s := string([]rune(w)[:i+1])
			d.mark(nil, s, gpui.Range{Start: i + 1, End: i + 1})
		}
		d.insert(w)
		d.insert(" ")
	}
	expect(t, "undo", back(d), "việt ", "")
	expect(t, "redo", forth(d), "việt ", "việt đường ")

	d, _ = timed()
	d.insert("caf")
	d.mark(nil, "´", gpui.Range{Start: 1, End: 1})
	d.insert("é")
	d.insert("s")
	expect(t, "undo of a letter with a dead key", back(d), "")

	d, _ = timed()
	d.mark(nil, "にほん", gpui.Range{Start: 3, End: 3})
	d.mark(nil, "日本", gpui.Range{Start: 2, End: 2})
	d.unmark()
	d.mark(nil, "ご", gpui.Range{Start: 1, End: 1})
	d.insert("語")
	expect(t, "undo without spaces", back(d), "日本", "")

	d, _ = timed()
	d.insert("a")
	d.mark(nil, "xy", gpui.Range{})
	d.mark(nil, "", gpui.Range{})
	if d.composing || d.String() != "a" {
		t.Errorf("a cancelled composition leaves %q", d.String())
	}
	expect(t, "undo after a cancelled composition", back(d), "")

	d, _ = timed()
	d.insert("one ")
	d.mark(nil, "tw", gpui.Range{Start: 2, End: 2})
	expect(t, "undo while composing", back(d), "one ", "")
}

func TestUndoSteps(t *testing.T) {
	left := movement{character, false}
	for _, c := range []struct {
		name string
		edit func(d *document, wait func(time.Duration))
		want []string
	}{
		{"words", func(d *document, _ func(time.Duration)) { typeAll(d, "one two,  three") }, []string{"one two,  ", "one ", ""}},
		{"a pause", func(d *document, wait func(time.Duration)) {
			typeAll(d, "on")
			wait(999 * time.Millisecond)
			typeAll(d, "e")
			wait(time.Second)
			typeAll(d, "s")
		}, []string{"one", ""}},
		{"a tone after a pause in the word", func(d *document, wait func(time.Duration)) {
			typeAll(d, "a vi")
			wait(time.Minute)
			typeAll(d, "et")
			d.replace(gpui.Range{Start: 3, End: 6}, "iệt")
		}, []string{"a ", ""}},
		{"a click", func(d *document, _ func(time.Duration)) { typeAll(d, "on"); d.moveTo(2); typeAll(d, "e") }, []string{"on", ""}},
		{"a tone in a word after a click", func(d *document, _ func(time.Duration)) {
			typeAll(d, "viet")
			d.moveTo(4)
			d.replace(gpui.Range{Start: 1, End: 4}, "iệt")
			typeAll(d, "s")
		}, []string{"viet", ""}},
		{"a paste", func(d *document, _ func(time.Duration)) { typeAll(d, "a"); d.paste("b"); typeAll(d, "c") }, []string{"ab", "a", ""}},
		{"a cut", func(d *document, _ func(time.Duration)) {
			typeAll(d, "ab")
			d.move(left, true)
			d.cut()
			typeAll(d, "c")
		}, []string{"a", "ab", ""}},
		{"a corrected letter", func(d *document, _ func(time.Duration)) { typeAll(d, "on"); d.remove(left); typeAll(d, "ne") }, []string{""}},
		{"a word taken back", func(d *document, _ func(time.Duration)) {
			typeAll(d, "a b")
			d.remove(left)
		}, []string{""}},
		{"deleting", func(d *document, wait func(time.Duration)) {
			d.set("abcdef")
			d.remove(left)
			d.remove(left)
			wait(time.Second)
			d.remove(left)
			typeAll(d, "x")
		}, []string{"abc", "abcd", "abcdef"}},
		{"deleting forward", func(d *document, _ func(time.Duration)) {
			d.set("abcdef")
			d.moveTo(0)
			d.remove(movement{character, true})
			d.remove(movement{character, true})
		}, []string{"abcdef"}},
		{"typing over a selection", func(d *document, _ func(time.Duration)) {
			d.set("one two")
			d.selectWord(5)
			typeAll(d, "six")
		}, []string{"one two"}},
	} {
		d, wait := timed()
		c.edit(d, wait)
		end := d.String()
		expect(t, c.name, back(d), c.want...)
		if texts := forth(d); len(texts) != len(c.want) || d.String() != end {
			t.Errorf("%s: redo ends at %q after %q", c.name, d.String(), texts)
		}
	}
}

func typeAll(d *document, s string) {
	for _, r := range s {
		d.insert(string(r))
	}
}

func TestUndoRestoresTheSelection(t *testing.T) {
	d := documentWith("one two three", 0)
	d.selectWord(5)
	d.insert("x")
	d.undo()
	if d.selected() != (gpui.Range{Start: 4, End: 7}) {
		t.Errorf("undo selects %v", d.selected())
	}
	d.redo()
	if d.selected() != (gpui.Range{Start: 5, End: 5}) {
		t.Errorf("redo selects %v", d.selected())
	}
	d.undo()
	d.insert("y")
	if d.redo() {
		t.Error("an edit keeps the steps to redo")
	}
	d.set("new")
	if d.undo() || d.redo() {
		t.Error("set keeps the steps")
	}
}

func TestUndoLimits(t *testing.T) {
	d := documentWith("", 0)
	for range maxSteps + 50 {
		d.paste("x")
	}
	if n := len(back(d)); n != maxSteps || len(d.text) != 50 {
		t.Errorf("%d steps back to %d letters", n, len(d.text))
	}
	d = documentWith("", 0)
	for range 10 {
		d.paste(strings.Repeat("x", 1<<20))
	}
	used := 0
	for _, s := range d.history.done {
		used += s.size()
	}
	if used != d.history.memory || used > maxMemory || len(d.history.done) != 3 {
		t.Errorf("%d steps use %d bytes, counted as %d", len(d.history.done), used, d.history.memory)
	}
}

func TestUndoRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	rounds := 2000
	if testing.Short() {
		rounds = 100
	}
	pieces := []string{"a", " ", "việt", "e\u0301", family, "日本", "\n", "", "x y"}
	for round := range rounds {
		start := pieces[r.IntN(len(pieces))]
		d, wait := timed()
		d.set(start)
		if r.IntN(4) == 0 {
			d.maxLength = 1 + r.IntN(20)
			d.set(start + "!")
			start = d.String()
		}
		seen := map[string]bool{start: true}
		for range 200 {
			which := byte(r.IntN(16))
			if which == 13 || which == 14 {
				which = 0
			}
			if d.composing { // an edit may first accept the unfinished text
				kept := d.fit(d.marked, d.text[d.marked.Start:d.marked.End], d.limit())
				seen[string(utf16.Decode(slices.Concat(d.text[:d.marked.Start], kept, d.text[d.marked.End:])))] = true
			}
			edit(d, which, r.IntN(1<<12), pieces[r.IntN(len(pieces))])
			check(t, d)
			seen[d.String()] = true
			if r.IntN(10) == 0 {
				wait(time.Second)
			}
		}
		d.unmark()
		end := d.String()
		seen[end] = true
		down := back(d)
		if len(down) > 0 && down[len(down)-1] != start {
			t.Fatalf("round %d: undo ends at %q, want %q", round, down[len(down)-1], start)
		}
		up := forth(d)
		if d.String() != end || len(up) != len(down) {
			t.Fatalf("round %d: redo ends at %q, want %q", round, d.String(), end)
		}
		for _, s := range append(down, up...) {
			if !seen[s] {
				t.Fatalf("round %d: undo shows %q, which never existed", round, s)
			}
		}
		used := 0
		for _, s := range append(d.history.done, d.history.undone...) {
			used += s.size()
		}
		if used != d.history.memory {
			t.Fatalf("round %d: %d bytes are counted as %d", round, used, d.history.memory)
		}
	}
}

func TestUndoKeepsAStepBeforeAClick(t *testing.T) {
	d := documentWith("", 0)
	typeAll(d, "vie")
	d.moveTo(3)
	typeAll(d, "t")
	d.replace(gpui.Range{Start: 1, End: 4}, "iệt")
	var got []string
	for d.undo() {
		got = append(got, d.String())
	}
	if len(got) < 2 || got[len(got)-2] != "vie" || got[len(got)-1] != "" {
		t.Errorf("undo leaves %q", got)
	}
}
