package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestComponents(t *testing.T) {
	x := gpuitest.New(t, size, newGallery)
	x.Send(platform.FocusEvent{Focused: true})
	g := x.Root()
	x.Click("primary")
	if g.clicks != 1 {
		t.Errorf("a click counts as %d", g.clicks)
	}
	x.Click("sort-button")
	x.Click("popover", "item/1")
	if g.sorted != "date" {
		t.Errorf("the menu sorts by %s", g.sorted)
	}
	x.Click("tab/0", "close")
	if len(g.tabs) != 4 || g.selected != 0 {
		t.Errorf("%d tabs are left, with %d selected", len(g.tabs), g.selected)
	}
	x.Click("row/4")
	if g.status != "Row 5 is selected." {
		t.Errorf("the status is %q", g.status)
	}
}
