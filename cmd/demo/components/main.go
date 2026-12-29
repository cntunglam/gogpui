// Command components shows the components of pkg/ui with the theme of the Mac.
package main

import (
	"flag"
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type (
	sortBy  struct{ key string }
	archive struct{}
	export  struct{ format string }
	missing struct{}
)

type gallery struct {
	files    Entity[ui.List]
	name     Entity[ui.TextInput]
	tabs     []ui.Tab
	selected int
	sorted   string
	status   string
	clicks   int
}

const addIcon = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><path d="M8 3V13M3 8H13" fill="none" stroke="black" stroke-width="1.5" stroke-linecap="round"/></svg>`

const copyIcon = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><g fill="none" stroke="black" stroke-width="1.3" stroke-linejoin="round"><rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V4A1.5 1.5 0 0 0 9 2.5H4A1.5 1.5 0 0 0 2.5 4V9A1.5 1.5 0 0 0 4 10.5H5.5"/></g></svg>`

func newGallery(w *Window, cx *Context[gallery]) gallery {
	cx.App.BindKeys(Bind("cmd-shift-a", archive{}, ""), Bind("cmd-e", export{"PDF"}, ""))
	g := gallery{sorted: "name", status: "Click, right-drag, or use the keyboard."}
	for i, name := range []string{"main.go", "agent.go", "README.md", "a_very_long_file_name_for_a_tab.go", "diff.go"} {
		g.tabs = append(g.tabs, ui.Tab{Label: name, Dot: i == 1, Closable: true})
	}
	self := cx.Entity().Downgrade()
	tell := func(cx *App, s string) {
		if e, ok := self.Upgrade(); ok {
			e.Update(cx, func(g *gallery, cx *Context[gallery]) { g.status = s; cx.Notify() })
		}
	}
	g.files = ui.NewList(cx.App, 10_000, func(i int, _ bool, _ *Window, _ *App) Element {
		return Div().Truncate().Child(Text(fmt.Sprintf("file_%05d.go", i+1)))
	})
	g.files.Read(cx.App).RowHeight(24).Multiple(true).
		OnSelect(func(i int, _ *Window, cx *App) { tell(cx, fmt.Sprintf("Row %d is selected.", i+1)) }).
		OnOpen(func(i int, _ *Window, cx *App) { tell(cx, fmt.Sprintf("Row %d opens.", i+1)) })
	g.files.Read(cx.App).Select(2)
	g.name = ui.NewTextInput(cx.App)
	g.name.Read(cx.App).Placeholder("A name")
	return g
}

func (g *gallery) Render(_ *Window, cx *Context[gallery]) Element {
	t := ui.ThemeOf(cx.App)
	do := func(f func(g *gallery)) func(*Window, *App) {
		self := cx.Entity()
		return func(_ *Window, cx *App) {
			self.Update(cx, func(g *gallery, cx *Context[gallery]) { f(g); cx.Notify() })
		}
	}
	click := do(func(g *gallery) { g.clicks++; g.status = fmt.Sprintf("%d clicks.", g.clicks) })
	row := func(es ...Element) *DivElement {
		return Div().Flex().ItemsCenter().Gap(Px(t.Spacing)).ShrinkNone().Children(es...)
	}
	sorted := func(label, key string) MenuEntry { return ActionItem(label, sortBy{key}).Checked(g.sorted == key) }
	content := Div().FlexCol().Gap(Px(16)).P(Px(16)).
		Child(row(
			ui.Button("plain", "Button").OnClick(click), ui.Button("primary", "Primary").Primary().OnClick(click),
			ui.Button("danger", "Delete").Danger().OnClick(click), ui.Button("filled", "Delete all").Primary().Danger().OnClick(click),
			ui.Button("off", "Disabled").Disabled(true), ui.Button("icon", "Copy").Icon([]byte(copyIcon)).OnClick(click),
			ui.IconButton("add", []byte(addIcon), "Add one").OnClick(click), ui.CopyButton("copy", "Copy the status", func() string { return g.status }))).
		Child(row(
			ui.Menu("sort", ui.Button("sort-button", "Menu"),
				sorted("Sort by Name", "name"), sorted("Sort by Date", "date"), Separator(),
				ActionItem("Archive", archive{}), ActionItem("Nothing Handles This", missing{}), Separator(),
				SubMenu(Menu{Title: "Export As", Items: []MenuEntry{ActionItem("PDF", export{"PDF"}), ActionItem("Markdown", export{"Markdown"})}})),
			ui.Popover("more", ui.Button("more-button", "Popover"), func(close func(), _ *Window, _ *App) Element {
				return Div().W(Px(220)).FlexCol().Gap(Px(10)).
					Child(Text("Choose a name for the file.")).
					Child(ViewOf(g.name)).
					Child(Div().Flex().JustifyEnd().Child(ui.Button("done", "Done").Primary().OnClick(func(*Window, *App) { close() })))
			}))).
		Child(ui.SelectableText("words", "Text can be selected and copied: Tiếng Việt có dấu, 漢字, emoji 🎉."))
	for i := range 12 {
		content.Child(Div().ID("card", i).P(Px(12)).Rounded(8).Bg(t.Surface).Border(1).BorderColor(t.Border).
			Child(Text(fmt.Sprintf("Card %d", i+1))).Child(Div().TextColor(t.Muted).Child(Text("Scroll to see the bar at the right edge."))))
	}
	right := Div().SizeFull().FlexCol().
		Child(Div().Px(Px(8)).Py(Px(4)).BorderB(1).BorderColor(t.Border).Child(ui.Tabs("tabs", g.selected, g.tabs...).
			OnSelect(func(i int, w *Window, cx *App) { do(func(g *gallery) { g.selected = i })(w, cx) }).
			OnClose(func(i int, w *Window, cx *App) { do(func(g *gallery) { g.close(i) })(w, cx) }))).
		Child(ui.ScrollView("content", content)).
		Child(Div().Px(Px(16)).Py(Px(8)).BorderT(1).BorderColor(t.Border).TextColor(t.Muted).Child(Text(g.status)))
	return ui.Page(cx.App).
		OnAction(func(a sortBy, w *Window, cx *App) {
			do(func(g *gallery) { g.sorted = a.key; g.status = "Sorted by " + a.key + "." })(w, cx)
		}).
		OnAction(func(_ archive, w *Window, cx *App) { do(func(g *gallery) { g.status = "Archived." })(w, cx) }).
		OnAction(func(a export, w *Window, cx *App) {
			do(func(g *gallery) { g.status = "Exported as " + a.format + "." })(w, cx)
		}).
		Child(ui.SplitPane("split", Div().SizeFull().FlexCol().Bg(t.Surface).Child(ViewOf(g.files)), right).Start(0.27).Min(140, 420))
}

func (g *gallery) close(i int) {
	g.tabs = append(append([]ui.Tab{}, g.tabs[:i]...), g.tabs[i+1:]...)
	if g.selected > i || g.selected == len(g.tabs) {
		g.selected = max(g.selected-1, 0)
	}
}

var size = scene.Size{W: 860, H: 600}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Shows the components of pkg/ui. For the light look: make demo-components ARGS=\"-- -NSRequiresAquaSystemAppearance YES\"")
		flag.PrintDefaults()
	}
	demo.Run("GoGPUI components", size, newGallery)
}
