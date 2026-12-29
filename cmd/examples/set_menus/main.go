// Command set_menus shows a menu bar, file panels, a question, and a link.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/set_menus.rs.
package main

import (
	"fmt"
	"strings"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type (
	setGrid  struct{ on bool }
	openFile struct{}
	saveFile struct{}
	ask      struct{}
	visit    struct{}
	nothing  struct{}
)

type setMenus struct {
	input  Entity[ui.TextInput]
	result string
}

func (v *setMenus) Render(_ *Window, cx *Context[setMenus]) Element {
	show := func(s string) { v.result = s; cx.Notify() }
	return Div().FlexCol().Gap(16).Bg(White).SizeFull().JustifyCenter().ItemsCenter().TextLg().TextColor(Black).
		OnAction(func(_ openFile, _ *Window, a *App) {
			a.OpenPanel(OpenOptions{Files: true, Folders: true, Multiple: true}, func(paths []string, err error) {
				show(fmt.Sprintf("Open: %s %v", strings.Join(paths, ", "), err))
			})
		}).
		OnAction(func(_ saveFile, _ *Window, a *App) {
			a.SavePanel(SaveOptions{Name: "Ghi chú.txt", Extensions: []string{"txt"}}, func(path string, err error) {
				show(fmt.Sprintf("Save: %s %v", path, err))
			})
		}).
		OnAction(func(_ ask, w *Window, _ *App) {
			w.Prompt(PromptWarning, "Discard the changes?", "This cannot be undone.", []string{"Discard", "Cancel"}, func(button int) {
				show(fmt.Sprintf("Button %d", button))
			})
		}).
		Child(Text("Use the menus at the top of the screen")).
		Child(Div().W(280).Child(ViewOf(v.input))).
		Child(Div().TextSm().TextColor(RGB(0x606060)).Child(Text(v.result)))
}

func menus(cx *App, grid bool) {
	app := AppMenu()
	app.Items = append([]MenuEntry{
		ActionItem("Disabled Item", nothing{}).Disabled(true),
		SubMenu(Menu{Title: "Disabled Submenu", Disabled: true}),
		Separator(),
		SubMenu(Menu{Title: "Mode", Items: []MenuEntry{
			ActionItem("List", setGrid{false}).Checked(!grid),
			ActionItem("Grid", setGrid{true}).Checked(grid),
		}}),
		Separator(),
	}, app.Items...)
	cx.SetMenus(app, Menu{Title: "File", Items: []MenuEntry{
		ActionItem("Open…", openFile{}), ActionItem("Save As…", saveFile{}), Separator(),
		ActionItem("Ask a Question", ask{}), ActionItem("Visit the Go Website", visit{}),
	}}, EditMenu(), WindowMenu())
}

func open(cx *App, o WindowOptions) error {
	cx.BindKeys(Bind("cmd-o", openFile{}, ""), Bind("cmd-shift-s", saveFile{}, ""))
	cx.OnAction(func(a setGrid, cx *App) { menus(cx, a.on) })
	cx.OnAction(func(_ visit, cx *App) { _ = cx.OpenURL("https://go.dev") })
	menus(cx, false)
	cx.OnWindowClosed(func(cx *App) { cx.Quit() })
	o.Title, o.Size = "Set Menus", scene.Size{W: 500, H: 320}
	_, err := cx.OpenWindow(o, func(_ *Window, cx *Context[setMenus]) setMenus { return setMenus{input: ui.NewTextInput(cx.App)} })
	return err
}

func main() { demo.RunApp(open) }
