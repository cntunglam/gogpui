package main

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestPopover(t *testing.T) {
	x := gpuitest.New(t, size, newPopovers)
	expect := func(when string, first, second bool) {
		t.Helper()
		for id, want := range map[string]bool{"first": first, "second": second} {
			_, err := x.Window().FindElement(ElementID{Name: id})
			if got := err == nil; got != want {
				t.Errorf("%s: %s is open: %v, want %v", when, id, got, want)
			}
		}
	}
	outside := func() {
		x.Down(scene.Point{X: 5, Y: 5})
		x.Up(scene.Point{X: 5, Y: 5})
	}
	expect("at the start", false, false)
	x.Click("popover1")
	expect("after a click", true, false)
	x.Click("first") // inside
	expect("after a click inside", true, false)
	x.Click("secondary-btn")
	expect("after a click on the child's button", true, true)
	outside()
	expect("after a click outside", true, false)
	outside()
	expect("after another click outside", false, false)
}
