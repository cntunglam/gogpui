package demo

import (
	"flag"
	"log"
	"time"

	"github.com/cntunglam/gogpui/pkg/desktop"
	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func parseFlags() (inactive *bool, seconds *float64) {
	inactive = flag.Bool("inactive", false, "open without taking keyboard focus")
	seconds = flag.Float64("seconds", 0, "exit after this many seconds")
	flag.Parse()
	return inactive, seconds
}

// Run opens one window with a view, and blocks until it closes.
func Run[T any, V gpui.View[T]](title string, size scene.Size, build func(w *gpui.Window, cx *gpui.Context[T]) T) {
	RunApp(func(cx *gpui.App, o gpui.WindowOptions) error {
		cx.OnWindowClosed(func(cx *gpui.App) { cx.Quit() })
		o.Title, o.Size = title, size
		_, err := cx.OpenWindow[T, V](o, build)
		return err
	})
}

// RunApp runs an application that opens its windows in ready, from options that
// follow the command line.
func RunApp(ready func(cx *gpui.App, o gpui.WindowOptions) error) {
	inactive, seconds := parseFlags()
	err := gpui.NewApp(desktop.NewPlatform()).Run(func(cx *gpui.App) {
		if err := ready(cx, gpui.WindowOptions{ShowInactive: *inactive}); err != nil {
			log.Print(err)
			cx.Quit()
			return
		}
		if *seconds > 0 {
			time.AfterFunc(time.Duration(*seconds*float64(time.Second)), func() { cx.Dispatch((*gpui.App).Quit) })
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
