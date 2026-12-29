// Command shell shows the frame of a typical app: a sidebar, tabs, a grid of
// cards that adapts to the window's width, details, a menu, and shortcuts.
package main

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const detailsFrom = 800 // window width that has room for the details

var (
	background = RGB(0x0d0d0f)
	panel      = RGB(0x151518)
	raised     = RGB(0x1d1d21)
	hovered    = RGB(0x26262b)
	border     = RGB(0x2c2c32)
	text       = RGB(0xededf0)
	muted      = RGB(0x9a9aa5)
	accent     = RGB(0x5b7cfa)
	good       = RGB(0x3fb27f)
	waiting    = RGB(0xd9a441)
)

type agent struct {
	name, task string
	running    bool
	progress   int // percent
}

var agents = func() []agent {
	names := []string{"Atlas", "Beacon", "Cedar", "Delta", "Ember", "Fjord", "Grove", "Harbor"}
	tasks := []string{"Fix the login test", "Sửa lỗi gõ tiếng Việt", "Review the layout code", "Write release notes"}
	list := make([]agent, 24)
	for i := range list {
		list[i] = agent{names[i*5%8] + " " + strconv.Itoa(i+1), tasks[i%4], i%3 != 2, (i*37 + 20) % 101}
	}
	return list
}()

var (
	projects = []string{"gogpui", "agent-app", "website", "notes"}
	tabs     = []string{"Agents", "Changes", "Logs"}
)

// ToggleSidebar shows or hides the sidebar.
type ToggleSidebar struct{}

type shell struct {
	focus              FocusHandle
	scroll             ScrollHandle
	sidebar, menu      bool
	byName             bool
	project, tab, card int
}

func newShell(w *Window, cx *Context[shell]) shell {
	cx.BindKeys(Bind("cmd-b", ToggleSidebar{}, "Shell"))
	s := shell{focus: cx.FocusHandle(), scroll: NewScrollHandle(), sidebar: true}
	s.focus.Focus(w)
	return s
}

// set returns a click handler that changes the view.
func set(cx *Context[shell], f func(s *shell)) func(ClickEvent, *Window, *App) {
	return Listener(cx, func(s *shell, _ ClickEvent, _ *Window, cx *Context[shell]) {
		f(s)
		cx.Notify()
	})
}

func (s *shell) Render(w *Window, cx *Context[shell]) Element {
	return Div().KeyContext("Shell").TrackFocus(s.focus).
		OnAction(Listener(cx, func(s *shell, _ ToggleSidebar, _ *Window, cx *Context[shell]) {
			s.sidebar = !s.sidebar
			cx.Notify()
		})).
		SizeFull().FlexCol().Bg(background).TextColor(text).TextSize(13).
		Child(Div().Flex1().FlexRow().
			When(s.sidebar, func(d *DivElement) { d.Child(s.renderSidebar(cx)) }).
			Child(Div().Flex1().FlexCol().
				Child(s.renderTabs(cx)).
				Child(s.renderGrid(cx))).
			When(w.Size().W >= detailsFrom, func(d *DivElement) { d.Child(s.renderDetails()) })).
		Child(s.renderStatus())
}

func (s *shell) renderSidebar(cx *Context[shell]) Element {
	d := Div().ID("sidebar").W(180).ShrinkNone().FlexCol().Gap(2).P(8).Bg(panel).BorderR(1).BorderColor(border).
		Child(Div().Px(8).Py(6).TextXs().TextColor(muted).Child(Text("Projects")))
	for i, name := range projects {
		d.Child(Div().ID("project", i).Px(8).Py(6).Rounded(6).CursorPointer().
			When(i == s.project, func(d *DivElement) { d.Bg(accent.Opacity(0.25)) }).
			When(i != s.project, func(d *DivElement) {
				d.TextColor(muted).Hover(func(s *StyleBuilder) { s.Bg(hovered).TextColor(text) })
			}).
			OnClick(set(cx, func(s *shell) { s.project = i })).
			Child(Text(name)))
	}
	return d
}

func (s *shell) renderTabs(cx *Context[shell]) Element {
	d := Div().ID("tabs").H(40).ShrinkNone().FlexRow().ItemsCenter().Gap(4).Px(12).BorderB(1).BorderColor(border)
	for i, name := range tabs {
		d.Child(Div().ID("tab", i).Px(10).Py(5).Rounded(6).CursorPointer().
			When(i == s.tab, func(d *DivElement) { d.Bg(raised) }).
			When(i != s.tab, func(d *DivElement) {
				d.TextColor(muted).Hover(func(s *StyleBuilder) { s.TextColor(text) })
			}).
			OnClick(set(cx, func(s *shell) { s.tab = i })).
			Child(Text(name)))
	}
	return d.Child(Div().Flex1()).Child(s.renderMenu(cx))
}

func (s *shell) renderMenu(cx *Context[shell]) Element {
	entry := func(id, label string, byName bool) Element {
		return Div().ID(id).Px(10).Py(6).Rounded(4).CursorPointer().
			Hover(func(s *StyleBuilder) { s.Bg(accent) }).
			OnClick(set(cx, func(s *shell) { s.byName, s.menu = byName, false })).
			Child(Text(label))
	}
	return Div().FlexCol().
		Child(Div().ID("menu").Px(10).Py(5).Rounded(6).Border(1).BorderColor(border).CursorPointer().
			Hover(func(s *StyleBuilder) { s.Bg(hovered) }).
			OnClick(set(cx, func(s *shell) { s.menu = true })).
			Child(Text("Sort"))).
		When(s.menu, func(d *DivElement) {
			d.Child(Deferred(Anchored().SnapToWindow(8).Child(
				Div().ID("menu-list").Occlude().W(150).Mt(4).P(4).FlexCol().
					Bg(raised).Border(1).BorderColor(border).Rounded(8).ShadowLg().
					OnMouseDownOut(Listener(cx, func(s *shell, _ MouseEvent, _ *Window, cx *Context[shell]) {
						s.menu = false
						cx.Notify()
					})).
					Child(entry("newest", "Newest first", false)).
					Child(entry("sort", "By name", true)))))
		})
}

func (s *shell) renderGrid(cx *Context[shell]) Element {
	order := make([]int, len(agents))
	for i := range order {
		order[i] = i
	}
	if s.byName {
		slices.SortFunc(order, func(a, b int) int { return cmp.Compare(agents[a].name, agents[b].name) })
	}
	d := Div().ID("grid").Flex1().OverflowYScroll().TrackScroll(s.scroll).
		FlexRow().Wrap().ContentStart().Gap(12).P(12)
	for _, i := range order {
		d.Child(s.renderCard(cx, i))
	}
	return d
}

func (s *shell) renderCard(cx *Context[shell], i int) Element {
	a := agents[i]
	return Div().ID("card", i).Basis(191).Grow().FlexCol().Gap(6).P(12).
		Bg(panel).Border(1).BorderColor(border).Rounded(8).CursorPointer().
		Hover(func(s *StyleBuilder) { s.Bg(raised) }).
		When(i == s.card, func(d *DivElement) { d.BorderColor(accent) }).
		OnClick(set(cx, func(s *shell) { s.card = i })).
		Tooltip(func(*Window, *App) Element {
			return Div().Px(8).Py(4).Rounded(6).Bg(hovered).Border(1).BorderColor(border).
				TextColor(text).TextXs().Child(Text(a.task))
		}).
		Child(Div().FlexRow().ItemsCenter().Gap(8).
			Child(status(a)).
			Child(Text(a.name))).
		Child(Div().TextColor(muted).TextXs().Child(Text(a.task))).
		Child(progress(a))
}

func status(a agent) Element {
	color := waiting
	if a.running {
		color = good
	}
	return Div().Size(8).ShrinkNone().RoundedFull().Bg(color)
}

func progress(a agent) Element {
	return Div().H(4).RoundedFull().Bg(border).
		Child(Div().HFull().W(Rel(float32(a.progress) / 100)).RoundedFull().Bg(accent))
}

func (s *shell) renderDetails() Element {
	a := agents[s.card]
	state := "Waiting"
	if a.running {
		state = "Running"
	}
	return Div().ID("details").W(200).ShrinkNone().FlexCol().Gap(10).P(14).Bg(panel).BorderL(1).BorderColor(border).
		Child(Div().TextLg().Child(Text(a.name))).
		Child(Div().FlexRow().ItemsCenter().Gap(8).Child(status(a)).Child(Text(state))).
		Child(Div().TextColor(muted).Child(Text(a.task))).
		Child(progress(a)).
		Child(Div().TextColor(muted).TextXs().Child(Text(strconv.Itoa(a.progress) + "% done")))
}

func (s *shell) renderStatus() Element {
	running := 0
	for _, a := range agents {
		if a.running {
			running++
		}
	}
	return Div().ID("status").H(26).ShrinkNone().FlexRow().ItemsCenter().JustifyBetween().Px(12).
		Bg(panel).BorderT(1).BorderColor(border).TextXs().TextColor(muted).
		Child(Text(strconv.Itoa(running) + " of " + strconv.Itoa(len(agents)) + " running in " + projects[s.project])).
		Child(Text("⌘B sidebar"))
}

var size = scene.Size{W: 1200, H: 760}

func main() { demo.Run("Shell", size, newShell) }
