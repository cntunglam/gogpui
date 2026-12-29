//go:build darwin

package metal

import (
	"math"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

func TestRenderPaths(t *testing.T) {
	heart := func() *text.PathBuilder {
		return text.NewPath().MoveTo(100, 170).CubicTo(20, 110, 20, 30, 70, 30).QuadTo(95, 30, 100, 60).QuadTo(105, 30, 130, 30).CubicTo(180, 30, 180, 110, 100, 170)
	}
	star := func(x, y float32) *text.PathBuilder {
		b := text.NewPath().MoveTo(x, y-42)
		for i := 1; i < 5; i++ {
			sin, cos := math.Sincos(float64(i) * 4 * math.Pi / 5)
			b.LineTo(x+42*float32(sin), y-42*float32(cos))
		}
		return b.Close()
	}
	ring := func(x, y float32, inner bool) *text.PathBuilder { // two circles in opposite or the same direction
		return text.NewPath().MoveTo(x+40, y).ArcTo(40, 40, 0, false, true, x-40, y).ArcTo(40, 40, 0, false, true, x+40, y).Close().
			MoveTo(x+20, y).ArcTo(20, 20, 0, false, inner, x-20, y).ArcTo(20, 20, 0, false, inner, x+20, y).Close()
	}
	zigzag := func(y float32) *text.PathBuilder {
		return text.NewPath().MoveTo(25, y+25).LineTo(70, y-10).LineTo(90, y+25).LineTo(120, y-10).CubicTo(140, y+50, 170, y+30, 175, y-10)
	}
	for _, c := range []struct {
		name string
		draw func(add func(b *text.PathBuilder, f scene.Background))
	}{
		{"path_curves", func(add func(*text.PathBuilder, scene.Background)) {
			add(heart(), scene.LinearGradient(180, pink, blue, 0.2, 1))
		}},
		{"path_rules", func(add func(*text.PathBuilder, scene.Background)) {
			add(star(50, 50), scene.Solid(blue))
			add(star(150, 50).FillRule(text.NonZero), scene.Solid(blue))
			add(ring(50, 150, true).FillRule(text.NonZero), scene.Solid(pink))
			add(ring(150, 150, false).FillRule(text.NonZero), scene.Solid(pink))
		}},
		{"path_strokes", func(add func(*text.PathBuilder, scene.Background)) {
			add(zigzag(25).Stroke(10), scene.Solid(blue))
			add(zigzag(70).Stroke(10).Join(text.JoinRound).Cap(text.CapRound), scene.Solid(blue))
			add(zigzag(115).Stroke(10).Join(text.JoinBevel).Cap(text.CapSquare), scene.Solid(blue))
			add(zigzag(160).Stroke(4).Dash(8, 6).Cap(text.CapRound), scene.Solid(pink))
			add(text.NewPath().MoveTo(10, 10).LineTo(10, 190).Stroke(1), scene.Solid(black))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, a := offscreen(t, 200, 200), text.NewSystem().NewAtlas()
			defer a.Close()
			var s scene.Scene
			a.Begin(&s, 1)
			backdrop(&s)
			c.draw(func(b *text.PathBuilder, f scene.Background) {
				p, err := b.Build()
				if err != nil {
					t.Fatal(err)
				}
				a.DrawPath(p, f, bounds(full))
			})
			checkImage(t, c.name, render(t, r, &s))
		})
	}
}
