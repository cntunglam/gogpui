package main

import (
	"fmt"
	"slices"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type (
	newChat       struct{}
	closeTab      struct{}
	nextTab       struct{}
	previousTab   struct{}
	stopReply     struct{}
	toggleSidebar struct{}
	showChat      struct{}
	showChanges   struct{}
	chooseModel   struct{ Index int }
)

const (
	sidebarWidth = 240
	columnWidth  = 760 // of messages
)

var models = []string{"Fast", "Balanced", "Thorough"}

const (
	sendIcon    = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><path d="M8 13V3.5M4 7.5L8 3.5L12 7.5" fill="none" stroke="black" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`
	stopIcon    = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect x="4" y="4" width="8" height="8" rx="1.5"/></svg>`
	endIcon     = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><path d="M8 3V12.5M4 8.5L8 12.5L12 8.5" fill="none" stroke="black" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`
	closedArrow = `<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12"><path d="M4.5 2.5L8 6L4.5 9.5" fill="none" stroke="black" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`
	openArrow   = `<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12"><path d="M2.5 4.5L6 8L9.5 4.5" fill="none" stroke="black" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`
)

var sendSVG, stopSVG, endSVG, closedSVG, openSVG = []byte(sendIcon), []byte(stopIcon), []byte(endIcon), []byte(closedArrow), []byte(openArrow)

// frame is what surrounds the page: the glass and the toolbar of the Mac.
type frame interface {
	height(cx *App) float32          // of the toolbar, which covers the page
	glass() Element                  // fills the sidebar
	show(changes, any bool, cx *App) // chooses the screen in the toolbar
}

// screen is what the page shows.
type screen struct {
	session *Session
	changes bool
	sidebar bool
}

// page is the content of the window.
type page struct {
	sessions []*Session // the newest first
	tabs     []*Session
	current  *Session // one of tabs, or nil if there is none
	changes  bool     // the changes are shown, and not the chat
	shown    screen   // in the last frame
	sidebar  bool
	list     Entity[ui.List] // of sessions
	frame    frame
	redraw   func()
	tick     func(w *Window) // called for each frame, for measuring; or nil
	window   *Window
	cx       *App
}

func newPage(w *Window, cx *Context[page]) page {
	self, app := cx.Entity(), cx.App
	p := page{sidebar: true, window: w, cx: app}
	p.redraw = func() { self.Update(app, func(_ *page, cx *Context[page]) { cx.Notify() }) }
	p.sessions = examples(app, func(s *Session) { self.Read(app).changed(s) })
	p.tabs, p.current = slices.Clone(p.sessions[:2]), p.sessions[0]
	p.list = ui.NewList(app, len(p.sessions), func(i int, _ bool, _ *Window, cx *App) Element { return self.Read(cx).sessionRow(i) })
	p.list.Read(app).RowHeight(30).
		OnSelect(func(i int, _ *Window, cx *App) { p := self.Read(cx); p.open(p.sessions[i]) }).
		OnOpen(func(i int, w *Window, cx *App) { self.Read(cx).current.input.Read(cx).FocusHandle().Focus(w) })
	p.list.Read(app).Select(0)
	p.current.input.Read(app).FocusHandle().Focus(w)
	return p
}

// changed is called when something happened in a session.
func (p *page) changed(s *Session) {
	if s == p.current {
		s.unread = false
	}
	p.redraw()
}

// open shows a session, in its tab if it has one.
func (p *page) open(s *Session) {
	if !slices.Contains(p.tabs, s) {
		p.tabs = append(p.tabs, s)
	}
	if p.current != s {
		p.current, p.changes = s, false
	}
	s.unread = false
	p.list.Read(p.cx).Select(slices.Index(p.sessions, s))
	p.redraw()
}

// close removes a tab, which ends the reply in it. The session stays in the sidebar.
func (p *page) close(i int) {
	s := p.tabs[i]
	s.Stop()
	p.tabs = slices.Delete(p.tabs, i, i+1)
	if s != p.current {
		p.redraw()
		return
	}
	if len(p.tabs) == 0 {
		p.current, p.changes = nil, false
		p.list.Read(p.cx).Select(-1)
		p.redraw()
		return
	}
	p.open(p.tabs[min(i, len(p.tabs)-1)])
	p.focus()
}

// focus gives the keyboard to the screen that is shown.
func (p *page) focus() {
	switch {
	case p.current == nil:
	case p.changes:
		p.current.review.fileList(p).Read(p.cx).FocusHandle().Focus(p.window)
	default:
		p.current.input.Read(p.cx).FocusHandle().Focus(p.window)
	}
}

func (p *page) add() {
	s := newSession("New chat", p.cx, p.changed)
	p.sessions = slices.Insert(p.sessions, 0, s)
	p.list.Read(p.cx).Splice(0, 0, 1)
	p.open(s)
	p.focus()
}

// step moves to another tab.
func (p *page) step(by int) {
	if n := len(p.tabs); n > 0 {
		p.open(p.tabs[(slices.Index(p.tabs, p.current)+by+n)%n])
		p.focus()
	}
}

func (p *page) stopAll() {
	for _, s := range p.sessions {
		s.Stop()
	}
}

func (p *page) Render(w *Window, cx *Context[page]) Element {
	if p.tick != nil {
		p.tick(w)
	}
	if now := (screen{p.current, p.changes, p.sidebar}); p.shown != now {
		p.shown = now
		cx.Dispatch(func(*App) { // once this frame tells whether the focus went away with the last screen
			if w.FocusMissing() {
				p.focus()
			}
		})
	}
	top := float32(0)
	if p.frame != nil {
		top = p.frame.height(cx.App)
		p.frame.show(p.changes, p.current != nil && p.current.review != nil, cx.App)
	}
	root := ui.Page(cx.App).FlexRow().Relative().
		OnAction(func(newChat, *Window, *App) { p.add() }).
		OnAction(func(toggleSidebar, *Window, *App) { p.sidebar = !p.sidebar; p.redraw() })
	if p.current != nil {
		root.OnAction(func(closeTab, *Window, *App) { p.close(slices.Index(p.tabs, p.current)) }).
			OnAction(func(showChat, *Window, *App) { p.changes = false; p.redraw(); p.focus() }).
			OnAction(func(a chooseModel, _ *Window, _ *App) { p.current.model = a.Index; p.redraw() })
		if p.current.review != nil {
			root.OnAction(func(showChanges, *Window, *App) {
				if !p.changes {
					p.current.openReview(nil)
				}
				p.changes = true
				p.redraw()
				p.focus()
			})
		}
		if p.current.running() {
			root.OnAction(func(stopReply, *Window, *App) { p.current.Stop() })
		}
	}
	if len(p.tabs) > 1 {
		root.OnAction(func(nextTab, *Window, *App) { p.step(1) }).OnAction(func(previousTab, *Window, *App) { p.step(-1) })
	}
	if p.sidebar {
		root.Child(p.renderSidebar(top, cx.App))
	}
	content := Div().Flex1().MinW(Px(0)).HFull().FlexCol().Pt(Px(top))
	switch {
	case p.current == nil:
		content.ItemsCenter().JustifyCenter().Gap(Px(12)).TextColor(ui.ThemeOf(cx.App).Muted).
			Child(Text("Choose a session, or start a new one")).
			Child(ui.Button("start", "New chat").OnClick(func(*Window, *App) { p.add() }))
	case p.changes:
		content.Child(p.renderTabs()).Child(Div().Flex1().MinH(Px(0)).BorderT(1).BorderColor(ui.ThemeOf(cx.App).Border).Child(p.renderReview(p.current.review, w, cx.App)))
	default:
		content.Child(p.renderTabs()).Child(p.renderMessages(p.current, cx.App)).Child(p.renderInput(p.current, cx.App))
	}
	return root.Child(content).Child(Div().Absolute().Top(Px(0)).Left(Px(0)).WFull().H(Px(top)).WindowDrag())
}

func (p *page) renderSidebar(top float32, cx *App) Element {
	t := ui.ThemeOf(cx)
	side := Div().Relative().W(Px(sidebarWidth)).HFull().ShrinkNone()
	if p.frame != nil {
		side.Child(Div().Absolute().SizeFull().Child(p.frame.glass()))
	} else {
		side.Bg(t.Surface)
	}
	return side.Child(Div().Relative().SizeFull().FlexCol().Pt(Px(top)).
		Child(Div().Px(Px(16)).Pb(Px(6)).TextSize(11).FontSemibold().TextColor(t.Muted).Child(Text("Sessions"))).
		Child(Div().Flex1().MinH(Px(0)).Child(ViewOf(p.list))))
}

func (p *page) sessionRow(i int) Element {
	s := p.sessions[i]
	row := Div().Flex1().MinW(Px(0)).Flex().ItemsCenter().Gap(Px(6)).Child(Div().Flex1().MinW(Px(0)).Truncate().Child(Text(s.title)))
	if s.running() || s.unread {
		row.Child(Div().Size(Px(6)).RoundedFull().ShrinkNone().Bg(ui.ThemeOf(p.cx).Accent).BorderColor(White).Border(0.5))
	}
	return row
}

func (p *page) renderTabs() Element {
	tabs := make([]ui.Tab, len(p.tabs))
	for i, s := range p.tabs {
		tabs[i] = ui.Tab{Label: s.title, Dot: s.running() || s.unread, Closable: true}
	}
	return ui.Tabs("tabs", slices.Index(p.tabs, p.current), tabs...).
		OnSelect(func(i int, _ *Window, _ *App) { p.open(p.tabs[i]) }).
		OnClose(func(i int, _ *Window, _ *App) { p.close(i) })
}

func (p *page) renderMessages(s *Session, cx *App) Element {
	t := ui.ThemeOf(cx)
	box := Div().Relative().Flex1().MinH(Px(0)).BorderT(1).BorderColor(t.Border)
	if len(s.entries) == 0 {
		return box.Flex().ItemsCenter().JustifyCenter().TextColor(t.Muted).Child(Text("What should the agent do?"))
	}
	// Each session has a list of its own, with the text that is selected in it.
	box.Child(Div().ID("messages", slices.Index(p.sessions, s)).SizeFull().
		Child(List("rows", s.list, func(i int, w *Window, cx *App) Element { return p.renderEntry(s, i, w, cx) }).SizeFull().Py(Px(12)))).
		Child(ui.Scrollbar("bar", ui.ListScroll(s.list)))
	if !s.list.Following() && !s.list.AtEnd() {
		box.Child(Div().Absolute().Bottom(Px(10)).Left(Px(0)).WFull().Flex().JustifyCenter().
			Child(Div().Rounded(t.ControlHeight).Bg(t.Raised).Border(1).BorderColor(t.Border).ShadowMd().
				Child(ui.IconButton("end", endSVG, "Go to the end").OnClick(func(*Window, *App) { s.list.FollowEnd(true); p.redraw(); p.focus() }))))
	}
	return box
}

func (p *page) renderEntry(s *Session, i int, w *Window, cx *App) Element {
	t, e := ui.ThemeOf(cx), s.entries[i]
	column := Div().WFull().MaxW(Px(columnWidth)).FlexCol()
	switch e.kind {
	case userEntry:
		column.ItemsEnd().Child(Div().MaxW(Rel(0.85)).Px(Px(14)).Py(Px(9)).Rounded(14).Bg(t.Surface).LineHeight(Rel(1.5)).
			Child(ui.SelectableText("text", e.text))).
			Child(copyButton(e))
	case textEntry:
		column.Child(e.markdown().Element("text", w, cx))
	case toolEntry:
		column.Child(renderTool(e, t))
	case changesEntry:
		added, removed := e.review.counts()
		column.Child(card(t).Flex().ItemsCenter().Gap(Px(10)).Px(Px(12)).Py(Px(8)).
			Child(Div().FontSemibold().Child(Text(plural(len(e.review.files), "changed file")))).
			Child(Div().TextColor(t.Added).Child(Text(fmt.Sprintf("+%d", added)))).
			Child(Div().Flex1().TextColor(t.Removed).Child(Text(fmt.Sprintf("−%d", removed)))).
			Child(ui.Button("review", "Review").OnClick(func(*Window, *App) { s.openReview(e.review); p.changes = true; p.redraw() })))
	case noteEntry:
		column.TextSize(t.TextSize - 1).TextColor(t.Muted).Child(Text(e.text))
	}
	if s.endsAnswer(i) {
		column.Child(Div().Flex().Child(copyButton(e)))
	}
	return Div().ID("entry", i).WFull().Flex().JustifyCenter().Px(Px(24)).Py(Px(6)).Child(column)
}

func copyButton(e *entry) Element {
	return Div().Opacity(0.7).Child(ui.CopyButton("copy", "Copy the message", e.copies))
}

func card(t ui.Theme) *DivElement {
	return Div().WFull().Rounded(8).Border(1).BorderColor(t.Border).OverflowHidden()
}

func renderTool(e *entry, t ui.Theme) Element {
	arrow, state := closedSVG, "Running…"
	if e.open {
		arrow = openSVG
	}
	if e.tool.Done {
		state = "Done"
	}
	if e.tool.Stopped {
		state = "Stopped"
	}
	box := card(t).Child(Div().ID("tool").Role(RoleButton).Label(e.tool.Name).TabStop(true).Flex().ItemsCenter().Gap(Px(8)).Px(Px(12)).H(Px(34)).
		Hover(func(s *StyleBuilder) { s.Bg(t.Hover) }).FocusVisible(func(s *StyleBuilder) { s.Bg(t.Hover) }).
		OnClick(func(_ ClickEvent, w *Window, cx *App) { e.toggle(w, cx) }).
		Child(Div().TextColor(t.Muted).Child(SVGBytes(arrow).Size(Px(12)))).
		Child(Div().FontSemibold().Child(Text(e.tool.Name))).
		Child(Div().Flex1().MinW(Px(0)).Truncate().FontFamily(t.MonoFont).TextSize(t.TextSize - 1).TextColor(t.Muted).Child(Text(e.tool.Target))).
		Child(Div().TextSize(t.TextSize - 2).TextColor(t.Muted).Child(Text(state))))
	if e.open && e.tool.Output != "" {
		box.Child(Div().ID("output").WFull().MaxH(Px(260)).OverflowYScroll().BorderT(1).BorderColor(t.Border).Bg(t.Surface).Px(Px(12)).Py(Px(8)).
			FontFamily(t.MonoFont).TextSize(codeSize).LineHeight(Rel(1.5)).Child(ui.SelectableText("text", e.tool.Output)))
	}
	return box
}

func (p *page) renderInput(s *Session, cx *App) Element {
	t := ui.ThemeOf(cx)
	entries := make([]MenuEntry, len(models))
	for i, name := range models {
		entries[i] = ActionItem(name, chooseModel{i}).Checked(i == s.model)
	}
	send := ui.IconButton("send", sendSVG, "Send").Primary().Disabled(!s.canSend(cx)).
		OnClick(func(_ *Window, cx *App) { s.send(cx); p.focus() })
	if s.running() {
		send = ui.IconButton("send", stopSVG, "Stop").Primary().OnClick(func(*Window, *App) { s.Stop() })
	}
	return Div().Flex().JustifyCenter().ShrinkNone().Px(Px(24)).Pb(Px(16)).Pt(Px(4)).
		Child(Div().ID("composer").KeyContext("Composer").WFull().MaxW(Px(columnWidth)).FlexCol().Rounded(12).Border(1).BorderColor(t.Border).Bg(t.Raised).ShadowSm().P(Px(6)).
			Child(ViewOf(s.input)).
			Child(Div().Flex().ItemsCenter().JustifyBetween().Pl(Px(4)).
				Child(ui.Menu("models", ui.Button("model", models[s.model]), entries...)).
				Child(send)))
}
