package main

import (
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestOpensWindows(t *testing.T) {
	for name, want := range map[string]WindowOptions{
		"Normal": {}, "Popup": {Kind: WindowPopup}, "Floating": {Kind: WindowFloating}, "Unresizable": {FixedSize: true},
		"Custom Titlebar": {Titlebar: Titlebar{Hidden: true}},
	} {
		x := gpuitest.New(t, size, func(*Window, *Context[windowDemo]) windowDemo { return windowDemo{} })
		x.Click(ElementID{Name: name}.Name)
		x.RunUntilParked()
		got := x.Platform().Options()
		if want.Title, want.Size = name, got.Size; got != want || len(x.App().Windows()) != 2 {
			t.Errorf("%s opened %+v", name, got)
		}
		for _, w := range x.App().Windows() {
			w.Close()
		}
	}
	x := gpuitest.New(t, size, func(*Window, *Context[windowDemo]) windowDemo { return windowDemo{} })
	x.Click("Invisible for 3 Seconds")
	x.Advance(3 * time.Second)
	if got := x.Platform().WindowCalls(); len(got) != 1 || got[0] != "activate" {
		t.Errorf("the hidden window got %q", got)
	}
}
