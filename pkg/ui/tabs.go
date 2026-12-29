package ui

import (
	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Tab is one of the Tabs.
type Tab struct {
	Label    string
	Dot      bool // marks news, such as unsaved changes
	Closable bool
}

// TabsElement is a row of tabs. It scrolls when there are too many, and keeps the
// selected one in view.
type TabsElement struct {
	gpui.Element
	id       string
	selected int
	tabs     []Tab
	onSelect func(i int, w *gpui.Window, cx *gpui.App)
	onClose  func(i int, w *gpui.Window, cx *gpui.App)
}

// Tabs returns a row of tabs. The app keeps which one is selected, and shows the
// content. While the row has the focus, the arrow keys select.
func Tabs(id string, selected int, tabs ...Tab) *TabsElement {
	t := gpui.NewElement[TabsElement]()
	t.id, t.selected, t.tabs, t.Element = id, selected, tabs, gpui.Once(t)
	return t
}

// OnSelect sets a function that is called when the user chooses another tab.
func (t *TabsElement) OnSelect(f func(i int, w *gpui.Window, cx *gpui.App)) *TabsElement {
	t.onSelect = f
	return t
}

// OnClose sets a function that is called when the user closes a tab.
func (t *TabsElement) OnClose(f func(i int, w *gpui.Window, cx *gpui.App)) *TabsElement {
	t.onClose = f
	return t
}

// tabsState keeps the functions of the tabs, so that a frame creates none.
type tabsState struct {
	TabsElement // of the last frame
	theme       Theme
	scroll      gpui.ScrollHandle
	shown       int    // the number of tabs in the last frame
	label       string // of the selected one
	place       scene.Bounds
	width       float32
	inView      bool // the selected tab, in the last frame
	each        []*tabState

	whenHovered, whenPointed, whenOver, whenFocused func(*gpui.StyleBuilder)
}

type tabState struct {
	label, closeLabel string
	press             func(gpui.MouseEvent, *gpui.Window, *gpui.App)
	close             func(gpui.ClickEvent, *gpui.Window, *gpui.App)
}

func newTabsState() *tabsState {
	s := &tabsState{scroll: gpui.NewScrollHandle()}
	s.selected = -1
	s.whenHovered = func(b *gpui.StyleBuilder) { b.Bg(s.theme.Hover) }
	s.whenPointed = func(b *gpui.StyleBuilder) { b.Bg(s.theme.Pressed) }
	s.whenOver = func(b *gpui.StyleBuilder) { b.Opacity(1) }
	s.whenFocused = func(b *gpui.StyleBuilder) { focusRing(b, s.theme.Accent) }
	return s
}

// state returns what stays with tab i.
func (s *tabsState) state(i int) *tabState {
	for k := len(s.each); k <= i; k++ {
		s.each = append(s.each, &tabState{
			press: func(m gpui.MouseEvent, w *gpui.Window, cx *gpui.App) {
				keepFocus(m, w, cx)
				s.choose(k, w, cx)
			},
			close: func(_ gpui.ClickEvent, w *gpui.Window, cx *gpui.App) {
				if s.onClose != nil && k < len(s.tabs) {
					s.onClose(k, w, cx)
				}
			},
		})
	}
	return s.each[i]
}

func (s *tabsState) choose(i int, w *gpui.Window, cx *gpui.App) {
	if i >= 0 && i < len(s.tabs) && i != s.selected && s.onSelect != nil {
		s.onSelect(i, w, cx)
	}
}

func (s *tabsState) key(e gpui.KeyEvent, w *gpui.Window, cx *gpui.App) {
	if e.Modifiers != 0 {
		return
	}
	switch e.Key {
	case "left":
		s.choose(s.selected-1, w, cx)
	case "right":
		s.choose(s.selected+1, w, cx)
	case "home":
		s.choose(0, w, cx)
	case "end":
		s.choose(len(s.tabs)-1, w, cx)
	default:
		return
	}
	cx.StopPropagation()
}

// follow scrolls to the selected tab if it is another one, or if tabs were added.
func (s *tabsState) follow(t *TabsElement) {
	label := ""
	if t.selected >= 0 && t.selected < len(t.tabs) {
		label = t.tabs[t.selected].Label
	}
	moved := t.selected != s.selected
	if len(t.tabs) < s.shown { // the same tab can have another number now
		moved = label != s.label
	}
	if (moved || len(t.tabs) > s.shown) && t.selected >= 0 {
		s.scroll.ScrollToItem(t.selected)
	}
	s.shown, s.label = len(t.tabs), label
}

// tabRow keeps the selected tab in view when the row becomes narrower.
type tabRow struct {
	gpui.Element
	state *tabsState
}

// Prepaint implements gpui.Element.
func (r *tabRow) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	s := r.state
	if b.W != s.width && s.inView {
		s.scroll.ScrollToItem(s.selected)
	}
	s.width, s.place = b.W, scene.Bounds{}
	r.Element.Prepaint(w, cx, b)
	s.inView = s.place.W > 0 && s.place.X > b.X-1 && s.place.X+s.place.W < b.X+b.W+1
}

// selectedTab tells where the selected tab is.
type selectedTab struct {
	gpui.Element
	state *tabsState
}

// Prepaint implements gpui.Element.
func (t *selectedTab) Prepaint(w *gpui.Window, cx *gpui.App, b scene.Bounds) {
	t.state.place = b
	t.Element.Prepaint(w, cx, b)
}

// Render implements gpui.Component.
func (t *TabsElement) Render(w *gpui.Window, cx *gpui.App) gpui.Element {
	theme := ThemeOf(cx)
	s := *gpui.ElementState(w, gpui.ElementID{Name: t.id}, newTabsState)
	s.follow(t)
	s.TabsElement, s.theme = *t, theme
	s.Element = nil // which lives only for a frame
	inner := gpui.Div().ID("tabs").Flex().ItemsCenter().Gap(gpui.Px(2)).OverflowXScroll().TrackScroll(s.scroll)
	for i, tab := range t.tabs {
		if d := s.tab(i, tab); i == t.selected {
			e := gpui.NewElement[selectedTab]()
			e.Element, e.state = d, s
			inner.Child(e)
		} else {
			inner.Child(d)
		}
	}
	row := gpui.NewElement[tabRow]()
	row.Element, row.state = inner, s
	return gpui.Div().ID(t.id).Role(gpui.RoleTabList).MinW(gpui.Px(0)).P(gpui.Px(2)).Rounded(theme.Radius+2).
		Border(1).BorderColor(gpui.Transparent).TextSize(theme.TextSize).FontFamily(theme.Font).
		TabStop(true).OnMouseDown(0, keepFocus).OnKeyDown(s.key).FocusVisible(s.whenFocused).Child(row)
}

func (s *tabsState) tab(i int, tab Tab) *gpui.DivElement {
	theme, st := &s.theme, s.state(i)
	d := gpui.Div().ID("tab", i).Role(gpui.RoleTab).Label(tab.Label).Group("tab").Flex().ItemsCenter().Gap(gpui.Px(6)).
		H(gpui.Px(theme.ControlHeight-2)).MaxW(gpui.Px(220)).Px(gpui.Px(10)).ShrinkNone().Rounded(theme.Radius).CursorDefault().
		OnMouseDown(0, st.press)
	if i == s.selected {
		d.Bg(theme.Pressed).TextColor(theme.Text)
	} else {
		d.TextColor(theme.Muted).Hover(s.whenHovered)
	}
	if tab.Dot {
		d.Child(gpui.Div().Size(gpui.Px(6)).ShrinkNone().RoundedFull().Bg(theme.Accent))
	}
	d.Child(gpui.Div().MinW(gpui.Px(0)).Truncate().Child(gpui.Text(tab.Label)))
	if tab.Closable {
		if st.label != tab.Label || st.closeLabel == "" {
			st.label, st.closeLabel = tab.Label, "Close "+tab.Label
		}
		x := gpui.Div().ID("close").Role(gpui.RoleButton).Label(st.closeLabel).Size(gpui.Px(16)).Mr(gpui.Px(-4)).ShrinkNone().
			Flex().ItemsCenter().JustifyCenter().Rounded(4).Hover(s.whenPointed).
			OnMouseDown(0, keepFocus).OnClick(st.close).Child(gpui.SVGBytes(closeIcon).Size(gpui.Px(10)))
		if i != s.selected {
			x.Opacity(0).GroupHover("tab", s.whenOver)
		}
		d.Child(x)
	}
	return d
}
