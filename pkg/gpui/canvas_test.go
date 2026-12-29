package gpui_test

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func square(x, y, side float32) *Path {
	p, err := NewPath().MoveTo(x, y).LineTo(x+side, y).LineTo(x+side, y+side).LineTo(x, y+side).Close().Build()
	if err != nil {
		panic(err)
	}
	return p
}

func TestCanvas(t *testing.T) {
	var log []string
	var outer Hitbox
	hovered := false
	x := show(t, func() Element {
		c := Canvas(func(b scene.Bounds, w *Window, _ *App) any {
			log = append(log, "prepaint")
			outer = w.InsertHitbox(scene.Bounds{W: 200, H: 200}, HitboxNormal)
			if got := w.TextStyle().Size; got != 30 {
				t.Errorf("text of size %v in Prepaint", got)
			}
			return b
		}, func(b scene.Bounds, state any, w *Window, _ *App) {
			log = append(log, "paint")
			hovered = outer.Hovered(w)
			if state != b || w.TextStyle().Size != 30 {
				t.Errorf("state %v at %v, text of size %v", state, b, w.TextStyle().Size)
			}
			w.PaintPath(square(b.X+10, b.Y+10, 100), Solid(Red))
			w.PaintPath(square(b.X+10, b.Y+10, 100), Solid(Transparent))
		})
		return Div().P(5).FlexCol().
			Child(c.W(50).H(40).TextSize(30).Bg(Blue).Border(1).BorderColor(Black).OverflowHidden().Opacity(0.5).CursorPointer()).
			Child(Canvas(nil, nil).Size(10)).
			Child(Canvas(func(scene.Bounds, *Window, *App) any { t.Error("Prepaint of a hidden canvas"); return nil },
				func(scene.Bounds, any, *Window, *App) { t.Error("Paint of a hidden canvas") }).Hidden())
	})
	expectLines(t, "phases", log, "prepaint", "paint")
	s := x.Scene()
	if len(s.Paths) != 1 || len(s.Quads) != 2 {
		t.Fatalf("%d paths and %d quads", len(s.Paths), len(s.Quads))
	}
	p := s.Paths[0]
	if p.Bounds != [4]float32{30, 30, 120, 120} || p.FillBounds != [4]float32{30, 30, 200, 200} || p.ContentMask != [4]float32{12, 12, 96, 76} {
		t.Errorf("a path at %v, clipped to %v", p.Bounds, p.ContentMask)
	}
	if p.Background.Color0 != [4]float32{0.5, 0, 0, 0.5} || s.Quads[0].Order >= p.Order || p.Order >= s.Quads[1].Order {
		t.Errorf("color %v, orders %d, %d, %d", p.Background.Color0, s.Quads[0].Order, p.Order, s.Quads[1].Order)
	}
	x.Move(scene.Point{X: 20, Y: 20})
	if got := x.Platform().Cursor(); got != platform.CursorPointingHand {
		t.Errorf("cursor %v over the canvas", got)
	}
	for at, want := range map[scene.Point]bool{{X: 20, Y: 20}: true, {X: 100, Y: 20}: false} {
		x.Move(at)
		x.Window().Refresh()
		x.Step()
		if hovered != want {
			t.Errorf("a hitbox larger than the canvas at %v: hovered %v", at, hovered)
		}
	}
}

// A crowded window that becomes nearly empty gets sharp without further changes.
func TestShapesSettle(t *testing.T) {
	n := 400
	x := show(t, func() Element {
		return Canvas(nil, func(b scene.Bounds, _ any, w *Window, _ *App) {
			for i := range n {
				x, y := float32(i%10)*50, float32(i%7)*50
				p, err := NewPath().Stroke(2).MoveTo(x, y).CubicTo(x+250+float32(i), y, x+250, y+400, x+500, y+400).Build()
				if err != nil {
					t.Fatal(err)
				}
				w.PaintPath(p, Solid(Red))
			}
		}).W(1000).H(800)
	})
	x.Resize(scene.Size{W: 1000, H: 800}, 2)
	coarse := func() (n int) {
		x.RunUntilParked()
		for _, p := range x.Scene().Paths {
			if p.AtlasBounds[2] != p.Bounds[2] {
				n++
			}
		}
		return n
	}
	if coarse() == 0 {
		t.Fatal("the window is not crowded")
	}
	n = 10
	x.Window().Refresh()
	if n := coarse(); n != 0 {
		t.Errorf("%d tiles stay coarse", n)
	}
}
