package markdown

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// dump writes blocks in a short form.
func dump(d *Document) string {
	var b strings.Builder
	var write func(b2 *block, in string)
	text := func(l leaf) string {
		var s strings.Builder
		rest := l.text
		for _, sp := range l.spans {
			part := rest[:sp.len]
			rest = rest[sp.len:]
			for i, mark := range "biscl<" {
				if sp.style&(1<<i) != 0 {
					part = string(mark) + "(" + part + ")"
				}
			}
			s.WriteString(part)
		}
		return s.String() + rest
	}
	write = func(k *block, in string) {
		switch k.kind {
		case code:
			fmt.Fprintf(&b, "%scode %q %q\n", in, k.code.language, k.code.source)
		case table:
			for _, r := range k.rows {
				b.WriteString(in + "row")
				for _, c := range r {
					fmt.Fprintf(&b, " |%d %s", c.align, text(c.leaf))
				}
				b.WriteString("\n")
			}
		case heading:
			fmt.Fprintf(&b, "%sh%d %s\n", in, k.level, text(k.leaf))
		case paragraph:
			fmt.Fprintf(&b, "%sp %s\n", in, text(k.leaf))
		case item:
			fmt.Fprintf(&b, "%s%s %d\n", in, k.marker, k.task)
		default:
			fmt.Fprintf(&b, "%s%s\n", in, map[kind]string{quote: "quote", list: "list", rule: "rule"}[k.kind])
		}
		for _, c := range k.children {
			write(c, in+"  ")
		}
	}
	for _, t := range d.tops {
		write(t.block, "")
	}
	return b.String()
}

func set(source string) *Document {
	d := New()
	d.Set(source)
	return d
}

func TestBlocks(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"# One\n\nTwo\n===\n\n###### Six", "h1 One\nh1 Two\nh6 Six\n"},
		{"a\nb  \nc", "p a b\nc\n"},
		{"**b** *i* ~~s~~ `c` ***bi***", "p b(b) i(i) s(s) c(c) i(b(bi))\n"},
		{"[l](http://a.b) <http://c.d> https://e.f x@y.z", "p l(l) l(http://c.d) l(https://e.f) l(x@y.z)\n"},
		{"![alt *x*](u.png) ![](v.png)", "p l(alt )l(i(x)) l(v.png)\n"},
		{"3. a\n4. b\n   - c\n     - d", "list\n  3. 0\n    p a\n  4. 0\n    p b\n    list\n      • 0\n        p c\n        list\n          • 0\n            p d\n"},
		{"- [ ] a\n- [x] b", "list\n  • 1\n    p a\n  • 2\n    p b\n"},
		{"> a\n>\n> > b", "quote\n  p a\n  quote\n    p b\n"},
		{"|a|b|c|\n|:-|:-:|-:|\n|1|**2**|", "row |1 a |3 b |2 c\nrow |1 1 |3 b(2) |4 \n"},
		{"***", "rule\n"},
		{"```Go title\nif a {\n\tb()\n}\n```\n\n    plain", "code \"go\" \"if a {\\n\\tb()\\n}\"\ncode \"\" \"plain\"\n"},
		{"```\nopen\n\nfence", "code \"\" \"open\\n\\nfence\"\n"},
		{"<div>\nhi\n</div>\n\na <b>x</b>", "p <(<div>\nhi\n</div>)\np a <(<b>)x<(</b>)\n"},
		{`\* &amp; &#x41; ` + "`&amp; \\*`", "p * & A c(&amp; \\*)\n"},
		{"[a]\n\n[a]: http://x.y", "p l(a)\n"},
		{"tiếng Việt 👋🏽\r\nxin", "p tiếng Việt 👋🏽 xin\n"},
	} {
		if got := dump(set(c.source)); got != c.want {
			t.Errorf("%q:\n%swant\n%s", c.source, got, c.want)
		}
	}
}

func TestCopiedText(t *testing.T) {
	d := set("# T\n\na **b**\n\n1. x\n   - [x] y\n   - z\n\n```go\n\tf()\n```\n\n|a|b|\n|-|-|\n|1|2|\n\n> 👋 [l](u)")
	want := "T\n\na b\n\n1. x\n  [x] y\n  • z\n\n\tf()\n\na\tb\n1\t2\n\n👋 l"
	if d.Text() != want {
		t.Errorf("%q, want %q", d.Text(), want)
	}
	if u := units(d.Text()); len(d.links) != 1 || d.links[0].Start != u-1 || d.links[0].End != u || d.links[0].URL != "u" {
		t.Errorf("links %+v in %d units", d.links, u)
	}
	// Every paragraph finds its text at its place.
	all := []rune(strings.ReplaceAll(d.Text(), "👋", "👋\x00")) // one element for each unit
	at := func(start int, s string) {
		if n := units(s); string(all[start:start+n]) != strings.ReplaceAll(s, "👋", "👋\x00") {
			t.Errorf("%q is at %d", s, start)
		}
	}
	var walk func(b *block, start int)
	walk = func(b *block, start int) {
		switch b.kind {
		case code:
			at(start+b.code.start, b.code.source)
		case table:
			for _, r := range b.rows {
				for _, c := range r {
					at(start+c.leaf.start, c.leaf.text)
				}
			}
		default:
			at(start+b.leaf.start, b.leaf.text)
		}
		for _, c := range b.children {
			walk(c, start)
		}
	}
	for i, b := range d.tops {
		walk(b.block, d.starts[i])
	}
}

func TestSetKeepsFinishedBlocks(t *testing.T) {
	d := set("# a\n\nb\n\n- c\n- e\n")
	first, second, last := d.tops[0].block, d.tops[1].block, d.tops[2].block
	d.Set("# a\n\nb\n\n- c\n- e\n- d")
	if d.tops[0].block != first || d.tops[1].block != second {
		t.Error("finished blocks were parsed again")
	}
	if d.tops[2].block == last || dump(d) != dump(set("# a\n\nb\n\n- c\n- e\n- d")) {
		t.Errorf("the last block did not grow:\n%s", dump(d))
	}
	d.Set("# a\n\nb [x]\n\n[x]: u")
	if want := "h1 a\np b l(x)\n"; dump(d) != want {
		t.Errorf("a reference reaches back:\n%s", dump(d))
	}
}

func TestStream(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"a **bo", "p a b(bo)\n"},
		{"a **", "p a\n"}, {"a **bold*", "p a b(bold)\n"}, {"a **bold**", "p a b(bold)\n"},
		{"a **b *c", "p a b(b )i(b(c))\n"}, {"~~old", "p s(old)\n"}, {"snake_case", "p snake_case\n"},
		{"2 * 3", "p 2 * 3\n"}, {"`co", "p c(co)\n"}, {"``a`b", "p c(a`b)\n"}, {"`a` b", "p c(a) b\n"},
		{"see [the li", "p see the li\n"}, {"see [the link](htt", "p see l(the link)\n"}, {"see [the link]", "p see l(the link)\n"},
		{"![pict", "p pict\n"}, {"a[0]", "p a[0]\n"},
		{"text\n-", "p text\n"}, {"text\n---", "p text\n"}, {"text\n\n1.", "p text\n"}, {"#", ""}, {"# He", "h1 He\n"},
		{"- a\n- **b", "list\n  • 0\n    p a\n  • 0\n    p b(b)\n"}, {"- a\n- [", "list\n  • 0\n    p a\n  • 0\n"},
		{"|a|b|\n|-", "p |a|b|\n"}, {"|a|b|\n|-|-|\n|1", "row |4 a |4 b\nrow |4 1 |4 \n"},
		{"```go\na **b", "code \"go\" \"a **b\"\n"}, {"```go\nx\n``", "code \"go\" \"x\"\n"}, {"``", ""},
		{"a \xf0\x9f\x91", "p a\n"},
	} {
		d := New()
		d.Stream(c.source)
		if got := dump(d); strings.ReplaceAll(got, " \n", "\n") != strings.ReplaceAll(c.want, " \n", "\n") {
			t.Errorf("%q:\n%swant\n%s", c.source, got, c.want)
		}
		d.Set(c.source)
		if got, want := dump(d), dump(set(c.source)); got != want {
			t.Errorf("%q at its end:\n%swant\n%s", c.source, got, want)
		}
	}
}

// sample has every kind of block.
const sample = "# Title\n\nSome **bold**, *italic*, ~~struck~~ and `code` with [a link](https://example.com/a).\n\n" +
	"1. one\n2. two\n   - nested **item**\n   - [x] done\n\n> A quote\n> over lines\n\n" +
	"| Name | Size |\n|:--|--:|\n| `a.go` | 12 |\n| tiếng Việt | 3 |\n\n```go\n// Hello\nfunc main() {\n\n\tprintln(\"👋\")\n}\n\nvar x = 1\n```\n\nThe end.\n\n---\n\n<br>\n"

// The text of a reply grows, and nothing that was shown in full turns back.
func TestStreamSample(t *testing.T) {
	d := New()
	seen := 0
	for i := range len(sample) + 1 {
		d.Stream(sample[:i])
		if strings.Contains(d.Text(), "**") || strings.Contains(d.Text(), "](") || strings.Contains(d.Text(), "```") {
			t.Fatalf("after %q the text is %q", sample[:i], d.Text())
		}
		if n := len(d.tops); n < seen {
			t.Fatalf("after %q there are %d blocks, there were %d", sample[max(0, i-20):i], n, seen)
		} else {
			seen = n
		}
	}
	d.Set(sample)
	if got, want := dump(d), dump(set(sample)); got != want {
		t.Errorf("the grown document is\n%swant\n%s", got, want)
	}
}

func TestDeepNesting(t *testing.T) {
	for _, s := range []string{strings.Repeat("> ", 500) + "x", strings.Repeat("- ", 500) + "x", strings.Repeat("*a ", 5000), strings.Repeat("[", 5000), "x" + strings.Repeat("`", 5000) + "a"} {
		d := set(s)
		if !strings.Contains(d.Text(), s[len(s)-1:]) {
			t.Errorf("%.20q… lost its text", s)
		}
		depth := 0
		for b := d.tops[0].block; b != nil; depth++ {
			if len(b.children) == 0 {
				break
			}
			b = b.children[0]
		}
		if depth > 2*maxDepth+2 {
			t.Errorf("%.20q… is %d deep", s, depth)
		}
		New().Stream(s)
	}
}

func FuzzSet(f *testing.F) {
	for _, s := range []string{
		sample, "", "```", "~~~\n```", "|a|\n|-|", "a\n|a|\n|-|\n|1", "- a\n\n  b\n- c", "[a]: b\n[a]", "[a]\n\n[a]:\n b", "\t\tx\n\ty", "> - ```\n> a",
		"<!--", "<div>\n\n*a*", "&#0;&#xffffffff;", "\x00\xff\xfe", "![[[](", "**a *b **c* d**", "1) a\n2. b", "\\", "a\\\nb", "- - - -", "***\n---\n===",
		"# #\n#", "`` ` ``", "[a](<b c> 'd'", "http://a.b/c_d_e*", "- [ ]", "- [x]\n  a", "a\r\rb\r\n", "　全角 **太字**です", "[^1]: x", "|a|b|\n|-|-|\n|`|`|\\|",
	} {
		f.Add(s, 3)
	}
	f.Fuzz(func(t *testing.T, s string, step int) {
		if len(s) > 4000 {
			return
		}
		whole := dump(set(s))
		step = min(max(step, 1), 64)
		grown, streamed := New(), New()
		for i := 0; i < len(s); i += step {
			grown.Set(s[:i])
			streamed.Stream(s[:i])
		}
		grown.Set(s)
		streamed.Set(s)
		if got := dump(grown); got != whole {
			t.Errorf("%q in steps of %d:\n%swant\n%s", s, step, got, whole)
		}
		if got := dump(streamed); got != whole {
			t.Errorf("%q streamed in steps of %d:\n%swant\n%s", s, step, got, whole)
		}
	})
}

// Text that no person writes does not stop the window.
func TestCrowdedText(t *testing.T) {
	for _, sign := range []string{"[a](", "*a_ ", "*a ", "~~a ", "[", "> ", "- ", "+ ", "1. ", "* > "} {
		source := strings.Repeat(sign, 100_000/len(sign))
		start := time.Now()
		d := New()
		d.Set(source)
		d.Stream(source + "a")
		if took := time.Since(start); took > time.Second {
			t.Errorf("%q takes %v", sign, took)
		}
	}
	for _, source := range []string{
		"   ```\nx\n```\n" + strings.Repeat("*a_ ", 25_000),
		"  ```\nx\n```\n" + strings.Repeat("- ", 50_000),
		"- ~~~\n  x\n  ~~~\n~~~\nx\n~~~\n" + strings.Repeat("> ", 50_000),
		"a\n    ```\n    " + strings.Repeat("*a_ ", 25_000),
		"a\n    ```\n    " + strings.Repeat("[a](", 25_000),
		strings.Repeat("\\```\n", 20_000),
		strings.Repeat("\\``` ", 20_000),
	} {
		start := time.Now()
		d := New()
		d.Set(source)
		d.Stream(source + "a")
		if took := time.Since(start); took > time.Second {
			t.Errorf("%.20q takes %v", source, took)
		}
	}
	quotes := strings.Repeat("> ", 200) + "a"
	for _, source := range []string{quotes, "<!--\n```\n-->\n" + quotes, "```\nx\n```\n" + quotes, "```a`\n" + quotes, "    ```\n" + quotes, "```\n    ```\n```\n" + quotes, "~~~\n```\n~~~\n" + quotes, "  ```\nx\n```\n" + quotes, "  ~~~\nx\n~~~\n" + quotes} {
		if !crowded(source) {
			t.Errorf("%.20q is not crowded", source)
		}
	}
	code := "```\n" + strings.Repeat(">", 200) + " BUILD\n```\n"
	for _, source := range []string{code, "<https://a.b> has it\n\n" + code} {
		if crowded(source) {
			t.Errorf("%.20q is crowded", source)
		}
	}
	many := strings.Repeat("- **a** and [b](https://c.d)\n", maxSigns)
	if d := set(many); len(d.links) != maxSigns {
		t.Errorf("a long list has %d links", len(d.links))
	}
}

func TestSignsInCode(t *testing.T) {
	d := set("- **a** and [b](https://c.d)\n\n```json\n" + strings.Repeat("\"a_b_c\": [1, 2],\n", 2000) + "```\n")
	if len(d.links) != 1 || len(d.tops) != 2 {
		t.Errorf("%d blocks and %d links beside long code", len(d.tops), len(d.links))
	}
	signs := strings.Repeat("    \"a_b_c_d\": [1],\n", 1500)
	for _, source := range []string{"**a**\n\n- ```json\n" + signs, "**a**\n\n" + signs} {
		if d := set(source); !strings.HasPrefix(d.Text(), "a\n") {
			t.Errorf("text beside code reads %.20q", d.Text())
		}
	}
}

func TestLateDefinitions(t *testing.T) {
	for _, source := range []string{"[foo\nbar]\n\nmid\n\n[foo\nbar]: /url\n\nend\n", "see [a]\n\nmid\n\n1. [a]: /url\n\nend\n", "see [a]\n\nmid\n\n- 2) [a]: /url\n\nend\n"} {
		d := New()
		for i := range len(source) + 1 {
			d.Set(source[:i])
		}
		if len(d.links) != 1 {
			t.Errorf("%q has %d links", source, len(d.links))
		}
	}
}

func TestImageInALink(t *testing.T) {
	d := set("[![build](https://img/badge.svg)](https://ci/run) ![b](https://img/b.svg)")
	if len(d.links) != 2 || d.links[0].URL != "https://ci/run" || d.links[1].URL != "https://img/b.svg" {
		t.Errorf("the links are %+v", d.links)
	}
}

// Wide output of programs and long tables leave the text around them as it is.
func TestOrdinaryTextIsNotCrowded(t *testing.T) {
	row := "| `user_account_id` | created_at_time | is_active_flag |\n"
	for name, middle := range map[string]string{
		"psql":           "```\n" + strings.Repeat("-", 120) + "+" + strings.Repeat("-", 120) + "\n```",
		"mysql":          "```\n" + strings.Repeat("+-----------", 30) + "+\n```",
		"without fences": strings.Repeat("+-----------", 30) + "+",
		"a long rule":    strings.Repeat("- ", 300),
		"a divider":      "```\n" + strings.Repeat(">", 200) + " BUILD\n```",
		"plus signs":     "~~~\n" + strings.Repeat("+ ", 200) + "a\n~~~",
		"paths":          strings.Repeat("src/my_module/test_file_name.py\n", 1500),
		"a table":        "| a | b | c |\n|---|---|---|\n" + strings.Repeat(row, 900),
	} {
		source := "**hi**\n\n" + middle + "\n\nSee [docs](https://a.b)\n"
		d := New()
		for i := 0; i < len(source); i += 1 + len(source)/300 {
			if d.Stream(source[:i]); d.plain {
				t.Fatalf("%s: plain after %d bytes", name, i)
			}
		}
		if d.Set(source); !strings.HasPrefix(d.Text(), "hi\n") || len(d.links) != 1 {
			t.Errorf("%s: %d links in %.40q", name, len(d.links), d.Text())
		}
	}
}

func TestTextThatIsCrowdedForAMoment(t *testing.T) {
	source := "- **hi**\n- two\n\nmid\n\n" + strings.Repeat("*a* ", 1500) + "\n***\n\nthe end\n\nmore\n"
	d, was := New(), false
	for i := range len(source) + 1 {
		if i > 6000 || i%500 == 0 {
			d.Set(source[:i])
			was = was || d.plain
		}
	}
	if whole := set(source); !was || d.plain || d.Text() != whole.Text() {
		t.Errorf("crowded for a moment: %v, at the end: %v, the text starts with %.20q", was, d.plain, d.Text())
	}
}

func TestStreamOfACrowdedText(t *testing.T) {
	d := New()
	d.Stream(strings.Repeat("*a ", maxSigns+1) + "\n\nsee **b")
	if !strings.HasSuffix(d.Text(), "see **b") {
		t.Errorf("the text ends with %q", d.Text()[len(d.Text())-12:])
	}
}

func TestSameTextCostsNothing(t *testing.T) {
	d, source := New(), strings.Repeat("a\r\n", 1000)
	d.Set(source)
	if n := testing.AllocsPerRun(10, func() { d.Set(source) }); n > 0 {
		t.Errorf("an unchanged text with carriage returns makes %v allocations", n)
	}
}
