package ui

import (
	"slices"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	popoverGap    = 4 // points between a popover and what opens it
	windowMargin  = 8
	popoverShadow = 0.22
)

// Popover shows a trigger that opens a box with content below it, or above it where
// there is no room. A click on the trigger opens and closes it. It also closes on
// Escape, on a press elsewhere, when something outside it gets the focus, when the window
// loses the keyboard, and when the content calls close. The focus goes to the first text
// field of the content, and returns to where it was in the end. The trigger can be a Button.
func Popover(id string, trigger gpui.Element, content func(close func(), w *gpui.Window, cx *gpui.App) gpui.Element) gpui.Element {
	p := gpui.NewElement[popoverElement]()
	p.id, p.trigger, p.content = id, trigger, content
	return p
}

// popoverElement is the element of Popover and Menu.
type popoverElement struct {
	id       string
	trigger  gpui.Element
	content  func(close func(), w *gpui.Window, cx *gpui.App) gpui.Element // nil for a Menu
	entries  []gpui.MenuEntry
	state    *popoverState
	box      *gpui.DivElement
	anchored *gpui.AnchoredElement // nil while it is closed
}

// popoverState stays with the ID of a popover.
type popoverState struct {
	open     bool
	isNew    bool             // its content was not shown yet
	focus    gpui.FocusHandle // of the content
	before   gpui.FocusHandle // which had the focus
	trigger  scene.Bounds
	disabled bool            // the trigger
	panels   []scene.Bounds  // of the content, and of submenus
	inner    []*popoverState // that are open inside the content
	menu     menuState
	appeared bool // in the window that has the keyboard
	all      *openPopovers
	window   *gpui.Window // which shows it

	// What the last frame got, for functions that are made once.
	isMenu  bool
	entries []gpui.MenuEntry
	onClick func(*gpui.Window, *gpui.App) // of the trigger
	accent  gpui.Color
	click   func(*gpui.Window, *gpui.App)
	press   func(gpui.ClickEvent, *gpui.Window, *gpui.App)
	ring    func(*gpui.StyleBuilder)
}

func newPopoverState(cx *gpui.App) *popoverState {
	s := &popoverState{focus: cx.FocusHandle()}
	s.click = func(w *gpui.Window, cx *gpui.App) {
		before := w.Focused()
		if s.onClick != nil {
			s.onClick(w, cx)
		}
		if s.open {
			s.close(w)
		} else {
			s.show(before, w, cx)
		}
	}
	s.press = func(_ gpui.ClickEvent, w *gpui.Window, cx *gpui.App) { s.click(w, cx) }
	s.ring = func(b *gpui.StyleBuilder) { focusRing(b, s.accent) }
	return s
}

// popoverHolder closes a popover that is missing from a frame.
type popoverHolder struct{ *popoverState }

// Dropped is called by the window.
func (s *popoverHolder) Dropped(w *gpui.Window, _ *gpui.App) {
	if s.open {
		s.hide()
		if w.FocusMissing() {
			s.before.Restore(w)
		}
	}
}

// openPopovers is an application's global that leads from a popover to those inside.
type openPopovers struct {
	around *popoverState
	open   []*popoverState // the outer ones first
}

// DismissPopovers closes the popovers and menus of a window and gives the focus back. The
// toolbar of pkg/ui/appkit calls it, whose presses do not reach the window's elements.
func DismissPopovers(w *gpui.Window, cx *gpui.App) {
	if o := gpui.Global[openPopovers](cx); o != nil {
		for _, s := range slices.Clone(o.open) {
			if s.window == w {
				s.close(w)
			}
		}
	}
}

// hide marks the content as closed.
func (s *popoverState) hide() {
	s.open = false
	s.all.open = slices.DeleteFunc(s.all.open, func(o *popoverState) bool { return o == s })
}

// closePopover is bound to Escape inside a popover, which takes it from the actions
// around it.
type closePopover struct{}

func (s *popoverState) show(before gpui.FocusHandle, w *gpui.Window, cx *gpui.App) {
	if gpui.Global[openPopovers](cx) == nil {
		gpui.SetGlobal(cx, openPopovers{})
		cx.OnWindowClosed(func(cx *gpui.App) {
			o, windows := gpui.Global[openPopovers](cx), cx.Windows()
			o.open = slices.DeleteFunc(o.open, func(s *popoverState) bool { return !slices.Contains(windows, s.window) })
		})
		bindKeys(cx)
	}
	s.open, s.isNew, s.appeared, s.before = true, true, w.IsActive(), before
	s.all, s.window = gpui.Global[openPopovers](cx), w
	s.all.open = append(s.all.open, s)
	if s.isMenu {
		before.Restore(w) // whose actions the menu offers
		s.menu = menuState{levels: []*menuLevel{newLevel(s.entries, w)}}
	}
	s.focus.Focus(w)
	w.Refresh()
}

// close hides the content and gives the focus back, unless it has moved to something
// else.
func (s *popoverState) close(w *gpui.Window) {
	if s.open {
		s.hide()
		if s.focus.ContainsFocused(w) || w.FocusMissing() {
			s.before.Restore(w)
		}
		w.Refresh()
	}
}

// contains reports whether a point is on the content or on that of a popover inside.
func (s *popoverState) contains(p scene.Point) bool {
	for _, b := range s.panels {
		if b.Contains(p) {
			return true
		}
	}
	for _, in := range s.inner {
		if in.open && in.contains(p) {
			return true
		}
	}
	return false
}

// pressElsewhere closes the content. A press that gives the focus to something else
// keeps it there.
func (s *popoverState) pressElsewhere(m gpui.MouseEvent, w *gpui.Window, cx *gpui.App) {
	if !s.open || s.contains(m.Position) || s.trigger.Contains(m.Position) && m.Button == 0 && !s.disabled { // the click will close it
		return
	}
	s.hide()
	w.Refresh()
	s.returnFocus(w, cx)
}

// returnFocus gives the focus back soon, unless it moves before that.
func (s *popoverState) returnFocus(w *gpui.Window, cx *gpui.App) {
	serial := w.FocusSerial()
	cx.Dispatch(func(*gpui.App) {
		if !s.open && w.FocusSerial() == serial {
			s.before.Restore(w)
		}
	})
}

// leave closes the content once something else has the focus, which keeps it. If the
// control with the focus went away, the content takes the keys.
func (s *popoverState) leave(w *gpui.Window) {
	switch {
	case !s.open || s.focus.ContainsFocused(w):
	case w.FocusMissing():
		if !slices.ContainsFunc(s.inner, func(in *popoverState) bool { return in.open }) { // which takes them
			s.focus.Focus(w)
		}
	default:
		s.hide()
		w.Refresh()
	}
}

// tab moves the focus among the controls of the content, or to another entry.
func (s *popoverState) tab(step int, w *gpui.Window) {
	switch {
	case s.isMenu:
		s.menu.levels[len(s.menu.levels)-1].move(step)
		w.Refresh()
	case step > 0:
		s.focus.FocusNext(w)
	default:
		s.focus.FocusPrev(w)
	}
}

func (s *popoverState) key(e gpui.KeyEvent, w *gpui.Window, cx *gpui.App) {
	switch {
	case !s.open:
	case s.isMenu && e.Modifiers == 0 && s.menuKey(e, w):
		cx.StopPropagation()
	case e.Modifiers&^gpui.ModShift == 0 && e.Key != "enter" && e.Key != "space" && w.InputHandler() == nil:
		cx.StopPropagation() // the elements around the trigger have no use for it
	}
}

// layer returns the content in its box.
func (s *popoverState) layer(content gpui.Element, cx *gpui.App) *gpui.DivElement {
	late := func(_ gpui.MouseEvent, w *gpui.Window, _ *gpui.App) {
		if !s.open { // the next frame hides it
			w.PreventDefault()
		}
	}
	return panelBox(cx).ID("popover").Role(gpui.RoleDialog).TrackFocus(s.focus).
		OnMouseDown(0, late).OnMouseDown(1, late).OnMouseDownOut(s.pressElsewhere).OnKeyDown(s.key).
		KeyContext("Popover").OnAction(func(_ closePopover, w *gpui.Window, _ *gpui.App) { s.close(w) }).
		OnAction(func(_ gpui.FocusNext, w *gpui.Window, _ *gpui.App) { s.tab(1, w) }).
		OnAction(func(_ gpui.FocusPrev, w *gpui.Window, _ *gpui.App) { s.tab(-1, w) }).
		Child(content)
}

// RequestLayout implements gpui.Element.
func (p *popoverElement) RequestLayout(w *gpui.Window, cx *gpui.App) gpui.LayoutID {
	s := gpui.ElementState(w, gpui.ElementID{Name: p.id}, func() popoverHolder { return popoverHolder{newPopoverState(cx)} }).popoverState
	p.state = s
	s.isMenu, s.entries, s.onClick, s.accent, s.disabled = p.content == nil, p.entries, nil, ThemeOf(cx).Accent, false
	if s.open && s.appeared && !w.IsActive() {
		s.hide()
		s.returnFocus(w, cx)
	}
	s.appeared = s.appeared || s.open && w.IsActive()
	p.box = gpui.Div().ID(p.id).ShrinkNone()
	if b, ok := p.trigger.(*ButtonElement); ok {
		s.onClick, s.disabled = b.onClick, b.blocked
		b.held, b.onClick = s.open, s.click
	} else {
		p.box.TabStop(true).OnMouseDown(0, keepFocus).OnClick(s.press).FocusVisible(s.ring)
	}
	p.box.Child(p.trigger)
	if s.open {
		serial := w.FocusSerial()
		cx.Dispatch(func(*gpui.App) { // once this frame tells where the focus is
			if w.FocusSerial() == serial {
				s.leave(w)
			}
		})
		if o := gpui.Global[openPopovers](cx); o.around != nil {
			o.around.inner = append(o.around.inner, s)
		}
		var content gpui.Element
		if s.isMenu {
			content = s.menuPanel(0, w, cx)
		} else {
			content = gpui.Div().P(gpui.Px(ThemeOf(cx).Spacing + 4)).Child(p.content(func() { s.close(w) }, w, cx))
			if s.isNew {
				cx.Dispatch(func(*gpui.App) { // once the content is shown
					if s.open && s.focus.IsFocused(w) {
						s.focus.FocusInput(w)
					}
				})
			}
		}
		s.isNew = false
		s.panels = s.panels[:0]
		p.anchored = gpui.Anchored().Offset(scene.Point{Y: popoverGap}).SnapToWindow(windowMargin).Child(newPanel(s, s.layer(content, cx)))
		p.box.Child(gpui.Deferred(p.anchored).Priority(1))
	}
	return p.box.RequestLayout(w, cx)
}

// Prepaint implements gpui.Element.
func (p *popoverElement) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	p.state.trigger = b
	if p.anchored != nil {
		p.anchored.Attach(b, gpui.BottomLeft)
	}
	p.box.Prepaint(w, cx, b)
}

// Paint implements gpui.Element.
func (p *popoverElement) Paint(w *gpui.Window, cx *gpui.App, b scene.Bounds) { p.box.Paint(w, cx, b) }

// panelBox returns the box of a popover or menu.
func panelBox(cx *gpui.App) *gpui.DivElement {
	t := ThemeOf(cx)
	return gpui.Div().Occlude().Bg(t.Raised).Rounded(t.Radius + 3).Border(1).BorderColor(t.Border).
		Shadow(gpui.BoxShadow{Color: gpui.Black.Opacity(popoverShadow), Offset: scene.Point{Y: 6}, Blur: 9}).
		TextColor(t.Text).TextSize(t.TextSize).FontFamily(t.Font).CursorDefault()
}

// panel tells a popover where a part of its content is.
type panel struct {
	gpui.Element
	state *popoverState
}

func newPanel(s *popoverState, content gpui.Element) *panel {
	p := gpui.NewElement[panel]()
	p.Element, p.state = content, s
	return p
}

// inside calls f, in which popovers know that they are inside this one.
func (p *panel) inside(cx *gpui.App, f func()) {
	o := gpui.Global[openPopovers](cx)
	outer := o.around
	o.around = p.state
	f()
	o.around = outer
}

// RequestLayout implements gpui.Element.
func (p *panel) RequestLayout(w *gpui.Window, cx *gpui.App) (id gpui.LayoutID) {
	p.state.inner = p.state.inner[:0]
	p.inside(cx, func() { id = p.Element.RequestLayout(w, cx) })
	return id
}

// Prepaint implements gpui.Element.
func (p *panel) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	p.state.panels = append(p.state.panels, b)
	p.inside(cx, func() { p.Element.Prepaint(w, cx, b) })
}
