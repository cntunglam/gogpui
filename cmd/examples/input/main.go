// Command input shows a text box and the keys that are pressed.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/input.rs.
package main

import (
	"slices"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type inputExample struct {
	input Entity[ui.TextInput]
	keys  []string
}

func newInputExample(w *Window, cx *Context[inputExample]) inputExample {
	input := ui.NewTextInput(cx.App)
	input.Read(cx.App).Placeholder("Type here...").Style(func(box *DivElement) {
		box.Bg(White).Border(0).Rounded(0).P(Px(4))
	})
	input.Read(cx.App).FocusHandle().Focus(w)
	return inputExample{input: input}
}

func nameOf(e KeyEvent) string {
	name := ""
	for _, m := range []struct {
		bit  Modifiers
		name string
	}{{ModControl, "ctrl-"}, {ModOption, "alt-"}, {ModCommand, "cmd-"}, {ModShift, "shift-"}} {
		if e.Modifiers&m.bit != 0 {
			name += m.name
		}
	}
	return name + e.Key
}

func (x *inputExample) Render(_ *Window, cx *Context[inputExample]) Element {
	root := Div().Bg(RGB(0xaaaaaa)).FlexCol().SizeFull().
		OnKeyDown(Listener(cx, func(x *inputExample, e KeyEvent, _ *Window, cx *Context[inputExample]) {
			x.keys = append(x.keys, nameOf(e))
			cx.Notify()
		})).
		Child(Div().Bg(White).BorderB(1).BorderColor(Black).Flex().JustifyBetween().
			Child(Text("Keyboard")).
			Child(Div().ID("reset").Border(1).BorderColor(Black).Px(Px(8)).Bg(Yellow).Child(Text("Reset")).
				Hover(func(s *StyleBuilder) { s.Bg(RGB(0xbfbf40)).CursorPointer() }).
				OnClick(Listener(cx, func(x *inputExample, _ ClickEvent, _ *Window, cx *Context[inputExample]) {
					x.keys = nil
					x.input.Read(cx.App).SetValue("", cx.App)
					cx.Notify()
				})))).
		Child(Div().ID("input").Bg(RGB(0xeeeeee)).LineHeight(Px(30)).TextSize(24).Child(ViewOf(x.input)))
	for _, key := range slices.Backward(x.keys) {
		root.Child(Text(key))
	}
	return root
}

var size = scene.Size{W: 300, H: 300}

func main() { demo.Run("Input", size, newInputExample) }
