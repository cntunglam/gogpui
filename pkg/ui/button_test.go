package ui

import (
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// stage is a window that shows what a test builds.
type stage struct {
	build func(w *gpui.Window, cx *gpui.App) gpui.Element
}

func (s *stage) Render(w *gpui.Window, cx *gpui.Context[stage]) gpui.Element {
	return s.build(w, cx.App)
}

func openStage(t testing.TB, build func(w *gpui.Window, cx *gpui.App) gpui.Element) *gpuitest.Test[stage] {
	x := gpuitest.New(t, scene.Size{W: 400, H: 300}, func(*gpui.Window, *gpui.Context[stage]) stage { return stage{build} })
	x.Send(platform.FocusEvent{Focused: true})
	return x
}

func redrawStage(x *gpuitest.Test[stage]) {
	x.Window().Refresh()
	x.Step()
}

const cross = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><path d="M3 3L13 13M13 3L3 13" stroke="black" stroke-width="2"/></svg>`

// boxOf returns the quad that fills the box of an element.
func boxOf(x *gpuitest.Test[stage], path ...string) scene.Quad {
	b, k := x.Bounds(path...), x.Window().ScaleFactor()
	for _, q := range x.Scene().Quads {
		if q.Bounds == [4]float32{b.X * k, b.Y * k, b.W * k, b.H * k} {
			return q
		}
	}
	return scene.Quad{}
}

func middle(b scene.Bounds) scene.Point { return scene.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }

func TestButton(t *testing.T) {
	clicks, disabled := 0, false
	var input gpui.Entity[TextInput]
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		if input == (gpui.Entity[TextInput]{}) {
			input = NewTextInput(cx)
		}
		return Page(cx).P(gpui.Px(40)).ItemsStart().Gap(gpui.Px(20)).
			Child(gpui.ViewOf(input)).
			Child(Button("send", "Gửi").Primary().Disabled(disabled).OnClick(func(*gpui.Window, *gpui.App) { clicks++ }))
	})
	expect := func(what string, want int) {
		t.Helper()
		if clicks != want {
			t.Errorf("%s: %d clicks, want %d", what, clicks, want)
		}
	}
	theme := ThemeOf(x.App())
	if got := boxOf(x, "send"); got.Background.Color0 != inScene(theme.Accent) || x.Bounds("send").H != theme.ControlHeight {
		t.Errorf("the button is drawn as %+v", got)
	}

	focus := input.Read(x.App()).FocusHandle()
	focus.Focus(x.Window())
	x.Click("send")
	expect("a click", 1)
	if !focus.IsFocused(x.Window()) {
		t.Error("a click takes the focus from the text")
	}
	p := middle(x.Bounds("send"))
	x.Down(p)
	pressed := boxOf(x, "send").Background.Color0
	if pressed == inScene(theme.Accent) {
		t.Error("the pressed button looks as before")
	}
	x.Drag(scene.Point{X: 390, Y: 290})
	x.Up(scene.Point{X: 390, Y: 290})
	expect("a release beside the button", 1)

	if n := len(x.Scene().Shadows); n != 0 {
		t.Errorf("a click leaves a ring around the button")
	}
	x.Key("tab")
	if n := len(x.Scene().Shadows); n != 1 || focus.IsFocused(x.Window()) {
		t.Errorf("Tab shows %d focus rings", n)
	}
	x.Key("space")
	expect("Space", 2)
	x.Key("enter")
	expect("Enter", 3)

	disabled = true
	x.Window().Blur()
	redrawStage(x)
	x.Click("send")
	expect("a click on the disabled button", 3)
	x.Key("tab")
	x.Key("tab")
	if len(x.Scene().Shadows) != 0 {
		t.Error("the disabled button gets the focus")
	}
	x.Key("space")
	expect("Space without the button", 3)
}

func TestIconButtonAndTooltip(t *testing.T) {
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		return Page(cx).P(gpui.Px(40)).ItemsStart().Child(IconButton("close", []byte(cross), "Close"))
	})
	if b := x.Bounds("close"); b.W != b.H {
		t.Errorf("the button is %v", b)
	}
	icon := len(x.Scene().MonochromeSprites)
	if icon == 0 {
		t.Fatal("no icon is shown")
	}
	x.Hover("close")
	if x.Advance(400 * time.Millisecond); len(x.Scene().MonochromeSprites) != icon {
		t.Error("the tooltip shows too early")
	}
	x.Advance(200 * time.Millisecond)
	if n := len(x.Scene().MonochromeSprites); n != icon+len("Close") {
		t.Errorf("%d sprites are shown with the tooltip", n)
	}
	x.Move(scene.Point{X: 390, Y: 290})
	if x.Step(); len(x.Scene().MonochromeSprites) != icon {
		t.Error("the tooltip stays")
	}
}

func TestButtonIsClippedWithItsRow(t *testing.T) {
	handle, clicks := gpui.NewUniformListHandle(), 0
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		return Page(cx).Child(gpui.Div().H(gpui.Px(40)).Child(
			gpui.UniformList("rows", 50, func(from, to int, _ *gpui.Window, _ *gpui.App) (rows []gpui.Element) {
				for i := from; i < to; i++ {
					rows = append(rows, gpui.Div().ID("row", i).H(gpui.Px(30)).Flex().
						Child(Button("run", "Run").OnClick(func(*gpui.Window, *gpui.App) { clicks++ })))
				}
				return rows
			}).HFull().TrackScroll(handle)))
	})
	handle.SetOffset(15)
	x.Step()
	for _, q := range x.Scene().Quads {
		if top, bottom := q.ContentMask[1], q.ContentMask[1]+q.ContentMask[3]; q.BorderWidths[0] > 0 && (top < 0 || bottom > 80) {
			t.Errorf("a button is drawn between %v and %v, outside of the list", top, bottom)
		}
	}
	b := x.Bounds("rows", "row/1", "run")
	if b.Y+b.H <= 40 {
		t.Fatalf("the button at %v is not cut off", b)
	}
	x.Down(scene.Point{X: b.X + 5, Y: 42})
	x.Up(scene.Point{X: b.X + 5, Y: 42})
	if clicks != 0 {
		t.Error("a click below the list reaches the hidden part of the button")
	}
}

func TestButtonsCostLittle(t *testing.T) {
	if gpui.Debug { // whose checks allocate
		t.Skip("counts allocations")
	}
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		d := Page(cx)
		for i := range 40 {
			d.Child(gpui.Div().ID("row", i).Child(Button("copy", "Copy").Icon(nil).OnClick(nothing)))
		}
		return d
	})
	redrawStage(x)
	redrawStage(x)
	if n := testing.AllocsPerRun(50, func() { redrawStage(x) }); n > 20 {
		t.Errorf("a frame with 40 buttons has %v allocations", n)
	}
}

func nothing(*gpui.Window, *gpui.App) {}
