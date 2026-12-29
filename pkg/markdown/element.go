package markdown

import (
	"time"

	east "github.com/yuin/goldmark/extension/ast"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/ui"
)

var checkSVG = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12"><path d="M2.5 6.5L5 9L9.5 3.5" fill="none" stroke="black" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`)

// view is what a document needs while it is drawn.
type view struct {
	theme  ui.Theme
	look   int // changes with the theme
	link   gpui.Color
	colors *[roles]gpui.Color
	w      *gpui.Window
	cx     *gpui.App
	part   ui.PartFunc
	start  int           // of the outermost block, in UTF-16 units
	codes  int           // code blocks so far, which name their elements
	lexing time.Duration // what is left in this frame to color code
	build  func(part ui.PartFunc) gpui.Element
	open   func(url string, w *gpui.Window, cx *gpui.App)
}

// Element returns the document as wide as its parent. All of its text is selected
// together. id names it among its siblings.
func (d *Document) Element(id string, w *gpui.Window, cx *gpui.App) gpui.Element {
	v := &d.view
	if v.build == nil {
		v.build = d.render
		v.open = func(url string, w *gpui.Window, cx *gpui.App) {
			if d.onLink != nil {
				d.onLink(url, w, cx)
			}
		}
	}
	if t := ui.ThemeOf(cx); v.look == 0 || t != v.theme {
		v.theme, v.colors, v.link = t, colorsFor(t), gpui.RGB(0x0060d0)
		if isDark(t) {
			v.link = gpui.RGB(0x5aa9ff)
		}
		v.look++
	}
	v.w, v.cx = w, cx
	return ui.SelectableParts(id, d.text, v.build).Links(v.open, d.links...)
}

func (d *Document) render(part ui.PartFunc) gpui.Element {
	v := &d.view
	v.part, v.codes, v.lexing = part, 0, maxLexingNow
	out := gpui.Div().WFull().MinW(gpui.Px(0)).FlexCol().Gap(gpui.Px(10)).TextSize(v.theme.TextSize).LineHeight(gpui.Rel(1.5))
	for i, t := range d.tops {
		v.start = d.starts[i]
		out.Child(v.block(t.block))
	}
	return out
}

// headings are the sizes of headings, as factors.
var headings = [...]float32{1.6, 1.35, 1.15, 1, 1, 1}

func (v *view) block(b *block) gpui.Element {
	t := &v.theme
	switch b.kind {
	case heading:
		scale := headings[min(max(b.level, 1), len(headings))-1]
		return gpui.Div().WFull().Pt(gpui.Px(4)).TextSize(t.TextSize * scale).LineHeight(gpui.Rel(1.3)).FontSemibold().Child(v.leaf(&b.leaf, scale))
	case code:
		return v.code(b.code)
	case quote:
		return v.children(gpui.Div().WFull().FlexCol().Gap(gpui.Px(8)).BorderL(3).BorderColor(t.Border).Pl(gpui.Px(12)).TextColor(t.Muted), b)
	case list:
		return v.children(gpui.Div().WFull().FlexCol().Gap(gpui.Px(4)), b)
	case item:
		content := v.children(gpui.Div().Flex1().MinW(gpui.Px(0)).FlexCol().Gap(gpui.Px(4)), b)
		return gpui.Div().WFull().Flex().ItemsStart().Gap(gpui.Px(8)).Child(v.marker(b)).Child(content)
	case table:
		return v.table(b)
	case rule:
		return gpui.Div().WFull().Py(gpui.Px(4)).Child(gpui.Div().H(gpui.Px(1)).Bg(t.Border))
	}
	return gpui.Div().WFull().Child(v.leaf(&b.leaf, 1))
}

func (v *view) children(to *gpui.DivElement, b *block) *gpui.DivElement {
	for _, c := range b.children {
		to.Child(v.block(c))
	}
	return to
}

func (v *view) marker(b *block) gpui.Element {
	t := &v.theme
	if b.task == noTask {
		return gpui.Div().MinW(gpui.Px(16)).ShrinkNone().TextRight().TextColor(t.Muted).Child(gpui.Text(b.marker))
	}
	box := gpui.Div().Size(gpui.Px(14)).Flex().ItemsCenter().JustifyCenter().Rounded(3.5).Border(1).BorderColor(t.Muted)
	if b.task == doneTask {
		box.Bg(t.Accent).BorderColor(t.Accent).TextColor(t.OnAccent).Child(gpui.SVGBytes(checkSVG).Size(gpui.Px(12)))
	}
	return gpui.Div().H(gpui.Px(t.TextSize * 1.5)).ShrinkNone().Flex().ItemsCenter().Child(box)
}

// leaf shows a paragraph. scale is its size as a factor of the normal one.
func (v *view) leaf(l *leaf, scale float32) gpui.Element {
	if l.look != v.look {
		l.look, l.runs = v.look, l.runs[:0]
		for _, s := range l.spans {
			l.runs = append(l.runs, v.run(s, scale))
		}
	}
	return v.part(v.start+l.start, l.text, l.runs...)
}

func (v *view) run(s span, scale float32) gpui.TextRun {
	t := &v.theme
	r := gpui.TextRun{Len: s.len, Italic: s.style&italic != 0}
	if s.style&bold != 0 {
		r.Weight = gpui.WeightSemibold
	}
	if s.style&(mono|markup) != 0 {
		r.Family, r.Size = t.MonoFont, t.TextSize*scale*monoScale
	}
	if s.style&mono != 0 {
		r.Background = t.Hover
	}
	if s.style&markup != 0 {
		r.Color = t.Muted
	}
	if s.style&struck != 0 {
		r.LineThrough = gpui.TextLine{Thickness: 1}
	}
	if s.style&link != 0 {
		r.Color, r.Underline = v.link, gpui.TextLine{Thickness: 1, Color: v.link.Opacity(0.4)}
	}
	return r
}

// monoScale is the size of the letters of code beside those of text.
const monoScale = 0.92

func (v *view) code(c *codeText) gpui.Element {
	t := &v.theme
	c.color(&v.lexing, v.w, v.cx)
	c.layOut(v.colors, v.look)
	id := v.codes
	v.codes++
	label := c.language
	if label == "" {
		label = "text"
	}
	header := gpui.Div().Flex().ItemsCenter().JustifyBetween().Pl(gpui.Px(12)).Pr(gpui.Px(4)).BorderB(1).BorderColor(t.Border).
		TextColor(t.Muted).TextSize(t.TextSize - 1).CursorDefault().
		Child(gpui.Div().Truncate().Child(gpui.Text(label))).Child(ui.CopyButton("copy", "Copy the code", c.copies))
	text := gpui.Div().ShrinkNone().FlexCol().ItemsStart().NoWrap().FontFamily(t.MonoFont).TextSize(t.TextSize * monoScale)
	for i := range c.chunks {
		k := &c.chunks[i]
		text.Child(v.part(v.start+k.start, k.text, k.runs...))
	}
	return gpui.Div().ID("code", id).WFull().FlexCol().Rounded(8).Bg(t.Surface).Border(1).BorderColor(t.Border).OverflowHidden().
		Child(header).Child(gpui.Div().ID("scroll").WFull().Flex().OverflowXScroll().Px(gpui.Px(12)).Py(gpui.Px(8)).Child(text))
}

func (v *view) table(b *block) gpui.Element {
	t := &v.theme
	columns := 0
	for _, r := range b.rows {
		columns = max(columns, len(r))
	}
	grid := gpui.Div().Grid().GridCols(gpui.Repeat(columns, gpui.Auto()))
	for i := range b.rows {
		for k := range columns {
			box := gpui.Div().Px(gpui.Px(10)).Py(gpui.Px(5)).BorderColor(t.Border)
			if i > 0 {
				box.BorderT(1)
			} else {
				box.FontSemibold().Bg(t.Surface)
			}
			if k > 0 {
				box.BorderL(1)
			}
			if k < len(b.rows[i]) {
				c := &b.rows[i][k]
				switch c.align {
				case east.AlignCenter:
					box.TextCenter()
				case east.AlignRight:
					box.TextRight()
				}
				box.Child(v.leaf(&c.leaf, 1))
			}
			grid.Child(box)
		}
	}
	return gpui.Div().Flex().Child(gpui.Div().MinW(gpui.Px(0)).Rounded(6).Border(1).BorderColor(t.Border).OverflowHidden().Child(grid))
}
