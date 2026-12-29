package ui

import (
	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// SplitPaneElement shows two elements with a divider that the user can drag.
type SplitPaneElement struct {
	gpui.Element
	id            string
	first, second gpui.Element
	vertical      bool
	start         float32
	least         [2]float32
	onResize      func(fraction float32, w *gpui.Window, cx *gpui.App)
}

// SplitPane returns an element that fills its parent with two elements beside each
// other.
func SplitPane(id string, first, second gpui.Element) *SplitPaneElement {
	s := gpui.NewElement[SplitPaneElement]()
	s.id, s.first, s.second, s.start, s.Element = id, first, second, 0.5, gpui.Once(s)
	return s
}

// Vertical puts the second element below the first one.
func (s *SplitPaneElement) Vertical() *SplitPaneElement { s.vertical = true; return s }

// Start sets the share of the first element until the user moves the divider, from 0
// to 1.
func (s *SplitPaneElement) Start(fraction float32) *SplitPaneElement { s.start = fraction; return s }

// Min sets the smallest widths, or heights if the pane is Vertical. A pane that is too
// small for both divides its space in their proportion.
func (s *SplitPaneElement) Min(first, second float32) *SplitPaneElement {
	s.least = [2]float32{max(first, 0), max(second, 0)}
	return s
}

// OnResize sets a function that is called while the user drags the divider, for an app
// that remembers the share.
func (s *SplitPaneElement) OnResize(f func(fraction float32, w *gpui.Window, cx *gpui.App)) *SplitPaneElement {
	s.onResize = f
	return s
}

type splitState struct {
	moved    bool
	fraction float32
	pressed  float32 // where the mouse took the divider
	from     float32 // the size of the first element then
}

// splitDrag is the value that a drag of the divider carries.
type splitDrag struct{ state *splitState }

// The points that take the mouse before and after the divider. The scroll bar of the
// first element is before it.
const gripBefore, gripAfter = 2, 6

// divide returns the size of the first element.
func (s *SplitPaneElement) divide(total, wanted float32) float32 {
	a, b := s.least[0], s.least[1]
	if a+b > total && a+b > 0 {
		return total * a / (a + b)
	}
	return min(max(wanted, a), total-b)
}

// Render implements gpui.Component.
func (s *SplitPaneElement) Render(w *gpui.Window, cx *gpui.App) gpui.Element {
	st := gpui.ElementState(w, gpui.ElementID{Name: s.id}, func() splitState { return splitState{} })
	border := ThemeOf(cx).Border
	along := func(p scene.Point) float32 {
		if s.vertical {
			return p.Y
		}
		return p.X
	}
	box := fill(gpui.Div().ID(s.id)).OnDragMove(func(e gpui.DragMoveEvent[splitDrag], w *gpui.Window, cx *gpui.App) {
		total := along(scene.Point{X: e.Bounds.W, Y: e.Bounds.H})
		if e.Value.state != st || total <= 0 {
			return
		}
		st.moved, st.fraction = true, s.divide(total, st.from+along(e.Position)-st.pressed)/total
		w.Refresh()
		if s.onResize != nil {
			s.onResize(st.fraction, w, cx)
		}
	})
	return box.Child(gpui.ContainerQuery(func(size scene.Size, _ *gpui.Window, _ *gpui.App) gpui.Element {
		total, share := size.W, s.start
		if s.vertical {
			total = size.H
		}
		if st.moved {
			share = st.fraction
		}
		at := s.divide(total, total*share)
		part := func(e gpui.Element) *gpui.DivElement {
			return gpui.Div().FlexCol().OverflowHidden().MinW(gpui.Px(0)).MinH(gpui.Px(0)).Child(e)
		}
		first, second := part(s.first), part(s.second).Flex1()
		grip := gpui.Div().ID("divider").Absolute().OnMouseDown(0, func(m gpui.MouseEvent, _ *gpui.Window, cx *gpui.App) {
			st.pressed, st.from = along(m.Position), at
			cx.StopPropagation()
		}).
			OnDrag(splitDrag{st}, nil).BlockMouseExceptScroll()
		line := gpui.Div().Absolute().Bg(border)
		row := gpui.Div().Relative().SizeFull().Flex()
		if s.vertical {
			row.FlexCol()
			first.H(gpui.Px(at)).WFull().ShrinkNone()
			second.WFull()
			line.Left(gpui.Px(0)).Right(gpui.Px(0)).Top(gpui.Px(at - 0.5)).H(gpui.Px(1))
			grip.Left(gpui.Px(0)).Right(gpui.Px(0)).Top(gpui.Px(at - gripBefore)).H(gpui.Px(gripBefore + gripAfter)).CursorResizeRow()
		} else {
			first.W(gpui.Px(at)).HFull().ShrinkNone()
			second.HFull()
			line.Top(gpui.Px(0)).Bottom(gpui.Px(0)).Left(gpui.Px(at - 0.5)).W(gpui.Px(1))
			grip.Top(gpui.Px(0)).Bottom(gpui.Px(0)).Left(gpui.Px(at - gripBefore)).W(gpui.Px(gripBefore + gripAfter)).CursorResizeColumn()
		}
		return row.Child(first).Child(second).Child(line).Child(grip)
	}))
}
