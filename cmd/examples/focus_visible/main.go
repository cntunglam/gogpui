// Command focus_visible shows borders that depend on how an element got the
// focus. Its headings lack the bold weight of the original.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/focus_visible.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type example struct {
	focus   FocusHandle
	items   []FocusHandle
	message string
}

func newExample(w *Window, cx *Context[example]) example {
	e := example{focus: cx.FocusHandle(), message: "Try clicking vs tabbing! Click shows no border, Tab shows border."}
	for i := 1; i <= 3; i++ {
		e.items = append(e.items, cx.FocusHandle().TabIndex(i).TabStop(true))
	}
	e.focus.Focus(w)
	cx.BindKeys(Bind("cmd-q", Quit{}, ""))
	return e
}

func (e *example) onTab(_ FocusNext, w *Window, _ *Context[example]) {
	w.FocusNext()
	e.message = "Pressed Tab - focus-visible border should appear!"
}

func (e *example) onTabPrev(_ FocusPrev, w *Window, _ *Context[example]) {
	w.FocusPrev()
	e.message = "Pressed Shift-Tab - focus-visible border should appear!"
}

func border(c uint32) func(*StyleBuilder) {
	return func(s *StyleBuilder) { s.Border(4).BorderColor(RGB(c)) }
}

func (e *example) button(cx *Context[example], i int, label, message string) *DivElement {
	return Div().ID("button", i+1).H(64).WFull().Flex().JustifyCenter().ItemsCenter().
		Bg(RGB(0x2563eb)).TextColor(White).Rounded(6).CursorPointer().
		Hover(func(s *StyleBuilder) { s.Bg(RGB(0x1d4ed8)) }).
		Child(Text(label)).TrackFocus(e.items[i]).
		OnClick(Listener(cx, func(e *example, _ ClickEvent, _ *Window, cx *Context[example]) {
			e.message = message
			cx.Notify()
		}))
}

func section(title string, button Element) Element {
	return Div().FlexCol().Gap(8).
		Child(Div().TextSm().TextColor(RGB(0x374151)).Child(Text(title))).
		Child(button)
}

func (e *example) Render(_ *Window, cx *Context[example]) Element {
	const yellow, green = 0xfbbf24, 0x10b981
	return Div().ID("app").TrackFocus(e.focus).
		OnAction(Listener(cx, (*example).onTab)).OnAction(Listener(cx, (*example).onTabPrev)).
		SizeFull().FlexCol().P(32).Gap(24).Bg(RGB(0xf3f4f6)).
		Child(Div().Text2xl().TextColor(RGB(0x111827)).Child(Text("CSS focus-visible Demo"))).
		Child(Div().P(16).Rounded(6).Bg(RGB(0xdbeafe)).TextColor(RGB(0x1e3a8a)).Child(Text(e.message))).
		Child(Div().FlexCol().Gap(16).
			Child(section("1. Regular .focus() - always visible:",
				e.button(cx, 0, "Button with .focus() - always shows border when focused",
					"Clicked button 1 - focus border is visible!").Focus(border(yellow)))).
			Child(section("2. New .focus_visible() - only keyboard:",
				e.button(cx, 1, "Button with .focus_visible() - only shows border with keyboard",
					"Clicked button 2 - no border! Try Tab instead.").FocusVisible(border(green)))).
			Child(section("3. Both .focus() (yellow) and .focus_visible() (green):",
				e.button(cx, 2, "Button with both .focus() and .focus_visible()",
					"Clicked button 3 - yellow border. Tab shows green!").Focus(border(yellow)).FocusVisible(border(green)))))
}

var size = scene.Size{W: 800, H: 600}

func main() { demo.Run("Focus Visible", size, newExample) }
