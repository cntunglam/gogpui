// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's elements/animation.rs and changed.

package gpui

import (
	"math"
	"time"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Animation describes a movement. It rests when the user has chosen to reduce
// motion: at its end, or at its start if it repeats.
type Animation struct {
	Duration time.Duration
	Repeat   bool
	Easing   func(t float32) float32 // from time to progress, both from 0 to 1; nil is Linear
	MaxFPS   float32                 // the most frames per second, or 0 for those of the display
}

func (a *Animation) ease(t float32) float32 {
	if a.Easing == nil {
		return t
	}
	return a.Easing(t)
}

// at returns the progress after some time, and whether it changes later.
func (a *Animation) at(elapsed time.Duration, reduced bool) (progress float32, running bool) {
	switch {
	case reduced && a.Repeat:
		return a.ease(0), false
	case reduced || a.Duration <= 0 || !a.Repeat && elapsed >= a.Duration:
		return a.ease(1), false
	}
	return a.ease(float32(float64(elapsed%a.Duration) / float64(a.Duration))), true
}

// Linear is the time itself.
func Linear(t float32) float32 { return t }

// Quadratic starts slowly.
func Quadratic(t float32) float32 { return t * t }

// EaseInOut starts and ends slowly.
func EaseInOut(t float32) float32 {
	if t < 0.5 {
		return 2 * t * t
	}
	x := 2 - 2*t
	return 1 - x*x/2
}

// EaseOutQuint starts fast and ends very slowly.
func EaseOutQuint(t float32) float32 {
	x := 1 - t
	return 1 - x*x*x*x*x
}

// Bounce goes through an easing forwards and then backwards.
func Bounce(easing func(float32) float32) func(float32) float32 {
	return func(t float32) float32 {
		if t < 0.5 {
			return easing(2 * t)
		}
		return easing(2 - 2*t)
	}
}

// PulsatingBetween swings between two values like breath, for an opacity.
func PulsatingBetween(low, high float32) func(float32) float32 {
	return func(t float32) float32 {
		s := float32(math.Sin(float64(t) * 2 * math.Pi))
		return low + ((s*s*s+s)/2+1)/2*(high-low)
	}
}

// animationState belongs to the ID of an animation.
type animationState struct {
	start  time.Time
	last   time.Time     // of the last frame
	away   time.Duration // out of view, in frames that followed each other
	due    time.Time     // of a timer of MaxFPS, or zero
	cancel func()        // the timer

	slow  bool // it moves again only because of a Notify
	rests bool // it shows held, and asks for no frames
	held  float32
	place place
}

// place is what decides, besides the animation itself, whether an element can be
// seen.
type place struct {
	bounds, mask scene.Bounds
	notified     uint64
}

func (s *animationState) at(a *Animation, w *Window) (progress float32, running bool) {
	return a.at(max(w.now.Sub(s.start), 0), w.app.Appearance().ReduceMotion)
}

func (w *Window) animation(id ElementID) *animationState {
	return ElementState(w, id, func() animationState { return animationState{start: w.now, last: w.now} })
}

// slowInterval is about the time between the frames of an animation that is
// probably still out of view.
const slowInterval = 100 * time.Millisecond

// next calls request when the animation needs a frame. Out of view it needs fewer.
func (s *animationState) next(a *Animation, w *Window, request func()) {
	var interval time.Duration
	if a.MaxFPS > 0 {
		interval = time.Duration(float64(time.Second) / min(max(float64(a.MaxFPS), 1e-3), 1e6))
	}
	if s.away > 0 {
		away := min(a.Duration/64, slowInterval)
		if s.slow {
			// The frames fall on ever new parts of the duration.
			away = time.Duration(float64(a.Duration) / (float64(a.Duration/slowInterval) + 0.618))
			if a.Duration < 2*slowInterval {
				away = time.Duration(float64(a.Duration) * (float64(slowInterval/a.Duration) + 0.618))
			}
		}
		interval = max(interval, away)
	}
	if interval == 0 {
		s.stop()
		request()
		return
	}
	// Animations of the same rate share their frames.
	wait := interval - time.Duration(w.now.UnixNano())%interval
	due := w.now.Add(wait)
	if !s.due.IsZero() && !due.Before(s.due) {
		return
	}
	s.stop()
	s.due = due
	s.cancel = w.After(wait, func(*Window, *App) {
		s.due, s.cancel = time.Time{}, nil
		request()
	})
}

func (s *animationState) stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.due, s.cancel = time.Time{}, nil
}

// resting reports whether an element has been out of view for so long that its
// animation needs no more frames. The element can be empty or hidden for a moment,
// or leave the visible area and return, which takes less than a duration. A pause
// without frames counts as a short step, and can join two such times.
func (s *animationState) resting(a *Animation, w *Window, inView bool) bool {
	step := min(max(w.now.Sub(s.last), 0), a.Duration/16+1)
	s.last = w.now
	if inView {
		s.slow, s.away = false, 0
	} else {
		s.away += step
	}
	return s.away >= 2*a.Duration+a.Duration/8
}

// animatedElement shows an element that changes over time.
type animatedElement[E Element] struct {
	id        ElementID
	animation Animation
	element   E
	update    func(E, float32) E
	state     *animationState
	progress  float32
	running   bool
	place     place
	content   child
}

// WithAnimation returns an element that shows what update makes of e, for a
// progress that starts at 0 when the ID first appears and ends at 1. Give it
// another ID to start again. It draws the window for as long as it moves and can
// be seen: one that has been out of view for more than two durations rests until
// its place changes, or an entity that the window shows calls Notify.
func WithAnimation[E Element](id ElementID, a Animation, e E, update func(e E, progress float32) E) Element {
	n := NewElement[animatedElement[E]]()
	n.id, n.animation, n.element, n.update = id, a, e, update
	return n
}

// RequestLayout implements Element.
func (n *animatedElement[E]) RequestLayout(w *Window, cx *App) layout.LayoutID {
	s := w.animation(n.id)
	n.state = s
	n.progress, n.running = s.at(&n.animation, w)
	n.place.notified = w.notified
	if s.rests && n.place.notified != s.place.notified {
		s.rests, s.slow, s.away = false, true, 0
	}
	if s.rests && n.running { // whatever moves it now comes from outside
		n.progress = s.held
	}
	n.content.element = n.update(n.element, n.progress)
	return n.content.requestLayout(w, cx)
}

// Prepaint implements Element.
func (n *animatedElement[E]) Prepaint(w *Window, cx *App, b scene.Bounds) {
	n.content.bounds = b
	n.place.bounds, n.place.mask = b, w.mask
	n.content.element.Prepaint(w, cx, b)
}

// Paint implements Element.
func (n *animatedElement[E]) Paint(w *Window, cx *App, b scene.Bounds) {
	n.content.paint(w, cx)
	s := n.state
	moved := n.place.bounds != s.place.bounds || n.place.mask != s.place.mask
	if moved && !w.idleFrame && (s.rests || s.slow) {
		s.slow, s.away = false, 0
	}
	s.rests, s.held, s.place = false, n.progress, n.place
	if !n.running {
		return
	}
	h, ok := n.content.element.(interface{ hidden() bool })
	area := scene.Bounds{X: b.X - 1, Y: b.Y - 1, W: b.W + 2, H: b.H + 2}
	inView := !(ok && h.hidden()) && area.Intersect(w.mask) != (scene.Bounds{})
	if s.rests = s.resting(&n.animation, w, inView); s.rests {
		return
	}
	request := w.Refresh
	if !inView {
		request = w.refreshIdle
	}
	s.next(&n.animation, w, request)
}

// refreshIdle requests a frame for an animation that is out of view.
func (w *Window) refreshIdle() {
	idle := w.idle || !w.stale
	w.Refresh()
	w.idle = idle
}

func (s *Styled[S]) hidden() bool { return s.style.layout.Display == layout.None }

// Transformation changes how an icon is drawn, about its center. It is scaled,
// turned, and then moved.
type Transformation struct {
	degrees, opacity float32
	scale            [2]float32
	move             scene.Point
}

// Transform returns a Transformation without any change.
func Transform() Transformation { return Transformation{opacity: 1, scale: [2]float32{1, 1}} }

// Rotate turns clockwise.
func (t Transformation) Rotate(degrees float32) Transformation { t.degrees = degrees; return t }

// Scale changes the size.
func (t Transformation) Scale(x, y float32) Transformation { t.scale = [2]float32{x, y}; return t }

// Translate moves by points.
func (t Transformation) Translate(x, y float32) Transformation {
	t.move = scene.Point{X: x, Y: y}
	return t
}

// Opacity multiplies the opacity.
func (t Transformation) Opacity(o float32) Transformation { t.opacity = o; return t }

func (t *Transformation) matrix() text.Matrix {
	m := text.Rotation(t.degrees)
	return text.Matrix{m[0] * t.scale[0], m[1] * t.scale[0], m[2] * t.scale[1], m[3] * t.scale[1], t.move.X, t.move.Y}
}

// movingIcon is an icon that moves in the scene of the last frame. The ID of its
// sprite is its index in Window.moving plus 1.
type movingIcon struct {
	state     *animationState
	animation Animation
	pose      func(float32) Transformation
	color     Color
	opacity   float32
	area      scene.Bounds // that the scene keeps for it, in physical pixels
}

// draw adds the icon to the scene.
func (i *movingIcon) draw(w *Window, icon *text.SVG, b scene.Bounds) {
	progress, running := i.state.at(&i.animation, w)
	t := i.pose(progress)
	color := i.color.premultiply(i.opacity * clampOpacity(t.opacity))
	if !running {
		w.atlas.DrawSVG(icon, b, t.matrix(), color, w.mask)
		return
	}
	if !t.matrix().Finite() { // nothing to draw now, but perhaps in the next frame
		if !i.state.resting(&i.animation, w, false) {
			i.state.next(&i.animation, w, w.Refresh)
		}
		return
	}
	i.state.away = 0
	const samples = 16
	var poses [samples + 1]text.Matrix
	for k := range poses {
		at := float32(k)
		if k%samples != 0 {
			at += 0.3 * float32(k%3-1) // uneven, to see poses that repeat
		}
		p := i.pose(i.animation.ease(at / samples))
		poses[k] = p.matrix()
	}
	var drawn bool
	if i.area, drawn = w.atlas.DrawMovingSVG(icon, b, t.matrix(), poses[:], color, w.mask, uint32(len(w.moving)+1)); drawn {
		w.moving = append(w.moving, *i)
		i.state.next(&i.animation, w, w.moveIcons)
	}
}

// moveIcons requests a frame in which only icons move.
func (w *Window) moveIcons() {
	if !w.closed && w.window != nil {
		w.window.RequestFrame()
	}
}

// canMove reports whether the last scene can be drawn again with its icons moved.
func (w *Window) canMove() bool {
	return !w.stale && len(w.moving) > 0 && w.scene.Drawn && !w.scene.AtlasLost && len(w.scene.MissingImages) == 0
}

// drawMoved draws the last scene again with its icons moved.
func (w *Window) drawMoved() {
	w.now = w.app.clock.Now()
	for k := range w.scene.MonochromeSprites {
		s := &w.scene.MonochromeSprites[k]
		if s.ID == 0 || int(s.ID) > len(w.moving) {
			continue
		}
		i := &w.moving[s.ID-1]
		progress, running := i.state.at(&i.animation, w)
		t := i.pose(progress)
		if !w.atlas.MoveSprite(s, t.matrix(), i.area) { // it can cover something that is above it
			w.draw()
			return
		}
		s.Color = i.color.premultiply(i.opacity * clampOpacity(t.opacity))
		if running {
			i.state.next(&i.animation, w, w.moveIcons)
		}
	}
	w.scene.Repeat()
	err := w.window.Draw(&w.scene) // after an error the platform asks for another frame
	if err == nil && (w.scene.AtlasLost || len(w.scene.MissingImages) > 0) {
		w.Refresh()
	}
}
