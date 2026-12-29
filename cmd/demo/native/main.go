//go:build darwin

// Command native shows an AppKit button beneath GoGPUI content.
package main

import (
	"fmt"
	"log"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

const buttonID = 1

var (
	panelColor = [4]float32{0x1c / 255., 0x1c / 255., 0x1f / 255., 1}
	white      = [4]float32{1, 1, 1, 1}
)

type view struct {
	platform      platform.Platform
	window        platform.PlatformWindow
	system        *text.System
	atlas         *text.Atlas
	scene         scene.Scene
	button, cover scene.Bounds // points
	clicks        int          // on the button
	coverClicks   int
}

func (v *view) HandleEvent(e platform.Event) bool {
	if m, ok := e.(platform.MouseEvent); ok && m.Kind == platform.MouseDown && v.cover.Contains(m.Position) {
		v.coverClicks++
		v.window.RequestFrame()
		return true
	}
	return false
}

func (v *view) Resized(scene.Size, float32)                 {}
func (v *view) InputHandler() platform.PlatformInputHandler { return nil }
func (v *view) CloseRequested() bool                        { v.platform.Quit(); return true }

// HitTestNativeView gives the button the mouse where nothing covers it.
func (v *view) HitTestNativeView(p scene.Point) (uint64, bool) {
	return buttonID, v.button.Contains(p) && !v.cover.Contains(p)
}
func (v *view) NativeViewFocused(uint64)                   {}
func (v *view) KeyBeforeNativeView(platform.KeyEvent) bool { return false }
func (v *view) MouseDownElsewhere(platform.MouseEvent)     {}
func (v *view) TabIntoContent(bool)                        {}

func (v *view) Frame() {
	size, scale := v.window.Size(), v.window.ScaleFactor()
	page := scene.Bounds{W: size.W, H: size.H}
	physical := func(b scene.Bounds) [4]float32 {
		return [4]float32{b.X * scale, b.Y * scale, b.W * scale, b.H * scale}
	}
	mask, r := physical(page), 10*scale
	radii := [4]float32{r, r, r, r}

	panel := scene.Bounds{X: 24, Y: 24, W: max(size.W-48, 0), H: max(size.H-48, 0)}
	v.button = scene.Bounds{X: panel.X + panel.W/2 - 80, Y: panel.Y + panel.H/2 - 16, W: 160, H: 32}
	v.cover = scene.Bounds{X: v.button.X + 80, Y: v.button.Y - 16, W: 120, H: 64}

	s := &v.scene
	s.Clear()
	v.atlas.Begin(s, scale)
	s.AddQuad(scene.Quad{Bounds: mask, ContentMask: mask, Background: scene.Solid([4]float32{0.05, 0.05, 0.06, 1})})
	s.AddQuad(scene.Quad{Bounds: physical(panel), ContentMask: mask, Background: scene.Solid(panelColor), CornerRadii: radii})
	s.AddNativeView(scene.NativeView{ID: buttonID, Bounds: physical(v.button), ContentMask: mask, Background: panelColor})
	s.AddQuad(scene.Quad{Bounds: physical(v.cover), ContentMask: mask, CornerRadii: radii,
		Background:   scene.Solid([4]float32{0.16, 0.28, 0.7, 1}),
		BorderColor:  [4]float32{0.3, 0.3, 0.3, 0.3},
		BorderWidths: [4]float32{3 * scale, 3 * scale, 3 * scale, 3 * scale}})

	style := text.Style{Size: 14}
	v.atlas.Draw(v.system.Shape(fmt.Sprintf("Button: %d", v.clicks), style), v.button.X-90, v.button.Y+21, white, page)
	v.atlas.Draw(v.system.Shape(fmt.Sprintf("Cover: %d", v.coverClicks), style), v.cover.X+24, v.button.Y+21, white, page)
	if err := v.window.Draw(s); err != nil {
		log.Print(err)
	}
}

// attachButton creates the AppKit button and connects it to the counter.
func (v *view) attachButton() error {
	clicked, sel := objc.RegisterName("clicked:"), objc.RegisterName
	class, err := objc.RegisterClass("GoGPUIDemoTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: clicked, Fn: func(objc.ID, objc.SEL, objc.ID) { v.clicks++; v.window.RequestFrame() }},
	})
	if err != nil {
		return err
	}
	title := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "Gửi")
	button := objc.ID(objc.GetClass("NSButton")).
		Send(sel("buttonWithTitle:target:action:"), title, objc.ID(class).Send(sel("new")), clicked)
	button.Send(sel("setControlSize:"), 3) // large
	host, ok := v.window.(platform.NativeViewHost)
	if !ok {
		return fmt.Errorf("this window cannot embed native views")
	}
	_, err = host.AttachNativeView(buttonID, uintptr(button))
	return err
}

func main() {
	demo.RunHandler("GoGPUI native button", scene.Size{W: 640, H: 280}, func(p platform.Platform) (platform.WindowHandler, func(platform.PlatformWindow)) {
		sys := text.NewSystem()
		v := &view{platform: p, system: sys, atlas: sys.NewAtlas()}
		return v, func(w platform.PlatformWindow) {
			v.window = w
			if err := v.attachButton(); err != nil {
				log.Print(err)
			}
		}
	})
}
