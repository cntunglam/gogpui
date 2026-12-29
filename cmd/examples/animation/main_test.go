package main

import (
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestBallRolls(t *testing.T) {
	x := gpuitest.New(t, size, newExample)
	start := x.Bounds("track", "ball").X
	x.Click("track")
	x.Step()
	if got := x.Bounds("track", "ball").X; got != start {
		t.Errorf("the ball jumped from %v to %v", start, got)
	}
	x.Platform().Advance(300 * time.Millisecond)
	x.Step()
	if got := x.Bounds("track", "ball").X; got <= start || got >= start+98 {
		t.Errorf("the ball is at %v on its way from %v", got, start)
	}
	x.Platform().Advance(300 * time.Millisecond)
	x.Step()
	if got := x.Bounds("track", "ball").X; got != start+98 {
		t.Errorf("the ball rolled from %v to %v", start, got)
	}
}

func TestArrowTurns(t *testing.T) {
	x := gpuitest.New(t, size, newExample)
	x.Platform().Advance(500 * time.Millisecond)
	x.Step()
	for _, s := range x.Scene().MonochromeSprites {
		if s.Transform[0] < -0.99 {
			return
		}
	}
	t.Error("the arrow is not upside down after half a second")
}
