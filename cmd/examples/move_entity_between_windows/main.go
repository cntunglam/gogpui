// Command move_entity_between_windows moves a running view to a new window.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/move_entity_between_windows.rs.
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// traveler keeps what it counts when it moves.
type traveler struct{ ticks, moves int }

func (v *traveler) Render(w *Window, cx *Context[traveler]) Element {
	return Div().FlexCol().Gap(12).Bg(RGB(0x505050)).SizeFull().JustifyCenter().ItemsCenter().TextXl().TextColor(White).
		Child(Text("Hello, World!")).
		Child(Text(fmt.Sprintf("Ticks seen by the entity: %d", v.ticks))).
		Child(Text(fmt.Sprintf("Moves of the entity: %d", v.moves))).
		Child(Div().ID("move").Px(16).Py(8).Bg(RGB(0x4040ff)).Rounded(6).Child(Text("Move me to a new window")).
			OnClick(Listener(cx, func(v *traveler, _ ClickEvent, w *Window, cx *Context[traveler]) {
				v.moves++
				me := cx.Entity()
				cx.Dispatch(func(cx *App) {
					if err := show(cx, me); err != nil {
						log.Print(err)
						return
					}
					w.Close()
				})
			})))
}

// host is a window's root view. It shows a traveler and tells it the time.
type host struct{ guest Entity[traveler] }

func (h *host) Render(*Window, *Context[host]) Element { return ViewOf(h.guest) }

func show(cx *App, guest Entity[traveler]) error {
	o := options
	o.Title, o.Size = "Move an Entity", scene.Size{W: 500, H: 500}
	_, err := cx.OpenWindow(o, func(w *Window, _ *Context[host]) host {
		var tick func(w *Window, cx *App)
		tick = func(w *Window, cx *App) {
			guest.Update(cx, func(v *traveler, cx *Context[traveler]) { v.ticks++; cx.Notify() })
			w.After(time.Second, tick)
		}
		w.After(time.Second, tick)
		return host{guest}
	})
	return err
}

var options WindowOptions // from the command line

func open(cx *App, o WindowOptions) error {
	options = o
	cx.OnWindowClosed(func(cx *App) {
		if len(cx.Windows()) == 0 {
			cx.Quit()
		}
	})
	return show(cx, NewEntity(cx, func(*Context[traveler]) traveler { return traveler{} }))
}

func main() { demo.RunApp(open) }
