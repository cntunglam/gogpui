package ui

import (
	"math"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// Scrollable is what a scroll bar shows and moves. Offsets are distances from the
// start, in points. A gpui.UniformListHandle is one.
type Scrollable interface {
	Offset() float64
	MaxOffset() float64
	SetOffset(v float64)
	Bounds() scene.Bounds // of the view
}

// VerticalScroll returns the vertical position of an element.
func VerticalScroll(h gpui.ScrollHandle) Scrollable { return verticalScroll{h} }

type verticalScroll struct{ gpui.ScrollHandle }

func (s verticalScroll) Offset() float64    { return -float64(s.ScrollHandle.Offset().Y) }
func (s verticalScroll) MaxOffset() float64 { return float64(s.ScrollHandle.MaxOffset().Y) }
func (s verticalScroll) SetOffset(v float64) {
	s.ScrollHandle.SetOffset(scene.Point{X: s.ScrollHandle.Offset().X, Y: -float32(v)})
}

// ListScroll returns the position of a list whose rows have different heights. It is
// an estimate as long as rows were not measured.
func ListScroll(s gpui.ListState) Scrollable { return listScroll{s} }

type listScroll struct{ gpui.ListState }

func (s listScroll) Offset() float64    { v, _ := s.PixelOffset(); return v }
func (s listScroll) MaxOffset() float64 { _, end := s.PixelOffset(); return end }

// top returns the first row in view, which is exact. The offset changes with every row
// that is measured.
func (s listScroll) top() gpui.ListOffset { return s.Top() }

func (s listScroll) SetOffset(v float64) {
	switch offset, end := s.PixelOffset(); {
	case v >= end:
		s.ScrollToEnd()
	case v <= 0:
		s.ScrollTo(gpui.ListOffset{})
	default:
		s.ScrollBy(float32(v - offset))
	}
}

const (
	barWidth    = 15 // the area at the edge that takes the mouse
	thumbWidth  = 7
	thumbMargin = 2
	thumbLength = 26 // at least
	barStays    = 800 * time.Millisecond
	barFades    = 250 * time.Millisecond
)

// scrollbar is the element of Scrollbar.
type scrollbar struct {
	id     string
	of     Scrollable
	state  *scrollbarState
	theme  Theme
	always bool
	hitbox gpui.Hitbox
	track  scene.Bounds
	thumb  scene.Bounds
}

type scrollbarState struct {
	known       bool // the values below are those of a frame
	offset, max float64
	top         gpui.ListOffset // of a list
	view        float32
	moved       time.Time // when the content moved last
	wake        func()    // cancels the timer that starts the fading
	hovered     bool
	dragging    bool
	grab        float32 // from the top of the handle to the mouse
	length      float32 // of the handle while it is dragged
	place       float32 // of the handle's top while it is dragged
	pivot       float32 // the place where the content had the offset pivotOffset
	pivotOffset float64
}

// Scrollbar returns a vertical scroll bar. Put it after the scrolling element, whose
// right edge it covers. It shows while the content moves, or always if the user has
// chosen that.
func Scrollbar(id string, of Scrollable) gpui.Element {
	s := gpui.NewElement[scrollbar]()
	s.id, s.of = id, of
	return s
}

var scrollbarStyle = func() gpui.LayoutStyle {
	s := gpui.DefaultLayoutStyle()
	s.Position = gpui.PositionAbsolute
	return s
}()

// RequestLayout implements gpui.Element.
func (s *scrollbar) RequestLayout(w *gpui.Window, cx *gpui.App) gpui.LayoutID {
	s.state = gpui.ElementState(w, gpui.ElementID{Name: s.id}, func() scrollbarState { return scrollbarState{} })
	s.theme, s.always = ThemeOf(cx), cx.Appearance().ScrollbarsAlwaysVisible
	return w.Layout(&scrollbarStyle, nil)
}

// Prepaint implements gpui.Element. The scrolling element has its place by now.
func (s *scrollbar) Prepaint(w *gpui.Window, cx *gpui.App, _ scene.Bounds) {
	b, st := s.of.Bounds(), s.state
	offset, most := s.of.Offset(), s.of.MaxOffset()
	grown := most != st.max && offset >= most // the content follows its end
	moved, top := offset != st.offset, st.top
	if l, ok := s.of.(interface{ top() gpui.ListOffset }); ok {
		top = l.top()
		moved = moved && top != st.top
	}
	if st.known && moved && !grown {
		st.moved = cx.Now()
	}
	if st.dragging && most != st.max { // the handle stays under the mouse, and the content in its place
		st.pivot, st.pivotOffset = st.place, offset
	}
	st.known, st.offset, st.top, st.max, st.view = true, offset, top, most, b.H
	s.track = scene.Bounds{X: b.X + b.W - barWidth, Y: b.Y, W: barWidth, H: b.H}
	if most <= 0 || b.H <= 0 {
		st.dragging, st.hovered = false, false
		return
	}
	run := b.H - 2*thumbMargin
	length := max(run*float32(float64(b.H)/(float64(b.H)+most)), min(thumbLength, run))
	at := (run - length) * float32(min(max(offset/most, 0), 1))
	if st.dragging {
		length, at = st.length, st.place
	}
	width := float32(thumbWidth)
	if st.hovered || st.dragging {
		width += 3
	}
	s.thumb = scene.Bounds{X: s.track.X + barWidth - thumbMargin - width, Y: b.Y + thumbMargin + at, W: width, H: length}
	if s.opacity(cx) > 0 {
		s.hitbox = w.InsertHitbox(s.track, gpui.HitboxBlockExceptScroll)
	}
}

// opacity returns how visible the bar is.
func (s *scrollbar) opacity(cx *gpui.App) float32 {
	st := s.state
	if s.always || st.dragging || st.hovered {
		return 1
	}
	if st.moved.IsZero() {
		return 0
	}
	gone := cx.Now().Sub(st.moved) - barStays
	switch {
	case gone <= 0:
		return 1
	case gone >= barFades || cx.Appearance().ReduceMotion:
		return 0
	}
	return 1 - float32(gone)/float32(barFades)
}

// Paint implements gpui.Element.
func (s *scrollbar) Paint(w *gpui.Window, cx *gpui.App, _ scene.Bounds) {
	st := s.state
	if s.thumb.H <= 0 {
		return
	}
	visible := s.opacity(cx)
	if visible > 0 {
		w.OnMouse(s.mouse)
		if s.always || st.hovered || st.dragging {
			w.PaintQuad(gpui.Quad{Bounds: s.track, Fill: gpui.Solid(s.theme.Hover)})
		}
		color := s.theme.Text.Opacity(0.4 * visible)
		if st.dragging {
			color = s.theme.Text.Opacity(0.6)
		}
		r := s.thumb.W / 2
		w.PaintQuad(gpui.Quad{Bounds: s.thumb, Fill: gpui.Solid(color), CornerRadii: [4]float32{r, r, r, r}})
	}
	if st.wake != nil {
		st.wake()
		st.wake = nil
	}
	if visible == 0 || s.always || st.dragging || st.hovered {
		return
	}
	if left := barStays - cx.Now().Sub(st.moved); left > 0 {
		st.wake = w.After(left, func(w *gpui.Window, _ *gpui.App) {
			st.wake = nil
			w.Refresh()
		})
	} else {
		w.Refresh()
	}
}

func (s *scrollbar) mouse(m gpui.MouseEvent, phase gpui.Phase, w *gpui.Window, cx *gpui.App) {
	st, over := s.state, s.hitbox.Hovered(w)
	if (phase == gpui.Capture) == (m.Kind == gpui.MouseDown) { // others may have to see a press, such as an open menu
		return
	}
	switch {
	case m.Kind == gpui.MouseDown && m.Button == 0 && over:
		if y := m.Position.Y; y >= s.thumb.Y && y < s.thumb.Y+s.thumb.H {
			st.dragging, st.grab, st.length, st.place = true, y-s.thumb.Y, s.thumb.H, s.thumb.Y-s.track.Y-thumbMargin
			st.pivot, st.pivotOffset = st.place, st.offset
		} else {
			page := float64(st.view)
			if y < s.thumb.Y {
				page = -page
			}
			s.move(st.offset + page)
		}
		w.PreventDefault() // the focus stays
		cx.StopPropagation()
		w.Refresh()
	case st.dragging && m.Kind == gpui.MouseDrag:
		room := s.track.H - 2*thumbMargin - st.length
		st.place = min(max(m.Position.Y-st.grab-s.track.Y-thumbMargin, 0), max(room, 0))
		if room > 0 {
			s.move(st.offsetAt(st.place, room, s.of.MaxOffset()))
		}
		cx.StopPropagation()
		w.Refresh()
	case st.dragging && (m.Kind == gpui.MouseUp || m.Kind == gpui.MouseMove):
		st.dragging, st.moved = false, cx.Now()
		cx.StopPropagation()
		w.Refresh()
	}
	if hovered := over && m.Kind != gpui.MouseExit; hovered != st.hovered && !st.dragging {
		st.hovered, st.moved = hovered, cx.Now()
		w.Refresh()
	}
}

// offsetAt returns the offset for a place of the handle, which can move by room. Both
// parts of the bar beside the pivot are even, so that the handle reaches both ends.
func (s *scrollbarState) offsetAt(place, room float32, most float64) float64 {
	switch {
	case place <= 0:
		return 0
	case place >= room:
		return most
	case place < s.pivot:
		return s.pivotOffset * float64(place/s.pivot)
	}
	return s.pivotOffset + (most-s.pivotOffset)*float64((place-s.pivot)/(room-s.pivot))
}

func (s *scrollbar) move(v float64) {
	most := s.of.MaxOffset()
	if v >= most { // whose exact value the next frame knows
		v = math.Inf(1)
	}
	s.of.SetOffset(max(v, 0))
	s.state.offset = min(max(v, 0), most)
}

// ScrollViewElement shows content that can be higher than the view.
type ScrollViewElement struct {
	gpui.Element
	id      string
	content gpui.Element
	handle  gpui.ScrollHandle
	tracked bool
}

// ScrollView returns an element that fills its parent and scrolls its content up and
// down, with a scroll bar.
func ScrollView(id string, content gpui.Element) *ScrollViewElement {
	s := gpui.NewElement[ScrollViewElement]()
	s.id, s.content, s.Element = id, content, gpui.Once(s)
	return s
}

// TrackScroll connects a handle to the scroll position.
func (s *ScrollViewElement) TrackScroll(h gpui.ScrollHandle) *ScrollViewElement {
	s.handle, s.tracked = h, true
	return s
}

// Render implements gpui.Component.
func (s *ScrollViewElement) Render(w *gpui.Window, cx *gpui.App) gpui.Element {
	if !s.tracked {
		s.handle = *gpui.ElementState(w, gpui.ElementID{Name: s.id}, gpui.NewScrollHandle)
	}
	view := gpui.Div().ID("content").SizeFull().OverflowYScroll().TrackScroll(s.handle).Child(s.content)
	if cx.Appearance().ScrollbarsAlwaysVisible {
		view.Pr(gpui.Px(barWidth))
	}
	return fill(gpui.Div().ID(s.id)).Child(view).Child(Scrollbar("bar", VerticalScroll(s.handle)))
}

// fill makes a box as large as its parent, or as the rest of a row or column.
func fill(d *gpui.DivElement) *gpui.DivElement {
	return d.Relative().SizeFull().Flex1().MinH(gpui.Px(0)).MinW(gpui.Px(0))
}
