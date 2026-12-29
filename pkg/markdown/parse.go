// Package markdown shows Markdown and colored code with the elements of pkg/ui.
package markdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	goldparser "github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/ui"
)

var parser = goldmark.New(goldmark.WithExtensions(
	extension.Strikethrough, extension.Table, extension.TaskList, extension.Linkify)).Parser()

// plainParser finds paragraphs, headings, and code, with no styles, links, or code in their text.
var plainParser = goldmark.New(goldmark.WithParser(goldparser.NewParser(
	goldparser.WithBlockParsers(
		util.Prioritized(goldparser.NewATXHeadingParser(), 100),
		util.Prioritized(goldparser.NewFencedCodeBlockParser(), 200),
		util.Prioritized(goldparser.NewParagraphParser(), 300))))).Parser()

// The parser's time grows with the square of these numbers.
const (
	maxSigns = 3000 // for styles and links in a paragraph
	maxOuter = 100  // quotes and lists around a line
	maxGrid  = 50_000
)

// maxCells is how many cells a table can have. Each frame builds all of them, so larger
// tables show as they are written.
const maxCells = 3000

// These parsers find only blocks, with the signs in their text.
var (
	blockParser = goldparser.NewParser(goldparser.WithBlockParsers(goldparser.DefaultBlockParsers()...))
	tableParser = goldparser.NewParser(goldparser.WithBlockParsers(goldparser.DefaultBlockParsers()...),
		goldparser.WithParagraphTransformers(util.Prioritized(extension.NewTableParagraphTransformer(), 200)))
)

// crowded reports whether a source has more signs than a person writes.
func crowded(source string) bool {
	all, bars, count := 0, 0, 0
	var code fence
	for line := range strings.Lines(source) {
		if !code.contains(line) && markers(line) > maxOuter {
			return true
		}
		all += signs(line)
		bars += strings.Count(line, "|")
		count++
	}
	if all <= maxSigns && bars*count <= maxGrid {
		return false
	}
	src, many := []byte(source), false
	if anyText(blockParser, src, func(signs, bars, lines int) bool {
		many = many || signs > maxSigns
		return bars*lines > maxGrid
	}) {
		return true
	}
	// Each cell of a table is parsed by itself.
	return many && anyText(tableParser, src, func(signs, _, _ int) bool { return signs > maxSigns })
}

// autolink is an address in angle brackets, which begins no HTML.
var autolink = regexp.MustCompile(`^<[A-Za-z][A-Za-z0-9+.-]+:`)

// fence follows the code of a source that is certainly in no other block.
type fence struct {
	mark   string // which opened it
	unsure bool   // a line may begin HTML, in which a fence means nothing, or be a fence in another block; it stays so for the rest
}

// contains reports whether the next line of the source is code.
func (f *fence) contains(line string) bool {
	line = strings.TrimRight(line, " \t\n")
	if f.mark != "" {
		s := strings.TrimLeft(line, " ")
		if len(line)-len(s) < 4 && strings.HasPrefix(s, f.mark) && strings.Trim(s, f.mark[:1]) == "" {
			f.mark = ""
		}
		return true
	}
	text := strings.TrimLeft(line, " \t")
	f.unsure = f.unsure || strings.HasPrefix(text, "<") && !autolink.MatchString(text) ||
		len(text) < len(line) && (strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~"))
	for _, sign := range []string{"`", "~"} {
		info := strings.TrimLeft(line, sign)
		if n := len(line) - len(info); n >= 3 && !f.unsure && (sign == "~" || !strings.Contains(info, "`")) {
			f.mark = line[:n]
		}
	}
	return f.mark != ""
}

// anyText reports whether f is true for a text: its signs, the most bars in a line, and
// its lines.
func anyText(p goldparser.Parser, src []byte, f func(signs, bars, lines int) bool) (found bool) {
	_ = ast.Walk(p.Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if n.Type() == ast.TypeInline {
			return ast.WalkSkipChildren, nil
		}
		switch n.Kind() {
		case ast.KindParagraph, ast.KindTextBlock, ast.KindHeading, east.KindTableCell:
			if !entering {
				break
			}
			all, bars := 0, 0
			for i := range n.Lines().Len() {
				line := n.Lines().At(i)
				s := string(line.Value(src))
				all, bars = all+signs(s), max(bars, strings.Count(s, "|"))
			}
			if found = f(all, bars, n.Lines().Len()); found {
				return ast.WalkStop, nil
			}
		}
		return ast.WalkContinue, nil
	})
	return found
}

// signs counts what can begin a style, a link, or code. The search for the end of code
// takes the longest.
func signs(s string) int {
	n := strings.Count(s, "*") + strings.Count(s, "[") + strings.Count(s, "~")
	for i := range len(s) {
		if s[i] == '_' && (i == 0 || i == len(s)-1 || !isWord(s[i-1]) || !isWord(s[i+1])) { // in a word it is a letter
			n++
		}
	}
	for rest := s; ; n += 3 {
		i := strings.IndexByte(rest, '`')
		if i < 0 {
			return n
		}
		rest = strings.TrimLeft(rest[i:], "`")
	}
}

func isWord(c byte) bool { return c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z' }

// markers counts the quotes and lists that begin on a line.
func markers(line string) (n int) {
	s := strings.TrimSpace(line)
	if s == "" || strings.Trim(s, s[:1]+" \t") == "" && s[0] != '>' { // a rule
		return 0
	}
	for s != "" {
		if s[0] != '>' && (!strings.Contains("-+*", s[:1]) || len(s) > 1 && s[1] != ' ' && s[1] != '\t') {
			return n
		}
		s = strings.TrimLeft(s[1:], " \t")
		n++
	}
	return n
}

type kind uint8

const (
	paragraph kind = iota
	heading
	code
	quote
	list
	item
	table
	rule
)

// block is a part of a document. Its offsets count from the start of the outermost
// block around it.
type block struct {
	kind     kind
	level    int // of a heading
	leaf     leaf
	children []*block
	marker   string // of an item
	task     task
	rows     [][]cell // of a table, with the header first
	code     *codeText
}

type task uint8

const (
	noTask task = iota
	openTask
	doneTask
)

type cell struct {
	leaf  leaf
	align east.Alignment
}

// leaf is a paragraph of text with one style after the other.
type leaf struct {
	start int // in UTF-16 units
	text  string
	spans []span

	look int // of runs
	runs []gpui.TextRun
}

type span struct {
	len   int // in bytes
	style style
}

type style uint8

const (
	bold style = 1 << iota
	italic
	struck
	mono
	link
	markup // HTML, which shows as it is written
)

// top is an outermost block.
type top struct {
	*block
	at    int    // where its first line starts in the source
	text  string // what the user copies
	units int    // the length of text in UTF-16 units
	links []ui.Link
}

// maxDepth limits how deep blocks are nested. Deeper ones follow each other.
const maxDepth = 12

// parse returns the blocks of a source. base is added to their places.
func parse(source string, base int, p goldparser.Parser) []top {
	src := []byte(source)
	var tops []top
	for n := p.Parse(text.NewReader(src)).FirstChild(); n != nil; n = n.NextSibling() {
		c := converter{src: src}
		b := c.block(n, 0, "")
		if b == nil {
			continue
		}
		t := top{block: b, at: -1, text: c.out.String(), units: c.units, links: c.links}
		if p := n.Pos(); p >= 0 && p <= len(source) {
			t.at = base + strings.LastIndexByte(source[:p], '\n') + 1
		}
		tops = append(tops, t)
	}
	return tops
}

type converter struct {
	src   []byte
	out   strings.Builder
	units int
	links []ui.Link
}

func (c *converter) write(s string) {
	c.out.WriteString(s)
	c.units += units(s)
}

// units returns the length of a text in UTF-16 units.
func units(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n
}

// blocks converts the children of a node. sep separates them for the user who
// copies, indent starts their lines.
func (c *converter) blocks(parent ast.Node, depth int, sep, indent string) []*block {
	var out []*block
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		if n.Kind() == ast.KindLinkReferenceDefinition {
			continue
		}
		if len(out) > 0 {
			c.write(sep + indent)
		}
		if b := c.block(n, depth, indent); b != nil {
			out = append(out, b)
		}
	}
	return out
}

func (c *converter) block(n ast.Node, depth int, indent string) *block {
	if depth > maxDepth {
		return &block{kind: paragraph, leaf: c.leaf(func(w *inline) { w.flat(n) })}
	}
	switch n := n.(type) {
	case *ast.LinkReferenceDefinition:
		return nil
	case *ast.Heading:
		return &block{kind: heading, level: n.Level, leaf: c.leaf(func(w *inline) { w.nodes(n, 0) })}
	case *ast.ThematicBreak:
		c.write("---")
		return &block{kind: rule}
	case *ast.FencedCodeBlock:
		return c.code(n, string(n.Language(c.src)))
	case *ast.CodeBlock:
		return c.code(n, "")
	case *ast.HTMLBlock:
		return &block{kind: paragraph, leaf: c.leaf(func(w *inline) {
			s := lines(n, c.src)
			if n.HasClosure() {
				s += string(n.ClosureLine.Value(c.src))
			}
			w.add(strings.TrimRight(s, "\n"), markup)
		})}
	case *ast.Blockquote:
		return &block{kind: quote, children: c.blocks(n, depth+1, "\n\n", indent)}
	case *ast.List:
		return c.list(n, depth, indent)
	case *east.Table:
		if n.ChildCount()*len(n.Alignments) > maxCells {
			return &block{kind: paragraph, leaf: c.leaf(func(w *inline) { w.add(tableSource(n, c.src), markup) })}
		}
		return c.table(n)
	}
	return &block{kind: paragraph, leaf: c.leaf(func(w *inline) { w.nodes(n, 0) })}
}

func (c *converter) code(n ast.Node, language string) *block {
	s := strings.TrimSuffix(lines(n, c.src), "\n")
	start := c.units
	c.write(s)
	return &block{kind: code, code: newCodeText(s, language, start)}
}

func tableSource(n *east.Table, src []byte) string {
	var b strings.Builder
	for r := n.FirstChild(); r != nil; r = r.NextSibling() {
		if r != n.FirstChild() {
			b.WriteByte('\n')
		}
		for d := r.FirstChild(); d != nil; d = d.NextSibling() {
			b.WriteString("| " + strings.TrimSpace(lines(d, src)) + " ")
		}
		b.WriteByte('|')
	}
	return b.String()
}

func lines(n ast.Node, src []byte) string {
	var b strings.Builder
	for i := range n.Lines().Len() {
		line := n.Lines().At(i)
		b.Write(line.Value(src))
	}
	return b.String()
}

func (c *converter) list(n *ast.List, depth int, indent string) *block {
	out := &block{kind: list}
	number := n.Start
	for i := n.FirstChild(); i != nil; i = i.NextSibling() {
		if len(out.children) > 0 {
			c.write("\n" + indent)
		}
		b := &block{kind: item, marker: "•"}
		if n.IsOrdered() {
			b.marker = strconv.Itoa(number) + string(n.Marker)
			number++
		}
		mark := b.marker
		if box := taskOf(i); box != nil {
			b.task, mark = openTask, "[ ]"
			if box.IsChecked {
				b.task, mark = doneTask, "[x]"
			}
		}
		c.write(mark + " ")
		b.children = c.blocks(i, depth+1, "\n", indent+"  ")
		out.children = append(out.children, b)
	}
	return out
}

func taskOf(item ast.Node) *east.TaskCheckBox {
	if first := item.FirstChild(); first != nil {
		box, _ := first.FirstChild().(*east.TaskCheckBox)
		return box
	}
	return nil
}

func (c *converter) table(n *east.Table) *block {
	out := &block{kind: table}
	for r := n.FirstChild(); r != nil; r = r.NextSibling() {
		if len(out.rows) > 0 {
			c.write("\n")
		}
		var row []cell
		for d := r.FirstChild(); d != nil; d = d.NextSibling() {
			if len(row) > 0 {
				c.write("\t")
			}
			cell := cell{leaf: c.leaf(func(w *inline) { w.nodes(d, 0) })}
			if t, ok := d.(*east.TableCell); ok {
				cell.align = t.Alignment
			}
			row = append(row, cell)
		}
		out.rows = append(out.rows, row)
	}
	return out
}

// leaf collects the text that f writes.
func (c *converter) leaf(f func(w *inline)) leaf {
	w := inline{c: c, start: c.units}
	f(&w)
	s := w.text.String()
	if trimmed := strings.TrimRight(s, "\n"); len(trimmed) < len(s) {
		w.cut(len(trimmed))
		s = trimmed
	}
	c.write(s)
	return leaf{start: w.start, text: s, spans: w.spans}
}

// inline collects a paragraph.
type inline struct {
	c     *converter
	start int
	text  strings.Builder
	units int
	spans []span
}

func (w *inline) add(s string, st style) {
	if s == "" {
		return
	}
	w.text.WriteString(s)
	w.units += units(s)
	if n := len(w.spans); n > 0 && w.spans[n-1].style == st {
		w.spans[n-1].len += len(s)
		return
	}
	w.spans = append(w.spans, span{len(s), st})
}

// cut shortens the spans to n bytes.
func (w *inline) cut(n int) {
	for i := range w.spans {
		if n <= w.spans[i].len {
			w.spans[i].len = n
			w.spans = w.spans[:i+1]
			return
		}
		n -= w.spans[i].len
	}
}

func (w *inline) nodes(parent ast.Node, st style) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		w.node(n, st)
	}
}

func (w *inline) node(n ast.Node, st style) {
	src := w.c.src
	switch n := n.(type) {
	case *ast.Text:
		w.add(plain(n.Segment.Value(src), n.IsRaw() || st&mono != 0), st)
		switch {
		case n.HardLineBreak():
			w.add("\n", st)
		case n.SoftLineBreak():
			w.add(" ", st)
		}
	case *ast.String:
		w.add(plain(n.Value, n.IsRaw() || n.IsCode()), st)
	case *ast.CodeSpan:
		w.nodes(n, st|mono)
	case *ast.Emphasis:
		if n.Level == 1 {
			w.nodes(n, st|italic)
		} else {
			w.nodes(n, st|bold)
		}
	case *east.Strikethrough:
		w.nodes(n, st|struck)
	case *ast.Link:
		w.linked(string(n.Destination), func() { w.nodes(n, st|link) })
	case *ast.Image:
		show := func() {
			if n.HasChildren() {
				w.nodes(n, st|link)
			} else {
				w.add(string(n.Destination), st|link)
			}
		}
		if st&link != 0 { // the link around it counts
			show()
		} else {
			w.linked(string(n.Destination), show)
		}
	case *ast.AutoLink:
		url := string(n.URL(src))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(url), "mailto:") {
			url = "mailto:" + url
		}
		w.linked(url, func() { w.add(string(n.Label(src)), st|link) })
	case *ast.RawHTML:
		for i := range n.Segments.Len() {
			segment := n.Segments.At(i)
			w.add(string(segment.Value(src)), st|markup)
		}
	case *east.TaskCheckBox:
	default:
		w.nodes(n, st)
	}
}

// linked records what f writes as a link.
func (w *inline) linked(url string, f func()) {
	from := w.start + w.units
	f()
	if to := w.start + w.units; url != "" && from < to {
		w.c.links = append(w.c.links, ui.Link{Start: from, End: to, URL: url})
	}
}

// flat writes the text of blocks that are nested too deep.
func (w *inline) flat(n ast.Node) {
	stack := []ast.Node{n}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type() == ast.TypeInline || n.FirstChild() != nil && n.FirstChild().Type() == ast.TypeInline || n.FirstChild() == nil {
			if w.text.Len() > 0 {
				w.add("\n", 0)
			}
			if n.Type() == ast.TypeBlock && n.FirstChild() == nil {
				w.add(strings.TrimRight(lines(n, w.c.src), "\n"), 0)
			} else {
				w.nodes(n, 0)
			}
			continue
		}
		for child := n.LastChild(); child != nil; child = child.PreviousSibling() {
			stack = append(stack, child)
		}
	}
}

// plain resolves escapes and entities, such as \* and &amp;.
func plain(b []byte, raw bool) string {
	if !raw {
		b = util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(b)))
	}
	return strings.ToValidUTF8(string(b), string(utf8.RuneError))
}
