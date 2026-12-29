//go:build darwin

// Command mac joins a glass sidebar, a toolbar, and controls of macOS with lists,
// text, and a popover of GoGPUI.
package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
	"github.com/cntunglam/gogpui/pkg/ui/appkit"
)

var popover = flag.Bool("popover", false, "show the files at the start")

type (
	newChat       struct{}
	openFile      struct{}
	saveFile      struct{}
	toggleSidebar struct{}
	closeFiles    struct{}
)

const (
	sidebarWidth = 240
	files        = 10_000
)

var models = []string{"Fast", "Balanced", "Thorough"}

type page struct {
	chats   []string
	chosen  int
	found   []int // the chats that match the search
	sidebar bool
	popover bool
	matches []int // the files that match theirs
	status  string

	overButton, overField bool // the mouse is over what controls the list of files

	rows, files UniformListHandle
	input       Entity[ui.TextInput]
	glass       Entity[appkit.Glass]
	toolbar     Entity[appkit.Toolbar]
	chatSearch  *appkit.ToolbarItem
	filter      Entity[appkit.SearchField]
	model       Entity[appkit.PopUpButton]
	mode        Entity[appkit.SegmentedControl]
	stream      Entity[appkit.Switch]
	busy        Entity[appkit.ProgressIndicator]
	send        Entity[appkit.Button]
}

func newPage(w *Window, cx *Context[page]) page {
	p := page{sidebar: true, popover: *popover, status: "Ready", rows: NewUniformListHandle(), files: NewUniformListHandle()}
	for i := range 200 {
		p.chats = append(p.chats, fmt.Sprintf("%s %d", []string{"Sửa lỗi gõ Telex", "Review the layout", "Plan the release", "Viết tài liệu"}[i%4], i+1))
	}
	p.search("")
	p.searchFiles("")
	self := cx.Entity()
	update := func(f func(p *page, cx *Context[page])) {
		self.Update(cx.App, func(p *page, cx *Context[page]) { f(p, cx); cx.Notify() })
	}

	p.glass = appkit.NewGlass(w, cx.App)
	p.chatSearch = appkit.ToolbarSearch("Search chats", func(s string, _ *Window, _ *App) { update(func(p *page, _ *Context[page]) { p.search(s) }) }, nil)
	p.toolbar = appkit.NewToolbar([]*appkit.ToolbarItem{
		appkit.SidebarToggle(func(w *Window, cx *App) { w.DispatchAction(toggleSidebar{}) }),
		appkit.SidebarSeparator(),
		appkit.ToolbarButton("New Chat", "square.and.pencil", func(w *Window, cx *App) { w.DispatchAction(newChat{}) }),
		appkit.FlexibleSpace(),
		p.chatSearch,
	}, w, cx.App)
	p.toolbar.Read(cx.App).SidebarWidth(sidebarWidth)

	p.filter = appkit.NewSearchField(w, cx.App)
	p.filter.Read(cx.App).Placeholder("Search files").OnChange(func(s string, _ *Window, _ *App) {
		update(func(p *page, _ *Context[page]) { p.searchFiles(s); p.popover = s != "" })
	})
	p.filter.Read(cx.App).OnSubmit(func(string, *Window, *App) { update(func(p *page, _ *Context[page]) { p.popover = true }) })
	p.model = appkit.NewPopUpButton(models, w, cx.App)
	p.model.Read(cx.App).Select(1).OnChange(func(i int, _ *Window, _ *App) {
		update(func(p *page, _ *Context[page]) { p.status = "Model: " + models[i] })
	})
	p.mode = appkit.NewSegmentedControl([]appkit.Segment{{Label: "Chat"}, {Label: "Plan"}, {Label: "Build"}}, w, cx.App)
	p.stream = appkit.NewSwitch(w, cx.App)
	p.busy = appkit.NewProgressIndicator(appkit.Spinner, w, cx.App)
	p.busy.Read(cx.App).Running(false)
	p.stream.Read(cx.App).OnChange(func(on bool, _ *Window, cx *App) { p.busy.Read(cx).Running(on) })
	p.input = ui.NewTextInput(cx.App)
	submit := func(cx *App) {
		input := p.input.Read(cx)
		text := strings.TrimSpace(input.Value())
		input.SetValue("", cx)
		if text != "" {
			update(func(p *page, _ *Context[page]) { p.status = "Sent: " + text })
		}
	}
	p.input.Read(cx.App).Placeholder("Ask anything").OnSubmit(func(_ string, _ *Window, cx *App) { submit(cx) })
	p.input.Read(cx.App).FocusHandle().Focus(w)
	p.send = appkit.NewButton("Send", w, cx.App)
	p.send.Read(cx.App).Icon("paperplane").OnClick(func(_ *Window, cx *App) { submit(cx) })
	return p
}

// search shows the chats that contain a text.
func (p *page) search(s string) {
	p.found = p.found[:0]
	for i, name := range p.chats {
		if strings.Contains(strings.ToLower(name), strings.ToLower(s)) {
			p.found = append(p.found, i)
		}
	}
	p.rows.SetOffset(0)
}

func fileName(i int) string { return fmt.Sprintf("file_%05d.go", i+1) }

// searchFiles keeps the files whose names contain a text.
func (p *page) searchFiles(s string) {
	p.matches = p.matches[:0]
	for i := range files {
		if strings.Contains(fileName(i), strings.ToLower(s)) {
			p.matches = append(p.matches, i)
		}
	}
	p.files.SetOffset(0)
}

type colors struct{ page, text, muted, line, card, hover, chosen Color }

func palette(cx *App) colors {
	if cx.Appearance().Dark {
		return colors{RGB(0x1e1e1e), RGB(0xececec), RGB(0x9a9a9e), RGB(0x3a3a3c), RGB(0x2a2a2c), RGBA(0xffffff14), RGBA(0xffffff24)}
	}
	return colors{White, RGB(0x1d1d1f), RGB(0x6e6e73), RGB(0xe0e0e4), RGB(0xf5f5f7), RGBA(0x0000000d), RGBA(0x0000001a)}
}

func (p *page) Render(_ *Window, cx *Context[page]) Element {
	c := palette(cx.App)
	for _, on := range []func(Color){
		func(c Color) { p.filter.Read(cx.App).On(c) }, func(c Color) { p.model.Read(cx.App).On(c) }, func(c Color) { p.mode.Read(cx.App).On(c) },
		func(c Color) { p.stream.Read(cx.App).On(c) }, func(c Color) { p.busy.Read(cx.App).On(c) }, func(c Color) { p.send.Read(cx.App).On(c) },
	} {
		on(c.page)
	}
	say := func(s string) { p.status = s; cx.Notify() }
	return Div().Relative().Flex().SizeFull().Bg(c.page).TextColor(c.text).TextSm().
		OnAction(func(_ newChat, _ *Window, cx *App) {
			p.chats = append([]string{fmt.Sprintf("New chat %d", len(p.chats)+1)}, p.chats...)
			p.chatSearch.SetText("")
			p.search("")
			p.chosen = 0
			say("A new chat")
		}).
		OnAction(func(_ toggleSidebar, _ *Window, _ *App) { p.sidebar = !p.sidebar; cx.Notify() }).
		OnAction(func(_ openFile, _ *Window, a *App) {
			a.OpenPanel(OpenOptions{Files: true, Folders: true}, func(paths []string, err error) { say("Open: " + strings.Join(paths, ", ")) })
		}).
		OnAction(func(_ saveFile, _ *Window, a *App) {
			a.SavePanel(SaveOptions{Name: "Chat.md", Extensions: []string{"md"}}, func(path string, err error) { say("Save: " + path) })
		}).
		When(p.popover, func(d *DivElement) {
			d.OnAction(func(_ closeFiles, _ *Window, _ *App) { p.popover = false; cx.Notify() })
		}).
		When(p.sidebar, func(d *DivElement) { d.Child(p.renderSidebar(c, cx)) }).
		Child(p.renderContent(c, cx)).
		Child(Div().Absolute().Top(0).Left(0).WFull().H(Px(p.toolbar.Read(cx.App).Height())).WindowDrag())
}

func (p *page) renderSidebar(c colors, cx *Context[page]) Element {
	top := p.toolbar.Read(cx.App).Height()
	return Div().Relative().W(sidebarWidth).HFull().ShrinkNone().
		Child(Div().Absolute().SizeFull().Child(ViewOf(p.glass))).
		Child(Div().Relative().FlexCol().SizeFull().Pt(Px(top)).
			Child(Div().Px(18).Pb(6).TextXs().FontSemibold().TextColor(c.muted).Child(Text(fmt.Sprintf("%d Chats", len(p.found))))).
			Child(UniformList("chats", len(p.found), func(from, to int, _ *Window, _ *App) (rows []Element) {
				for i := from; i < to; i++ {
					chat := p.found[i]
					row := Div().ID("chat", chat).Mx(10).H(30).Px(8).Flex().ItemsCenter().Rounded(6).
						Hover(func(s *StyleBuilder) { s.Bg(c.hover) }).
						OnClick(func(ClickEvent, *Window, *App) { p.chosen = chat; cx.Notify() }).
						Child(Div().Truncate().Child(Text(p.chats[chat])))
					if chat == p.chosen {
						row.Bg(c.chosen)
					}
					rows = append(rows, row)
				}
				return rows
			}).TrackScroll(p.rows).Flex1()))
}

func (p *page) renderContent(c colors, cx *Context[page]) Element {
	row := func(label string, e Element) Element {
		return Div().Flex().ItemsCenter().Gap(12).Child(Div().W(90).ShrinkNone().TextColor(c.muted).Child(Text(label))).Child(e)
	}
	return Div().FlexCol().Flex1().MinW(0).Pt(Px(p.toolbar.Read(cx.App).Height())).
		Child(Div().Flex1().FlexCol().Gap(16).P(28).
			Child(Div().TextXl().FontSemibold().Child(Text(p.chats[p.chosen]))).
			Child(row("Model", Div().ID("model").Child(ViewOf(p.model)))).
			Child(row("Mode", ViewOf(p.mode))).
			Child(row("Working", Div().Flex().ItemsCenter().Gap(10).Child(ViewOf(p.stream)).Child(ViewOf(p.busy)))).
			Child(row("Files", Div().ID("filter").W(300).OnHover(func(on bool, _ *Window, _ *App) { p.overField = on }).Child(ViewOf(p.filter)))).
			Child(Div().Flex().Child(Div().Relative().
				Child(Div().ID("show").Px(12).Py(6).Rounded(6).Bg(c.card).Hover(func(s *StyleBuilder) { s.Bg(c.line) }).
					OnHover(func(on bool, _ *Window, _ *App) { p.overButton = on }).
					OnClick(func(ClickEvent, *Window, *App) { p.popover = !p.popover; cx.Notify() }).
					Child(Text("Show the files"))).
				When(p.popover, func(d *DivElement) {
					d.Child(Div().Absolute().Left(0).Top(Rel(1)).Mt(6).
						Child(Deferred(Anchored().Anchor(TopLeft).SnapToWindow(8).Child(p.renderFiles(c, cx)))))
				})))).
		Child(Div().Flex().ItemsCenter().Gap(10).Px(28).Pb(10).
			Child(Div().Flex1().Child(ViewOf(p.input))).
			Child(ViewOf(p.send))).
		Child(Div().ID("status").Px(28).Pb(14).TextXs().TextColor(c.muted).Child(Text(p.status)))
}

// renderFiles shows the files that match the search field, below the button.
func (p *page) renderFiles(c colors, cx *Context[page]) Element {
	list := Div().ID("files").W(300).H(180).Occlude().Rounded(10).Border(1).BorderColor(c.line).Bg(c.card).ShadowLg().P(6).FlexCol().
		OnMouseDownOut(func(MouseEvent, *Window, *App) {
			if !p.overButton && !p.overField { // the button closes the list itself
				p.popover = false
				cx.Notify()
			}
		})
	if len(p.matches) == 0 {
		return list.ItemsCenter().JustifyCenter().TextColor(c.muted).Child(Div().ID("none").Child(Text("No files match")))
	}
	return list.Child(UniformList("file", len(p.matches), func(from, to int, _ *Window, _ *App) (rows []Element) {
		for _, file := range p.matches[from:to] {
			rows = append(rows, Div().ID("row", file).H(26).Px(8).Flex().ItemsCenter().Rounded(5).
				Hover(func(s *StyleBuilder) { s.Bg(c.hover) }).
				OnClick(func(ClickEvent, *Window, *App) { p.status, p.popover = "Chosen: "+fileName(file), false; cx.Notify() }).
				Child(Text(fileName(file))))
		}
		return rows
	}).TrackScroll(p.files).Flex1())
}

func menus(cx *App) {
	cx.BindKeys(Bind("cmd-n", newChat{}, ""), Bind("cmd-o", openFile{}, ""), Bind("cmd-s", saveFile{}, ""), Bind("ctrl-cmd-s", toggleSidebar{}, ""), Bind("escape", closeFiles{}, ""))
	cx.SetMenus(AppMenu(),
		Menu{Title: "File", Items: []MenuEntry{ActionItem("New Chat", newChat{}), Separator(), ActionItem("Open…", openFile{}), ActionItem("Save As…", saveFile{})}},
		EditMenu(),
		Menu{Title: "View", Items: []MenuEntry{ActionItem("Toggle Sidebar", toggleSidebar{})}},
		WindowMenu())
}

func open(cx *App, o WindowOptions) error {
	menus(cx)
	cx.OnWindowClosed(func(cx *App) { cx.Quit() })
	o.Title, o.Size, o.MinSize = "GoGPUI on the Mac", scene.Size{W: 920, H: 600}, scene.Size{W: 720, H: 520} // the list of files fits below its button
	o.Titlebar.Transparent = true
	_, err := cx.OpenWindow(o, newPage)
	return err
}

func main() {
	demo.RunApp(func(cx *App, o WindowOptions) error {
		return open(cx, o)
	})
}
