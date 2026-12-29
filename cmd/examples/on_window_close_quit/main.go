// Command on_window_close_quit quits when its last window closes.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/on_window_close_quit.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// closeWindow is an action.
type closeWindow struct{}

type exampleWindow struct{ focus FocusHandle }

func newWindow(w *Window, cx *Context[exampleWindow]) exampleWindow {
	v := exampleWindow{cx.FocusHandle()}
	v.focus.Focus(w)
	return v
}

func (v *exampleWindow) Render(*Window, *Context[exampleWindow]) Element {
	return Div().OnAction(func(_ closeWindow, w *Window, _ *App) { w.Close() }).TrackFocus(v.focus).
		FlexCol().Gap(12).Bg(RGB(0x505050)).SizeFull().P(40).JustifyCenter().ItemsCenter().Border(1).BorderColor(RGB(0x0000ff)).TextXl().TextColor(White).
		Child(Text("Closing the last window with cmd-w or its close button quits the application!"))
}

func open(cx *App, o WindowOptions) error {
	cx.BindKeys(Bind("cmd-w", closeWindow{}, ""))
	cx.OnWindowClosed(func(cx *App) {
		if len(cx.Windows()) == 0 {
			cx.Quit()
		}
	})
	screen := cx.Displays()[0].Visible
	for i := range 2 {
		o.Title = "Close Me"
		o.Bounds = scene.Bounds{X: screen.X + screen.W/2 + float32(i-1)*500, Y: screen.Y + 100, W: 500, H: 500}
		if _, err := cx.OpenWindow(o, newWindow); err != nil {
			return err
		}
	}
	return nil
}

func main() { demo.RunApp(open) }
