package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func TestListExample(t *testing.T) {
	x := gpuitest.New(t, size, newBottomList)
	x.RunUntilParked()
	list, track := x.Bounds("list"), x.Bounds("track")
	if last := x.Bounds("item/39"); last.Y+last.H != list.Y+list.H {
		t.Errorf("the last item is at %v in a list at %v", last, list)
	}
	if thumb := x.Bounds("thumb"); thumb.Y+thumb.H != track.Y+track.H {
		t.Errorf("at the end the thumb is at %v in a track at %v", thumb, track)
	}
	x.Scroll(scene.Point{X: 100, Y: 200}, scene.Point{Y: 1e6})
	x.RunUntilParked()
	if first, thumb := x.Bounds("item/0"), x.Bounds("thumb"); first.Y != list.Y || thumb.Y != track.Y {
		t.Errorf("at the start the first item is at %v and the thumb at %v", first, thumb)
	}
	if _, most := x.Root().list.PixelOffset(); most != 40*50-float64(list.H) {
		t.Errorf("the content is %v higher than the list", most)
	}
}
