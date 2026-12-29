package main

import (
	"slices"
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestInput(t *testing.T) {
	x := gpuitest.New(t, size, newInputExample)
	x.Send(platform.FocusEvent{Focused: true})
	if h := x.Bounds("input").H; h != 38 {
		t.Errorf("the input is %v high", h)
	}
	x.Type("Hi")
	x.Key("cmd-a") // used by the input
	if want := []string{"shift-h", "i"}; !slices.Equal(x.Root().keys, want) {
		t.Errorf("keys %q, want %q", x.Root().keys, want)
	}
	if v := x.Root().input.Read(x.App()).Value(); v != "Hi" {
		t.Errorf("the text is %q", v)
	}
	x.Click("reset")
	if v := x.Root().input.Read(x.App()).Value(); v != "" || len(x.Root().keys) != 0 {
		t.Errorf("Reset leaves %q and %q", v, x.Root().keys)
	}
}
