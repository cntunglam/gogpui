package gpui_test

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// record returns an animated box that appends every progress to log.
func record(log *[]float32, a Animation) Element {
	return WithAnimation(ElementID{Name: "move"}, a, Div().ID("box").Size(10), func(d *DivElement, p float32) *DivElement {
		*log = append(*log, p)
		return d.Ml(Px(100 * p))
	})
}

func frames(x *gpuitest.Test[screen], step time.Duration, n int) (drawn int) {
	for range n {
		x.Platform().Advance(step)
		if x.Platform().Pending() {
			drawn++
		}
		x.Step()
	}
	return drawn
}

func near(t *testing.T, what string, got []float32, want ...float32) {
	t.Helper()
	if !slices.EqualFunc(got, want, func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }) {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func TestAnimation(t *testing.T) {
	const second = time.Second
	for name, c := range map[string]struct {
		animation Animation
		steps     int
		want      []float32
		drawn     int
	}{
		"once":            {Animation{Duration: second}, 6, []float32{0, 0.25, 0.5, 0.75, 1}, 4},
		"eased":           {Animation{Duration: second, Easing: Quadratic}, 6, []float32{0, 0.0625, 0.25, 0.5625, 1}, 4},
		"repeated":        {Animation{Duration: second, Repeat: true}, 6, []float32{0, 0.25, 0.5, 0.75, 0, 0.25, 0.5}, 6},
		"no time":         {Animation{}, 3, []float32{1}, 0},
		"no time, again":  {Animation{Repeat: true}, 3, []float32{1}, 0},
		"negative time":   {Animation{Duration: -second}, 3, []float32{1}, 0},
		"easing past 1":   {Animation{Duration: second, Easing: func(t float32) float32 { return 2 * t }}, 4, []float32{0, 0.5, 1, 1.5, 2}, 4},
		"two each second": {Animation{Duration: second, Repeat: true, MaxFPS: 2}, 8, []float32{0, 0.5, 0, 0.5, 0}, 4},
	} {
		var log []float32
		x := show(t, func() Element { return record(&log, c.animation) })
		if drawn := frames(x, second/4, c.steps); drawn != c.drawn {
			t.Errorf("%s: %d frames, want %d", name, drawn, c.drawn)
		}
		near(t, name, log, c.want...)
		if n := x.Platform().Timers(); c.drawn == 0 && n > 0 {
			t.Errorf("%s: %d timers", name, n)
		}
	}
}

func TestMostFrames(t *testing.T) {
	var log []float32
	x := show(t, func() Element { return record(&log, Animation{Duration: time.Second, Repeat: true, MaxFPS: 10}) })
	log = nil
	if n := frames(x, time.Millisecond, 1000); n < 9 || n > 10 {
		t.Errorf("%d frames in a second", n)
	}
}

func TestReduceMotion(t *testing.T) {
	var once, again []float32
	x := show(t, func() Element {
		return Div().Children(record(&once, Animation{Duration: time.Second}),
			WithAnimation(ElementID{Name: "again"}, Animation{Duration: time.Second, Repeat: true, Easing: PulsatingBetween(0.2, 1)}, Div(), func(d *DivElement, p float32) *DivElement {
				again = append(again, p)
				return d
			}))
	})
	x.Platform().SetAppearance(platform.PlatformAppearance{ReduceMotion: true})
	once, again = nil, nil
	if n := frames(x, time.Second/4, 4); n != 1 {
		t.Errorf("%d frames without motion", n)
	}
	near(t, "once", once, 1)
	near(t, "again", again, 0.6)
	x.Platform().SetAppearance(platform.PlatformAppearance{})
	if n := frames(x, time.Second/4, 4); n != 4 {
		t.Errorf("%d frames with motion", n)
	}
}

func TestAnimationOutOfView(t *testing.T) {
	var log []float32
	hidden, away := false, false
	x := show(t, func() Element {
		e := WithAnimation(ElementID{Name: "move"}, Animation{Duration: time.Second, Repeat: true}, Div().Size(10), func(d *DivElement, p float32) *DivElement {
			log = append(log, p)
			if hidden {
				d.Hidden()
			}
			return d
		})
		if away {
			e = Div().H(20).OverflowHidden().Child(Div().H(50)).Child(e)
		}
		return Div().Child(e)
	})
	expect := func(when string, least, most int) {
		t.Helper()
		redraw(x)
		if n := frames(x, time.Second/4, 40); n < least || n > most {
			t.Errorf("%s: %d frames, want %d to %d", when, n, least, most)
		}
	}
	expect("in view", 40, 40)
	away = true
	expect("clipped away", 1, 35)
	away = false
	x.Platform().Advance(time.Second / 4)
	redraw(x)
	log = nil
	x.Step()
	near(t, "in phase again", log, 0.25)
	expect("in view again", 40, 40)
	away = true
	x.Update(func(_ *screen, cx *Context[screen]) { cx.Notify() })
	frames(x, time.Second/4, 40)
	x.Platform().Advance(time.Second * 3 / 8)
	away, log = false, nil
	x.Update(func(_ *screen, cx *Context[screen]) { cx.Notify() })
	x.Step()
	near(t, "in phase in its first frame", log, 0.625)
	hidden = true
	expect("hidden", 1, 35)
}

// An element that starts empty or outside the window still arrives.
func TestAnimationIntoView(t *testing.T) {
	for name, update := range map[string]func(*DivElement, float32) *DivElement{
		"grows":     func(d *DivElement, p float32) *DivElement { return d.W(Px(50 * p)).H(Px(50 * p)) },
		"slides in": func(d *DivElement, p float32) *DivElement { return d.Size(50).Ml(Px(-1000 * (1 - p))) },
		"marquee":   func(d *DivElement, p float32) *DivElement { return d.Size(50).Ml(Px(2000*p - 500)) },
	} {
		x := show(t, func() Element {
			return Div().Child(WithAnimation(ElementID{Name: "move"}, Animation{Duration: time.Second, Repeat: name == "marquee"}, Div().ID("box"), update))
		})
		n := frames(x, time.Second/50, 300)
		if name == "marquee" && n != 300 || name != "marquee" && (n != 50 || x.Bounds("box") != scene.Bounds{W: 50, H: 50}) {
			t.Errorf("%s: %d frames, at %v", name, n, x.Bounds("box"))
		}
	}
}

func TestAnimationsStartAgain(t *testing.T) {
	var log []float32
	id := 0
	x := show(t, func() Element {
		return WithAnimation(ElementID{Name: "move", Index: id}, Animation{Duration: time.Second}, Div(), func(d *DivElement, p float32) *DivElement {
			log = append(log, p)
			return d
		})
	})
	frames(x, time.Second, 2)
	id++
	redraw(x)
	frames(x, time.Second/2, 3)
	near(t, "progress", log, 0, 1, 0, 0.5, 1)
}

func TestEasings(t *testing.T) {
	for name, f := range map[string]func(float32) float32{"Linear": Linear, "Quadratic": Quadratic, "EaseInOut": EaseInOut, "EaseOutQuint": EaseOutQuint} {
		if f(0) != 0 || f(1) != 1 {
			t.Errorf("%s goes from %v to %v", name, f(0), f(1))
		}
	}
	near(t, "middle", []float32{EaseInOut(0.25), EaseInOut(0.75), EaseOutQuint(0.5), Bounce(Linear)(0.25), Bounce(Linear)(0.75), Bounce(Linear)(1)}, 0.125, 0.875, 0.96875, 0.5, 0.5, 0)
	near(t, "pulse", []float32{PulsatingBetween(1, 3)(0), PulsatingBetween(1, 3)(0.25), PulsatingBetween(1, 3)(0.75)}, 2, 3, 1)
}

func TestTurningIcon(t *testing.T) {
	builds := 0
	animation := Animation{Duration: time.Second, Repeat: true}
	x := show(t, func() Element {
		builds++
		turn := func(p float32) Transformation {
			return Transform().Rotate(360*p).Scale(1+p, 1+p).Translate(10*p, 0).Opacity(1 - p/2)
		}
		return Div().P(50).Child(SVGBytes([]byte(wideIcon)).TimedTransformation(ElementID{Name: "turn"}, animation, turn).TextColor(Red)).
			Child(Div().ID("other").Size(10).Bg(Blue).Hover(func(s *StyleBuilder) { s.Bg(Green) }))
	})
	builds = 0
	uploads := 0
	for i := range 40 {
		x.Platform().Advance(time.Second / 8)
		x.Step()
		s := x.Scene()
		uploads += len(s.Uploads)
		if len(s.MonochromeSprites) != 1 || len(s.Quads) != 1 {
			t.Fatalf("frame %d: %d icons, %d quads", i, len(s.MonochromeSprites), len(s.Quads))
		}
		p := float64(i+1) / 8
		p -= math.Floor(p)
		icon := s.MonochromeSprites[0]
		near(t, "pose", []float32{icon.Transform[0], icon.Transform[1], icon.Translation[0], icon.Color[3]},
			float32(math.Cos(2*math.Pi*p)*(1+p)), float32(math.Sin(2*math.Pi*p)*(1+p)), float32(20*p), float32(1-p/2))
	}
	if builds != 0 || uploads != 0 {
		t.Errorf("%d builds and %d uploads for 40 frames", builds, uploads)
	}
	x.Hover("other") // a change of the window builds it again
	x.Step()
	if builds == 0 || x.Scene().Quads[0].Background.Color0 != Green {
		t.Errorf("%d builds after a change", builds)
	}
	animation.Repeat = false
	redraw(x)
	if n := frames(x, time.Second/2, 6); n > 1 {
		t.Errorf("%d frames after the end", n)
	}
}

// An icon whose first pose cannot be seen appears later.
func TestIconAppears(t *testing.T) {
	x := show(t, func() Element {
		return Div().Children(
			SVGBytes([]byte(wideIcon)).TimedTransformation(ElementID{Name: "grow"}, Animation{Duration: time.Second}, func(p float32) Transformation { return Transform().Scale(p, p) }),
			SVGBytes([]byte(wideIcon)).TimedTransformation(ElementID{Name: "slide"}, Animation{Duration: time.Second}, func(p float32) Transformation {
				return Transform().Translate(5000*(1-p), 0)
			}),
			Div().H(20).OverflowHidden().Child(Div().H(50)).
				Child(SVGBytes([]byte(tallIcon)).TimedTransformation(ElementID{Name: "away"}, Animation{Duration: time.Second, Repeat: true}, func(p float32) Transformation { return Transform().Rotate(p) })),
		)
	})
	if n := frames(x, time.Second/4, 8); n != 4 {
		t.Errorf("%d frames", n)
	}
	s := x.Scene().MonochromeSprites
	if len(s) != 2 || s[0].Transform != [4]float32{1, 0, 0, 1} || s[1].Translation != [2]float32{} {
		t.Errorf("icons at the end: %+v", s)
	}
}

func TestIconsMoveAtTheirRate(t *testing.T) {
	builds := 0
	x := show(t, func() Element {
		builds++
		return SVGBytes([]byte(wideIcon)).TimedTransformation(ElementID{Name: "turn"}, Animation{Duration: time.Second, Repeat: true, MaxFPS: 10},
			func(p float32) Transformation { return Transform().Rotate(360 * p) })
	})
	builds = 0
	if n := frames(x, time.Millisecond, 1000); n < 9 || n > 10 || builds != 0 {
		t.Errorf("%d frames in a second, %d builds", n, builds)
	}
	x.Window().Close()
	frames(x, time.Second, 2)
}

// Animations that began at different times are drawn in the same frames.
func TestAnimationsShareFrames(t *testing.T) {
	n := 1
	x := show(t, func() Element {
		d := Div()
		for i := range n {
			d.Child(WithAnimation(ElementID{Name: "move", Index: i}, Animation{Duration: time.Second, Repeat: true, MaxFPS: 10}, Div().Size(10),
				func(d *DivElement, p float32) *DivElement { return d.Opacity(p) }))
		}
		return d
	})
	for range 5 {
		frames(x, 23*time.Millisecond, 1)
		n++
		redraw(x)
	}
	if got := frames(x, time.Millisecond, 1000); got < 9 || got > 10 {
		t.Errorf("%d frames in a second", got)
	}
}

// Frames that are not drawn for a while do not count as time out of view.
func TestAnimationAfterPause(t *testing.T) {
	marquee := func(d *DivElement, p float32) *DivElement { return d.Ml(Px(2000*p - 500)) }
	blink := func(d *DivElement, p float32) *DivElement {
		if p >= 0.5 {
			d.Hidden()
		}
		return d
	}
	for name, update := range map[string]func(*DivElement, float32) *DivElement{"marquee": marquee, "blink": blink} {
		x := show(t, func() Element {
			return Div().Child(WithAnimation(ElementID{Name: "move"}, Animation{Duration: time.Second, Repeat: true}, Div().Size(50), update))
		})
		moves := func(when string) {
			t.Helper()
			if n := frames(x, time.Second/50, 100); n != 100 {
				t.Errorf("%s %s: %d of 100 frames", name, when, n)
			}
		}
		moves("at first")
		x.Platform().Advance(5*time.Second + 700*time.Millisecond)
		moves("after a pause")
		x.Platform().SetAppearance(platform.PlatformAppearance{ReduceMotion: true})
		frames(x, time.Second/4, 19)
		x.Platform().SetAppearance(platform.PlatformAppearance{})
		moves("after reduced motion")
	}
}

// An animation that rests goes on when its surroundings change, also if it hides
// the element at that moment. A frame for another reason leaves it at rest.
func TestAnimationReturns(t *testing.T) {
	blink := func(d *DivElement, p float32) *DivElement {
		if p >= 0.5 {
			d.Hidden()
		}
		return d
	}
	marquee := func(d *DivElement, p float32) *DivElement { return d.Ml(Px(2000*p - 500)) }
	for name, update := range map[string]func(*DivElement, float32) *DivElement{"blink": blink, "marquee": marquee} {
		for how := range 4 {
			for step := range 10 {
				away := false
				handle := NewScrollHandle()
				x := show(t, func() Element {
					e := WithAnimation(ElementID{Name: "move"}, again, Div().Size(20), update)
					top := float32(0)
					if away && how < 2 {
						top = 100
					}
					height := float32(50)
					if away && how == 3 { // the area shrinks to nothing
						height = 0
					}
					return Div().ID("area").Size(50).H(Px(height)).OverflowYScroll().TrackScroll(handle).
						Child(Div().H(Px(top)).ShrinkNone()).Child(Div().H(20).ShrinkNone().Child(e)).Child(Div().H(500).ShrinkNone())
				})
				turn := func(on bool) {
					away = on
					switch {
					case how == 0:
						x.Update(func(_ *screen, cx *Context[screen]) { cx.Notify() })
					case how == 2 && on:
						handle.SetOffset(pt(0, -200))
						redraw(x)
					case how == 2:
						handle.SetOffset(pt(0, 0))
						redraw(x)
					default:
						redraw(x)
					}
				}
				frames(x, time.Second/50, 5*step)
				turn(true)
				if n := frames(x, time.Second/50, 200); n == 200 {
					t.Fatalf("%s, way %d, step %d: never rests", name, how, step)
				}
				for range 3 { // like the blinking caret of a text field
					x.Platform().Advance(time.Second / 5)
					redraw(x)
				}
				if n := frames(x, time.Second/50, 20); n > 0 {
					t.Errorf("%s: %d frames after redraws", name, n)
				}
				turn(false)
				if n := frames(x, time.Second/50, 100); n < 99 {
					t.Fatalf("%s, way %d, step %d: %d of 100 frames after its return", name, how, step, n)
				}
			}
		}
	}
}

func TestAnimationRestsSlowly(t *testing.T) {
	x := show(t, func() Element {
		return WithAnimation(ElementID{Name: "move"}, Animation{Duration: time.Minute, Repeat: true}, Div(), func(d *DivElement, _ float32) *DivElement { return d.Hidden() })
	})
	if n := frames(x, time.Second/50, 500); n < 90 || n > 101 {
		t.Errorf("%d frames in 10 seconds out of view", n)
	}
	frames(x, time.Second/10, 1300)
	if x.Platform().Pending() || x.Platform().Timers() != 0 {
		t.Error("it does not rest")
	}
}

func TestMostFramesChange(t *testing.T) {
	a := Animation{Duration: time.Second, Repeat: true, MaxFPS: 0.1}
	var log []float32
	x := show(t, func() Element { return record(&log, a) })
	frames(x, time.Second/50, 5)
	a.MaxFPS = 20
	redraw(x)
	if n := frames(x, time.Second/50, 100); n < 35 || n > 41 {
		t.Errorf("%d frames in 2 seconds at 20 per second", n)
	}
	a.MaxFPS = 0
	redraw(x)
	if x.Platform().Timers() != 0 {
		t.Error("the timer of the old rate still runs")
	}
	if n := frames(x, time.Second/50, 100); n != 100 {
		t.Errorf("%d of 100 frames without a limit", n)
	}
}

func icon(id string, a Animation, pose func(float32) Transformation) *SVGElement {
	return SVGBytes([]byte(wideIcon)).TimedTransformation(ElementID{Name: id}, a, pose)
}

var (
	once  = Animation{Duration: time.Second}
	again = Animation{Duration: time.Second, Repeat: true}
)

func slide(p float32) Transformation { return Transform().Translate(50*p, 0) }

func TestEndedIconStays(t *testing.T) {
	builds := 0
	x := show(t, func() Element {
		builds++
		return Div().Children(icon("turn", once, func(p float32) Transformation { return Transform().Rotate(90 * p) }).TextColor(Red),
			icon("slide", again, slide).TextColor(Blue))
	})
	frames(x, time.Second/4, 6)
	redraw(x)
	redraw(x)
	builds = 0
	frames(x, time.Second/4, 1)
	s := x.Scene().MonochromeSprites
	if builds != 0 || len(s) != 2 || s[0].Color != [4]float32(Red) || s[0].Translation != [2]float32{} || s[0].Transform[1] != 1 || s[1].Color != [4]float32(Blue) || s[1].Translation != [2]float32{75, 0} {
		t.Errorf("%d builds, %+v", builds, s)
	}
}

func TestIconWithoutPose(t *testing.T) {
	x := show(t, func() Element {
		return icon("grow", once, func(p float32) Transformation { return Transform().Scale(1/p, 1) })
	})
	if n := len(x.Scene().MonochromeSprites); n != 0 {
		t.Errorf("%d icons of infinite width", n)
	}
	never := show(t, func() Element {
		return icon("never", again, func(p float32) Transformation { return Transform().Scale(float32(math.NaN()), 1) })
	})
	frames(never, time.Second/50, 300)
	if n := frames(never, time.Second/50, 50); n != 0 {
		t.Errorf("%d frames for an icon without any pose", n)
	}
	late := show(t, func() Element {
		return icon("late", Animation{Duration: time.Minute}, func(p float32) Transformation {
			if p < 0.01 {
				return Transform().Scale(float32(math.NaN()), 1)
			}
			return slide(p)
		})
	})
	frames(late, time.Second/50, 40)
	if n := frames(late, time.Second/50, 50); n != 50 {
		t.Errorf("%d of 50 frames once there is a pose", n)
	}
	frames(x, time.Second/4, 2)
	if s := x.Scene().MonochromeSprites; len(s) != 1 || s[0].Transform[0] != 2 {
		t.Errorf("in the middle: %+v", s)
	}
	frames(x, time.Second/4, 4)
	redraw(x)
	if s := x.Scene().MonochromeSprites; len(s) != 1 || s[0].Transform != [4]float32{1, 0, 0, 1} {
		t.Errorf("at the end: %+v", s)
	}
}

// An icon stays below what is painted later, wherever it jumps.
func TestIconKeepsItsPlaceInTheOrder(t *testing.T) {
	x := show(t, func() Element {
		return Div().Relative().Children(icon("jump", again, func(p float32) Transformation {
			if p > 0.55 && p < 0.57 {
				return Transform().Translate(100, 0)
			}
			return Transform()
		}), Div().Absolute().Left(100).Top(0).Size(50).Bg(Red))
	})
	met := 0
	for range 200 {
		frames(x, time.Second/100, 1)
		if s := x.Scene(); s.MonochromeSprites[0].Translation[0] > 0 {
			met++
			if s.MonochromeSprites[0].Order >= s.Quads[0].Order {
				t.Fatal("the icon is above the box")
			}
		}
	}
	if met != 2 {
		t.Errorf("the icon jumped %d times", met)
	}
}

// Icons move without a rebuild only if the last scene can be drawn again.
func TestMovingIconsRebuild(t *testing.T) {
	for name, c := range map[string]struct {
		draw    func(s *scene.Scene) error
		rebuilt bool
	}{
		"drawn":         {func(s *scene.Scene) error { s.Drawn = true; return nil }, false},
		"failed":        {func(s *scene.Scene) error { return errors.New("no") }, true},
		"not drawn":     {func(s *scene.Scene) error { return nil }, true},
		"atlas lost":    {func(s *scene.Scene) error { s.Drawn, s.AtlasLost = true, true; return nil }, true},
		"image missing": {func(s *scene.Scene) error { s.Drawn = true; s.MissingImages = append(s.MissingImages, 1); return nil }, true},
	} {
		builds := 0
		x := show(t, func() Element { builds++; return icon("slide", again, slide) })
		frames(x, time.Second/50, 2)
		builds = 0
		x.Platform().SetRenderer(c.draw)
		for range 5 {
			x.Platform().Advance(time.Second / 50)
			x.App().Dispatch(func(*App) {})
			x.Step()
		}
		if c.rebuilt && builds < 4 || !c.rebuilt && builds > 0 { // the first frame can move the icon
			t.Errorf("%s: %d builds in 5 frames", name, builds)
		}
	}
}

func TestMovingIconLook(t *testing.T) {
	x := show(t, func() Element {
		return Div().Opacity(0.5).Child(icon("slide", again, slide).Opacity(0.5).TextColor(Red))
	})
	for _, scale := range []float32{2, 1} {
		x.Resize(scene.Size{W: 400, H: 400}, scale)
		redraw(x)
		x.Platform().Advance(time.Duration(-x.Platform().Now().UnixNano()%int64(time.Second)) + time.Second)
		redraw(x)
		before := x.Scene().MonochromeSprites[0]
		frames(x, time.Second/4, 1)
		after := x.Scene().MonochromeSprites[0]
		moved := after.Translation[0] - before.Translation[0]
		if moved < 0 {
			moved += 50 * scale
		}
		near(t, "alpha and movement", []float32{before.Color[3], after.Color[3], moved}, 0.25, 0.25, 12.5*scale)
	}
}

// The last moved frame of an icon can come out incomplete too.
func TestIncompleteLastMove(t *testing.T) {
	for name, spoil := range map[string]func(s *scene.Scene){
		"atlas": func(s *scene.Scene) { s.AtlasLost = true }, "image": func(s *scene.Scene) { s.MissingImages = append(s.MissingImages, 1) },
	} {
		builds := 0
		x := show(t, func() Element { builds++; return icon("slide", once, slide) })
		x.Platform().SetRenderer(func(s *scene.Scene) error { s.Drawn = true; return nil })
		redraw(x)
		frames(x, time.Second/2, 1)
		builds = 0
		x.Platform().SetRenderer(func(s *scene.Scene) error { s.Drawn = true; spoil(s); return nil })
		x.Platform().Advance(time.Second)
		if x.Step(); builds != 0 || !x.Platform().Pending() {
			t.Errorf("%s: %d builds, another frame %v", name, builds, x.Platform().Pending())
		}
		x.Platform().SetRenderer(func(s *scene.Scene) error { s.Drawn = true; return nil })
		if x.Step(); builds != 1 {
			t.Errorf("%s: %d builds after the loss", name, builds)
		}
	}
}

func TestMovedIconWithoutPose(t *testing.T) {
	builds := 0
	x := show(t, func() Element {
		builds++
		return icon("slide", again, func(p float32) Transformation {
			if p > 0.45 && p < 0.55 {
				return Transform().Scale(float32(math.NaN()), 1)
			}
			return slide(p)
		})
	})
	x.Platform().SetRenderer(func(s *scene.Scene) error { s.Drawn = true; return nil })
	redraw(x)
	frames(x, time.Second/4, 1)
	builds = 0
	at := x.Scene().MonochromeSprites[0].Translation
	frames(x, time.Second/4, 1)
	if s := x.Scene().MonochromeSprites; builds != 0 || len(s) != 1 || s[0].Translation != at {
		t.Errorf("%d builds, %+v", builds, s)
	}
	frames(x, time.Second/4, 1)
	if s := x.Scene().MonochromeSprites; builds != 0 || s[0].Translation == at {
		t.Errorf("then %d builds, %+v", builds, s)
	}
}

// The setting can change while no window is open to hear of it.
func TestReduceMotionWithoutWindow(t *testing.T) {
	x := show(t, func() Element { return icon("slide", again, slide) })
	x.Window().OnShouldClose(func(*Window, *App) bool { return true })
	frames(x, time.Second/50, 2)
	x.Window().Close()
	x.Platform().SetAppearance(platform.PlatformAppearance{ReduceMotion: true})
	if _, err := x.App().OpenWindow(WindowOptions{Size: scene.Size{W: 100, H: 100}}, func(*Window, *Context[screen]) screen {
		return screen{func(*Window, *Context[screen]) Element { return icon("slide", again, slide) }}
	}); err != nil {
		t.Fatal(err)
	}
	x.Step()
	if n := frames(x, time.Second/50, 5); n != 0 {
		t.Errorf("%d frames without motion", n)
	}
}

// The system changes text through the input handler, and only asks for a frame.
func TestTypingBesideMovingIcon(t *testing.T) {
	builds := 0
	x := show(t, func() Element { builds++; return icon("slide", again, slide) })
	x.Platform().SetRenderer(func(s *scene.Scene) error { s.Drawn = true; return nil })
	redraw(x)
	frames(x, time.Second/50, 1)
	builds = 0
	x.Platform().InputHandler()
	if frames(x, time.Second/50, 1); builds != 1 {
		t.Errorf("%d builds after the system used the input handler", builds)
	}
}

// Animations out of view that move each other come to rest.
func TestIdleAnimationsRest(t *testing.T) {
	x := show(t, func() Element {
		row := Div().Mt(Px(5000)).W(300).Flex().JustifyCenter().ItemsCenter().ShrinkNone()
		for i, ms := range []time.Duration{1000, 1200, 1400} {
			row.Child(WithAnimation(ElementID{Name: "dot", Index: i}, Animation{Duration: ms * time.Millisecond, Repeat: true}, Div().ShrinkNone(),
				func(d *DivElement, p float32) *DivElement { return d.Size(Px(10 + 10*p)) }))
		}
		return Div().Size(300).OverflowHidden().Child(row)
	})
	frames(x, time.Second/60, 60*20)
	if n := frames(x, time.Second/60, 60*10); n > 0 {
		t.Errorf("%d frames in 10 seconds", n)
	}
}

// A view that calls Notify often does not keep an animation out of view fast.
func TestNotifyBesideIdleAnimation(t *testing.T) {
	for _, d := range []time.Duration{30 * time.Millisecond, 100 * time.Millisecond, time.Second, time.Minute} {
		x := show(t, func() Element {
			return WithAnimation(ElementID{Name: "move"}, Animation{Duration: d, Repeat: true}, Div(), func(d *DivElement, _ float32) *DivElement { return d.Hidden() })
		})
		for range 200 {
			frames(x, 100*time.Millisecond, 10)
		}
		n := 0
		for range 10 {
			x.Update(func(_ *screen, cx *Context[screen]) { cx.Notify() })
			n += frames(x, time.Second/50, 50)
		}
		if n < 20 || n > 130 {
			t.Errorf("%v: %d frames in 10 seconds", d, n)
		}
	}
}

// A blink that rests while it hides itself returns when the state that hides it
// changes, wherever that state is kept.
func TestIdleAnimationSeesModels(t *testing.T) {
	for _, inList := range []bool{false, true} {
		for _, d := range []time.Duration{30 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond, time.Second, 2 * time.Second} {
			for step := range 10 {
				end := float32(0.5) // the shortest time in view
				if d >= time.Second {
					end = 0.08
				}
				var shown Entity[bool]
				list := NewListState(1, AlignTop, 0)
				x := show(t, func() Element { return Div() })
				shown = NewEntity(x.App(), func(*Context[bool]) bool { return true })
				seen := false
				blink := func() Element {
					on := *shown.Read(x.App())
					return WithAnimation(ElementID{Name: "blink"}, Animation{Duration: d, Repeat: true}, Div().Size(20), func(e *DivElement, p float32) *DivElement {
						if !on || p >= end {
							e.Hidden()
						} else {
							seen = true
						}
						return e
					})
				}
				x.Update(func(s *screen, cx *Context[screen]) {
					s.build = func(*Window, *Context[screen]) Element {
						if inList {
							return List("list", list, func(int, *Window, *App) Element { return blink() }).Size(100)
						}
						return blink()
					}
					cx.Notify()
				})
				set := func(on bool) {
					shown.Update(x.App(), func(v *bool, cx *Context[bool]) { *v = on; cx.Notify() })
				}
				frames(x, time.Second/50, 20+7*step)
				set(false)
				frames(x, time.Second/50, 600)
				if n := frames(x, time.Second/50, 20); n > 0 {
					t.Fatalf("%v, in a list %v: does not rest", d, inList)
				}
				set(true)
				frames(x, time.Second/50, int(d/(time.Second/50))+20)
				seen = false
				if frames(x, time.Second/50, int(d/(time.Second/50))+20); !seen {
					t.Errorf("%v, in a list %v, step %d: stays hidden", d, inList, step)
				}
				if n := frames(x, time.Second/50, 100); d == time.Second && n < 90 {
					t.Errorf("in a list %v, step %d: %d of 100 frames after its return", inList, step, n)
				}
			}
		}
	}
}

// A change that comes together with the timer of an animation out of view wakes the
// others.
func TestIdleFrameWithAChange(t *testing.T) {
	for _, order := range []string{"change, timer", "timer, change", "timer, text"} {
		for step := range 10 {
			away := false
			x := show(t, func() Element {
				top := float32(0)
				if away {
					top = 100
				}
				blink := WithAnimation(ElementID{Name: "blink"}, Animation{Duration: time.Second, Repeat: true}, Div().Size(20), func(d *DivElement, p float32) *DivElement {
					if p >= 0.5 {
						d.Hidden()
					}
					return d
				})
				slow := WithAnimation(ElementID{Name: "slow"}, Animation{Duration: time.Hour, Repeat: true}, Div(), func(d *DivElement, _ float32) *DivElement { return d.Hidden() })
				return Div().Size(50).OverflowHidden().Child(Div().H(Px(top)).ShrinkNone()).Child(Div().H(20).ShrinkNone().Child(blink)).Child(slow)
			})
			frames(x, time.Second/50, 5*step)
			away = true
			redraw(x)
			frames(x, time.Second/50, 200)
			for x.Platform().Timers() == 0 {
				x.Step()
			}
			away = false
			if order == "change, timer" {
				x.Window().Refresh()
			}
			x.Platform().Advance(time.Second / 10)
			switch order {
			case "timer, change": // the timer runs in the next step, and this after it
				x.App().Dispatch(func(*App) { x.Window().Refresh() })
			case "timer, text":
				x.App().Dispatch(func(*App) { x.Platform().InputHandler() })
			}
			x.Step()
			if n := frames(x, time.Second/50, 50); n < 45 {
				t.Errorf("%s, step %d: %d of 50 frames", order, step, n)
			}
		}
	}
}
