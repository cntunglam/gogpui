//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// Glass is the material behind sidebars. It takes no input and fills its parent.
// Elements and controls painted after it lie on it:
//
//	gpui.Div().Relative().
//		Child(gpui.Div().Absolute().SizeFull().Child(gpui.ViewOf(glass))).
//		Child(rows)
type Glass struct {
	*control
	modern bool
	radius float32
}

// glassClass is missing on older systems.
var glassClass = "NSGlassEffectView"

// NewGlass returns glass with square corners.
func NewGlass(w *gpui.Window, cx *gpui.App) gpui.Entity[Glass] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[Glass]) Glass {
		modern := objc.GetClass(glassClass) != 0
		var view objc.ID
		if modern {
			view = initFrame(glassClass)
		} else {
			view = initFrame("NSVisualEffectView")
			const sidebar = 7
			view.Send(objcrt.Sel("setMaterial:"), sidebar)
			view.Send(objcrt.Sel("setWantsLayer:"), true)
		}
		g := Glass{attach(&control{part{display: true}}, view, w, cx), modern, -1}
		g.Rounded(0)
		return g
	})
}

// Rounded sets the radius of the corners, in points.
func (g *Glass) Rounded(radius float32) *Glass {
	if g.radius == radius {
		return g
	}
	g.radius = radius
	g.change(func(v objc.ID) {
		if g.modern {
			v.Send(objcrt.Sel("setCornerRadius:"), float64(radius))
			return
		}
		layer := v.Send(objcrt.Sel("layer"))
		layer.Send(objcrt.Sel("setCornerRadius:"), float64(radius))
		layer.Send(objcrt.Sel("setMasksToBounds:"), true)
	})
	return g
}

// Render implements gpui.View.
func (g *Glass) Render(*gpui.Window, *gpui.Context[Glass]) gpui.Element {
	g.size.W, g.size.H = 0, 0
	return g.element()
}
