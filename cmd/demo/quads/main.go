// Command quads moves 10,000 rounded quads and 1,000 shadows on every frame.
package main

import (
	"log"
	"math"
	"time"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	quads   = 10_000
	shadows = 1_000
	columns = 125
)

type view struct {
	platform platform.Platform
	window   platform.PlatformWindow
	scene    scene.Scene
	report   demo.Report
	start    time.Time
}

func (v *view) HandleEvent(platform.Event) bool             { return false }
func (v *view) Resized(scene.Size, float32)                 {}
func (v *view) InputHandler() platform.PlatformInputHandler { return nil }
func (v *view) CloseRequested() bool                        { v.platform.Quit(); return true }

func (v *view) Frame() {
	size, scale := v.window.Size(), v.window.ScaleFactor()
	w, h := size.W*scale, size.H*scale
	mask := [4]float32{0, 0, w, h}
	t := time.Since(v.start).Seconds()

	s := &v.scene
	s.Clear()
	s.AddQuad(scene.Quad{Bounds: mask, ContentMask: mask, Background: scene.Solid([4]float32{0.96, 0.96, 0.97, 1})})
	cw, ch := w/columns, h/(quads/columns)
	for i := range quads {
		sin, cos := math.Sincos(t*2 + float64(i)*0.05)
		x := float32(i%columns)*cw + float32(cos)*cw/8
		y := float32(i/columns)*ch + float32(sin)*ch/8
		b := [4]float32{x + cw/8, y + ch/8, cw * 0.7, ch * 0.7}
		r := scale * 2.5
		radii := [4]float32{r, r, r, r}
		if i%(quads/shadows) == 0 {
			s.AddShadow(scene.Shadow{Bounds: [4]float32{b[0], b[1] + scale, b[2], b[3]}, ShapeBounds: b, ContentMask: mask,
				BlurRadius: scale, CornerRadii: radii, ShapeCornerRadii: radii, Color: [4]float32{0, 0, 0, 0.5}})
		}
		s.AddQuad(scene.Quad{Bounds: b, ContentMask: mask, CornerRadii: radii,
			Background:   scene.Solid([4]float32{float32(i%columns) / columns, 0.5, float32(i) / quads, 1}),
			BorderColor:  [4]float32{0.1, 0.1, 0.2, 1},
			BorderWidths: [4]float32{scale / 2, scale / 2, scale / 2, scale / 2}})
	}
	if err := v.window.Draw(s); err != nil {
		log.Print(err)
	}
	v.report.Frame(v.window)
	v.window.RequestFrame()
}

func main() {
	demo.RunHandler("GoGPUI quads", scene.Size{W: 1280, H: 800}, func(p platform.Platform) (platform.WindowHandler, func(platform.PlatformWindow)) {
		v := &view{platform: p, start: time.Now()}
		return v, func(w platform.PlatformWindow) { v.window = w }
	})
}
