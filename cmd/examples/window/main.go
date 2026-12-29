// Command window opens windows of every kind.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/window.rs.
package main

import (
	"log"
	"time"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func button(text string, onClick func(w *Window, cx *App)) Element {
	return Div().ID(text).FlexNone().Px(8).Bg(RGB(0xf7f7f7)).Active(func(s *StyleBuilder) { s.Opacity(0.85) }).
		Border(1).BorderColor(RGB(0xe0e0e0)).Rounded(4).CursorPointer().Child(Text(text)).
		OnClick(func(_ ClickEvent, w *Window, cx *App) { onClick(w, cx) })
}

type subWindow struct{ titlebar bool }

func (v *subWindow) Render(*Window, *Context[subWindow]) Element {
	return Div().FlexCol().Bg(White).SizeFull().Gap(8).
		When(v.titlebar, func(d *DivElement) {
			d.Child(Div().Flex().ItemsCenter().JustifyCenter().H(32).WFull().Bg(Blue).TextColor(White).WindowDrag().Child(Text("Custom Titlebar")))
		}).
		Child(Div().P(32).FlexCol().Gap(8).Child(Text("SubWindow")).Child(button("Close", func(w *Window, _ *App) { w.Close() })))
}

type windowDemo struct{ options WindowOptions }

func (v *windowDemo) Render(*Window, *Context[windowDemo]) Element {
	open := func(name string, change func(o *WindowOptions)) Element {
		return button(name, func(_ *Window, cx *App) {
			o := v.options
			o.Title, o.Size = name, scene.Size{W: 300, H: 300}
			change(&o)
			w, err := cx.OpenWindow(o, func(*Window, *Context[subWindow]) subWindow { return subWindow{titlebar: o.Titlebar.Hidden} })
			if err != nil {
				log.Print(err)
			} else if o.Hidden {
				w.After(3*time.Second, func(w *Window, _ *App) { w.Activate() })
			}
		})
	}
	return Div().P(16).Flex().Wrap().Bg(White).SizeFull().JustifyCenter().ContentCenter().Gap(8).Children(
		open("Normal", func(*WindowOptions) {}),
		open("Popup", func(o *WindowOptions) { o.Kind = WindowPopup }),
		open("Floating", func(o *WindowOptions) { o.Kind = WindowFloating }),
		open("Custom Titlebar", func(o *WindowOptions) { o.Titlebar.Hidden = true }),
		open("Invisible for 3 Seconds", func(o *WindowOptions) { o.Hidden = true }),
		open("Unmovable", func(o *WindowOptions) { o.NotMovable, o.Titlebar.Hidden = true, true }),
		open("Unresizable", func(o *WindowOptions) { o.FixedSize = true }),
		open("Unminimizable", func(o *WindowOptions) { o.NotMinimizable = true }),
		button("Hide Application", func(w *Window, cx *App) {
			cx.Hide()
			w.After(3*time.Second, func(_ *Window, cx *App) { cx.Activate() })
		}),
	)
}

var size = scene.Size{W: 800, H: 600}

func main() {
	demo.RunApp(func(cx *App, o WindowOptions) error {
		main := o
		main.Title, main.Size = "Windows", size
		w, err := cx.OpenWindow(main, func(*Window, *Context[windowDemo]) windowDemo { return windowDemo{o} })
		if err == nil {
			cx.OnWindowClosed(func(cx *App) {
				if len(cx.Windows()) == 0 || cx.Windows()[0] != w {
					cx.Quit()
				}
			})
		}
		return err
	})
}
