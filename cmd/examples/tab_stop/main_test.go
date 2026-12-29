package main

import (
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestTabStop(t *testing.T) {
	x := gpuitest.New(t, size, newExample)
	names := []ElementID{{Name: "el1"}, {Name: "el2"}}
	for i := range 5 {
		names = append(names, ElementID{Name: "item", Index: i})
	}
	for _, g := range []string{"button-6-", "button-7-"} {
		for _, i := range []string{"1", "2", "3"} {
			names = append(names, ElementID{Name: g + i})
		}
	}
	focused := func() string { // the element with the thick blue border
		for _, q := range x.Scene().Quads {
			if q.BorderColor != Blue {
				continue
			}
			for _, n := range names {
				b, err := x.Window().FindElement(n)
				if err != nil {
					t.Fatal(err)
				}
				if q.Bounds == [4]float32{b.X * 2, b.Y * 2, b.W * 2, b.H * 2} {
					return n.String()
				}
			}
		}
		return ""
	}
	order := []string{"item", "item 1", "item 4", "item 2", "el1", "el2",
		"button-6-1", "button-6-2", "button-6-3", "button-7-1", "button-7-2", "button-7-3"}
	for _, want := range append(order, order[0]) {
		if x.Key("tab"); focused() != want {
			t.Errorf("tab: %q, want %q", focused(), want)
		}
	}
	slices.Reverse(order)
	for _, want := range order {
		if x.Key("shift-tab"); focused() != want {
			t.Errorf("shift-tab: %q, want %q", focused(), want)
		}
	}
	x.Click("el2")
	if got := x.Root().message; focused() != "el2" || got != "You have clicked Button 2." {
		t.Errorf("after a click: %q has the focus, message %q", focused(), got)
	}
}
