// Command tab_stop moves the focus with Tab in the order of tab indexes.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/tab_stop.rs.
package main

import (
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// item is a row that can have the focus. Its index is 0 if Tab skips it.
type item struct {
	focus FocusHandle
	index int
}

type example struct {
	focus   FocusHandle
	items   []item
	message string
}

func newExample(w *Window, cx *Context[example]) example {
	e := example{focus: cx.FocusHandle(), message: "Press `Tab`, `Shift-Tab` to switch focus."}
	for _, index := range []int{1, 2, 3, 0, 2} {
		e.items = append(e.items, item{cx.FocusHandle().TabIndex(index).TabStop(index > 0), index})
	}
	e.focus.Focus(w)
	return e
}

func (e *example) onTab(_ FocusNext, w *Window, _ *Context[example]) {
	w.FocusNext()
	e.message = "You have pressed `Tab`."
}

func (e *example) onTabPrev(_ FocusPrev, w *Window, _ *Context[example]) {
	w.FocusPrev()
	e.message = "You have pressed `Shift-Tab`."
}

func focused(s *StyleBuilder) { s.Border(3).BorderColor(Blue) }

func button(id string, index int, label string) *DivElement {
	return Div().ID(id).H(40).Flex1().Flex().JustifyCenter().ItemsCenter().
		Border(1).BorderColor(Black).Bg(Black).TextColor(White).
		Focus(focused).ShadowSm().TabIndex(index).Child(Text(label))
}

func group(index int) Element {
	d := Div().ID("group", index).TabIndex(index).TabGroup().TabStop(false)
	for i := 1; i <= 3; i++ {
		d.Child(button(fmt.Sprintf("button-%d-%d", index, i), i, fmt.Sprintf("Tab index [%d, %d]", index, i)))
	}
	return d
}

func (e *example) row(i int) Element {
	it := e.items[i]
	d := Div().ID("item", i).TrackFocus(it.focus).H(40).WFull().Flex().JustifyCenter().ItemsCenter().Border(1).BorderColor(Black)
	if it.index == 0 {
		return d.Opacity(0.4).Child(Text("tab_stop: false"))
	}
	return d.Focus(focused).Hover(func(s *StyleBuilder) { s.Bg(Black.Opacity(0.1)) }).
		Child(Text(fmt.Sprint("tab_index: ", it.index)))
}

func (e *example) Render(_ *Window, cx *Context[example]) Element {
	clicked := func(name string) func(ClickEvent, *Window, *App) {
		return Listener(cx, func(e *example, _ ClickEvent, _ *Window, cx *Context[example]) {
			e.message = "You have clicked " + name + "."
			cx.Notify()
		})
	}
	app := Div().ID("app").TrackFocus(e.focus).
		OnAction(Listener(cx, (*example).onTab)).OnAction(Listener(cx, (*example).onTabPrev)).
		SizeFull().FlexCol().P(16).Gap(12).Bg(White).TextColor(Black).
		Child(Text(e.message))
	for i := range e.items {
		app.Child(e.row(i))
	}
	return app.
		Child(Div().FlexRow().Gap(12).ItemsCenter().
			Child(button("el1", 4, "Button 1").OnClick(clicked("Button 1"))).
			Child(button("el2", 5, "Button 2").OnClick(clicked("Button 2")))).
		Children(group(6), group(7))
}

var size = scene.Size{W: 800, H: 600}

func main() { demo.Run("Tab Stop", size, newExample) }
