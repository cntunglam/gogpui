package gpui_test

import (
	"fmt"
	"testing"
	"testing/fstest"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	wideIcon = `<svg viewBox="0 0 20 10"><rect width="20" height="10"/></svg>`
	tallIcon = `<svg viewBox="0 0 10 20"><rect width="10" height="20"/></svg>`
)

func TestSVGElement(t *testing.T) {
	x := show(t, func() Element {
		return Div().P(5).FlexCol().ItemsStart().TextColor(Blue).
			Child(Div().ID("natural").Child(SVG("wide.svg"))).
			Child(Div().ID("by width").Child(SVG("wide.svg").W(40))).
			Child(Div().ID("by height").Child(SVG("wide.svg").H(40))).
			Child(Div().ID("both").Child(SVG("wide.svg").Size(30).P(4).Border(1).BorderColor(Black).Bg(White).TextColor(Red).Opacity(0.5).CursorPointer())).
			Child(Div().ID("bytes").Child(SVGBytes([]byte(tallIcon)).Rotate(90).Scale(2, 1).Translate(3, 4))).
			Child(SVG("wide.svg").Hidden()).
			Child(Div().ID("padded").Child(SVG("wide.svg").P(5).Border(1).TextColor(Transparent))).
			Child(Div().ID("padded height").Child(SVG("wide.svg").P(5).H(20).TextColor(Transparent))).
			Child(SVG("wide.svg").TextColor(Transparent)).
			Child(SVG("missing.svg")).
			Child(SVG("broken.svg").Size(7))
	})
	if n := len(x.Scene().MonochromeSprites); n != 1 { // that of SVGBytes
		t.Errorf("%d icons without files", n)
	}
	files := fstest.MapFS{"wide.svg": {Data: []byte(wideIcon)}, "broken.svg": {Data: []byte("<svg")}}
	x.Update(func(_ *screen, cx *Context[screen]) { cx.SetAssets(files) })
	x.Step()

	for name, want := range map[string]scene.Bounds{
		"natural": bounds(5, 5, 20, 10), "by width": bounds(5, 15, 40, 20), "by height": bounds(5, 35, 80, 40), "both": bounds(5, 75, 30, 30), "bytes": bounds(5, 105, 10, 20),
		"padded": bounds(5, 125, 32, 22), "padded height": bounds(5, 147, 30, 20),
	} {
		if got := x.Bounds(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	got := x.Scene().MonochromeSprites
	if len(got) != 5 {
		t.Fatalf("%d icons", len(got))
	}
	if s := got[0]; s.Color != [4]float32{0, 0, 1, 1} || s.Bounds != [4]float32{9, 9, 42, 22} {
		t.Errorf("the first icon: %+v", s)
	}
	if s := got[3]; s.Color != [4]float32{0.5, 0, 0, 0.5} || s.Bounds != [4]float32{19, 159, 42, 42} {
		t.Errorf("an icon with a box: %+v", s)
	}
	if s := got[4]; s.Translation != [2]float32{6, 8} || s.Transform[1] != 2 || s.Transform[2] != -1 {
		t.Errorf("a turned icon: %+v", s)
	}
	x.Move(scene.Point{X: 10, Y: 80})
	if got := x.Platform().Cursor(); got != platform.CursorPointingHand {
		t.Errorf("cursor %v over an icon", got)
	}

	// New files replace what was read.
	x.Update(func(_ *screen, cx *Context[screen]) { cx.SetAssets(fstest.MapFS{"wide.svg": {Data: []byte(tallIcon)}}) })
	x.Step()
	if got := x.Bounds("natural"); got != bounds(5, 5, 10, 20) {
		t.Errorf("an icon from new files is at %v", got)
	}
}

func TestIconsAreForgotten(t *testing.T) {
	n := 0
	x := show(t, func() Element {
		n++
		return Div().
			Child(SVGBytes([]byte(wideIcon))).
			Child(SVGBytes(fmt.Appendf(nil, `<svg><path d="M0 0H%d"/></svg>`, n)))
	})
	for range 1000 {
		redraw(x)
	}
	if n < 1000 || IconCount(x.App()) > 200 {
		t.Errorf("%d drawings are kept after %d frames", IconCount(x.App()), n)
	}
}
