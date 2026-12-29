package text

import (
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
)

func build(t testing.TB, b *PathBuilder) *Path {
	t.Helper()
	p, err := b.Build()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func rect(b *PathBuilder, x, y, w, h float32) *PathBuilder {
	return b.MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, y+h).LineTo(x, y+h).Close()
}

// picture is the coverage of a scene's paths, from 0 to 1.
type picture struct {
	w, h   int
	pixels []float64
}

func (p *picture) at(x, y int) float64 { return p.pixels[y*p.w+x] }

func (p *picture) sum() (total float64) {
	for _, v := range p.pixels {
		total += v
	}
	return total
}

// photograph draws paths the way the renderer does, on an area of w by h pixels.
func photograph(t testing.TB, a *Atlas, sc *scene.Scene, w, h int, scale float32, paths ...*Path) *picture {
	t.Helper()
	sc.Drawn = true
	sc.Clear()
	a.Begin(sc, scale)
	mask := scene.Bounds{W: float32(w) / scale, H: float32(h) / scale}
	for _, p := range paths {
		a.DrawPath(p, scene.Background{}, mask)
	}
	atlas := map[[2]int]byte{}
	for _, s := range a.tiles.shelves {
		for _, g := range s.glyphs {
			for y := range g.h {
				for x := range g.w {
					atlas[[2]int{g.x + x, g.y + y}] = g.pixels[y*(g.w+1)+x]
				}
			}
		}
	}
	out := &picture{w, h, make([]float64, w*h)}
	for _, s := range sc.Paths {
		b, from := s.Bounds, s.AtlasBounds
		for y := max(int(b[1]), 0); y < min(int(b[1]+b[3]), h); y++ {
			for x := max(int(b[0]), 0); x < min(int(b[0]+b[2]), w); x++ {
				// Like texture_position and a linear sampler in the shaders.
				u := from[0] + (float32(x)+0.5-b[0])/b[2]*from[2]
				v := from[1] + (float32(y)+0.5-b[1])/b[3]*from[3]
				u = min(max(u, from[0]+0.5), from[0]+from[2]-0.5) - 0.5
				v = min(max(v, from[1]+0.5), from[1]+from[3]-0.5) - 0.5
				iu, iv := int(u), int(v)
				fu, fv := float64(u)-float64(iu), float64(v)-float64(iv)
				sample := func(dx, dy int) float64 { return float64(atlas[[2]int{iu + dx, iv + dy}]) / 255 }
				c := (sample(0, 0)*(1-fu)+sample(1, 0)*fu)*(1-fv) + (sample(0, 1)*(1-fu)+sample(1, 1)*fu)*fv
				if c > 0 && out.pixels[y*w+x] > 0 && len(paths) == 1 {
					t.Fatalf("two tiles draw the pixel %d, %d", x, y)
				}
				out.pixels[y*w+x] += c
			}
		}
	}
	return out
}

func shoot(t testing.TB, w, h int, b *PathBuilder) *picture {
	t.Helper()
	var sc scene.Scene
	return photograph(t, NewSystem().NewAtlas(), &sc, w, h, 1, build(t, b))
}

func TestCoverageOfRectangles(t *testing.T) {
	overlap := func(a0, a1, b0, b1 float64) float64 { return max(min(a1, b1)-max(a0, b0), 0) }
	for i := range 4 {
		for j := range 4 {
			x, y := 3+float64(i)/4, 5+float64(j)/4
			const w, h = 6.5, 2.25
			p := shoot(t, 16, 16, rect(NewPath(), float32(x), float32(y), w, h))
			for v := range 16 {
				for u := range 16 {
					want := overlap(x, x+w, float64(u), float64(u+1)) * overlap(y, y+h, float64(v), float64(v+1))
					if got := p.at(u, v); math.Abs(got-want) > 0.51/255 {
						t.Fatalf("a rectangle at %v, %v: pixel %d, %d is %v, want %v", x, y, u, v, got, want)
					}
				}
			}
		}
	}
}

func TestNearlyCoveredTile(t *testing.T) {
	if got := shoot(t, 4, 4, rect(NewPath(), 0, 0, 0.9, 1)).sum(); math.Abs(got-0.9) > 0.01 {
		t.Errorf("a rectangle that covers 90%% of a pixel covers %v", got)
	}
}

// Every pixel is compared with 32 by 32 samples of the shape.
func TestCoverageOfTriangles(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 60 {
		var x, y [3]float64
		for i := range x {
			x[i], y[i] = float64(r.IntN(400)-100)/8, float64(r.IntN(400)-100)/8
		}
		p := shoot(t, 24, 24, NewPath().MoveTo(float32(x[0]), float32(y[0])).LineTo(float32(x[1]), float32(y[1])).LineTo(float32(x[2]), float32(y[2])))
		side := func(i int, u, v float64) bool {
			j := (i + 1) % 3
			return (x[j]-x[i])*(v-y[i])-(y[j]-y[i])*(u-x[i]) > 0
		}
		for v := range 24 {
			for u := range 24 {
				inside := 0
				for k := range 32 * 32 {
					su, sv := float64(u)+(float64(k%32)+0.5)/32, float64(v)+(float64(k/32)+0.5)/32
					if s := side(0, su, sv); s == side(1, su, sv) && s == side(2, su, sv) {
						inside++
					}
				}
				if got, want := p.at(u, v), float64(inside)/1024; math.Abs(got-want) > 0.05 {
					t.Fatalf("triangle %v %v: pixel %d, %d is %v, want %v", x, y, u, v, got, want)
				}
			}
		}
	}
}

func TestFillRules(t *testing.T) {
	nested := func() *PathBuilder { return rect(rect(rect(NewPath(), 0, 0, 30, 30), 5, 5, 20, 20), 10, 10, 10, 10) }
	if got := shoot(t, 32, 32, nested()).sum(); math.Abs(got-(900-400+100)) > 0.1 {
		t.Errorf("even-odd: area %v, want 600", got)
	}
	if got := shoot(t, 32, 32, nested().FillRule(NonZero)).sum(); math.Abs(got-900) > 0.1 {
		t.Errorf("non-zero: area %v, want 900", got)
	}
	between := func() *PathBuilder { return rect(rect(NewPath(), 0, 0, 30, 30), 5.5, 5, 20, 20) }
	if got := shoot(t, 32, 32, between()).sum(); math.Abs(got-500) > 0.1 {
		t.Errorf("even-odd between pixels: area %v, want 500", got)
	}
	hole := rect(NewPath(), 0, 0, 30, 30).MoveTo(5, 5).LineTo(5, 25).LineTo(25, 25).LineTo(25, 5).FillRule(NonZero)
	if got := shoot(t, 32, 32, hole).sum(); math.Abs(got-500) > 0.1 {
		t.Errorf("a contour in the other direction: area %v, want 500", got)
	}
}

func TestAreas(t *testing.T) {
	line := func() *PathBuilder { return NewPath().MoveTo(20, 20).LineTo(60, 20).Stroke(10) }
	corner := func() *PathBuilder { return NewPath().MoveTo(20, 20).LineTo(60, 20).LineTo(60, 60).Stroke(10) }
	circle := func(r float32) *PathBuilder {
		return NewPath().MoveTo(50+r, 50).ArcTo(r, r, 0, false, true, 50-r, 50).ArcTo(r, r, 0, false, true, 50+r, 50).Close()
	}
	sharp := func() *PathBuilder { return NewPath().MoveTo(20, 40).LineTo(80, 50).LineTo(20, 60).Stroke(6) }
	angle := math.Pi - 2*math.Atan2(10, 60) // of its turn
	legs := 2 * math.Hypot(60, 10) * 6
	inner := 9 * math.Tan(angle/2) // where the legs overlap
	for _, c := range []struct {
		name string
		path *PathBuilder
		want float64
	}{
		{"line", line(), 400},
		{"round caps", line().Cap(CapRound), 400 + math.Pi*25},
		{"square caps", line().Cap(CapSquare), 500},
		{"miter", corner(), 800 - 25 + 25},
		{"bevel", corner().Join(JoinBevel), 800 - 25 + 12.5},
		{"round join", corner().Join(JoinRound), 800 - 25 + math.Pi*25/4},
		{"a sharp corner is cut off", sharp(), legs - inner + 9*math.Sin(angle)/2},
		{"a sharp corner within the limit", sharp().MiterLimit(20), legs - inner + inner},
		{"the way back", NewPath().MoveTo(20, 20).LineTo(60, 20).LineTo(30, 20).Stroke(10), 400},
		{"closed", rect(NewPath(), 20, 20, 40, 40).Stroke(10), 50*50 - 30*30},
		{"closed twice", NewPath().MoveTo(20, 20).LineTo(60, 20).LineTo(60, 60).LineTo(20, 60).LineTo(20, 20).Close().Stroke(10), 50*50 - 30*30},
		{"disc", circle(30), math.Pi * 900},
		{"ring", circle(30).Stroke(10), math.Pi * (35*35 - 25*25)},
		{"a ring wider than its radius", circle(4).Stroke(20), math.Pi * 14 * 14},
		{"a thick curve has no corners", circle(1).Stroke(40).Join(JoinBevel), math.Pi * 21 * 21},
		{"nor in the other direction", NewPath().MoveTo(51, 50).ArcTo(1, 1, 0, false, false, 49, 50).ArcTo(1, 1, 0, false, false, 51, 50).Close().Stroke(40).Join(JoinBevel), math.Pi * 21 * 21},
		{"counterclockwise ring", NewPath().MoveTo(80, 50).ArcTo(30, 30, 0, false, false, 20, 50).ArcTo(30, 30, 0, false, false, 80, 50).Close().Stroke(10), math.Pi * (35*35 - 25*25)},
		{"parabola", NewPath().MoveTo(10, 10).QuadTo(50, 90, 90, 10), 2.0 / 3 * 80 * 40},
		{"cubic", NewPath().MoveTo(10, 10).CubicTo(10, 70, 90, 70, 90, 10), 3.0 / 5 * 80 * 60},
		{"dashes", line().Dash(5, 3), 5 * 5 * 10},
		{"an odd number of dashes", line().Dash(10), 200},
		{"dash offset", line().Dash(30, 10).DashOffset(20), 400 - 10*10},
		{"negative offset", line().Dash(30, 10).DashOffset(-5), 300},
		{"dashes around a corner", corner().Dash(30, 20), 300 + 300},
		{"dots", line().Dash(0, 20).Cap(CapRound), math.Pi * 25 * 2},
		{"dashes along a curve", circle(30).Stroke(4).Dash(math.Pi*3, math.Pi*3), math.Pi * 30 * 4},
		{"invalid dashes", line().Dash(5, -3), 400},
		{"dashes of no length", line().Dash(0, 0), 400},
		{"too many dashes", line().Dash(1e-9), 400},
		{"round point", NewPath().MoveTo(50, 50).LineTo(50, 50).Stroke(10).Cap(CapRound), math.Pi * 25},
		{"square point", NewPath().MoveTo(50, 50).Close().Stroke(10).Cap(CapSquare), 100},
		{"round point with dashes", NewPath().MoveTo(50, 50).LineTo(50, 50).Stroke(10).Cap(CapRound).Dash(3), math.Pi * 25},
		{"closed point with dashes", NewPath().MoveTo(50, 50).Close().Stroke(10).Cap(CapSquare).Dash(3), 100},
		{"point", NewPath().MoveTo(50, 50).LineTo(50, 50).Stroke(10), 0},
		{"no width", line().Stroke(0), 0},
		{"nothing", NewPath(), 0},
		{"scaled", rect(NewPath(), 5, 5, 10, 10).Stroke(2).Scale(3), (36*36 - 24*24)},
		{"turned", line().Translate(-40, -20).Rotate(30).Translate(50, 50), 400},
		{"mirrored", rect(NewPath(), 5, 5, 10, 10).Stroke(2).Scale(-3).Translate(80, 80), (36*36 - 24*24)},
		{"half an ellipse", NewPath().MoveTo(20, 50).ArcTo(30, 15, 0, true, true, 80, 50), math.Pi * 30 * 15 / 2},
		{"an arc that is too small grows", NewPath().MoveTo(20, 50).ArcTo(3, 3, 0, false, true, 80, 50), math.Pi * 900 / 2},
		{"small arc", NewPath().MoveTo(50, 20).ArcTo(30, 30, 0, false, true, 80, 50).LineTo(50, 50), math.Pi * 900 / 4},
		{"large arc", NewPath().MoveTo(50, 20).ArcTo(30, 30, 0, true, false, 80, 50).LineTo(50, 50), math.Pi * 900 * 3 / 4},
		{"turned ellipse", NewPath().MoveTo(50, 20).ArcTo(30, 10, 90, false, true, 50, 80).ArcTo(30, 10, 90, false, true, 50, 20), math.Pi * 300},
		{"arc without a radius", NewPath().MoveTo(20, 20).ArcTo(0, 5, 0, false, true, 60, 20).LineTo(60, 40), 400},
		{"without MoveTo", NewPath().LineTo(20, 0).LineTo(20, 20), 200},
		{"after Close", NewPath().MoveTo(20, 20).LineTo(40, 20).LineTo(40, 40).Close().LineTo(0, 20).LineTo(0, 0), 200 + 200},
	} {
		if got := shoot(t, 100, 100, c.path).sum(); math.Abs(got-c.want) > 0.7+c.want*0.003 {
			t.Errorf("%s: area %.2f, want %.2f", c.name, got, c.want)
		}
	}
}

// A curved stroke is compared with the distance of samples from the curve.
func TestCurvedStroke(t *testing.T) {
	const width = 14
	at := func(s float64) (x, y float64) { // the same curve as below
		a, b, c, d := (1-s)*(1-s)*(1-s), 3*s*(1-s)*(1-s), 3*s*s*(1-s), s*s*s
		return a*10 + b*110 + c*-20 + d*85, a*20 + b*10 + c*95 + d*80
	}
	p := shoot(t, 100, 100, NewPath().MoveTo(10, 20).CubicTo(110, 10, -20, 95, 85, 80).Stroke(width).Cap(CapRound))
	var xs, ys [2001]float64
	for i := range xs {
		xs[i], ys[i] = at(float64(i) / 2000)
	}
	worst := 0.0
	for v := range 100 {
		for u := range 100 {
			inside := 0
			for k := range 64 {
				x, y := float64(u)+(float64(k%8)+0.5)/8, float64(v)+(float64(k/8)+0.5)/8
				for i := range xs {
					if dx, dy := xs[i]-x, ys[i]-y; dx*dx+dy*dy <= width*width/4 {
						inside++
						break
					}
				}
			}
			worst = max(worst, math.Abs(p.at(u, v)-float64(inside)/64))
		}
	}
	if worst > 0.1 {
		t.Errorf("a pixel differs by %v", worst)
	}
}

func TestPathTiles(t *testing.T) {
	const side = 3000
	circle := NewPath().MoveTo(side, side/2).ArcTo(side/2, side/2, 0, true, true, side/2, 0).LineTo(side/2, side/2).Close()
	var sc scene.Scene
	a := NewSystem().NewAtlas()
	p := photograph(t, a, &sc, side, side, 1, build(t, circle))
	if got, want := p.sum(), math.Pi*side*side/4*3/4; math.Abs(got-want) > want*1e-4 {
		t.Errorf("area %v, want %v", got, want)
	}
	for i := range side { // along two lines across all tiles
		x := math.Sqrt(side*side/4 - math.Pow(float64(i)+0.5-side/2, 2))
		if i > side/2+1 && int(side/2-x)+2 < side/2 {
			if got := p.at(side/2-1, i); got < 0.99 {
				t.Fatalf("a seam at row %d: %v", i, got)
			}
		}
	}
	if len(a.tiles.entries) > 120 || len(sc.Paths) < 400 {
		t.Errorf("%d bitmaps for %d tiles: tiles that are covered need none", len(a.tiles.entries), len(sc.Paths))
	}
	for _, s := range sc.Paths {
		if s.FillBounds != [4]float32{0, 0, side, side} {
			t.Fatalf("fill bounds %v", s.FillBounds)
		}
	}
}

// Lines that leave a tile between two rows.
func TestShallowLinesAcrossTiles(t *testing.T) {
	p := shoot(t, 700, 60, NewPath().MoveTo(0, 0).LineTo(700, 0).LineTo(700, 50))
	for x := range 700 {
		sum := 0.0
		for y := range 60 {
			sum += p.at(x, y)
		}
		if want := (float64(x) + 0.5) * 50 / 700; math.Abs(sum-want) > 0.03 {
			t.Fatalf("column %d has the area %v, want %v", x, sum, want)
		}
	}
}

func TestShapesDiffer(t *testing.T) {
	line := func() *PathBuilder { return NewPath().MoveTo(1, 2).LineTo(5, 6).LineTo(9, 2).Stroke(2).Dash(3) }
	seen := map[[2]uint64]int{}
	for i, b := range []*PathBuilder{
		line(), line().Stroke(3), line().Cap(CapRound), line().Join(JoinRound), line().MiterLimit(1), line().Dash(4), line().Dash(3, 3, 3),
		line().DashOffset(1), line().Scale(2), line().Rotate(5), line().LineTo(1, 2), line().Close(),
		NewPath().MoveTo(1, 2).LineTo(5, 6).LineTo(9, 2), NewPath().MoveTo(1, 2).LineTo(5, 6).LineTo(9, 2).FillRule(NonZero),
		NewPath().MoveTo(1, 2).QuadTo(5, 6, 9, 2), NewPath().MoveTo(1, 2).LineTo(5, 6).MoveTo(9, 2), NewPath().MoveTo(1, 2).LineTo(5, 6).LineTo(9, 2.01),
		NewPath().LineTo(0.001, 0).LineTo(0, 0.001).Scale(1e4), NewPath().LineTo(0.0012, 0).LineTo(0, 0.001).Scale(1e4),
	} {
		h := build(t, b).hash
		if other, ok := seen[h]; ok {
			t.Errorf("paths %d and %d count as the same shape", other, i)
		}
		seen[h] = i
	}
}

func TestBuilderIsReused(t *testing.T) {
	dashes := []float32{10}
	b := NewPath().MoveTo(20, 20).LineTo(60, 20).Stroke(10).Dash(dashes...)
	p := build(t, b)
	dashes[0] = 99
	if again := build(t, b); again.hash != p.hash || again.x != p.x {
		t.Error("a second path from the same builder differs")
	}
	b.LineTo(60, 60).Dash(5, 1000)
	var sc scene.Scene
	if got := photograph(t, NewSystem().NewAtlas(), &sc, 100, 100, 1, p).sum(); math.Abs(got-200) > 0.5 {
		t.Errorf("a finished path has the area %v, want 200", got)
	}
}

func TestPathsAtAnotherScale(t *testing.T) {
	var sc scene.Scene
	a, p := NewSystem().NewAtlas(), build(t, rect(NewPath(), 5, 5, 10, 10.5))
	for _, scale := range []float32{2, 1, 1.5} {
		if got, want := photograph(t, a, &sc, 60, 60, scale, p).sum(), 105*float64(scale*scale); math.Abs(got-want) > 0.2 {
			t.Errorf("at scale %v: area %v, want %v", scale, got, want)
		}
	}
}

func TestPathsAreRasterizedOnce(t *testing.T) {
	var sc scene.Scene
	a := NewSystem().NewAtlas()
	star := func(x, y, size float32) *Path {
		b := NewPath()
		for i := range 5 {
			sin, cos := math.Sincos(float64(i) * 4 * math.Pi / 5)
			px, py := x+size*float32(sin), y-size*float32(cos)
			if i == 0 {
				b.MoveTo(px, py)
			}
			b.LineTo(px, py)
		}
		return build(t, b)
	}
	draw := func(p *Path) {
		sc.Drawn = true
		sc.Clear()
		a.Begin(&sc, 2)
		a.DrawPath(p, scene.Background{}, scene.Bounds{W: 200, H: 200})
	}
	photograph(t, a, &sc, 400, 400, 2, star(50, 50, 20))
	if n := len(sc.Uploads); n == 0 {
		t.Fatal("nothing was drawn")
	}
	photograph(t, a, &sc, 400, 400, 2, star(50, 50, 20), star(103, 77, 20), star(51.5, 60.25, 20), star(20, 20, 20).Translate(100, 1.5))
	if n := len(sc.Uploads); n != 1 { // one of the places lies between pixels
		t.Errorf("%d uploads for a shape at other places, want 1", n)
	}
	photograph(t, a, &sc, 400, 400, 2, star(50, 50, 21))
	if n := len(sc.Uploads); n != 1 {
		t.Errorf("%d uploads for another size, want 1", n)
	}
	for i := range 5000 { // an animation does not pile up shapes
		draw(star(10, 10, 5+float32(i)/100))
	}
	if len(a.paths) > 200 {
		t.Errorf("%d shapes are remembered", len(a.paths))
	}
	still := star(20, 20, 7)
	for i := range 500 {
		sc.Drawn = true
		sc.Clear()
		a.Begin(&sc, 2)
		for _, p := range []*Path{still, star(10, 10, 20+float32(i)/100)} {
			a.DrawPath(p, scene.Background{}, scene.Bounds{W: 200, H: 200})
		}
		if n := len(sc.Uploads); n != 1 && i > 0 {
			t.Fatalf("%d uploads beside an animation", n)
		}
	}
	keep := star(50, 50, 20)
	draw(keep)
	if n := testing.AllocsPerRun(20, func() { draw(keep) }); n != 0 {
		t.Errorf("%v allocations for a known shape", n)
	}
}

func TestPathErrors(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	for i, b := range []*PathBuilder{
		NewPath().MoveTo(nan, 0), NewPath().LineTo(0, inf), NewPath().QuadTo(1, nan, 2, 2), NewPath().CubicTo(1, 1, -inf, 2, 3, 3),
		NewPath().ArcTo(nan, 1, 0, true, true, 5, 5), NewPath().ArcTo(1, inf, 0, true, true, 5, 5), NewPath().ArcTo(1, 1, nan, true, true, 5, 5),
		NewPath().ArcTo(1, 1, 0, true, true, inf, 5), NewPath().LineTo(1, 1).Stroke(nan), NewPath().LineTo(1, 1).Stroke(inf), NewPath().LineTo(1, 1).Stroke(-1),
		NewPath().LineTo(1, 1).Stroke(1).Dash(1, nan), NewPath().LineTo(1, 1).Stroke(1).DashOffset(inf), NewPath().LineTo(1, 1).Stroke(1).MiterLimit(nan),
		NewPath().LineTo(1, 1).Scale(nan), NewPath().LineTo(1, 1).Rotate(inf), NewPath().MoveTo(3e38, 0).LineTo(-3e38, 0),
	} {
		if p, err := b.Build(); err == nil {
			t.Errorf("path %d: no error, %v", i, p)
		}
	}
}

// Shapes far outside of the window or of any size take little time and memory.
func TestHugePaths(t *testing.T) {
	var sc scene.Scene
	a := NewSystem().NewAtlas()
	big := float32(1e8)
	for i, b := range []*PathBuilder{
		rect(NewPath(), -big, -big, 2*big, 2*big),
		NewPath().MoveTo(-1e8, 50).CubicTo(-1e8, 1e8, 1e8, 1e8, 1e8, 50),
		NewPath().MoveTo(0, 50).LineTo(1e8, 50).Stroke(4).Dash(5),
		NewPath().MoveTo(0, 50).LineTo(1e8, 50).Stroke(1e8),
		rect(NewPath(), 1e12, 1e12, 5, 5),
		rect(NewPath(), 0, 0, 5, 5).Scale(1e-30),
		rect(NewPath(), 0, 0, 5, 5).Scale(0),
		NewPath().MoveTo(5, 5).LineTo(5, 50),
	} {
		p := photograph(t, a, &sc, 100, 100, 2, build(t, b))
		if len(sc.Paths) > 4 {
			t.Errorf("path %d: %d tiles", i, len(sc.Paths))
		}
		if got := p.sum(); i == 0 && got != 100*100 {
			t.Errorf("a shape larger than the window covers %v pixels", got)
		}
		for _, v := range p.pixels {
			if v != v || v > 1 {
				t.Fatalf("path %d: coverage %v", i, v)
			}
		}
	}
}

func TestPathBounds(t *testing.T) {
	for i, c := range []struct {
		b    *PathBuilder
		want scene.Bounds
	}{
		{rect(NewPath(), 3, 4, 5, 6), scene.Bounds{X: 3, Y: 4, W: 5, H: 6}},
		{rect(NewPath(), 3, 4, 5, 6).Stroke(2).Scale(2), scene.Bounds{X: 4, Y: 6, W: 14, H: 16}},
		{NewPath().MoveTo(10, 10).QuadTo(20, 30, 30, 10), scene.Bounds{X: 10, Y: 10, W: 20, H: 10}},
		{NewPath().MoveTo(7, 8), scene.Bounds{X: 7, Y: 8}},
	} {
		got := build(t, c.b).Bounds()
		if d := max(abs32(got.X-c.want.X), abs32(got.Y-c.want.Y), abs32(got.W-c.want.W), abs32(got.H-c.want.H)); d > 0.02 {
			t.Errorf("path %d: bounds %v, want %v", i, got, c.want)
		}
	}
}

func abs32(v float32) float32 { return max(v, -v) }

// connector is a long curve, as between the nodes of a graph.
func connector(t testing.TB, i int) *Path {
	x, y := float32(i%10)*50, float32(i%7)*50
	return build(t, NewPath().Stroke(2).MoveTo(x, y).CubicTo(x+250+float32(i), y, x+250, y+400, x+500, y+400))
}

// crowd draws curves and then a heading, like a window does.
type crowd struct {
	*System
	*Atlas
	sc     scene.Scene
	again  bool
	resets int
	curves map[int]*Path
	alone  map[int]int // tiles of a curve
}

var crowdMask = scene.Bounds{W: 1000, H: 800}

func newCrowd(s *System) *crowd {
	c := &crowd{System: s, Atlas: s.NewAtlas(), curves: map[int]*Path{}, alone: map[int]int{}}
	c.OnReset(func() { c.resets++ })
	return c
}

// draw returns how many tiles are missing, and are coarse, and the missing letters.
func (c *crowd) draw(t testing.TB, first, n int, size float32) (missing, coarse, letters int) {
	want := 0
	for i := first; i < first+n; i++ {
		if c.curves[i] == nil {
			c.curves[i] = connector(t, i)
			var sc scene.Scene
			a := NewSystem().NewAtlas()
			a.Begin(&sc, 2)
			a.DrawPath(c.curves[i], scene.Background{}, crowdMask)
			c.alone[i] = len(sc.Paths)
		}
		want += c.alone[i]
	}
	c.sc.Drawn = true
	c.sc.Clear()
	c.Begin(&c.sc, 2)
	for i := first; i < first+n; i++ {
		c.DrawPath(c.curves[i], scene.Background{}, crowdMask)
	}
	const heading = "Heading with ậữ"
	c.Atlas.Draw(c.Shape(heading, Style{Size: size}), 0, 50, [4]float32{}, crowdMask)
	c.again = c.End()
	return want - len(c.sc.Paths), coarseTiles(&c.sc), len([]rune(heading)) - 2 - len(c.sc.MonochromeSprites)
}

func coarseTiles(sc *scene.Scene) (n int) {
	for _, p := range sc.Paths {
		if p.AtlasBounds[2] != p.Bounds[2] {
			n++
		}
	}
	return n
}

// settle draws until the atlas asks for no more frames.
func (c *crowd) settle(t testing.TB, first, n int) (missing, coarse, letters int) {
	t.Helper()
	for range 100 {
		if missing, coarse, letters = c.draw(t, first, n, 40); !c.again {
			return missing, coarse, letters
		}
	}
	t.Errorf("%d curves: the atlas asks for frames without end", n)
	return missing, coarse, letters
}

// Many shapes get coarser and stay whole, and leave the letters alone.
func TestCrowdedAtlas(t *testing.T) {
	heavy(t)
	logged := captureLog(t)
	c := newCrowd(NewSystem())
	for _, n := range []int{10, 40, 100, 400, 1200, 10} {
		if missing, _, letters := c.draw(t, 0, n, 40); missing != 0 || letters != 0 {
			t.Errorf("%d curves: %d tiles and %d letters are missing in the first frame", n, missing, letters)
		}
		missing, coarse, letters := c.settle(t, 0, n)
		if missing != 0 || letters != 0 || (coarse > 0) != (n >= 400) {
			t.Errorf("%d curves: %d tiles and %d letters are missing, %d tiles are coarse", n, missing, letters, coarse)
		}
		sizes := map[float32]bool{}
		for _, p := range c.sc.Paths {
			if p.AtlasBounds[2] > 1 {
				sizes[p.Bounds[2]/p.AtlasBounds[2]] = true
			}
		}
		if len(sizes) != 1 {
			t.Errorf("%d curves have several resolutions: %v", n, sizes)
		}
	}
	if logged.Len() > 0 {
		t.Error(logged)
	}
	if c.resets != 0 {
		t.Errorf("%d resets by other windows", c.resets)
	}
}

// Shapes that come and go, first or last, lose neither tiles nor letters.
func TestScrolledShapes(t *testing.T) {
	heavy(t)
	logged := captureLog(t)
	for _, n := range []int{100, 300} {
		for _, step := range []int{1, -7} {
			c, first := newCrowd(NewSystem()), 2000
			for frame := range 100 {
				first += step
				if missing, _, letters := c.draw(t, first, n, 20+float32(frame%40)); missing != 0 || letters != 0 {
					t.Fatalf("%d curves, step %d, frame %d: %d tiles and %d letters are missing", n, step, frame, missing, letters)
				}
			}
			c.settle(t, first, n)
		}
	}
	if logged.Len() > 0 {
		t.Error(logged)
	}
}

// One old shape per shelf does not keep the room of all that came with it.
func TestGapsAreClosed(t *testing.T) {
	captureLog(t)
	s := NewSystem()
	s.atlasBytes = maxAtlasBytes - 2<<20 // two small textures
	a := s.NewAtlas()
	square := func(id int) *Path { // of one tile that has a bitmap
		x, y := float32(id%8)*120, float32(id/8%8)*120
		return build(t, NewPath().Stroke(1).MoveTo(x+1, y+1).LineTo(x+118, y+100-float32(id)/100).LineTo(x+1, y+118))
	}
	var kept, scratch []int
	for i := range 8 {
		kept = append(kept, 9*i)
	}
	var sc scene.Scene
	draw := func(ids []int) (missing int, again bool) {
		sc.Drawn = true
		sc.Clear()
		a.Begin(&sc, 1)
		for _, id := range ids {
			a.DrawPath(square(id), scene.Background{}, scene.Bounds{W: 1000, H: 1000})
		}
		return len(ids) - len(sc.Paths), a.End()
	}
	for i := range 64 {
		scratch = append(scratch, i)
	}
	draw(scratch)
	for frame := range 60 {
		scratch = append(scratch[:0], kept...)
		for i := range 20 {
			scratch = append(scratch, 100+frame*20+i)
		}
		missing, again := draw(scratch)
		if again {
			missing, _ = draw(scratch)
		}
		if missing != 0 {
			t.Fatalf("frame %d: %d shapes are missing", frame, missing)
		}
	}
}

// Tiles of shapes that moved on make room before the texture grows.
func TestMovingShapeStaysSmall(t *testing.T) {
	c := newCrowd(NewSystem())
	for i := range 100 {
		if missing, coarse, _ := c.draw(t, i, 5, 20); missing != 0 || coarse != 0 {
			t.Fatalf("frame %d: %d tiles are missing and %d coarse", i, missing, coarse)
		}
	}
	if c.tiles.size > 2*minAtlasSize {
		t.Errorf("five moving curves have a texture of %d", c.tiles.size)
	}
}

// A need that varies around the limit does not change the resolution each time.
func TestResolutionIsKept(t *testing.T) {
	a := NewSystem().NewAtlas()
	a.tiles.size = maxAtlasSize
	sharp := sharpRoom(maxAtlasSize)
	for _, c := range []struct{ demand, want int }{{sharp, 0}, {sharp + 1, 1}, {sharp - 1, 1}, {sharp / 2, 0}, {sharp - 1, 0}, {4*sharp + 4, 2}, {1 << 40, maxLevel}} {
		a.demand = c.demand
		if a.level = a.nextLevel(); a.level != c.want {
			t.Errorf("a need of %d pixels has level %d, want %d", c.demand, a.level, c.want)
		}
	}
}

// Shapes that stay coarse are not rasterized over and over.
func TestCoarseTilesRest(t *testing.T) {
	c := newCrowd(NewSystem())
	c.settle(t, 0, 400)
	draw := func() {
		c.sc.Drawn = true
		c.sc.Clear()
		c.Begin(&c.sc, 2)
		for i := range 400 {
			c.DrawPath(c.curves[i], scene.Background{}, crowdMask)
		}
		c.again = c.End()
	}
	if n := testing.AllocsPerRun(50, draw); n > 0 || c.again || c.refined != 0 || len(c.sc.Uploads) != 0 {
		t.Errorf("an unchanged frame: %v allocations, %d uploads, %d tiles drawn again, another frame %v", n, len(c.sc.Uploads), c.refined, c.again)
	}
	c.sc.Clear()
	c.Begin(&c.sc, 2)
	c.level, c.shapes = 0, c.tiles.size*c.tiles.size // others took the room
	if c.DrawPath(c.curves[0], scene.Background{}, crowdMask); c.refined != 0 || len(c.sc.Paths) != c.alone[0] {
		t.Errorf("%d tiles are drawn again without room, %d of %d are shown", c.refined, len(c.sc.Paths), c.alone[0])
	}
}

// Once a tile finds no place at a higher resolution, others wait until the need
// changes.
func TestRefiningStops(t *testing.T) {
	c := newCrowd(NewSystem())
	c.settle(t, 0, 400)
	c.sc.Clear()
	c.Begin(&c.sc, 2)
	c.level, c.tiles.bottom = 0, c.tiles.size
	for _, sh := range c.tiles.shelves { // full, although few pixels count
		sh.used, sh.x = c.frame, c.tiles.size
	}
	if c.DrawPath(c.curves[0], scene.Background{}, crowdMask); c.refined != 1 || !c.stuck || len(c.sc.Paths) != c.alone[0] {
		t.Errorf("%d tiles are drawn again without a place, %d of %d are shown", c.refined, len(c.sc.Paths), c.alone[0])
	}
	if _, coarse, _ := c.settle(t, 0, 10); coarse != 0 {
		t.Errorf("%d tiles stay coarse once there is room", coarse)
	}
}

// Shapes at rest look like in a window that has just opened.
func TestRestIsSharp(t *testing.T) {
	heavy(t)
	captureLog(t)
	for _, c := range []struct{ budget, before, n int }{
		{maxAtlasBytes, 150, 225}, {maxAtlasBytes, 450, 675}, {2 << 20, 100, 150}, {2 << 20, 150, 46},
	} {
		open := func() *crowd {
			s := NewSystem()
			s.atlasBytes = maxAtlasBytes - c.budget
			return newCrowd(s)
		}
		grown, fresh := open(), open()
		grown.settle(t, 1000, c.before)
		missing, coarse, _ := grown.settle(t, 2000, c.n)
		fresh.settle(t, 2000, c.n)
		var size, want float32
		for i := range min(len(grown.sc.Paths), len(fresh.sc.Paths)) {
			size += grown.sc.Paths[i].AtlasBounds[2]
			want += fresh.sc.Paths[i].AtlasBounds[2]
		}
		if missing != 0 || size < want {
			t.Errorf("%d curves after %d: %d tiles are missing, %d coarse, %v pixels wide and %v in a new window", c.n, c.before, missing, coarse, size, want)
		}
		for range 3 {
			if grown.draw(t, 2000, c.n, 40); grown.again || grown.refined != 0 {
				t.Errorf("%d curves after %d: the window does not rest", c.n, c.before)
			}
		}
	}
}

// A window does not rest right before a frame that would close gaps and make tiles
// sharper.
func TestRestAfterGaps(t *testing.T) {
	captureLog(t)
	s := NewSystem()
	s.atlasBytes = maxAtlasBytes - 2<<20
	a := s.NewAtlas()
	heading := s.Shape("Heading", Style{Size: 20})
	for step, n := range []int{100, 150, 66, 100} {
		random := rand.New(rand.NewPCG(uint64(step+1), 7))
		triangles := make([]*Path, n)
		for i := range triangles {
			x, y := random.Float32()*900, random.Float32()*700
			q := 10 + random.Float32()*40
			triangles[i] = build(t, NewPath().MoveTo(x, y).LineTo(x+q, y+q/3).LineTo(x+q/2, y+q).Close())
		}
		var sc scene.Scene
		draw := func() (again bool) {
			sc.Drawn = true
			sc.Clear()
			a.Begin(&sc, 2)
			for _, p := range triangles {
				a.DrawPath(p, scene.Background{}, crowdMask)
			}
			a.Draw(heading, 0, 50, [4]float32{}, crowdMask)
			return a.End()
		}
		for frames := 0; draw(); frames++ {
			if frames == 100 {
				t.Fatalf("step %d: the atlas asks for frames without end", step)
			}
		}
		coarse := coarseTiles(&sc)
		if draw(); coarseTiles(&sc) != coarse {
			t.Errorf("step %d: %d tiles are coarse at rest, and %d in another frame", step, coarse, coarseTiles(&sc))
		}
	}
}

// A tile that finds no place even then does not keep the window awake.
func TestTidyingStops(t *testing.T) {
	c := newCrowd(NewSystem())
	c.settle(t, 0, 20)
	again, uploads := 0, 0
	for range 10 {
		c.sc.Drawn = true
		c.sc.Clear()
		c.Begin(&c.sc, 2)
		for i := range 20 {
			c.DrawPath(c.curves[i], scene.Background{}, crowdMask)
		}
		if c.coarse = true; c.End() {
			again++
		}
		uploads += min(len(c.sc.Uploads), 1)
	}
	if again != 1 || uploads != 1 {
		t.Errorf("%d more frames, and %d with uploads, want 1 and 1", again, uploads)
	}
}

func TestRepackJoinsTiles(t *testing.T) {
	var sc scene.Scene
	a := NewSystem().NewAtlas()
	a.Begin(&sc, 1)
	for level := range 2 {
		side := 80 >> level
		g := a.tiles.add(glyphKey{pathFont, 1, 0, uint32(level)}, bitmap{w: side, h: side, pixels: make([]byte, (side+1)*(side+1))})
		g.counted = a.frame
	}
	a.level = 2
	a.tiles.repack()
	e := a.tiles.entries[glyphKey{pathFont, 1, 0, 2}]
	if len(a.tiles.entries) != 1 || len(a.tiles.shelves) != 1 || len(a.tiles.shelves[0].glyphs) != 1 || e == nil || e.w != 20 {
		t.Errorf("%d entries on %d shelves, %+v", len(a.tiles.entries), len(a.tiles.shelves), e)
	}
}

// A crowded window that opens while others have the memory shows all its shapes,
// and rests.
func TestCrowdedWindowOpens(t *testing.T) {
	heavy(t)
	captureLog(t)
	s := NewSystem()
	for range 5 {
		newCrowd(s).settle(t, 0, 150)
	}
	c := newCrowd(s)
	if missing, _, letters := c.settle(t, 0, 400); missing != 0 || letters != 0 {
		t.Errorf("%d tiles and %d letters are missing in a texture of %d", missing, letters, c.tiles.size)
	}
	// Many short lines leave gaps between the shelves.
	random := rand.New(rand.NewPCG(12, 7))
	for _, n := range []int{378, 409, 443, 607} {
		lines := make([]*Path, n)
		for i := range lines {
			x, y := random.Float32()*800, random.Float32()*600
			lines[i] = build(t, NewPath().Stroke(2).MoveTo(x, y).LineTo(x+random.Float32()*300-150, y+random.Float32()*300-150))
		}
		a := s.NewAtlas()
		var sc scene.Scene
		draw := func() bool {
			sc.Drawn = true
			sc.Clear()
			a.Begin(&sc, 2)
			for _, p := range lines {
				a.DrawPath(p, scene.Background{}, crowdMask)
			}
			return a.End()
		}
		frames := 1
		for draw() && frames < 200 {
			frames++
		}
		tiles := len(sc.Paths)
		draw()
		draw()
		if draw() || a.refined != 0 || frames >= 100 || len(sc.Paths) != tiles {
			t.Errorf("%d lines: %d frames, then %d tiles drawn again, %d and %d tiles shown", n, frames, a.refined, tiles, len(sc.Paths))
		}
		a.Close()
	}
}

// Windows whose glyphs need a wide texture do not take turns with others.
func TestWideIconRests(t *testing.T) {
	captureLog(t)
	s := NewSystem()
	icon := parse(t, `<svg viewBox="0 0 50 10"><rect width="50" height="10"/></svg>`)
	a := s.NewAtlas()
	awake := true
	a.OnReset(func() { awake = true })
	var windows []*crowd
	for range 4 {
		windows = append(windows, newCrowd(s))
		windows[len(windows)-1].resets = 1
	}
	var sc scene.Scene
	rounds := 0
	for busy := true; busy && rounds < 100; rounds++ {
		busy = false
		if awake {
			busy, awake = true, false
			sc.Drawn = true
			sc.Clear()
			a.Begin(&sc, 2)
			a.DrawSVG(icon, scene.Bounds{W: 520, H: 104}, identity, [4]float32{}, crowdMask)
			awake = a.End() || awake
		}
		for _, c := range windows {
			if c.resets > 0 || c.again {
				busy, c.resets = true, 0
				c.draw(t, 0, 150, 40)
			}
		}
	}
	if rounds >= 100 {
		t.Error("windows wake each other without end")
	}
}

// A window draws again when others need less memory than before.
func TestOthersNeedLess(t *testing.T) {
	captureLog(t)
	s := NewSystem()
	var others []*crowd
	for range 4 {
		others = append(others, newCrowd(s))
		others[len(others)-1].settle(t, 0, 150)
	}
	last := newCrowd(s)
	if _, coarse, _ := last.settle(t, 0, 60); coarse == 0 {
		t.Fatal("there is room for five windows")
	}
	last.resets = 0
	for range 3 {
		for _, c := range others {
			c.settle(t, 0, 1)
		}
	}
	if last.resets == 0 || last.resets > 4 {
		t.Errorf("%d resets", last.resets)
	}
	if missing, coarse, letters := last.settle(t, 0, 60); missing != 0 || coarse != 0 || letters != 0 {
		t.Errorf("%d tiles and %d letters are missing, %d tiles are coarse", missing, letters, coarse)
	}
}

// Shapes that a mask hides at first count once they are visible.
func TestHiddenThenVisible(t *testing.T) {
	captureLog(t)
	mask := scene.Bounds{W: 1000, H: 800}
	draw := func(hidden bool) (shapes, letters int) {
		var sc scene.Scene
		s := NewSystem()
		a := s.NewAtlas()
		a.Begin(&sc, 2)
		for i := range 400 {
			if hidden {
				a.DrawPath(connector(t, i), scene.Background{}, scene.Bounds{X: 5000, Y: 5000, W: 10, H: 10})
			}
			a.DrawPath(connector(t, i), scene.Background{}, mask)
		}
		a.Draw(s.Shape("Heading", Style{Size: 40}), 0, 50, [4]float32{}, mask)
		return a.shapes, len(sc.MonochromeSprites)
	}
	var sc scene.Scene
	a := NewSystem().NewAtlas()
	a.Begin(&sc, 2)
	a.DrawPath(connector(t, 0), scene.Background{}, mask)
	once := a.shapes
	if a.DrawPath(connector(t, 0), scene.Background{}, mask); a.shapes != once {
		t.Errorf("a shape counts %d pixels, and %d when it is drawn twice", once, a.shapes)
	}
	shapes, letters := draw(false)
	if again, n := draw(true); again != shapes || n != letters || letters != 7 {
		t.Errorf("%d pixels of shapes and %d letters, %d and %d with hidden ones", shapes, letters, again, n)
	}
}

// Animated windows that share a full budget keep their textures. The tiles of the
// zigzags pack without waste, so few rows hold more than a smaller texture may.
func TestAnimatedWindowsShare(t *testing.T) {
	captureLog(t)
	s := NewSystem()
	const windows = 5
	var scenes [windows]scene.Scene
	var atlases [windows]*Atlas
	resets := 0
	for i := range atlases {
		atlases[i] = s.NewAtlas()
		atlases[i].OnReset(func() { resets++ })
	}
	for frame := range 20 {
		for i, a := range atlases {
			scenes[i].Drawn = true
			scenes[i].Clear()
			a.Begin(&scenes[i], 2)
			for j := range 11 {
				top, x := float32(j)*60+1, float32(j)/50
				zigzag := NewPath().Stroke(2).MoveTo(x, top)
				for k := range 33 {
					zigzag.LineTo(x+float32(k+1)*30, top+float32((k+1)%2)*(57-float32(j)*0.05-float32(frame)*0.01))
				}
				a.DrawPath(build(t, zigzag), scene.Background{}, scene.Bounds{W: 1000, H: 800})
			}
		}
	}
	if resets > windows {
		t.Errorf("%d resets in 20 frames", resets)
	}
}

// A window that lacked room draws again when another one closes.
func TestRoomAfterClose(t *testing.T) {
	captureLog(t)
	s := NewSystem()
	var others []*crowd
	for range 4 {
		others = append(others, newCrowd(s))
		others[len(others)-1].settle(t, 0, 150)
	}
	last := newCrowd(s)
	if _, coarse, _ := last.settle(t, 0, 60); coarse == 0 {
		t.Fatal("there is room for five windows")
	}
	last.resets = 0
	for _, c := range others {
		c.Close()
	}
	if _, coarse, _ := last.settle(t, 0, 60); last.resets == 0 || coarse != 0 {
		t.Errorf("%d resets, and %d coarse tiles", last.resets, coarse)
	}
}

// heavy skips a long test that uses one goroutine under the race detector, which
// make test runs with -short.
func heavy(t *testing.T) {
	if testing.Short() {
		t.Skip("runs without -short")
	}
}

func captureLog(t *testing.T) *strings.Builder {
	var logged strings.Builder
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &logged
}

func TestHalfResolution(t *testing.T) {
	b := bitmap{w: 3, h: 3, pixels: []byte{100, 200, 50, 0, 0, 100, 250, 0, 8, 10, 77, 0, 0, 0, 0, 0}}
	got := halve(b)
	if want := []byte{100, 150, 0, 9, 77, 0, 0, 0, 0}; got.w != 2 || got.h != 2 || fmt.Sprint(got.pixels) != fmt.Sprint(want) {
		t.Errorf("%dx%d %v, want %v", got.w, got.h, got.pixels, want)
	}
}

func BenchmarkNewShape(b *testing.B) {
	var sc scene.Scene
	a := NewSystem().NewAtlas()
	i := 0
	for b.Loop() {
		i++
		p, _ := NewPath().MoveTo(100, 50).ArcTo(50, 50, 0, true, true, 50, float32(i%1000)/1000).Stroke(4).Build()
		sc.Drawn = true
		sc.Clear()
		a.Begin(&sc, 2)
		a.DrawPath(p, scene.Background{}, scene.Bounds{W: 200, H: 200})
	}
}

// Sorting the edges by tile gives the same pixels as adding all of them.
func TestGridMatchesAllEdges(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for n := range 60 {
		b := NewPath()
		reach := []float64{300, 900, 5000}[n%3]
		point := func() (x, y float32) {
			return float32((random.Float64() - 0.3) * reach), float32((random.Float64() - 0.3) * reach)
		}
		if n%2 == 1 {
			b.Stroke(float32(random.Float64() * 60))
		}
		if n%5 == 0 {
			b.FillRule(EvenOdd)
		}
		for range 2 {
			b.MoveTo(point())
			for range 6 {
				x, y := point()
				if random.IntN(4) == 0 { // vertical, on the edge of a tile
					x = float32(random.IntN(3) * tileSize)
					b.LineTo(x, y)
					_, y = point()
				}
				b.LineTo(x, y)
			}
			b.Close()
		}
		p := build(t, b)
		var r rasterizer
		edges := r.outline(p.shape, 1)
		x, y := -300.25, -300.5
		first, last := [2]int{1, 0}, [2]int{4, 3}
		r.grid.reset(edges, x, y, first, last)
		for row := first[1]; row <= last[1]; row++ {
			for column := first[0]; column <= last[0]; column++ {
				if random.IntN(4) == 0 { // a tile that is known already
					continue
				}
				var all canvas
				want, got := make([]byte, tileSize*tileSize), make([]byte, tileSize*tileSize)
				all.reset(tileSize, tileSize)
				for _, e := range edges {
					all.add(e, x+float64(column*tileSize), y+float64(row*tileSize))
				}
				all.coverage(p.rule, want, tileSize)
				r.canvas.reset(tileSize, tileSize)
				r.grid.draw(&r.canvas, column, row)
				if v, ok := r.canvas.plain(p.rule); ok && v != want[0] {
					t.Errorf("shape %d, tile %d %d: plain %d, want %d", n, column, row, v, want[0])
				}
				r.canvas.coverage(p.rule, got, tileSize)
				for i := range want {
					if d := int(want[i]) - int(got[i]); d < -1 || d > 1 {
						t.Fatalf("shape %d, tile %d %d, pixel %d %d: %d, want %d", n, column, row, i%tileSize, i/tileSize, got[i], want[i])
					}
				}
			}
		}
	}
}

func TestArcsWithHugeRadii(t *testing.T) {
	for _, radius := range []float32{1e6, 1e10, 1e17, 1e20, 1e30} {
		p := build(t, NewPath().Stroke(1).MoveTo(3, 7).ArcTo(radius, radius, 0, false, true, 13, 11))
		if b := p.Bounds(); b.W > 12 || b.H > 6 {
			t.Errorf("radius %g: bounds %v", radius, b)
		}
	}
}

// chart is a line that a program changes in each frame.
func chart(points int, w, h, phase float64) *Path {
	b := NewPath().Stroke(2)
	for i := range points {
		x := float64(i) / float64(points-1)
		y := h/2 + h/3*math.Sin(x*20+phase) + h/10*math.Sin(x*170)
		if i == 0 {
			b.MoveTo(float32(x*w), float32(y))
		} else {
			b.LineTo(float32(x*w), float32(y))
		}
	}
	p, err := b.Build()
	if err != nil {
		panic(err)
	}
	return p
}

func BenchmarkChangingChart(b *testing.B) {
	for _, points := range []int{100, 2000, 20_000, 100_000} {
		b.Run(strconv.Itoa(points), func(b *testing.B) {
			var sc scene.Scene
			a := NewSystem().NewAtlas()
			frame := 0
			for b.Loop() {
				frame++
				sc.Drawn = true
				sc.Clear()
				a.Begin(&sc, 2)
				a.DrawPath(chart(points, 1000, 600, float64(frame)/100), scene.Background{}, scene.Bounds{W: 1000, H: 600})
			}
		})
	}
}
