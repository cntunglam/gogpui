// Command popover shows floating layers, one inside another.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/popover.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type popovers struct{ open, secondaryOpen bool }

func button(id string) *DivElement {
	return Div().ID(id).Bg(Black).TextColor(White).Px(12).Py(4)
}

func popover() *DivElement {
	return Div().FlexCol().ItemsCenter().JustifyCenter().ShadowLg().P(12).Rounded(6).
		Bg(White).TextColor(Black).Border(1).TextSm().BorderColor(Black.Opacity(0.1))
}

func float(priority int, content Element) Element {
	return Deferred(Anchored().Anchor(TopLeft).SnapToWindow(8).Child(content)).Priority(priority)
}

func line(c Color) Element { return Div().W(480).H(8).Bg(c.Opacity(0.25)) }

func (p *popovers) renderSecondary(cx *Context[popovers]) Element {
	return button("secondary-btn").Mt(8).Child(Text("Child Popover")).
		OnClick(Listener(cx, func(p *popovers, _ ClickEvent, _ *Window, cx *Context[popovers]) {
			p.secondaryOpen = true
			cx.Notify()
		})).
		When(p.secondaryOpen, func(d *DivElement) {
			d.Child(float(2, popover().ID("second").Child(Text("This is second level Popover with nested deferred!")).
				Bg(White).BorderColor(Blue).
				OnMouseDownOut(Listener(cx, func(p *popovers, _ MouseEvent, _ *Window, cx *Context[popovers]) {
					p.secondaryOpen = false
					cx.Notify()
				}))))
		})
}

func (p *popovers) renderFirst(cx *Context[popovers]) Element {
	return popover().ID("first").W(384).Gap(12).
		Child(Text("This is first level Popover, we can use deferred to render it in a floating layer.\nClick outside to close.")).
		When(!p.secondaryOpen, func(d *DivElement) {
			d.OnMouseDownOut(Listener(cx, func(p *popovers, _ MouseEvent, _ *Window, cx *Context[popovers]) {
				p.open = false
				cx.Notify()
			}))
		}).
		Child(p.renderSecondary(cx))
}

func (p *popovers) Render(_ *Window, cx *Context[popovers]) Element {
	return Div().FlexCol().Gap(12).SizeFull().Bg(White).TextColor(Black).JustifyCenter().ItemsCenter().
		Child(Div().FlexRow().Gap(16).
			Child(button("popover0").Child(Text("Opened Popover")).Child(float(0,
				popover().W(384).Gap(12).Child(Text("This is a default opened Popover, we can use deferred to render it in a floating layer."))))).
			Child(button("popover1").Child(Text("Open Popover")).
				OnClick(Listener(cx, func(p *popovers, _ ClickEvent, _ *Window, cx *Context[popovers]) {
					p.open = true
					cx.Notify()
				})).
				When(p.open, func(d *DivElement) { d.Child(float(1, p.renderFirst(cx))) }))).
		Child(Text("Here is an example text rendered, to ensure the Popover will float above this contents.")).
		Children(line(Red), line(Yellow), line(Blue), line(Green))
}

func newPopovers(*Window, *Context[popovers]) popovers { return popovers{} }

var size = scene.Size{W: 1024, H: 700}

func main() { demo.Run("Popover", size, newPopovers) }
