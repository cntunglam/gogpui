// Command painting draws shapes and lets the user draw lines with the mouse. The
// Shift key keeps them straight.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/painting.rs.
package main

import (
	"math"
	"math/rand/v2"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type shape struct {
	path *Path
	fill Fill
}

type viewer struct {
	shapes   []shape
	lines    [][]scene.Point
	start    scene.Point
	dashed   bool
	painting bool
}

func newViewer(*Window, *Context[viewer]) viewer {
	return viewer{shapes: shapes()}
}

func polygon(points ...float32) *PathBuilder {
	b := NewPath().MoveTo(points[0], points[1])
	for i := 2; i < len(points); i += 2 {
		b.LineTo(points[i], points[i+1])
	}
	return b.Close()
}

func shapes() (all []shape) {
	add := func(b *PathBuilder, f Fill) {
		p, err := b.Build()
		if err != nil {
			panic(err)
		}
		all = append(all, shape{p, f})
	}
	// Half transparent squares over the black ones, and circles that overlap.
	for i, c := range []Color{Red, Blue, Green, Black} {
		x := 50 + 100*float32(i)
		add(polygon(x, 50, x+80, 50, x+80, 130, x, 130), Solid(c.Opacity(0.5)))
	}
	for _, x := range []float32{530, 570} {
		add(NewPath().MoveTo(x+30, 85).ArcTo(30, 30, 0, false, false, x-30, 85).ArcTo(30, 30, 0, false, false, x+30, 85).Close(),
			Solid(Red.Opacity(0.5)))
	}

	// A heart, a flash, and a star.
	add(NewPath().MoveTo(75, 330).CubicTo(-20, 260, 25, 190, 75, 235).CubicTo(125, 190, 170, 260, 75, 330).Close(), Solid(RGB(0xdc2626)))
	add(polygon(150, 300, 200, 225, 200, 275, 250, 200), Solid(RGB(0x1d4ed8)))
	add(polygon(350, 200, 370, 260, 430, 260, 380, 300, 400, 360, 350, 320, 300, 360, 320, 300, 270, 260, 330, 260),
		LinearGradientStops(180, RGB(0xFACC15), 0.7, RGB(0xD56D0C), 1).Oklab())

	add(NewPath().MoveTo(450, 280).QuadTo(450, 230, 530, 230).LineTo(570, 230).QuadTo(650, 230, 650, 280).Close(),
		LinearGradientStops(180, Blue, 0.4, Red, 1))

	// A pie chart. The end of each piece is the start of the next.
	at := [][2]float32{{871, 255}, {747, 163}, {679, 263}, {754, 349}, {854, 310}, {871, 255}}
	for i, c := range []uint32{0x1374e9, 0xe13527, 0x0751ce, 0x209742, 0xfbc10a} {
		add(NewPath().MoveTo(at[i][0], at[i][1]).ArcTo(96, 96, 0, false, false, at[i+1][0], at[i+1][1]).LineTo(775, 255).Close(), Solid(RGB(c)))
	}

	wave := NewPath().MoveTo(40, 420)
	for i := 1; i < 50; i++ {
		x := float64(i) * 10
		wave.LineTo(float32(40+x), float32(420+math.Sin(x)*40))
	}
	add(wave.Stroke(1).Join(JoinBevel), Solid(Green))
	return all
}

// scribble fills the area with 30 random lines, the same ones each time.
func (v *viewer) scribble() {
	random := rand.New(rand.NewPCG(1, 2))
	v.lines = nil
	for range 30 {
		x, y, angle := 40+random.Float64()*860, 80+random.Float64()*440, random.Float64()*2*math.Pi
		line := []scene.Point{{X: float32(x), Y: float32(y)}}
		for range 120 {
			angle += (random.Float64() - 0.5) * 1.2
			x += math.Cos(angle) * 12
			y += math.Sin(angle) * 12
			if x < 40 || x > 900 {
				angle, x = math.Pi-angle, min(max(x, 40), 900)
			}
			if y < 80 || y > 520 {
				angle, y = -angle, min(max(y, 80), 520)
			}
			line = append(line, scene.Point{X: float32(x), Y: float32(y)})
		}
		v.lines = append(v.lines, line)
	}
}

func (v *viewer) grid() {
	v.lines = nil
	for i := range 55 {
		y := 80 + float32(i)*8
		v.lines = append(v.lines, []scene.Point{{X: 40, Y: y}, {X: 900, Y: y}})
	}
	for i := range 108 {
		x := 40 + float32(i)*8
		v.lines = append(v.lines, []scene.Point{{X: x, Y: 80}, {X: x, Y: 520}})
	}
}

func (v *viewer) button(cx *Context[viewer], id, label string, f func(v *viewer)) Element {
	return Div().ID(id).Px(12).Py(4).Bg(Black).TextColor(White).Child(Text(label)).
		Active(func(s *StyleBuilder) { s.Opacity(0.8) }).
		OnClick(Listener(cx, func(v *viewer, _ ClickEvent, _ *Window, cx *Context[viewer]) {
			f(v)
			cx.Notify()
		}))
}

func (v *viewer) paint(_ scene.Bounds, _ any, w *Window, _ *App) {
	for _, b := range []scene.Bounds{{X: 70, Y: 70, W: 40, H: 40}, {X: 170, Y: 70, W: 40, H: 40}, {X: 270, Y: 70, W: 40, H: 40}, {X: 370, Y: 70, W: 40, H: 40}, {X: 450, Y: 50, W: 80, H: 80}} {
		w.PaintQuad(Quad{Bounds: b, Fill: Solid(Black)})
	}
	for _, s := range v.shapes {
		w.PaintPath(s.path, s.fill)
	}
	for _, line := range v.lines {
		if len(line) < 2 {
			continue
		}
		b := NewPath().Stroke(1).MoveTo(line[0].X, line[0].Y)
		if v.dashed {
			b.Dash(4, 2)
		}
		for _, p := range line[1:] {
			b.LineTo(p.X, p.Y)
		}
		if p, err := b.Build(); err == nil {
			w.PaintPath(p, Solid(Black))
		}
	}
}

func (v *viewer) Render(_ *Window, cx *Context[viewer]) Element {
	kind := "Dashed"
	if v.dashed {
		kind = "Solid"
	}
	return Div().Bg(White).SizeFull().P(16).FlexCol().
		Child(Div().Flex().Gap(8).JustifyBetween().ItemsCenter().
			Child(Text("Mouse down any point and drag to draw lines (Hold on shift key to draw straight lines)")).
			Child(Div().Flex().FlexNone().Gap(8).Children(
				v.button(cx, "dashed", kind, func(v *viewer) { v.dashed = !v.dashed }),
				v.button(cx, "scribble", "Scribble", (*viewer).scribble),
				v.button(cx, "grid", "Grid", (*viewer).grid),
				v.button(cx, "clear", "Clear", func(v *viewer) { v.lines = nil }),
			))).
		Child(Div().ID("canvas").Flex1().Child(Canvas(nil, v.paint).SizeFull()).
			OnMouseDown(0, Listener(cx, func(v *viewer, e MouseEvent, _ *Window, _ *Context[viewer]) {
				v.painting, v.start = true, e.Position
				v.lines = append(v.lines, []scene.Point{e.Position})
			})).
			OnMouseMove(Listener(cx, func(v *viewer, e MouseEvent, _ *Window, cx *Context[viewer]) {
				if !v.painting || len(v.lines) == 0 {
					return
				}
				p := e.Position
				if e.Modifiers&platform.ModShift != 0 {
					if math.Abs(float64(p.X-v.start.X)) > math.Abs(float64(p.Y-v.start.Y)) {
						p.Y = v.start.Y
					} else {
						p.X = v.start.X
					}
				}
				last := &v.lines[len(v.lines)-1]
				*last = append(*last, p)
				cx.Notify()
			})).
			OnMouseUp(0, Listener(cx, func(v *viewer, _ MouseEvent, _ *Window, _ *Context[viewer]) { v.painting = false })))
}

var size = scene.Size{W: 1100, H: 600}

func main() { demo.Run("Painting", size, newViewer) }
