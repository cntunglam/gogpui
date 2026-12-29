//go:build darwin

// Command agent-demo shows how an application for AI agents can look: sessions, tabs, a
// chat, and a review of changes. The agent is simulated. It uses no network, reads no
// files, and runs no programs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
	"github.com/cntunglam/gogpui/pkg/ui/appkit"
)

type macFrame struct {
	back    Entity[appkit.Glass]
	toolbar Entity[appkit.Toolbar]
	screens *appkit.ToolbarItem
}

func newMacFrame(w *Window, cx *App) *macFrame {
	f := &macFrame{back: appkit.NewGlass(w, cx)}
	run := func(a Action) func(*Window, *App) { return func(w *Window, _ *App) { w.DispatchAction(a) } }
	f.screens = appkit.ToolbarSegments([]appkit.Segment{{Label: "Chat"}, {Label: "Changes"}}, func(i int, w *Window, _ *App) {
		w.DispatchAction([]Action{showChat{}, showChanges{}}[i])
	})
	f.toolbar = appkit.NewToolbar([]*appkit.ToolbarItem{
		appkit.SidebarToggle(run(toggleSidebar{})), appkit.SidebarSeparator(),
		appkit.ToolbarButton("New Chat", "square.and.pencil", run(newChat{})), appkit.FlexibleSpace(), f.screens,
	}, w, cx)
	f.toolbar.Read(cx).SidebarWidth(sidebarWidth)
	return f
}

func (f *macFrame) height(cx *App) float32 { return f.toolbar.Read(cx).Height() }
func (f *macFrame) glass() Element         { return ViewOf(f.back) }

func (f *macFrame) show(changes, any bool, _ *App) {
	part := 0
	if changes {
		part = 1
	}
	f.screens.Select(part).Disabled(!any)
}

func menus(cx *App) {
	cx.BindKeys(Bind("enter", ui.Submit{}, "Composer > TextInput"),
		Bind("cmd-n", newChat{}, ""), Bind("cmd-w", closeTab{}, ""), Bind("ctrl-tab", nextTab{}, ""), Bind("ctrl-shift-tab", previousTab{}, ""),
		Bind("cmd-.", stopReply{}, ""), Bind("escape", stopReply{}, ""), Bind("ctrl-cmd-s", toggleSidebar{}, ""),
		Bind("cmd-1", showChat{}, ""), Bind("cmd-2", showChanges{}, ""))
	cx.SetMenus(AppMenu(),
		Menu{Title: "File", Items: []MenuEntry{ActionItem("New Chat", newChat{}), ActionItem("Close Tab", closeTab{}), Separator(), ActionItem("Stop the Reply", stopReply{})}},
		EditMenu(),
		Menu{Title: "View", Items: []MenuEntry{ActionItem("Chat", showChat{}), ActionItem("Changes", showChanges{}), Separator(),
			ActionItem("Next Tab", nextTab{}), ActionItem("Previous Tab", previousTab{}), Separator(), ActionItem("Toggle Sidebar", toggleSidebar{})}},
		WindowMenu())
}

func open(cx *App, o WindowOptions) (p Entity[page], err error) {
	menus(cx)
	o.Title, o.Size, o.MinSize = "Agent", scene.Size{W: 1180, H: 760}, scene.Size{W: 640, H: 420}
	o.Titlebar.Transparent = true
	_, err = cx.OpenWindow(o, func(w *Window, cx *Context[page]) page {
		p = cx.Entity()
		v := newPage(w, cx)
		v.frame = newMacFrame(w, cx.App)
		return v
	})
	cx.OnWindowClosed(func(cx *App) { p.Read(cx).stopAll(); cx.Quit() })
	return p, err
}

func main() {
	demo.RunApp(func(cx *App, o WindowOptions) error {
		p, err := open(cx, o)
		if err == nil && *measured != "" {
			err = p.Read(cx).measure(*measured)
		}
		return err
	})
}
