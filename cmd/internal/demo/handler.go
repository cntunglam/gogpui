package demo

import (
	"log"
	"sync/atomic"
	"time"

	"github.com/cntunglam/gogpui/pkg/desktop"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// RunHandler opens one window without package gpui and blocks until it closes. New receives the platform
// and returns the window's handler with a function that receives the window.
func RunHandler(title string, size scene.Size, new func(platform.Platform) (platform.WindowHandler, func(platform.PlatformWindow))) {
	inactive, seconds := parseFlags()

	p := desktop.NewPlatform()
	var expired atomic.Bool
	ready := func() {
		h, opened := new(p)
		w, err := p.OpenWindow(platform.WindowOptions{Title: title, Size: size, ShowInactive: *inactive}, h)
		if err != nil {
			log.Print(err)
			p.Quit()
			return
		}
		opened(w)
		if *seconds > 0 {
			time.AfterFunc(time.Duration(*seconds*float64(time.Second)), func() {
				expired.Store(true)
				p.WakeUp()
			})
		}
	}
	wake := func() {
		if expired.Load() {
			p.Quit()
		}
	}
	if err := p.Run(ready, wake); err != nil {
		log.Fatal(err)
	}
}
