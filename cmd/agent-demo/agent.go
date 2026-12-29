package main

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Event is something that an agent reports while it works on a reply.
type Event struct {
	Text    string   // more text of the message
	Tool    *Tool    // a tool that starts, or a running one with its result
	Changes []Change // files that the agent wants to change
}

// Tool is one use of a tool.
type Tool struct {
	ID           int // tells the tools of a reply apart
	Name, Target string
	Output       string
	Done         bool
	Stopped      bool // it ended without a result
}

// Change is a file before and after the work of the agent. Old is empty for a new file,
// and New for a deleted one.
type Change struct{ Path, Old, New string }

// pace is the time between two pieces of a reply.
var pace = 16 * time.Millisecond

// runAgent plays a reply to a prompt. It uses no network, files, or programs. It returns
// when the reply is complete, ctx has ended, or emit reports false.
func runAgent(ctx context.Context, prompt string, emit func(Event) bool) {
	wait := func(steps int) bool {
		t := time.NewTimer(time.Duration(steps) * pace)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		}
	}
	say := func(s string) bool {
		for i := 0; s != ""; i++ {
			n := min(5+i*7%9, len(s))
			for n < len(s) && !utf8.RuneStart(s[n]) {
				n++
			}
			if !wait(1) || !emit(Event{Text: s[:n]}) {
				return false
			}
			s = s[n:]
		}
		return true
	}
	use := func(t Tool) bool {
		running := t
		running.Output = ""
		if !emit(Event{Tool: &running}) || !wait(30) {
			return false
		}
		t.Done = true
		return emit(Event{Tool: &t})
	}
	subject := strings.Join(strings.Fields(prompt), " ")
	if utf8.RuneCountInString(subject) > 60 {
		subject = string([]rune(subject)[:60]) + "…"
	}
	_ = wait(20) &&
		say(fmt.Sprintf("I'll look at **%s** first, and then change as little as possible.\n", escape(subject))) &&
		use(Tool{Name: "Search", Target: "func compose", Output: searchOutput}) &&
		use(Tool{Name: "Read", Target: "telex/compose.go", Output: composeOld}) &&
		say(explanation) &&
		use(Tool{Name: "Run", Target: "go test ./telex", Output: "ok  \texample.com/telex\t0.012s\n"}) &&
		emit(Event{Changes: exampleChanges()}) &&
		say(closing)
}

// escape keeps the signs of a text from having a meaning in Markdown.
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < utf8.RuneSelf && strings.ContainsRune("\\`*_{}[]()<>#+-.!|~", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

const searchOutput = "telex/compose.go:12:func compose(base rune, key byte) (rune, bool) {\ntelex/compose_test.go:9:func TestCompose(t *testing.T) {\n"

const explanation = `## What goes wrong

The tone is looked up **before** the vowel is complete. After ` + "`vie`" + `, the second *e* makes ` + "`ê`" + `, and a tone that is already there gets lost:

| Keys | Now | Expected |
|:--|:-:|:-:|
| ` + "`vieetj`" + ` | việt | việt |
| ` + "`vietje`" + ` | viêt | **việt** |

The fix keeps the tone while the vowel changes:

` + "```go" + `
// compose returns the letter that a key makes of the one before it.
func compose(base rune, key byte) (rune, bool) {
	plain, tone := split(base)
	if next, ok := vowels[pair{plain, key}]; ok {
		return join(next, tone), true // the tone stays
	}
	return base, false
}
` + "```" + `

- [x] Keep the tone
- [x] Add a test for ` + "`vietje`" + `
- [ ] Try it with a slow keyboard

> Unicode has two forms of each letter. The table uses the composed one, see [Unicode TR 15](https://unicode.org/reports/tr15/).

`

const closing = `The tests pass. I changed the lookup, added a test, and removed a file that nothing uses. **Review the changes** before you accept them.
`

const composeOld = `package telex

type pair struct {
	base rune
	key  byte
}

var vowels = map[pair]rune{
	{'a', 'a'}: 'â', {'e', 'e'}: 'ê', {'o', 'o'}: 'ô',
	{'a', 'w'}: 'ă', {'o', 'w'}: 'ơ', {'u', 'w'}: 'ư',
}

func compose(base rune, key byte) (rune, bool) {
	next, ok := vowels[pair{base, key}]
	if !ok {
		return base, false
	}
	return next, true
}
`

const composeNew = `package telex

type pair struct {
	base rune
	key  byte
}

var vowels = map[pair]rune{
	{'a', 'a'}: 'â', {'e', 'e'}: 'ê', {'o', 'o'}: 'ô',
	{'a', 'w'}: 'ă', {'o', 'w'}: 'ơ', {'u', 'w'}: 'ư',
}

// compose returns the letter that a key makes of the one before it.
func compose(base rune, key byte) (rune, bool) {
	plain, tone := split(base)
	if next, ok := vowels[pair{plain, key}]; ok {
		return join(next, tone), true // the tone stays
	}
	return base, false
}
`

const composeTest = `package telex

import "testing"

func TestCompose(t *testing.T) {
	for keys, want := range map[string]string{
		"vieetj": "việt",
		"vietje": "việt",
		"dduwowngf": "đường",
	} {
		if got := typeKeys(keys); got != want {
			t.Errorf("%s makes %q, want %q", keys, got, want)
		}
	}
}
`

const unusedFile = `package telex

// lookup is the old table.
var lookup = []string{"aa", "ee", "oo"}
`

// syllables makes a file with a number of lines, some of them different in the new form.
func syllables(lines int, changed bool) string {
	starts := []string{"b", "ch", "đ", "gi", "h", "kh", "ng", "nh", "ph", "th", "tr", "v"}
	ends := []string{"ăn", "iệt", "ường", "ấy", "oàn", "uyết", "ơi"}
	var b strings.Builder
	b.WriteString("package telex\n\nvar syllables = []string{\n")
	for i := 3; i < lines-1; i++ {
		word := starts[i%len(starts)] + ends[i%len(ends)]
		switch {
		case !changed || i%41 != 0:
			fmt.Fprintf(&b, "\t%q, // %d\n", word, i)
		case i%3 == 0:
			fmt.Fprintf(&b, "\t%q, // %d\n", strings.ToUpper(word[:1])+word[1:], i)
		case i%3 == 1:
			fmt.Fprintf(&b, "\t%q, // %d\n\t%q, // and its plural\n", word, i, "các "+word)
		}
	}
	b.WriteString("}\n")
	return b.String()
}

func exampleChanges() []Change {
	return []Change{
		{Path: "telex/compose.go", Old: composeOld, New: composeNew},
		{Path: "telex/compose_test.go", New: composeTest},
		{Path: "telex/lookup.go", Old: unusedFile},
		{Path: "telex/syllables.go", Old: syllables(5000, false), New: syllables(5000, true)},
	}
}
