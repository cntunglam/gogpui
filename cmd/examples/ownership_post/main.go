// Command ownership_post shows two entities that are connected by an event. It
// prints its result and opens no window.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/ownership_post.rs.
package main

import (
	"fmt"
	"log"

	"github.com/cntunglam/gogpui/pkg/desktop"
	. "github.com/cntunglam/gogpui/pkg/gpui"
)

type counter struct{ count int }

// change is an event of a counter.
type change struct{ increment int }

// run returns the count of an entity that adds twice what another one counts.
func run(cx *App) int {
	first := NewEntity(cx, func(*Context[counter]) counter { return counter{} })
	second := NewEntity(cx, func(cx *Context[counter]) counter {
		Subscribe(cx, first, func(c *counter, _ Entity[counter], ev change, _ *Context[counter]) {
			c.count += ev.increment * 2
		})
		return counter{first.Read(cx.App).count * 2}
	})
	first.Update(cx, func(c *counter, cx *Context[counter]) {
		c.count += 2
		cx.Notify()
		Emit(cx, change{2})
	})
	return second.Read(cx).count
}

func main() {
	err := NewApp(desktop.NewPlatform()).Run(func(cx *App) {
		fmt.Println("The second counter is at", run(cx))
		cx.Quit()
	})
	if err != nil {
		log.Fatal(err)
	}
}
