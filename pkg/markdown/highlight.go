package markdown

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/ui"
)

// maxColored is the size of code above which it stays plain.
const maxColored = 200 << 10

// The patterns of some languages take very long for unusual code.
const (
	maxLexing    = 2 * time.Second
	maxLexingNow = 3 * time.Millisecond // for all code of a document, while a frame waits
)

// Code is source code with a role for each part. The colors for the roles follow the
// theme.
type Code struct{ lines []codeLine }

type codeLine struct {
	text   string
	spans  []codeSpan // of the start of the text; the rest is plain
	inside bool       // it starts in a comment or a string of the line before
}

type codeSpan struct {
	len  int // in bytes
	role role
}

type role uint8

const (
	plainRole role = iota
	keywordRole
	typeRole
	functionRole
	stringRole
	numberRole
	commentRole
	addedRole
	removedRole
	roles
)

// Highlight finds the parts of source code. language is a name such as "go", or the
// name of a file. Code in an unknown language, and more than 200 KB, stays plain. It
// takes about a millisecond per kilobyte and at most a few seconds, after which the rest
// stays plain. It is safe to call from any goroutine.
func Highlight(code, language string) Code {
	code = strings.ReplaceAll(code, "\r\n", "\n")
	lines, _ := lex(code, lexerFor(language), maxLexing, nil)
	return Code{lines}
}

// Lines returns the number of lines.
func (c Code) Lines() int { return len(c.lines) }

// Line returns a line without its line break.
func (c Code) Line(i int) string { return c.lines[i].text }

// Runs returns the colors of a line, for gpui.StyledText.
func (c Code) Runs(i int, t ui.Theme) []gpui.TextRun {
	return c.lines[i].runs(nil, colorsFor(t))
}

func (l codeLine) runs(to []gpui.TextRun, colors *[roles]gpui.Color) []gpui.TextRun {
	left := len(l.text)
	for _, s := range l.spans {
		n := min(s.len, left)
		to = append(to, gpui.TextRun{Len: n, Color: colors[s.role]})
		left -= n
	}
	if left > 0 {
		to = append(to, gpui.TextRun{Len: left})
	}
	return to
}

var lightColors, darkColors = [roles]gpui.Color{
	keywordRole: gpui.RGB(0x9b2393), typeRole: gpui.RGB(0x3900a0), functionRole: gpui.RGB(0x2a646d),
	stringRole: gpui.RGB(0xb3140f), numberRole: gpui.RGB(0x1c00cf), commentRole: gpui.RGB(0x5d6c79),
}, [roles]gpui.Color{
	keywordRole: gpui.RGB(0xfc5fa3), typeRole: gpui.RGB(0xd0a8ff), functionRole: gpui.RGB(0x78c2b3),
	stringRole: gpui.RGB(0xff8170), numberRole: gpui.RGB(0xd9c97c), commentRole: gpui.RGB(0x8a97a5),
}

func isDark(t ui.Theme) bool { return t.Text[0]+t.Text[1]+t.Text[2] > 1.5 }

func colorsFor(t ui.Theme) *[roles]gpui.Color {
	c := lightColors
	if isDark(t) {
		c = darkColors
	}
	c[addedRole], c[removedRole] = t.Added, t.Removed
	return &c
}

// knownLexers holds the results of searches by name, with nil for unknown languages. A
// search looks at all languages.
var knownLexers = struct {
	sync.Mutex
	byName map[string]chroma.Lexer
}{byName: map[string]chroma.Lexer{}}

// lexerFor returns nil for unknown languages.
func lexerFor(language string) chroma.Lexer {
	k := &knownLexers
	k.Lock()
	defer k.Unlock()
	l, ok := k.byName[language]
	if !ok {
		if len(k.byName) == 1000 {
			clear(k.byName)
		}
		if language != "" {
			l = lexers.Get(language)
		}
		k.byName[language] = l
	}
	return l
}

// lex divides code into lines and parts. It returns plain lines if the lexer fails, and
// reports false if the time ran out before the last part. Setting unused ends it early;
// it can be nil.
func lex(code string, l chroma.Lexer, limit time.Duration, unused *atomic.Bool) (out []codeLine, done bool) {
	out = make([]codeLine, 0, strings.Count(code, "\n")+1)
	for line := range strings.SplitSeq(code, "\n") {
		out = append(out, codeLine{text: line})
	}
	if l == nil || len(code) > maxColored {
		return out, true
	}
	ok, done := color(out, code, l, time.Now().Add(limit), unused)
	if !ok {
		for i := range out {
			out[i].spans, out[i].inside = nil, false
		}
	}
	return out, done
}

func color(lines []codeLine, code string, l chroma.Lexer, end time.Time, unused *atomic.Bool) (ok, done bool) {
	defer func() {
		if recover() != nil { // a rule of the language does not expect this code
			ok, done = false, true
		}
	}()
	code = lexable(code)
	tokens, err := l.Tokenise(nil, code+"\n") // which ends a comment in some languages
	if err != nil {
		return false, true
	}
	line, rest, before := 0, code, plainRole
	for t := tokens(); t != chroma.EOF; t = tokens() {
		if time.Now().After(end) || unused != nil && unused.Load() {
			return true, false
		}
		if len(t.Value) > len(rest) && strings.Trim(t.Value[len(rest):], "\n") == "" { // the end that was added
			t.Value = t.Value[:len(rest)]
		}
		if !strings.HasPrefix(rest, t.Value) {
			return rest == "", true
		}
		rest = rest[len(t.Value):]
		role := roleOf(t.Type)
		if role == before && lines[line].spans == nil && (role == commentRole || role == stringRole) {
			lines[line].inside = true
		}
		before = role
		for value := t.Value; ; {
			n := strings.IndexByte(value, '\n')
			part := value
			if n >= 0 {
				part = value[:n]
			}
			if part != "" {
				spans := &lines[line].spans
				if k := len(*spans); k > 0 && (*spans)[k-1].role == role {
					(*spans)[k-1].len += len(part)
				} else {
					*spans = append(*spans, codeSpan{len(part), role})
				}
			}
			if n < 0 {
				break
			}
			value = value[n+1:]
			line++
			lines[line].inside = value != "" && (role == commentRole || role == stringRole)
		}
	}
	return true, true
}

// lexable returns code of the same length without the bytes that a lexer replaces.
func lexable(code string) string {
	if utf8.ValidString(code) && !strings.Contains(code, "\r") {
		return code
	}
	b := []byte(strings.ReplaceAll(code, "\r", " "))
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && n == 1 {
			b[i] = '?'
		}
		i += n
	}
	return string(b)
}

func roleOf(t chroma.TokenType) role {
	switch {
	case t == chroma.GenericInserted:
		return addedRole
	case t == chroma.GenericDeleted:
		return removedRole
	case t == chroma.KeywordType, t == chroma.NameClass, t == chroma.NameNamespace, t == chroma.NameException, t == chroma.NameTag:
		return typeRole
	case t.InCategory(chroma.Keyword), t == chroma.OperatorWord:
		return keywordRole
	case t.InSubCategory(chroma.NameFunction), t == chroma.NameBuiltin, t == chroma.NameDecorator, t == chroma.NameAttribute, t == chroma.NameProperty:
		return functionRole
	case t.InSubCategory(chroma.LiteralString):
		return stringRole
	case t.InSubCategory(chroma.LiteralNumber), t == chroma.NameConstant:
		return numberRole
	case t.InCategory(chroma.Comment):
		return commentRole
	}
	return plainRole
}

// codeText is a code block of a document.
type codeText struct {
	source, language string
	start            int  // of the source in its outermost block, in UTF-16 units
	open             bool // more of it arrives
	colors           *coloring

	chunks []chunk
	drawn  int           // the version of colors in chunks
	look   int           // the look of the document in chunks
	copies func() string // the source
}

// chunk is a number of lines that are drawn as one text, so that a change in long
// code reaches a small part of it.
type chunk struct {
	start int
	text  string
	runs  []gpui.TextRun
}

const chunkLines = 32

// coloring is what is known about the parts of a code block. It moves on when the
// block grows.
type coloring struct {
	lexer   chroma.Lexer
	source  string // that has colors
	reading string // that gets them on another goroutine
	slow    bool   // a frame can not wait for this code
	stuck   bool   // the time ran out, and the rest stays plain
	lines   []codeLine
	safe    int // a line that does not depend on the ones before
	whole   bool
	busy    bool
	version int
	unused  atomic.Bool // no block has these colors
}

func newCodeText(source, language string, start int) *codeText {
	c := &codeText{source: source, language: strings.ToLower(language), start: start, colors: &coloring{}}
	c.copies = func() string { return c.source }
	return c
}

// continues takes the colors of an earlier state of the block, and reports whether it did.
func (c *codeText) continues(before *codeText) bool {
	if c.language == before.language && strings.HasPrefix(c.source, before.colors.source) && strings.HasPrefix(c.source, before.colors.reading) {
		c.colors = before.colors
		return true
	}
	return false
}

// inBackground is the size from which code is colored on another goroutine.
const inBackground = 4 << 10

// lexing limits how many goroutines find colors at the same time.
var lexing = make(chan struct{}, 2)

// color finds the parts that have no colors yet. Code that still grows is colored
// from the last safe line on, and once more as a whole at its end. left is the time that
// the frame still has for this.
func (c *codeText) color(left *time.Duration, w *gpui.Window, cx *gpui.App) {
	k := c.colors
	if k.busy || k.stuck || k.source == c.source && (k.whole || c.open) || len(c.source) > maxColored {
		return
	}
	if k.lexer == nil {
		if k.lexer = lexerFor(c.language); k.lexer == nil {
			k.source, k.whole = c.source, true
			return
		}
	}
	keep, source, whole := 0, c.source, !c.open
	from := 0
	if c.open {
		keep = k.safe
		for _, l := range k.lines[:keep] {
			from += len(l.text) + 1
		}
	}
	done := func(lines []codeLine) {
		k.lines = append(k.lines[:keep:keep], lines...)
		k.source, k.whole = source, whole || keep == 0
		k.version++
		for i := len(k.lines) - 1; i > keep; i-- {
			if l := k.lines[i]; k.lines[i-1].text == "" && l.text != "" && !l.inside && !strings.ContainsRune(" \t}])", rune(l.text[0])) {
				k.safe = i
				break
			}
		}
	}
	if !k.slow && len(source)-from < inBackground && *left > 0 {
		start, all := time.Now(), *left == maxLexingNow
		lines, ok := lex(source[from:], k.lexer, *left, nil)
		*left -= time.Since(start)
		if ok {
			done(lines)
			return
		}
		k.slow = all
	}
	k.busy, k.reading = true, source
	go func() {
		lexing <- struct{}{}
		lines, ok := lex(source[from:], k.lexer, maxLexing, &k.unused)
		<-lexing
		if k.unused.Load() {
			return
		}
		cx.Dispatch(func(*gpui.App) {
			k.busy, k.reading, k.stuck = false, "", !ok
			done(lines)
			w.Refresh()
		})
	}()
}

// layOut divides the code into chunks with colors.
func (c *codeText) layOut(colors *[roles]gpui.Color, look int) {
	if c.chunks != nil && c.drawn == c.colors.version && c.look == look {
		return
	}
	c.drawn, c.look, c.chunks = c.colors.version, look, c.chunks[:0]
	known := c.colors.lines
	if !strings.HasPrefix(c.source, c.colors.source) {
		known = nil
	}
	at, from, line := c.start, 0, 0
	for from <= len(c.source) {
		next := chunk{start: at}
		to, rest := from, c.source[from:]
		for i := 0; i < chunkLines; i++ {
			text, after, more := strings.Cut(rest, "\n")
			if i > 0 {
				next.runs = append(next.runs, gpui.TextRun{Len: 1})
			}
			l := codeLine{text: text}
			if line < len(known) {
				l.spans = known[line].spans
			}
			next.runs = l.runs(next.runs, colors)
			to += len(text) + 1
			line++
			if rest = after; !more {
				to = len(c.source) + 1
				break
			}
		}
		next.text = c.source[from : to-1]
		c.chunks = append(c.chunks, next)
		at += units(next.text) + 1
		from = to
	}
}
