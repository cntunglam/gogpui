// Package ui has components with the normal behavior of a Mac app.
package ui

import (
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"weak"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Actions of TextInput and SelectableText. They have the usual keys, which act
// inside the key contexts TextInput and SelectableText. App.BindKeys changes them.
type (
	Copy                 = gpui.Copy
	Cut                  = gpui.Cut
	Paste                = gpui.Paste
	SelectAll            = gpui.SelectAll
	Undo                 = gpui.Undo
	Redo                 = gpui.Redo
	ShowCharacterPalette struct{}
)

func bindKeys(cx *gpui.App) {
	const input, both = "TextInput", "TextInput || SelectableText"
	cx.BindDefaultKeys("gogpui/pkg/ui",
		gpui.Bind("secondary-a", SelectAll{}, both),
		gpui.Bind("secondary-c", Copy{}, both),
		gpui.Bind("secondary-x", Cut{}, input),
		gpui.Bind("secondary-v", Paste{}, input),
		gpui.Bind("secondary-z", Undo{}, input),
		gpui.Bind("secondary-shift-z", Redo{}, input),
		gpui.Bind("ctrl-cmd-space", ShowCharacterPalette{}, input),
		gpui.Bind("escape", closePopover{}, "Popover").BeforeGlobal(),
	)
}

var (
	neutral = gpui.RGBA(0x80808066) // a selection without the focus
)

const (
	blink      = 500 * time.Millisecond // how long the caret stays on, and off
	dragScroll = 50 * time.Millisecond
	caretWidth = 1.5
	bullet     = '•'
)

// TextInput is a box for text, with one line or, with Lines, with several. It
// behaves like a Mac text field: editing keys, input methods, clipboard, undo,
// mouse, and a context menu need no code in the app. It fills the width of its
// parent and takes over the style of the text around it.
//
//	name := ui.NewTextInput(cx)
//	name.Read(cx).Placeholder("Your name").OnSubmit(save)
//	// in Render:
//	gpui.Div().W(240).Child(gpui.ViewOf(name))
//
// Set the options before the input is shown, or in Entity.Update with Notify.
type TextInput struct{ e *editor }

// NewTextInput returns an empty text box.
func NewTextInput(cx *gpui.App) gpui.Entity[TextInput] {
	bindKeys(cx)
	return gpui.NewEntity(cx, func(cx *gpui.Context[TextInput]) TextInput {
		e := &editor{doc: newDocument(), minRows: 1, maxRows: 1, focus: cx.FocusHandle(), cx: cx.App, self: cx.Entity(), away: map[weak.Pointer[gpui.Window]]uint64{}}
		e.doc.singleLine, e.doc.clock = true, cx.Now
		return TextInput{e}
	})
}

// Value returns the text, including unfinished text of an input method.
func (t *TextInput) Value() string { return t.e.doc.String() }

// SetValue replaces the text and forgets the undo steps. It does not call the
// OnChange handler. Setting the text that is already there changes nothing.
func (t *TextInput) SetValue(s string, cx *gpui.App) {
	e, before := t.e, t.e.doc.revision
	e.doc.set(s)
	if e.doc.revision != before {
		for _, p := range e.fields {
			if f := p.Value(); f != nil {
				f.memo = caretMemo{}
			}
		}
		e.touch()
	}
}

// Placeholder sets a text that is shown while the input is empty.
func (t *TextInput) Placeholder(s string) *TextInput { t.e.placeholder = s; return t }

// ReadOnly keeps the user from changing the text, which can still be selected
// and copied.
func (t *TextInput) ReadOnly(on bool) *TextInput {
	if e := t.e; on && e.doc.composing {
		e.settle()
		e.touch()
	}
	t.e.doc.readOnly = on
	return t
}

// Disabled makes the input pale and ignores the user.
func (t *TextInput) Disabled(on bool) *TextInput { t.e.disabled = on; return t }

// MaxLength limits the text to a number of characters as the user sees them. 0
// means no limit. It applies to later changes, also to those of SetValue.
func (t *TextInput) MaxLength(n int) *TextInput { t.e.doc.maxLength = n; return t }

// Password shows dots for the text and keeps it from being copied or cut.
// It has one line.
func (t *TextInput) Password(on bool) *TextInput {
	t.e.doc.secret = on
	t.e.limitLines()
	return t
}

// OnChange sets a function that is called with the text after the user changed it.
func (t *TextInput) OnChange(f func(value string, w *gpui.Window, cx *gpui.App)) *TextInput {
	t.e.onChange = f
	return t
}

// OnSubmit sets a function that is called with the text when the user presses
// Enter, or in an input with several lines what the app binds to Submit.
func (t *TextInput) OnSubmit(f func(value string, w *gpui.Window, cx *gpui.App)) *TextInput {
	t.e.onSubmit = f
	return t
}

// OnFocus sets a function that is called after the input got the focus.
func (t *TextInput) OnFocus(f func(w *gpui.Window, cx *gpui.App)) *TextInput {
	t.e.onFocus = f
	return t
}

// OnBlur sets a function that is called after the input lost the focus.
func (t *TextInput) OnBlur(f func(w *gpui.Window, cx *gpui.App)) *TextInput {
	t.e.onBlur = f
	return t
}

// Style sets a function that changes the look of the box in each frame.
func (t *TextInput) Style(f func(box *gpui.DivElement)) *TextInput { t.e.style = f; return t }

// FocusHandle returns the handle that gives the input the focus.
func (t *TextInput) FocusHandle() gpui.FocusHandle { return t.e.focus }

// Render implements gpui.View.
func (t *TextInput) Render(w *gpui.Window, cx *gpui.Context[TextInput]) gpui.Element {
	e := t.e
	f := *gpui.ElementState(w, gpui.ElementID{Name: "field"}, func() *field { return e.fieldIn(w) })
	theme := ThemeOf(cx.App)
	box := gpui.Div().ID("text-input").Role(gpui.RoleTextField).Label(e.placeholder).WFull().Px(gpui.Px(8)).Py(gpui.Px(4)).
		Rounded(theme.Radius).Border(1).BorderColor(theme.Border).TrackFocus(e.focus.TabStop(!e.disabled))
	c := gpui.NewElement[inputContent]()
	c.f, c.width = f, gpui.ElementState(w, gpui.ElementID{Name: "width"}, func() float32 { return 0 })
	box.Child(c)
	press := func(m gpui.MouseEvent, w *gpui.Window, cx *gpui.App) {
		f.bounds = c.bounds // of the element that was clicked
		f.press(m, w, cx)
	}
	if e.disabled {
		ignore := func(_ gpui.MouseEvent, w *gpui.Window, _ *gpui.App) { w.PreventDefault() }
		box.Opacity(0.5).OnMouseDown(0, ignore).OnMouseDown(1, ignore)
	} else {
		box.KeyContext("TextInput").CursorText().
			Focus(func(s *gpui.StyleBuilder) { s.BorderColor(theme.Accent) }).
			OnMouseDown(0, press).OnMouseDown(1, press).
			OnAction(func(SelectAll, *gpui.Window, *gpui.App) { f.act(e.doc.selectAll) }).
			OnAction(func(Copy, *gpui.Window, *gpui.App) { e.copy() }).
			OnAction(func(Cut, *gpui.Window, *gpui.App) { f.cut() }).
			OnAction(func(Paste, *gpui.Window, *gpui.App) { f.paste() }).
			OnAction(func(Undo, *gpui.Window, *gpui.App) { f.act(func() { e.doc.undo() }) }).
			OnAction(func(Redo, *gpui.Window, *gpui.App) { f.act(func() { e.doc.redo() }) }).
			OnAction(func(Submit, *gpui.Window, *gpui.App) { f.submit() }).
			OnAction(func(NewLine, *gpui.Window, *gpui.App) { f.newLine() }).
			OnAction(func(_ ShowCharacterPalette, _ *gpui.Window, cx *gpui.App) {
				if !e.doc.readOnly {
					cx.ShowCharacterPalette()
				}
			})
	}
	if e.style != nil {
		e.style(box)
	}
	return box
}

// editor is a document with the options and handlers of its input. Several
// windows can show it.
type editor struct {
	doc         *document
	cx          *gpui.App
	self        gpui.Entity[TextInput]
	focus       gpui.FocusHandle
	focused     []*field // one for each window in which it has the focus
	fields      []weak.Pointer[field]
	away        map[weak.Pointer[gpui.Window]]uint64 // FocusSerial after a loss of the focus; it stays if the focus did not move
	placeholder string
	disabled    bool
	minRows     int
	maxRows     int // 0 means no limit
	style       func(*gpui.DivElement)
	onChange    func(string, *gpui.Window, *gpui.App)
	onSubmit    func(string, *gpui.Window, *gpui.App)
	onFocus     func(*gpui.Window, *gpui.App)
	onBlur      func(*gpui.Window, *gpui.App)
}

// fieldIn returns the field of a window. All elements that show the input there
// share it, and it stays when the IDs around the input change.
func (e *editor) fieldIn(w *gpui.Window) *field {
	e.fields = slices.DeleteFunc(e.fields, func(p weak.Pointer[field]) bool { return p.Value() == nil })
	for _, p := range e.fields {
		if f := p.Value(); f != nil && f.w == w {
			return f
		}
	}
	f := &field{editor: e, w: w}
	e.fields = append(e.fields, weak.Make(f))
	return f
}

// touch draws the input again, with carets that have just begun to blink.
func (e *editor) touch() {
	for _, f := range e.focused {
		f.stopBlinking()
		f.reveal = true
		f.w.Platform().InvalidateCaret()
	}
	e.self.Update(e.cx, func(_ *TextInput, cx *gpui.Context[TextInput]) { cx.Notify() })
}

// settle ends what is being typed. The report of a change waits until no element
// is being drawn.
func (e *editor) settle() {
	before := e.doc.revision
	if e.doc.settle(); e.doc.revision == before || len(e.focused) == 0 {
		return
	}
	w := e.focused[0].w
	e.cx.Dispatch(func(cx *gpui.App) {
		if e.onChange != nil {
			e.onChange(e.doc.String(), w, cx)
		}
	})
}

func (e *editor) copy() {
	if s := e.doc.copy(); s != "" {
		e.cx.WriteClipboard(s)
	}
}

// field shows an editor in a window. It implements gpui.InputHandler and
// gpui.EditHandler.
type field struct {
	*editor
	w *gpui.Window

	line    textLine // of an input with one line
	rows    *wrapped // of one with several, for the width of the box
	layouts []*wrapped
	fonts   int       // of the text system, in the last frame
	memo    caretMemo // cleared by each change
	shown   layoutKey // what line or rows show
	look    gpui.TextStyle
	bounds  scene.Bounds // of the text, in the window
	scroll  float32      // sideways, or down if there are several lines
	reveal  bool         // the next frame scrolls to the caret
	told    caretSpace
	seen    bool // the caret was in the box in the last frame

	hasFocus  bool
	clicking  bool // the focus comes from a click
	dragging  bool
	mouse     scene.Point
	caretOff  bool // between two blinks
	stopBlink func()
	stopDrag  func()
}

// caretSpace is what the place of the caret in the window depends on, apart from
// the text.
type caretSpace struct {
	bounds scene.Bounds
	scroll float32
}

type layoutKey struct {
	valid, secret bool
	multiple      bool // the rest is only the style
	revision      int
	style         text.Style
}

// focusChanged follows the focus of the window. Like a Mac text field, an input
// with one line selects its text when the focus moves to it without a click.
func (f *field) focusChanged(on bool, w *gpui.Window, cx *gpui.App) {
	call := f.onBlur
	if f.hasFocus = on; on {
		call = f.onFocus
		f.focused = append(f.focused, f)
		if !f.clicking && !f.multiple() && !w.FocusRestored() && f.away[weak.Make(w)] != w.FocusSerial() {
			f.settle()
			f.doc.selectAll()
		}
		f.touch()
	} else {
		maps.DeleteFunc(f.away, func(w weak.Pointer[gpui.Window], _ uint64) bool { return w.Value() == nil })
		f.away[weak.Make(w)] = w.FocusSerial()
		f.settle()
		f.stopBlinking()
		f.endDrag()
		if !f.multiple() {
			f.scroll = 0
		}
		f.focused = slices.DeleteFunc(f.focused, func(o *field) bool { return o == f })
		w.Refresh()
	}
	if call != nil {
		cx.Dispatch(func(cx *gpui.App) { call(w, cx) })
	}
}

// act makes a change for the user, shows it, and reports it.
func (f *field) act(change func()) {
	if !f.disabled {
		f.apply(change)
	}
}

func (f *field) apply(change func()) {
	before := f.doc.revision
	f.memo = caretMemo{}
	change()
	f.touch()
	if f.doc.revision != before && f.onChange != nil {
		f.onChange(f.doc.String(), f.w, f.cx)
	}
}

func (f *field) stopBlinking() {
	if f.caretOff = false; f.stopBlink != nil {
		f.stopBlink()
		f.stopBlink = nil
	}
}

func (f *field) endDrag() {
	if f.dragging = false; f.stopDrag != nil {
		f.stopDrag()
		f.stopDrag = nil
	}
}

func (f *field) cut() {
	f.act(func() {
		if s := f.doc.cut(); s != "" {
			f.cx.WriteClipboard(s)
		}
	})
}

func (f *field) paste() {
	if f.doc.readOnly {
		return
	}
	if s := f.cx.ReadClipboard(); s != "" {
		f.act(func() { f.doc.paste(s) })
	}
}

// layout brings the line or the rows up to date with the document.
func (f *field) layout() {
	if f.multiple() {
		f.wrapToBox()
		return
	}
	key := layoutKey{valid: true, secret: f.doc.secret, revision: f.doc.revision, style: f.look.Style}
	if f.shown == key {
		return
	}
	units := f.doc.text
	if f.doc.secret {
		units = utf16.Encode([]rune(strings.Repeat(string(bullet), text.Graphemes(units))))
	}
	f.line.update(f.w.TextSystem(), f.look.Style, units)
	f.shown = key
}

// place returns the offset in the line of an offset in the document.
func (f *field) place(index int) int {
	if f.doc.secret {
		return text.Graphemes(f.doc.text[:index])
	}
	return index
}

// index returns the offset in the document of an offset in the line.
func (f *field) index(place int) int {
	if f.doc.secret {
		return len(text.CutGraphemes(f.doc.text, place))
	}
	return place
}

// left returns where the line starts in the window.
func (f *field) left() float32 {
	free := f.bounds.W - f.line.width() - caretWidth
	return f.bounds.X + max(free, 0)*f.look.Align - f.scroll
}

func (f *field) caret(index int) scene.Bounds {
	f.layout()
	if f.multiple() {
		return f.caretInRow(f.rows.rowOf(index, index == f.doc.head && f.memo.atEnd), index)
	}
	l := f.w.TextSystem().Shape("", f.look.Style)
	h := l.Ascent + l.Descent
	return scene.Bounds{X: f.left() + f.line.xForIndex(f.place(index)), Y: f.bounds.Y + (f.bounds.H-h)/2, W: caretWidth, H: h}
}

// follow scrolls so that the caret can be seen.
func (f *field) follow() {
	if f.reveal && f.hasFocus && f.multiple() {
		f.followRow()
		f.seen = true
	} else if f.reveal && f.hasFocus {
		x := f.line.xForIndex(f.place(f.doc.head))
		f.scroll = max(min(f.scroll, x), x+caretWidth-f.bounds.W)
		f.seen = true
	}
	f.reveal = false
	f.limitScroll()
}

// overflow returns how far the text can scroll.
func (f *field) overflow() float32 {
	if f.multiple() {
		return max(float32(f.rows.count())*f.look.LineHeight-f.bounds.H, 0)
	}
	return max(f.line.width()+caretWidth-f.bounds.W, 0)
}

func (f *field) limitScroll() { f.scroll = max(min(f.scroll, f.overflow()), 0) }

// mouseInside returns the place in the box that is nearest to the mouse.
func (f *field) mouseInside() scene.Point {
	p := scene.Point{X: max(min(f.mouse.X, f.bounds.X+f.bounds.W), f.bounds.X), Y: f.mouse.Y}
	if f.multiple() { // the lower edge belongs to what is below
		p.Y = max(min(p.Y, f.bounds.Y+f.bounds.H-0.5), f.bounds.Y)
	}
	return p
}

// under returns the start of the character at the mouse.
func (f *field) under() int {
	f.layout()
	if p := f.mouseInside(); f.multiple() {
		row, _ := f.rowAt(p.Y)
		return f.rows.characterAt(row, p.X-f.rowLeft(f.rows.row(row)))
	}
	return f.index(f.line.characterAt(f.mouseInside().X - f.left()))
}

// press handles a click. Several clicks select a word, or everything.
func (f *field) press(m gpui.MouseEvent, w *gpui.Window, cx *gpui.App) {
	if !f.hasFocus { // the user does not see the selection
		f.settle()
		f.doc.moveTo(f.doc.head)
	}
	f.clicking = true
	f.focus.Focus(w)
	f.clicking = false
	f.mouse = m.Position
	at, atEnd := f.indexAt(m.Position)
	menu := m.OpensContextMenu()
	f.act(func() {
		switch {
		case menu:
			if r := f.doc.selected(); at < r.Start || at > r.End || r.Start == r.End {
				f.doc.selectWord(f.under())
			}
		case m.ClickCount == 2:
			f.doc.selectWord(f.under())
		case m.ClickCount > 2:
			f.doc.selectParagraph(f.under())
		case m.Modifiers&gpui.ModShift != 0:
			f.doc.resume(at)
			f.doc.dragTo(f.dragTarget())
		default:
			f.doc.moveTo(at)
			f.memo.atEnd = atEnd
		}
	})
	if f.dragging = !menu && f.hasFocus; menu && f.hasFocus {
		f.showMenu(m.Position)
		cx.StopPropagation() // the menus of outer elements stay closed
	}
}

func (f *field) showMenu(at scene.Point) {
	item := func(label string, enabled bool, run func()) gpui.MenuItem {
		return gpui.MenuItem{Label: label, Disabled: !enabled, OnSelect: func(*gpui.Window, *gpui.App) {
			if f.hasFocus && !f.disabled { // it can change while the menu is open
				run()
			}
		}}
	}
	selected := !f.doc.secret && f.doc.anchor != f.doc.head
	f.w.ShowContextMenu(at,
		item("Cut", selected && !f.doc.readOnly, f.cut),
		item("Copy", selected, f.copy),
		item("Paste", !f.doc.readOnly, f.paste),
		item("Select All", len(f.doc.text) > 0, func() { f.act(f.doc.selectAll) }),
	)
}

// dragTarget returns the offset to select up to for the mouse.
func (f *field) dragTarget() int {
	if f.doc.drag == character {
		return f.IndexForPoint(f.mouseInside())
	}
	return f.under()
}

// selectToMouse extends the selection to the mouse, or to the end of the text if
// the mouse is outside of the box and there is nothing left to scroll to. more
// reports whether there is.
func (f *field) selectToMouse() (more bool) {
	f.layout()
	before := f.doc.selection
	past := f.past()
	more = past > 0 && f.scroll < f.overflow() || past < 0 && f.scroll > 0
	switch {
	case past == 0 || more:
		f.doc.dragTo(f.dragTarget())
	case (past > 0) != (!f.multiple() && f.line.rightToLeft()):
		f.doc.dragTo(len(f.doc.text))
	default:
		f.doc.dragTo(0)
	}
	if f.doc.selection != before {
		f.memo = caretMemo{}
		f.touch()
		f.reveal = past == 0 // the timer scrolls
	}
	return more
}

// past returns how far the mouse is outside of the box along the way it scrolls.
// It is negative on the left or above.
func (f *field) past() float32 {
	at, start, size := f.mouse.X, f.bounds.X, f.bounds.W
	if f.multiple() {
		at, start, size = f.mouse.Y, f.bounds.Y, f.bounds.H
	}
	return max(at-start-size, 0) + min(at-start, 0)
}

// drag follows the mouse. While the mouse is outside of the box, it goes on.
func (f *field) drag() {
	if f.doc.composing {
		if f.apply(f.doc.settle); !f.dragging {
			return
		}
	}
	if more := f.selectToMouse(); more && f.stopDrag == nil {
		f.stopDrag = f.w.After(dragScroll, func(w *gpui.Window, _ *gpui.App) {
			f.stopDrag = nil
			if past := f.past(); past < 0 {
				f.scroll += min(past, -f.look.LineHeight)
			} else if past > 0 {
				f.scroll += max(past, f.look.LineHeight)
			}
			f.limitScroll()
			w.Refresh()
			f.drag()
		})
	}
}

// SelectedRange implements gpui.InputHandler.
func (f *field) SelectedRange() gpui.Range { return f.doc.selected() }

// MarkedRange implements gpui.InputHandler.
func (f *field) MarkedRange() (gpui.Range, bool) { return f.doc.marked, f.doc.composing }

// Text implements gpui.InputHandler.
func (f *field) Text(r gpui.Range) (string, gpui.Range) {
	r = f.doc.clamp(r)
	if f.doc.secret {
		return strings.Repeat(string(bullet), r.End-r.Start), r
	}
	return f.doc.slice(r), r
}

// Replace implements gpui.InputHandler.
func (f *field) Replace(r *gpui.Range, s string) {
	f.act(func() {
		if r == nil {
			f.doc.insert(s)
		} else {
			f.doc.replace(*r, s)
		}
	})
}

// SetMarked implements gpui.InputHandler.
func (f *field) SetMarked(r *gpui.Range, s string, selected gpui.Range) {
	f.act(func() { f.doc.mark(r, s, selected) })
}

// Unmark implements gpui.InputHandler.
func (f *field) Unmark() { f.apply(f.doc.unmark) }

// BoundsForRange implements gpui.InputHandler.
func (f *field) BoundsForRange(r gpui.Range) scene.Bounds {
	r = f.doc.clamp(r)
	if f.reveal {
		f.layout()
		f.follow()
	}
	if f.multiple() {
		return f.boundsInRows(r)
	}
	b, end := f.caret(r.Start), f.caret(r.End)
	b.X, b.W = min(b.X, end.X), max(b.X-end.X, end.X-b.X)
	return b
}

// IndexForPoint implements gpui.InputHandler.
func (f *field) IndexForPoint(p scene.Point) int {
	index, _ := f.indexAt(p)
	return index
}

// movements maps the commands that move by a unit of the text.
var movements = map[gpui.EditCommand]movement{
	gpui.MoveBackward: {character, false}, gpui.MoveForward: {character, true},
	gpui.MoveWordBackward: {word, false}, gpui.MoveWordForward: {word, true},
	gpui.MoveUp: {textEdge, false}, gpui.MoveDown: {textEdge, true},
	gpui.MoveToLineStart: {lineEdge, false}, gpui.MoveToLineEnd: {lineEdge, true},
	gpui.MoveToParagraphStart: {paragraphEdge, false}, gpui.MoveToParagraphEnd: {paragraphEdge, true},
	gpui.MoveToTextStart: {textEdge, false}, gpui.MoveToTextEnd: {textEdge, true},
}

// sideways maps the commands that move by the screen. The unit's direction holds
// for a line that runs from left to right.
var sideways = map[gpui.EditCommand]movement{
	gpui.MoveLeft: {character, false}, gpui.MoveRight: {character, true},
	gpui.MoveWordLeft: {word, false}, gpui.MoveWordRight: {word, true},
	gpui.MoveToLineLeft: {lineEdge, false}, gpui.MoveToLineRight: {lineEdge, true},
}

var deletions = map[gpui.EditCommand]movement{
	gpui.DeleteBackward: {character, false}, gpui.DeleteForward: {character, true},
	gpui.DeleteWordBackward: {word, false}, gpui.DeleteWordForward: {word, true},
	gpui.DeleteToLineStart: {lineEdge, false}, gpui.DeleteToLineEnd: {lineEdge, true},
	gpui.DeleteToParagraphStart: {paragraphEdge, false}, gpui.DeleteToParagraphEnd: {paragraphEdge, true},
}

// Edit implements gpui.EditHandler.
func (f *field) Edit(c gpui.EditCommand) bool {
	extend := c&gpui.Selecting != 0
	if f.multiple() {
		if c == gpui.InsertNewline || c == gpui.InsertLineBreak {
			f.newLine()
			return !f.doc.readOnly
		}
		if f.editRows(c) {
			return true
		}
	}
	if m, ok := movements[c&^gpui.Selecting]; ok {
		f.act(func() { f.doc.move(m, extend) })
		return true
	}
	if m, ok := sideways[c&^gpui.Selecting]; ok {
		f.act(func() { f.moveSideways(m, extend) })
		return true
	}
	if m, ok := deletions[c]; ok {
		f.act(func() { f.doc.remove(m) })
		return true
	}
	if c == gpui.InsertNewline && f.onSubmit != nil {
		submit := f.onSubmit
		f.act(f.doc.unmark)
		if !f.disabled && f.w.InputHandler() != nil { // the change handler can have removed the input
			submit(f.doc.String(), f.w, f.cx)
		}
		return true
	}
	return false
}

// moveSideways moves the caret by the screen. A single character is the next one
// that the user sees; other units follow the main direction of the line.
func (f *field) moveSideways(m movement, extend bool) {
	f.doc.settle()
	f.layout()
	if m.unit == character && (extend || f.doc.anchor == f.doc.head) {
		var to int
		if f.multiple() {
			to = f.rows.beside(f.caretRow(), f.doc.head, m.forward)
		} else {
			to = f.index(f.line.beside(f.place(f.doc.head), m.forward))
		}
		if f.doc.extend(to); !extend {
			f.doc.anchor = to
		}
		return
	}
	if f.multiple() {
		m.forward = m.forward != f.rows.row(f.caretRow()).RightToLeft()
	} else {
		m.forward = m.forward != f.line.rightToLeft()
	}
	f.doc.move(m, extend)
}

// inputContent draws the text of an input and connects it to the keyboard and to
// the mouse.
type inputContent struct {
	f      *field
	width  *float32 // in the last frame
	bounds scene.Bounds
	hitbox gpui.Hitbox
}

// RequestLayout implements gpui.Element.
func (c *inputContent) RequestLayout(w *gpui.Window, _ *gpui.App) gpui.LayoutID {
	c.f.look = w.TextStyle()
	s := gpui.DefaultLayoutStyle()
	if c.f.multiple() {
		s.Size[0] = gpui.Rel(1)
		return w.LayoutLeaf(&s, c.f)
	}
	s.Size = [2]gpui.Length{gpui.Rel(1), gpui.Px(c.f.look.LineHeight)}
	return w.Layout(&s, nil)
}

// Prepaint implements gpui.Element.
func (c *inputContent) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	f := c.f
	resized, was := *c.width != b.W, f.shown
	*c.width, c.bounds, f.bounds = b.W, b, b
	f.layout()
	fonts := w.TextSystem().Fonts()
	moved := f.fonts != fonts
	f.fonts = fonts
	if !f.multiple() {
		width := f.line.width()
		f.line.visible(f.scroll, f.scroll+b.W, func(chunk, *text.Line) {})
		moved = moved || f.line.width() != width
	}
	if f.shown.style != was.style || f.shown.secret != was.secret || moved {
		f.reveal = f.reveal || f.seen
	}
	f.reveal = f.reveal || resized && f.seen
	revealed := f.reveal
	f.follow()
	if f.hasFocus {
		at := f.caret(f.doc.head)
		f.seen = revealed || b.X <= at.X && at.X <= b.X+b.W && b.Y < at.Y+at.H && at.Y < b.Y+b.H
	}
	if now := (caretSpace{b, f.scroll}); f.hasFocus && f.told != now {
		f.told = now
		cx.Dispatch(func(*gpui.App) { w.Platform().InvalidateCaret() })
	}
	c.hitbox = w.InsertHitbox(b, gpui.HitboxNormal)
}

// Paint implements gpui.Element.
func (c *inputContent) Paint(w *gpui.Window, _ *gpui.App, b scene.Bounds) {
	f, d := c.f, c.f.doc
	f.bounds = b // another element can show the same field
	f.layout()
	if !f.disabled {
		w.WatchFocus(f.focus, f.focusChanged)
		w.HandleInput(f.focus, f)
		c.listen(w)
	}
	w.WithMask(b, func() {
		ink := w.TextStyle().Color
		active := f.hasFocus && w.IsActive()
		fill := neutral
		if active {
			fill = ThemeOf(f.cx).Selection
		}
		if f.multiple() {
			f.paintRows(w, fill, ink)
		} else {
			f.paintLine(w, fill, ink)
		}
		if active && d.anchor == d.head && !d.readOnly {
			if !f.caretOff {
				w.PaintQuad(gpui.Quad{Bounds: f.caret(d.head), Fill: gpui.Solid(ThemeOf(f.cx).Accent)})
			}
			if f.stopBlink == nil {
				f.stopBlink = w.After(blink, func(w *gpui.Window, _ *gpui.App) {
					f.stopBlink, f.caretOff = nil, !f.caretOff
					w.Refresh()
				})
			}
		} else {
			f.stopBlinking()
		}
	})
}

// paintLine draws the text of one line, the selection behind it, and the line
// below unfinished text.
func (f *field) paintLine(w *gpui.Window, selection, ink gpui.Color) {
	b, d := f.bounds, f.doc
	if r := d.selected(); f.hasFocus && r.Start < r.End {
		for _, v := range f.line.selection(nil, f.place(r.Start), f.place(r.End)) {
			w.PaintQuad(gpui.Quad{Bounds: scene.Bounds{X: f.left() + v.Left, Y: b.Y, W: v.Right - v.Left, H: b.H}, Fill: gpui.Solid(selection)})
		}
	}
	left := f.left()
	if len(d.text) == 0 && f.placeholder != "" {
		l := w.TextSystem().Shape(f.placeholder, f.look.Style)
		x := b.X + max(b.W-l.Width-caretWidth, 0)*f.look.Align
		w.PaintText(l, x, baseline(b, l), ink.Opacity(0.4))
	}
	width := f.line.width()
	f.line.visible(b.X-left, b.X+b.W-left, func(c chunk, l *text.Line) {
		w.PaintText(l, left+c.x, baseline(b, l), ink)
	})
	if f.line.width() != width {
		f.reveal = f.reveal || f.seen
		w.Refresh()
	}
	if d.composing {
		l := w.TextSystem().Shape("", f.look.Style)
		for _, v := range f.line.selection(nil, f.place(d.marked.Start), f.place(d.marked.End)) {
			w.PaintTextLine(scene.Point{X: left + v.Left, Y: baseline(b, l) + 2}, v.Right-v.Left, 1, ink, false)
		}
	}
}

func baseline(b scene.Bounds, l *text.Line) float32 {
	return b.Y + (b.H-l.Ascent-l.Descent)/2 + l.Ascent
}

func (c *inputContent) listen(w *gpui.Window) {
	f, hitbox := c.f, c.hitbox
	w.OnMouse(func(m gpui.MouseEvent, phase gpui.Phase, _ *gpui.Window, _ *gpui.App) {
		if phase != gpui.Capture || !f.dragging {
			return
		}
		switch m.Kind {
		case gpui.MouseDrag:
			f.mouse = m.Position
			f.drag()
		case gpui.MouseUp, gpui.MouseMove:
			f.endDrag()
		}
	})
	w.OnMouse(func(s gpui.ScrollEvent, phase gpui.Phase, w *gpui.Window, cx *gpui.App) {
		sideways := s.Delta.X*s.Delta.X > s.Delta.Y*s.Delta.Y
		if phase != gpui.Bubble || sideways == f.multiple() || f.overflow() == 0 || !hitbox.Hovered(w) {
			return
		}
		step := s.Delta.X
		if f.multiple() {
			step = s.Delta.Y
		}
		if !s.Precise {
			step *= f.look.LineHeight
		}
		before := f.scroll
		f.scroll -= step
		if f.limitScroll(); f.scroll == before && f.multiple() {
			return // at the edge, what is around the input scrolls
		}
		w.Refresh()
		cx.StopPropagation()
	})
}
