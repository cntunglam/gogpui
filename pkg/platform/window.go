package platform

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// WindowOptions describes a new window.
type WindowOptions struct {
	Title string
	// Bounds is where the content goes, in points from the top left of the display
	// with the menu bar. Without a size, the window has the size Size and is centered.
	Bounds  scene.Bounds
	Size    scene.Size
	Display DisplayID  // on which the window is centered; 0 is the one with the menu bar
	MinSize scene.Size // of the content

	Kind       WindowKind
	Background WindowBackground
	Titlebar   Titlebar

	FixedSize      bool // the user cannot resize the window
	NotMovable     bool
	NotMinimizable bool

	ShowInactive bool // show the window without taking keyboard focus
	Hidden       bool // do not show it until it is activated
}

// WindowKind is the role of a window.
type WindowKind uint8

const (
	WindowNormal WindowKind = iota
	// WindowPopup has no frame, stays above other windows on every desktop, and does
	// not bring its application to the front.
	WindowPopup
	// WindowFloating stays above the normal windows.
	WindowFloating
)

// WindowBackground is what shows where a window's content is not opaque.
type WindowBackground uint8

const (
	WindowOpaque WindowBackground = iota
	WindowTransparent
	WindowBlurred // what lies behind the window, blurred
)

// Titlebar describes the bar at the top of a window.
type Titlebar struct {
	// Transparent lets the content reach the top of the window, behind the buttons.
	// The title is not shown. The content moves the window with WindowDrag.
	Transparent bool
	// TrafficLights is the top left corner of the close button in a transparent bar.
	// The zero value keeps the system's place.
	TrafficLights scene.Point
	Hidden        bool // the content reaches the top, and there are no buttons
}

// DisplayID names a display while it is connected.
type DisplayID uint32

// Display is a screen. Its bounds are in points from the top left of the display
// with the menu bar.
type Display struct {
	ID      DisplayID
	Name    string
	Bounds  scene.Bounds
	Visible scene.Bounds // without the menu bar and the Dock
	Scale   float32      // physical pixels per point
}

// Place returns where the content of a new window goes. A window that would be out
// of reach, because its display is gone, is centered. The first display is the one
// with the menu bar.
func (o WindowOptions) Place(displays []Display) scene.Bounds {
	b := o.Clean().place(displays)
	whole := func(v float32) float32 { return float32(math.Round(float64(v))) }
	b.X, b.Y = whole(b.X), whole(b.Y)
	return b
}

// Clean returns the options with numbers that a window can have. One that is not
// finite counts as not set.
func (o WindowOptions) Clean() WindowOptions {
	const most = 1e5
	number := func(v, least float32) float32 {
		if v != v || math.IsInf(float64(v), 0) {
			return 0
		}
		return min(max(v, least), most)
	}
	for _, v := range []*float32{&o.Bounds.W, &o.Bounds.H, &o.Size.W, &o.Size.H, &o.MinSize.W, &o.MinSize.H} {
		*v = number(*v, 0)
	}
	o.Bounds.X, o.Bounds.Y = number(o.Bounds.X, -most), number(o.Bounds.Y, -most)
	return o
}

func (o WindowOptions) place(displays []Display) scene.Bounds {
	b := o.Bounds
	placed := b.W > 0 && b.H > 0
	if !placed {
		b = scene.Bounds{W: o.Size.W, H: o.Size.H}
	}
	b.W, b.H = max(b.W, o.MinSize.W), max(b.H, o.MinSize.H)
	if len(displays) == 0 {
		return b
	}
	const reach = 40
	on := displays[0]
	for _, d := range displays {
		part := b.Intersect(d.Visible)
		if placed && part.W >= min(reach, b.W) && part.H >= min(reach, b.H) {
			return b
		}
		if !placed && d.ID == o.Display {
			on = d
		}
	}
	b.X = on.Visible.X + max((on.Visible.W-b.W)/2, 0)
	b.Y = on.Visible.Y + max((on.Visible.H-b.H)/2, 0)
	return b
}

// WindowControls is implemented by windows that can be arranged on a screen.
type WindowControls interface {
	SetTitle(string)
	Bounds() scene.Bounds // of the content, as in WindowOptions
	Minimize()
	Zoom() // to the best size for the display, or back
	ToggleFullscreen()
	Fullscreen() bool
	Activate() // shows the window in front and gives it the keyboard
	// StartMove moves the window with the mouse until its button is released, which
	// is not reported. It works while a press is handled, and returns false if the
	// window cannot move.
	StartMove() bool
	// DoubleClickTitlebar does what the user has chosen for a double click on a
	// titlebar.
	DoubleClickTitlebar()
}

// Desktop is implemented by platforms on which applications share displays.
type Desktop interface {
	Displays() []Display // the first is the one with the menu bar
	HideApp()
	ActivateApp()
	// OnReopen sets the function that runs when the user opens the running
	// application again and it has no window.
	OnReopen(func())
}
