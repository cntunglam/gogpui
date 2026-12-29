package main

import (
	"math"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestWindowsAreWhereTheyShouldBe(t *testing.T) {
	p := platform.NewTestPlatform()
	err := NewApp(p).Run(func(cx *App) {
		if err := open(cx, WindowOptions{}); err != nil {
			t.Fatal(err)
		}
		want := labels(cx.Displays()[0])
		if len(cx.Windows()) != 9 {
			t.Errorf("%d windows", len(cx.Windows()))
		}
		for i, w := range cx.Windows() {
			got := w.Bounds()
			if b := want[i].bounds; math.Abs(float64(got.X-b.X)) > 0.5 || math.Abs(float64(got.Y-b.Y)) > 0.5 || got.W != b.W || got.H != b.H {
				t.Errorf("%s is at %v, want %v", want[i].text, got, b)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}
