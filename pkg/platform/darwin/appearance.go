//go:build darwin

package darwin

import (
	"os"
	"strings"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
)

const systemFont = "/System/Library/Fonts/SFNS.ttf"

// Appearance implements platform.Platform.
func (p *Platform) Appearance() (a platform.PlatformAppearance) {
	objcrt.Pool(func() { a = readAppearance(p.app) })
	return a
}

func (w *Window) appearanceChanged() {
	if w.renderer != nil && !w.closed { // otherwise the window is still being created
		w.placeTrafficLights() // AppKit has laid out the titlebar again
		w.handler.HandleEvent(platform.AppearanceChanged{PlatformAppearance: readAppearance(w.view)})
	}
}

// workspaceCenter reports changes of the accessibility settings.
func workspaceCenter() objc.ID {
	return objcrt.Class("NSWorkspace").Send(objcrt.Sel("sharedWorkspace")).Send(objcrt.Sel("notificationCenter"))
}

func (w *Window) observeDisplayOptions() {
	workspaceCenter().Send(objcrt.Sel("addObserver:selector:name:object:"), w.view, objcrt.Sel("gogpuiDisplayOptionsChanged:"),
		objcrt.Constant("NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification"), objc.ID(0))
	colorCenter().Send(objcrt.Sel("addObserver:selector:name:object:"), w.view, objcrt.Sel("gogpuiDisplayOptionsChanged:"),
		objcrt.Constant("NSSystemColorsDidChangeNotification"), objc.ID(0))
	colorCenter().Send(objcrt.Sel("addObserver:selector:name:object:"), w.view, objcrt.Sel("gogpuiDisplayOptionsChanged:"),
		objcrt.Constant("NSPreferredScrollerStyleDidChangeNotification"), objc.ID(0))
}

func (w *Window) ignoreDisplayOptions() {
	workspaceCenter().Send(objcrt.Sel("removeObserver:"), w.view)
	colorCenter().Send(objcrt.Sel("removeObserver:name:object:"), w.view, objcrt.Constant("NSSystemColorsDidChangeNotification"), objc.ID(0))
	colorCenter().Send(objcrt.Sel("removeObserver:name:object:"), w.view, objcrt.Constant("NSPreferredScrollerStyleDidChangeNotification"), objc.ID(0))
}

// colorCenter reports changes of the system's colors, such as the accent color, and
// of the style of scroll bars.
func colorCenter() objc.ID {
	return objcrt.Class("NSNotificationCenter").Send(objcrt.Sel("defaultCenter"))
}

// readAppearance describes how owner, an application or view, is displayed.
func readAppearance(owner objc.ID) (a platform.PlatformAppearance) {
	appearance := owner.Send(objcrt.Sel("effectiveAppearance"))
	a.Dark = strings.Contains(objcrt.GoString(appearance.Send(objcrt.Sel("name"))), "Dark")
	workspace := objcrt.Class("NSWorkspace").Send(objcrt.Sel("sharedWorkspace"))
	a.ReduceMotion = objc.Send[bool](workspace, objcrt.Sel("accessibilityDisplayShouldReduceMotion"))

	const legacy = 0 // NSScrollerStyleLegacy
	a.ScrollbarsAlwaysVisible = objc.Send[int](objcrt.Class("NSScroller"), objcrt.Sel("preferredScrollerStyle")) == legacy

	srgb := objcrt.Class("NSColorSpace").Send(objcrt.Sel("sRGBColorSpace"))
	accent := objcrt.Class("NSColor").Send(objcrt.Sel("controlAccentColor")).Send(objcrt.Sel("colorUsingColorSpace:"), srgb)
	if accent != 0 {
		for i, component := range []string{"redComponent", "greenComponent", "blueComponent", "alphaComponent"} {
			a.Accent[i] = float32(objc.Send[float64](accent, objcrt.Sel(component)))
		}
	}
	if _, err := os.Stat(systemFont); err == nil {
		a.SystemFontPath = systemFont
	}
	return a
}
