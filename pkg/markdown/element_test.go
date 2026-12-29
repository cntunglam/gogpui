package markdown

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type page struct {
	doc    *Document
	opened []string
	width  float32
}

func (p *page) Render(w *gpui.Window, cx *gpui.Context[page]) gpui.Element {
	return ui.Page(cx.App).Child(gpui.Div().ID("page").W(gpui.Px(p.width)).P(gpui.Px(20)).Child(p.doc.Element("doc", w, cx.App)))
}

func show(t testing.TB, source string) *gpuitest.Test[page] {
	x := gpuitest.New(t, scene.Size{W: 700, H: 900}, func(*gpui.Window, *gpui.Context[page]) page { return page{doc: set(source), width: 600} })
	x.Root().doc.OnLink(func(url string, _ *gpui.Window, _ *gpui.App) { x.Root().opened = append(x.Root().opened, url) })
	x.Send(platform.FocusEvent{Focused: true})
	return x
}

func again(x *gpuitest.Test[page]) {
	x.Window().Refresh()
	x.Step()
}

func colorsIn(s *scene.Scene) map[[4]float32]int {
	out := map[[4]float32]int{}
	for _, m := range s.MonochromeSprites {
		out[m.Color]++
	}
	return out
}

func TestElement(t *testing.T) {
	x := show(t, sample)
	doc := x.Bounds("doc")
	if doc.W != 560 || doc.H < 300 {
		t.Errorf("the document takes %v", doc)
	}
	block := x.Bounds("code/0")
	if block.W != doc.W || block.H < 100 {
		t.Errorf("the code takes %v", block)
	}
	x.Click("code/0", "copy")
	if s := x.Platform().ReadClipboard(); s != "// Hello\nfunc main() {\n\n\tprintln(\"👋\")\n}\n\nvar x = 1" {
		t.Errorf("the button copies %q", s)
	}
	p := scene.Point{X: doc.X + 20, Y: doc.Y + 15}
	x.Down(p)
	x.Up(p)
	x.Key("cmd-a")
	x.Key("cmd-c")
	if s := x.Platform().ReadClipboard(); s != x.Root().doc.Text() {
		t.Errorf("everything is %q", s)
	}
}

func TestLinkOpens(t *testing.T) {
	x := show(t, "[link](https://a.b/c)")
	b := x.Bounds("doc")
	p := scene.Point{X: b.X + 5, Y: b.Y + 8}
	x.Down(p)
	x.Up(p)
	if o := x.Root().opened; len(o) != 1 || o[0] != "https://a.b/c" {
		t.Errorf("a click opens %v", o)
	}
	if n := len(x.Platform().OpenedURLs()); n != 0 {
		t.Errorf("%d addresses were opened by themselves", n)
	}
}

// A long line of code scrolls sideways, and wide tables stay in the document.
func TestWideContent(t *testing.T) {
	x := show(t, "```\n"+strings.Repeat("wide ", 100)+"\n```\n\n|"+strings.Repeat("a column of words|", 6)+"\n|"+strings.Repeat("-|", 6)+"\n|1|")
	b := x.Bounds("code/0")
	if doc := x.Bounds("doc"); doc.W != 560 || b.W != 560 {
		t.Errorf("the document is %v wide, the code %v", doc.W, b.W)
	}
	first := func() float32 { return x.Scene().MonochromeSprites[len("text")+5].Bounds[0] }
	before := first()
	x.Scroll(scene.Point{X: b.X + 50, Y: b.Y + b.H - 15}, scene.Point{X: -100})
	if after := first(); after == before {
		t.Error("the code does not scroll")
	}
}

func TestThemeColorsCodeWithoutParsing(t *testing.T) {
	x := show(t, "```go\nfunc f() {}\n```")
	k := x.Root().doc.tops[0].code.colors
	version := k.version
	light := [4]float32(lightColors[keywordRole])
	if colorsIn(x.Scene())[light] != len("func") {
		t.Errorf("light colors %v", colorsIn(x.Scene()))
	}
	x.Platform().SetAppearance(platform.PlatformAppearance{Dark: true})
	x.Step()
	if colorsIn(x.Scene())[[4]float32(darkColors[keywordRole])] != len("func") {
		t.Errorf("dark colors %v", colorsIn(x.Scene()))
	}
	if x.Root().doc.tops[0].code.colors != k || k.version != version {
		t.Error("the code was read again")
	}
}

// Long code gets its colors a little later, and the same ones as in one step.
func TestCodeColorsWhileGrowing(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		b.WriteString("// comment\nfunc f(s string) int {\n\treturn len(s + \"text\")\n}\n\n")
		if i == 30 {
			b.WriteString("/*\n\nnot(code)\n*/\n")
		}
	}
	source := "```go\n" + b.String() + "```\n"
	x := show(t, "")
	d := x.Root().doc
	for i := 0; i <= len(source); i += 37 {
		d.Stream(source[:i])
		again(x)
	}
	d.Set(source)
	c := d.tops[0].code
	for end := time.Now().Add(10 * time.Second); (c.colors.busy || !c.colors.whole) && time.Now().Before(end); {
		again(x)
		time.Sleep(time.Millisecond)
	}
	want := Highlight(c.source, "go")
	if len(c.colors.lines) != want.Lines() {
		t.Fatalf("%d lines have colors, want %d", len(c.colors.lines), want.Lines())
	}
	for i, l := range want.lines {
		got := c.colors.lines[i]
		if got.text != l.text || len(got.spans) != len(l.spans) {
			t.Fatalf("line %d is %+v, want %+v", i, got, l)
		}
	}
	var text strings.Builder
	for i, k := range c.chunks {
		if i > 0 {
			text.WriteString("\n")
		}
		text.WriteString(k.text)
	}
	if text.String() != c.source {
		t.Error("the parts of the code are not the code")
	}
}

func TestHighlight(t *testing.T) {
	c := Highlight("package a\r\n\n/* x\ny */ func f() { return \"👋\" + 1 }", "main.go")
	if c.Lines() != 4 || c.Line(0) != "package a" || c.Line(1) != "" || c.Line(3) != "y */ func f() { return \"👋\" + 1 }" {
		t.Fatalf("lines %+v", c.lines)
	}
	light, dark := ui.MacTheme(platform.PlatformAppearance{}), ui.MacTheme(platform.PlatformAppearance{Dark: true})
	runs := c.Runs(3, light)
	if runs[0].Len != 4 || runs[0].Color != lightColors[commentRole] || c.Runs(3, dark)[0].Color != darkColors[commentRole] {
		t.Errorf("runs %+v", runs)
	}
	for i := range c.Lines() {
		n := 0
		for _, r := range c.Runs(i, light) {
			n += r.Len
		}
		if n != len(c.Line(i)) {
			t.Errorf("the runs of line %d are %d long", i, n)
		}
	}
	for _, c := range []Code{Highlight("func f()", "no such language"), Highlight("func f()", ""), Highlight(strings.Repeat("func f()\n", maxColored/9+1), "go")} {
		if r := c.Runs(0, light); len(r) != 1 || r[0].Color != (gpui.Color{}) {
			t.Errorf("plain code has runs %+v", r)
		}
	}
}

// contrast returns the contrast ratio of two opaque colors, from 1 to 21, as WCAG
// defines it.
func contrast(a, b gpui.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(c gpui.Color) float64 {
	linear := func(v float32) float64 {
		if v <= 0.04045 {
			return float64(v) / 12.92
		}
		return math.Pow((float64(v)+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c[0]) + 0.7152*linear(c[1]) + 0.0722*linear(c[2])
}

func TestColorsAreReadable(t *testing.T) {
	for _, dark := range []bool{false, true} {
		theme := ui.MacTheme(platform.PlatformAppearance{Dark: dark})
		for role, c := range colorsFor(theme) {
			if role > 0 && contrast(c, theme.Surface) < 4.5 {
				t.Errorf("dark %v: role %d has a contrast of %.2f", dark, role, contrast(c, theme.Surface))
			}
		}
	}
}

func TestScrolledDocumentCostsLittle(t *testing.T) {
	if gpui.Debug {
		t.Skip("the checks of debug mode allocate")
	}
	x := show(t, strings.Repeat(sample, 3))
	again(x)
	again(x)
	if n := testing.AllocsPerRun(50, func() { again(x) }); n > 60 {
		t.Errorf("%v allocations for an unchanged document", n)
	}
}

func BenchmarkSet(b *testing.B) {
	source := strings.Repeat(sample, 20)
	b.SetBytes(int64(len(source)))
	for b.Loop() {
		set(source)
	}
}

func BenchmarkHighlight(b *testing.B) {
	source := strings.Repeat("func f(s string) int {\n\treturn len(s + \"text\") // c\n}\n\n", 100)
	b.SetBytes(int64(len(source)))
	for b.Loop() {
		Highlight(source, "go")
	}
}

// Another text can arrive while the colors of the last one are being found.
func TestCodeIsReplacedWhileColored(t *testing.T) {
	x := show(t, "")
	d := x.Root().doc
	d.Stream("```go\n" + strings.Repeat("func f() {\n}\n\n", 1000))
	again(x)
	d.Stream("```go\nx := 1\n")
	for range 50 {
		again(x)
		time.Sleep(time.Millisecond)
	}
	if c := d.tops[0].code; len(c.colors.lines) != 1 || c.colors.lines[0].text != "x := 1" {
		t.Errorf("the lines are %+v", c.colors.lines)
	}
}

func TestSlowCode(t *testing.T) {
	for _, language := range []string{"java", "c", "json"} {
		x := show(t, "")
		x.Root().doc.Set("```" + language + "\n" + strings.Repeat("\n", 3900) + "x\n```")
		start := time.Now()
		again(x)
		if took := time.Since(start); took > 300*time.Millisecond {
			t.Errorf("a frame with %s takes %v", language, took)
		}
	}
	start := time.Now()
	Highlight(strings.Repeat("\n", 40_000), "java")
	if took := time.Since(start); took > 2*maxLexing {
		t.Errorf("long code takes %v", took)
	}
}

func TestLargeTables(t *testing.T) {
	source := func(columns, rows int) string {
		return "|" + strings.Repeat("a|", columns) + "\n|" + strings.Repeat("-|", columns) + strings.Repeat("\n|b|", rows)
	}
	if k := set(source(10, 200)).tops[0].kind; k != table {
		t.Errorf("an ordinary table is a %v", k)
	}
	d := set(source(100, 100))
	if b := d.tops[0]; b.kind != paragraph || !strings.Contains(d.Text(), "| b |") {
		t.Errorf("a large table is a %v: %.80q", b.kind, d.Text())
	}
	start := time.Now()
	set(source(3000, 3000))
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Errorf("a huge table takes %v", took)
	}
}

// Code keeps its colors while a reply grows, wherever it stands.
func TestCodeKeepsColorsWhileGrowing(t *testing.T) {
	long := strings.Repeat("func f(s string) int {\n\treturn 1\n}\n\n", 300) // for another goroutine
	for name, c := range map[string]struct{ code, after string }{
		"text above":        {"Look:\n```go\n" + long + "```\n", ""},
		"a definition":      {"[a]: https://b.c\n\n```go\n" + long + "```\n\n", "and more text after it"},
		"text in the item":  {"1. one\n\n   ```go\n   func f() {}\n   ```\n\n", "   and more text after it"},
		"code in two items": {"- ```go\n  func f() {}\n  ```\n- ```go\n  func g() {}\n  ```\n", "\n  and more text"},
	} {
		x := show(t, "")
		d := x.Root().doc
		for i := 0; i <= len(c.code); i += 97 {
			d.Stream(c.code[:i])
			again(x)
		}
		d.Stream(c.code)
		colored := func() bool {
			for _, c := range codes(d.tops) {
				if len(c.colors.lines) == 0 || len(c.colors.lines[0].spans) < 2 {
					return false
				}
			}
			return true
		}
		for end := time.Now().Add(10 * time.Second); !colored() && time.Now().Before(end); time.Sleep(time.Millisecond) {
			again(x)
		}
		for i := range len(c.after) + 1 {
			d.Stream(c.code + c.after[:i])
			if !colored() {
				t.Errorf("%s: the code is plain after %q", name, c.after[:i])
				break
			}
			again(x)
		}
	}
}

func TestUnusedColorsStop(t *testing.T) {
	x := show(t, "```java\n"+strings.Repeat("\n", 40_000)+"\n```")
	again(x)
	k := codes(x.Root().doc.tops)[0].colors
	if !k.busy {
		t.Fatal("the code is not colored in the background")
	}
	x.Root().doc.Set("text")
	start := time.Now()
	if _, done := lex(strings.Repeat("\n", 40_000), lexerFor("java"), time.Minute, &k.unused); done || time.Since(start) > time.Second {
		t.Errorf("the colors of code that is gone take %v", time.Since(start))
	}
}

func TestManyCodeBlocksCostLittle(t *testing.T) {
	block := "```go\n" + strings.Repeat("func f(s string) int { return 1 }\n", 100) + "```\n\n"
	Highlight(block, "go") // which prepares the language
	x := show(t, "")
	x.Root().doc.Set(strings.Repeat(block, 100))
	start := time.Now()
	again(x)
	if took := time.Since(start); took > 100*time.Millisecond && !testing.Short() { // make test uses -short with the race detector
		t.Errorf("the first frame takes %v", took)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		again(x)
		if all := codes(x.Root().doc.tops); !slices.ContainsFunc(all, func(c *codeText) bool { return !c.colors.whole }) {
			return
		}
	}
	t.Error("some code stays plain")
}

func TestUnknownLanguagesAreRemembered(t *testing.T) {
	lexerFor("no-such-language")
	if l, ok := knownLexers.byName["no-such-language"]; !ok || l != nil {
		t.Error("the search is not remembered")
	}
}

func TestLastLineHasColors(t *testing.T) {
	for language, code := range map[string]string{"diff": "-a\n+b", "js": "x\n// done", "c": "int x; // done", "java": "int x; // done"} {
		c := Highlight(code, language)
		last := c.lines[c.Lines()-1]
		if n := len(last.spans); n == 0 || last.spans[n-1].role == plainRole {
			t.Errorf("the last line of %s has the parts %+v", language, last.spans)
		}
	}
}

func TestColorsMoveWithTheirCode(t *testing.T) {
	block := func(s string) string { return "```go\n" + strings.Repeat("var "+s+" = 1\n", 1000) + "```\n\n" }
	x := show(t, "")
	d := x.Root().doc
	d.Set(block("a") + block("b"))
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		again(x)
		if c := codes(d.tops); c[0].colors.whole && c[1].colors.whole {
			break
		}
	}
	d.Set("```go\nvar c = 1\n```\n\n" + block("a") + block("b"))
	for i, c := range codes(d.tops)[1:] {
		if !c.colors.whole || c.colors.source != c.source || c.colors.unused.Load() {
			t.Errorf("block %d loses its colors", i+1)
		}
	}
}

func TestColorsOfOddBytes(t *testing.T) {
	want := Highlight("package a\n// caf?\nfunc f() {}\n", "go")
	for _, code := range []string{"package a\n// caf\xe9\nfunc f() {}\n", "package a\n// caf\r\nfunc f() {}\n", "package a\n// c\rf?\nfunc f() {}\n"} {
		got := Highlight(code, "go")
		if got.Lines() != want.Lines() || !slices.Equal(got.lines[2].spans, want.lines[2].spans) || len(got.lines[1].spans) != 1 {
			t.Errorf("%q has the parts %+v", code, got.lines)
		}
	}
	if got := Highlight("// \xe9", "go").Line(0); got != "// \xe9" {
		t.Errorf("the text is changed to %q", got)
	}
}

// Code that is colored on another goroutine keeps the colors it has while it grows.
func TestLongCodeKeepsColorsWhileStreaming(t *testing.T) {
	source := "```go\n" + strings.Repeat("func f(s string) int {\n\treturn 1\n}\n\n", 400)
	x := show(t, "")
	d := x.Root().doc
	colored := func() bool { l := codes(d.tops)[0].colors.lines; return len(l) > 0 && len(l[0].spans) > 1 }
	at := 2 * inBackground
	d.Stream(source[:at])
	for end := time.Now().Add(10 * time.Second); !colored() && time.Now().Before(end); time.Sleep(time.Millisecond) {
		again(x)
	}
	for ; at < len(source); at += 50 {
		d.Stream(source[:at])
		if again(x); !colored() {
			t.Fatalf("the code is plain after %d bytes", at)
		}
	}
}

// A line in a comment is no place to continue from.
func TestSafeLines(t *testing.T) {
	x := show(t, "")
	d := x.Root().doc
	d.Stream("```go\nfunc f() {}\n\n/*\n\ntext\n\nfunc g() {}\n\nmore\n*/\n")
	again(x)
	c := codes(d.tops)[0].colors
	if len(c.lines) < 9 || !c.lines[8].inside || c.safe > 2 {
		t.Errorf("line %d counts as safe", c.safe)
	}
}
