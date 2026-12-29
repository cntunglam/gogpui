package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestLists(t *testing.T) {
	x := gpuitest.New(t, size, newChat)
	c := x.Root()
	if !c.list.AtEnd() {
		t.Error("the chat does not start at its end")
	}
	x.Type("việt")
	x.Edit(gpui.InsertNewline)
	if len(c.messages) != messages+2 || c.messages[messages].text != "việt" || !c.answering {
		t.Fatalf("%d messages after Enter", len(c.messages))
	}
	x.RunUntilParked()
	if n := len(c.messages[messages+1].text); n < 600 || c.answering || !c.list.Following() {
		t.Errorf("the answer has %d bytes, following: %v", n, c.list.Following())
	}
	x.Scroll(scene.Point{X: 600, Y: 200}, scene.Point{Y: 300})
	if c.list.Following() {
		t.Error("the chat follows its end after scrolling up")
	}
	x.Click("file/3")
	if c.chosen != 3 {
		t.Errorf("row %d is chosen", c.chosen)
	}
}
