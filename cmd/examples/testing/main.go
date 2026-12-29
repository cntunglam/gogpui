// Command testing shows a counter. Its tests show how to test an app: with
// actions, clicks, and work in the background.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/testing.rs.
package main

import (
	"strconv"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Increment and Decrement change the counter by one.
type (
	Increment struct{}
	Decrement struct{}
)

type counter struct {
	count int
	focus FocusHandle
}

// overflow is an event of the counter.
type overflow struct{}

func newCounter(w *Window, cx *Context[counter]) counter {
	Subscribe(cx, cx.Entity(), func(c *counter, _ Entity[counter], _ overflow, _ *Context[counter]) { c.count = 999 })
	cx.BindKeys(Bind("up", Increment{}, "Counter"), Bind("down", Decrement{}, "Counter"))
	c := counter{focus: cx.FocusHandle()}
	c.focus.Focus(w)
	return c
}

func (c *counter) increment(_ Increment, _ *Window, cx *Context[counter]) {
	c.count++
	cx.Notify()
}

func (c *counter) decrement(_ Decrement, _ *Window, cx *Context[counter]) {
	c.count--
	cx.Notify()
}

// load changes the counter from a goroutine, as after reading a file.
func (c *counter) load(cx *Context[counter], change func(c *counter)) {
	self := cx.Entity().Downgrade()
	cx.Spawn(func() {
		cx.Dispatch(func(cx *App) {
			if self, ok := self.Upgrade(); ok {
				self.Update(cx, func(c *counter, cx *Context[counter]) {
					change(c)
					cx.Notify()
				})
			}
		})
	})
}

func (c *counter) Render(_ *Window, cx *Context[counter]) Element {
	button := func(id, label string, f func(c *counter, w *Window, cx *Context[counter])) Element {
		return Div().ID(id).Px(16).Py(8).Bg(RGB(0x313244)).Hover(func(s *StyleBuilder) { s.Bg(RGB(0x45475a)) }).
			Rounded(6).CursorPointer().TextColor(RGB(0xcdd6f4)).Child(Text(label)).
			OnClick(Listener(cx, func(c *counter, _ ClickEvent, w *Window, cx *Context[counter]) { f(c, w, cx) }))
	}
	return Div().ID("counter").KeyContext("Counter").TrackFocus(c.focus).
		OnAction(Listener(cx, (*counter).increment)).OnAction(Listener(cx, (*counter).decrement)).
		SizeFull().FlexCol().Gap(16).JustifyCenter().ItemsCenter().Bg(RGB(0x1e1e2e)).
		Child(Div().Text3xl().TextColor(RGB(0xcdd6f4)).Child(Text(strconv.Itoa(c.count)))).
		Child(Div().Flex().Gap(8).
			Child(button("decrement", "−", func(c *counter, w *Window, cx *Context[counter]) { c.decrement(Decrement{}, w, cx) })).
			Child(button("increment", "+", func(c *counter, w *Window, cx *Context[counter]) { c.increment(Increment{}, w, cx) }))).
		Child(Div().Flex().Gap(8).
			Child(button("load", "Load", func(c *counter, _ *Window, cx *Context[counter]) {
				c.load(cx, func(c *counter) { c.count = 100 })
			})).
			Child(button("reload", "Reload", func(c *counter, _ *Window, cx *Context[counter]) {
				c.load(cx, func(c *counter) { c.count += 50 })
			}))).
		Child(Div().TextSm().TextColor(RGB(0x6c7086)).Child(Text("Press ↑/↓ or click buttons")))
}

var size = scene.Size{W: 300, H: 200}

func main() { demo.Run("Testing", size, newCounter) }
