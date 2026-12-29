package main

import (
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestClock(t *testing.T) {
	x := gpuitest.New(t, size, newClock)
	x.Advance(0)
	x.RunUntilParked()
	c := x.Root()
	if c.count != workers*rounds {
		t.Errorf("counted to %d, want %d", c.count, workers*rounds)
	}
	x.Advance(300 * time.Millisecond)
	x.Advance(700 * time.Millisecond)
	x.RunUntilParked()
	start, frames := c.now, c.frames
	for i := range 5 {
		x.Advance(time.Second)
		x.RunUntilParked()
		if want := start.Add(time.Duration(i+1) * time.Second); !c.now.Equal(want) {
			t.Errorf("the clock shows %v, want %v", c.now, want)
		}
	}
	if got := c.frames - frames; got != 5 {
		t.Errorf("%d frames in 5 seconds", got)
	}
	if n := x.Platform().Timers(); n != 1 {
		t.Errorf("%d timers, want 1", n)
	}
}
