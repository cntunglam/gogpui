// Command clock shows the time and a number that goroutines raise. Between two
// changes it draws nothing and uses almost no processor time.
package main

import (
	"fmt"
	"time"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	workers = 8
	rounds  = 1000 // of each worker
)

type clock struct {
	now    time.Time
	count  int
	frames int
}

func newClock(w *Window, cx *Context[clock]) clock {
	self := cx.Entity().Downgrade()
	update := func(cx *App, f func(c *clock)) {
		if e, ok := self.Upgrade(); ok {
			e.Update(cx, func(c *clock, cx *Context[clock]) {
				f(c)
				cx.Notify()
			})
		}
	}
	for range workers {
		cx.Spawn(func() {
			for range rounds {
				cx.Dispatch(func(cx *App) { update(cx, func(c *clock) { c.count++ }) })
			}
		})
	}
	var tick func(w *Window, cx *App)
	tick = func(w *Window, cx *App) {
		now := cx.Now()
		update(cx, func(c *clock) { c.now = now })
		w.After(now.Truncate(time.Second).Add(time.Second).Sub(now), tick)
	}
	w.After(0, tick)
	return clock{now: cx.Now()}
}

func (c *clock) Render(*Window, *Context[clock]) Element {
	c.frames++
	return Div().SizeFull().FlexCol().Gap(8).JustifyCenter().ItemsCenter().Bg(RGB(0x1e1e2e)).TextColor(RGB(0xcdd6f4)).
		Child(Div().TextSize(48).Child(Text(c.now.Format("15:04:05")))).
		Child(Div().TextSm().TextColor(RGB(0x9399b2)).
			Child(Text(fmt.Sprintf("Counted to %d in %d goroutines. Frame %d.", c.count, workers, c.frames))))
}

var size = scene.Size{W: 420, H: 180}

func main() { demo.Run("Clock", size, newClock) }
