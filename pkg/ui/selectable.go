package ui

import (
	"sort"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// SelectableText returns a paragraph that the user can select and copy with the
// mouse, the usual keys, and a context menu. The selection stays with the ID while
// the text grows, and ends when something else gets the focus. runs are those of
// gpui.StyledText.
func SelectableText(id string, s string, runs ...gpui.TextRun) *SelectableElement {
	e := newSelectable(id, s)
	e.runs = runs
	return e
}

// SelectableParts returns an element with several paragraphs that are selected
// together. s is what the user copies. build returns the content, in which part
// shows a piece of s that starts at an offset in UTF-16 units. The text between the
// parts, such as line breaks, is copied but not shown.
func SelectableParts(id string, s string, build func(part PartFunc) gpui.Element) *SelectableElement {
	e := newSelectable(id, s)
	e.build = build
	return e
}

// PartFunc returns the element of one paragraph. runs are those of gpui.StyledText.
type PartFunc func(start int, s string, runs ...gpui.TextRun) gpui.Element

// SelectableElement is the element of SelectableText and SelectableParts.
type SelectableElement struct {
	gpui.Element
	id, text string
	runs     []gpui.TextRun
	build    func(part PartFunc) gpui.Element
	links    []Link
	open     func(url string, w *gpui.Window, cx *gpui.App)
}

// Link is a part of a text that leads somewhere. Offsets count UTF-16 units. Links
// stand in the order of the text.
type Link struct {
	Start, End int
	URL        string
}

func newSelectable(id, s string) *SelectableElement {
	e := gpui.NewElement[SelectableElement]()
	e.id, e.text, e.Element = id, s, gpui.Once(e)
	return e
}

// Links makes parts of the text call open when they are clicked. Their look comes
// from the runs.
func (e *SelectableElement) Links(open func(url string, w *gpui.Window, cx *gpui.App), links ...Link) *SelectableElement {
	e.open, e.links = open, links
	return e
}

// textSelection is the state of a SelectableElement.
type textSelection struct {
	doc      *document
	text     string // of doc
	focus    gpui.FocusHandle
	parts    []textPart // of the shown frame
	dragging bool
	links    []Link
	pressed  string // the link under the mouse when the button went down
	open     func(url string, w *gpui.Window, cx *gpui.App)
	color    gpui.Color

	// Made once, so that a frame creates none.
	part       PartFunc
	press      func(gpui.MouseEvent, *gpui.Window, *gpui.App)
	mouse      func(gpui.MouseEvent, gpui.Phase, *gpui.Window, *gpui.App)
	copies     func(Copy, *gpui.Window, *gpui.App)
	selectsAll func(SelectAll, *gpui.Window, *gpui.App)
}

// textPart is a paragraph in the window.
type textPart struct {
	start, length int // length is at least that of the text
	info          *gpui.TextLayout
}

// linksIn returns the links that touch a piece of the text.
func (t *textSelection) linksIn(start, length int) []Link {
	from := sort.Search(len(t.links), func(i int) bool { return t.links[i].End > start })
	links := t.links[from:]
	return links[:sort.Search(len(links), func(i int) bool { return links[i].Start >= start+length })]
}

func newTextSelection(cx *gpui.App) *textSelection {
	t := &textSelection{doc: newDocument(), focus: cx.FocusHandle()}
	t.press, t.mouse = t.onPress, t.onMouse
	t.copies = func(_ Copy, _ *gpui.Window, cx *gpui.App) { t.copy(cx) }
	t.selectsAll = func(_ SelectAll, w *gpui.Window, _ *gpui.App) { t.selectAll(w) }
	t.part = func(start int, s string, runs ...gpui.TextRun) gpui.Element {
		c := gpui.NewElement[selectablePart]()
		c.state, c.start, c.length, c.text, c.links = t, start, len(s), gpui.StyledText(s, runs...), c.links[:0]
		if r := t.doc.selected(); r.End > start && r.Start < r.End {
			c.text.Selected(max(r.Start-start, 0), r.End-start, t.color)
		}
		return c
	}
	return t
}

// Render implements gpui.Component.
func (e *SelectableElement) Render(w *gpui.Window, cx *gpui.App) gpui.Element {
	t := *gpui.ElementState(w, gpui.ElementID{Name: e.id}, func() *textSelection {
		bindKeys(cx)
		return newTextSelection(cx)
	})
	if t.text != e.text {
		t.text = e.text
		t.doc.show(e.text)
	}
	if !t.focus.IsFocused(w) {
		t.doc.anchor, t.doc.clicked = t.doc.head, false
	}
	t.parts, t.links, t.open, t.color = t.parts[:0], e.links, e.open, neutral
	if w.IsActive() {
		t.color = ThemeOf(cx).Selection
	}
	box := gpui.Div().ID(e.id).Role(gpui.RoleText).Label(e.text).KeyContext("SelectableText").TrackFocus(t.focus).CursorText().
		OnMouseDown(0, t.press).OnMouseDown(1, t.press).OnAction(t.copies).OnAction(t.selectsAll)
	if e.build != nil {
		return box.Child(e.build(t.part))
	}
	return box.Child(t.part(0, e.text, e.runs...))
}

// partAt returns the paragraph nearest to a position.
func (t *textSelection) partAt(p scene.Point) *textPart {
	outside := func(v, from, size float32) float32 { return max(from-v, v-from-size, 0) }
	var best *textPart
	var bestX, bestY float32
	for i := range t.parts {
		b := t.parts[i].info.Bounds()
		x, y := outside(p.X, b.X, b.W), outside(p.Y, b.Y, b.H)
		if best == nil || y < bestY || y == bestY && x < bestX {
			best, bestX, bestY = &t.parts[i], x, y
		}
	}
	return best
}

func (t *textSelection) indexAt(p scene.Point) int {
	part := t.partAt(p)
	return part.start + part.info.IndexForPosition(p)
}

// linkAt returns the address of the link at a position.
func (t *textSelection) linkAt(p scene.Point) string {
	if len(t.links) == 0 {
		return ""
	}
	part := t.partAt(p)
	for _, l := range t.linksIn(part.start, part.length) {
		for _, b := range part.info.Selection(max(l.Start-part.start, 0), l.End-part.start) {
			if b.Contains(p) {
				return l.URL
			}
		}
	}
	return ""
}

func (t *textSelection) copy(cx *gpui.App) {
	if s := t.doc.copy(); s != "" {
		cx.WriteClipboard(s)
	}
}

func (t *textSelection) selectAll(w *gpui.Window) {
	t.doc.selectAll()
	w.Refresh()
}

func (t *textSelection) onPress(m gpui.MouseEvent, w *gpui.Window, cx *gpui.App) {
	if len(t.parts) == 0 {
		return
	}
	t.focus.Focus(w)
	at := t.indexAt(m.Position)
	t.pressed = ""
	switch {
	case m.OpensContextMenu():
		if r := t.doc.selected(); at < r.Start || at > r.End || r.Start == r.End {
			t.doc.selectWord(t.characterAt(m.Position))
		}
		items := []gpui.MenuItem{
			{Label: "Copy", Disabled: t.doc.anchor == t.doc.head, OnSelect: func(_ *gpui.Window, cx *gpui.App) { t.copy(cx) }},
			{Label: "Select All", Disabled: len(t.doc.text) == 0, OnSelect: func(w *gpui.Window, _ *gpui.App) { t.selectAll(w) }},
		}
		if link := t.linkAt(m.Position); link != "" {
			items = append(items, gpui.MenuItem{Label: "Copy Link", OnSelect: func(_ *gpui.Window, cx *gpui.App) { cx.WriteClipboard(link) }})
		}
		w.ShowContextMenu(m.Position, items...)
		cx.StopPropagation() // the menus of outer elements stay closed
	case m.ClickCount == 2:
		t.doc.selectWord(t.characterAt(m.Position))
		t.dragging = true
	case m.ClickCount > 2:
		t.doc.selectParagraph(t.characterAt(m.Position))
		t.dragging = true
	case m.Modifiers&gpui.ModShift != 0:
		t.doc.resume(at)
		t.doc.dragTo(t.dragTarget(m.Position))
		t.dragging = true
	default:
		t.doc.moveTo(at)
		t.dragging, t.pressed = true, t.linkAt(m.Position)
	}
	w.Refresh()
}

// dragTarget returns the offset to select up to for a position.
func (t *textSelection) dragTarget(p scene.Point) int {
	if t.doc.drag == character {
		return t.indexAt(p)
	}
	return t.characterAt(p)
}

// characterAt returns the start of the character at a position.
func (t *textSelection) characterAt(p scene.Point) int {
	part := t.partAt(p)
	i := part.start + part.info.IndexForPosition(p)
	if i > part.start {
		start, end := text.Grapheme(t.doc.text, i-1)
		for _, b := range part.info.Selection(max(start-part.start, 0), end-part.start) {
			if b.Contains(p) {
				return start
			}
		}
	}
	return i
}

func (t *textSelection) onMouse(m gpui.MouseEvent, phase gpui.Phase, w *gpui.Window, cx *gpui.App) {
	if phase != gpui.Capture || !t.dragging || len(t.parts) == 0 {
		return
	}
	if m.Kind != gpui.MouseDrag {
		if link := t.pressed; m.Kind == gpui.MouseUp && link != "" && t.doc.anchor == t.doc.head && t.linkAt(m.Position) == link && t.open != nil {
			t.open(link, w, cx)
		}
		t.dragging = m.Kind != gpui.MouseUp && m.Kind != gpui.MouseMove
		return
	}
	before := t.doc.selection
	if t.doc.dragTo(t.dragTarget(m.Position)); t.doc.selection != before {
		w.Refresh()
	}
}

// selectablePart is a paragraph of a SelectableElement. It tells the state where the
// text is.
type selectablePart struct {
	state         *textSelection
	start, length int
	text          *gpui.TextElement
	links         []gpui.Hitbox
}

// RequestLayout implements gpui.Element.
func (c *selectablePart) RequestLayout(w *gpui.Window, cx *gpui.App) gpui.LayoutID {
	return c.text.RequestLayout(w, cx)
}

// Prepaint implements gpui.Element.
func (c *selectablePart) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	c.text.Prepaint(w, cx, b)
	for _, l := range c.state.linksIn(c.start, c.length) {
		for _, box := range c.text.LayoutInfo().Selection(max(l.Start-c.start, 0), l.End-c.start) {
			c.links = append(c.links, w.InsertHitbox(box, gpui.HitboxNormal))
		}
	}
}

// Paint implements gpui.Element.
func (c *selectablePart) Paint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	if c.state.parts = append(c.state.parts, textPart{c.start, c.length, c.text.LayoutInfo()}); len(c.state.parts) == 1 {
		w.OnMouse(c.state.mouse)
	}
	for _, h := range c.links {
		w.SetCursor(h, gpui.CursorPointingHand)
	}
	c.text.Paint(w, cx, b)
}
