//go:build darwin

package appkit

import (
	"slices"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// SegmentedControl lets the user choose one of a few parts that stand side by side.
type SegmentedControl struct{ *control }

// Segment is a part of a SegmentedControl.
type Segment struct {
	Label string
	Icon  string // a name from Apple's SF Symbols, or empty
}

// NewSegmentedControl returns a control in which the first part is chosen.
func NewSegmentedControl(parts []Segment, w *gpui.Window, cx *gpui.App) gpui.Entity[SegmentedControl] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[SegmentedControl]) SegmentedControl {
		return SegmentedControl{attach(&control{part{margin: ring, radius: corner, segments: true}}, newSegments(slices.Clone(parts)), w, cx)}
	})
}

func newSegments(parts []Segment) objc.ID {
	view := objc.ID(segmentedClass()).Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithFrame:"), objcrt.CGRect{W: 100, H: 24})
	view.Send(objcrt.Sel("setSegmentCount:"), len(parts))
	for i, p := range parts {
		view.Send(objcrt.Sel("setLabel:forSegment:"), objcrt.NSString(p.Label), i)
		if picture := image(p.Icon); picture != 0 {
			view.Send(objcrt.Sel("setImage:forSegment:"), picture, i)
		}
	}
	if len(parts) > 0 {
		view.Send(objcrt.Sel("setSelectedSegment:"), 0)
	}
	return view
}

// Selected returns the index of the chosen part, or -1 if there is none.
func (s *SegmentedControl) Selected() int { return s.number("selectedSegment") }

// Select chooses a part, or with -1 none. It does not call the OnChange handler.
func (s *SegmentedControl) Select(i int) *SegmentedControl {
	if i == s.Selected() || i < -1 || i >= s.number("segmentCount") {
		return s
	}
	s.change(func(v objc.ID) { v.Send(objcrt.Sel("setSelectedSegment:"), i) })
	return s
}

// OnChange sets a function that is called with the index of the part that the user
// chose.
func (s *SegmentedControl) OnChange(f func(i int, w *gpui.Window, cx *gpui.App)) *SegmentedControl {
	c := s.control
	c.act = nil
	if f != nil {
		c.act = func() { f(c.number("selectedSegment"), c.window, c.cx) }
	}
	return s
}

// Disabled makes the control gray and ignores the user.
func (s *SegmentedControl) Disabled(on bool) *SegmentedControl { s.enable(!on); return s }

// On sets the color of the surface that the control stands on.
func (s *SegmentedControl) On(c gpui.Color) *SegmentedControl { s.on(c); return s }

// Render implements gpui.View.
func (s *SegmentedControl) Render(*gpui.Window, *gpui.Context[SegmentedControl]) gpui.Element {
	return s.element()
}
