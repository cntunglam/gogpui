//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// AppKit draws the focus ring of a view above everything in the window, also above
// elements that cover the view. The controls therefore draw their own.
const (
	ringOutside = 3 // points
	ringWidth   = 3.5
)

// noRing keeps AppKit from drawing a focus ring.
func noRing(view objc.ID) {
	const none = 1
	view.Send(objcrt.Sel("setFocusRingType:"), uint(none))
}

// focusRing returns the ring around the control, or nil while it does not have the
// keyboard.
func (c *control) focusRing() gpui.Element {
	if c.display || !c.enabled() || !c.window.IsActive() || !c.FocusHandle().IsFocused(c.window) {
		return nil
	}
	var color gpui.Color
	objcrt.Pool(func() {
		color = ringColor(c.view)
		if c.segments && c.insets == nil {
			if objc.Send[objcrt.CGRect](c.wrapper, objcrt.Sel("bounds")).W == 0 { // in the first frame, the control has no place yet
				m := 2 * c.margin
				c.place(objcrt.CGSize{W: float64(c.size.W + m), H: float64(c.size.H + m)})
			}
			left, right := focusedSegment(c.view, c.size)
			c.insets = &[2]float32{left, right}
		}
	})
	var left, right float32
	if c.insets != nil {
		left, right = c.insets[0], c.insets[1]
	}
	radius := c.radius
	if radius == 0 { // round ends
		radius = c.size.H / 2
	}
	const out = -ringOutside
	return gpui.Div().Absolute().Left(gpui.Px(left + out)).Right(gpui.Px(right + out)).Top(gpui.Px(out)).Bottom(gpui.Px(out)).
		Border(ringWidth).BorderColor(color).Rounded(radius + ringOutside)
}

// segmentMoved draws the ring again once another part of a segmented control can have
// the keyboard.
func (c *part) segmentMoved() {
	if c.segments && c.refresh != nil {
		c.insets = nil
		c.refresh()
	}
}

// ringColor returns the system's color for focus rings, as it looks on a view.
func ringColor(view objc.ID) (color gpui.Color) {
	block := objc.NewBlock(func(objc.Block) {
		c := objcrt.Class("NSColor").Send(objcrt.Sel("keyboardFocusIndicatorColor")).
			Send(objcrt.Sel("colorUsingColorSpace:"), objcrt.Class("NSColorSpace").Send(objcrt.Sel("sRGBColorSpace")))
		part := func(name string) float32 { return float32(objc.Send[float64](c, objcrt.Sel(name))) }
		if c != 0 {
			color = gpui.Color{part("redComponent"), part("greenComponent"), part("blueComponent"), part("alphaComponent")}
		}
	})
	defer block.Release()
	view.Send(objcrt.Sel("effectiveAppearance")).Send(objcrt.Sel("performAsCurrentDrawingAppearance:"), block)
	return color
}

// focusedSegment returns how far the part with the keyboard is from both ends of a
// segmented control of a size. AppKit tells it only by drawing the shape of the ring.
func focusedSegment(view objc.ID, size scene.Size) (left, right float32) {
	bounds := objcrt.CGRect{W: float64(size.W), H: float64(size.H)}
	const scale = 2
	w, h := int(bounds.W*scale), int(bounds.H*scale)
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	view.Send(objcrt.Sel("layoutSubtreeIfNeeded")) // the shape follows the inner views
	image := alloc("NSBitmapImageRep").Send(objcrt.Sel("initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:"),
		uintptr(0), w, h, 8, 4, true, false, objcrt.Constant("NSDeviceRGBColorSpace"), 0, 0)
	if image == 0 {
		return 0, 0
	}
	defer image.Send(objcrt.Sel("release"))
	image.Send(objcrt.Sel("setSize:"), objcrt.CGSize{W: bounds.W, H: bounds.H})
	context := objcrt.Class("NSGraphicsContext")
	context.Send(objcrt.Sel("saveGraphicsState"))
	context.Send(objcrt.Sel("setCurrentContext:"), context.Send(objcrt.Sel("graphicsContextWithBitmapImageRep:"), image))
	objcrt.Class("NSColor").Send(objcrt.Sel("blackColor")).Send(objcrt.Sel("set"))
	view.Send(objcrt.Sel("cell")).Send(objcrt.Sel("drawFocusRingMaskWithFrame:inView:"), bounds, view)
	context.Send(objcrt.Sel("restoreGraphicsState"))
	drawn := func(x int) bool {
		return objc.Send[float64](image.Send(objcrt.Sel("colorAtX:y:"), x, h/2), objcrt.Sel("alphaComponent")) > 0.5
	}
	from, to := 0, w
	for from < w && !drawn(from) {
		from++
	}
	for to > from && !drawn(to-1) {
		to--
	}
	if from == to {
		return 0, 0
	}
	return float32(from) / scale, float32(w-to) / scale
}

var segmentsClass objc.Class

// segmentedClass is a segmented control that is drawn again after a key, which can
// move the keyboard to another part.
func segmentedClass() objc.Class {
	if segmentsClass != 0 {
		return segmentsClass
	}
	parent := objc.GetClass("NSSegmentedControl")
	c, err := objc.RegisterClass("GoGPUISegmentedControl", parent, nil, nil, append(keepPresses(parent), objc.MethodDef{
		Cmd: objcrt.Sel("keyDown:"), Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
			objcrt.SendSuper[objc.ID](self, parent, cmd, event)
			if c := find(self); c != nil {
				c.segmentMoved()
			}
		},
	}))
	if err != nil {
		panic(err)
	}
	segmentsClass = c
	return c
}
