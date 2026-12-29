package ui

import (
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// iconOf returns the only icon, and how large it is of its full size. The copy icon
// is the first one in the atlas.
func iconOf(t *testing.T, x *gpuitest.Test[stage]) (check bool, size float32) {
	t.Helper()
	sprites := x.Scene().MonochromeSprites
	if len(sprites) != 1 {
		t.Fatalf("%d icons are drawn", len(sprites))
	}
	return sprites[0].AtlasBounds[0] > 1, sprites[0].Transform[0]
}

func TestCopyButton(t *testing.T) {
	text, clicks, shown := "one", 0, true
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		page := Page(cx).P(gpui.Px(40)).ItemsStart()
		if shown {
			page.Child(CopyButton("copy", "Copy", func() string { return text }).Tooltip("").OnClick(func(*gpui.Window, *gpui.App) { clicks++ }))
		}
		return page
	})
	settle := func(d time.Duration) {
		for ; d > 0; d -= 10 * time.Millisecond {
			x.Advance(10 * time.Millisecond)
			x.Step()
		}
	}
	expect := func(what string, want bool) {
		t.Helper()
		if check, size := iconOf(t, x); check != want || size != 1 {
			t.Errorf("%s: check mark %v, size %v", what, check, size)
		}
	}
	x.Step()
	expect("at first", false)

	text = "two" // the text at the time of the click
	x.Click("copy")
	x.Step()
	if s := x.Platform().ReadClipboard(); s != "two" || clicks != 1 {
		t.Errorf("%q is copied, %d clicks", s, clicks)
	}
	if check, size := iconOf(t, x); !check || size > 0.8 {
		t.Errorf("after a click: check mark %v, size %v", check, size)
	}
	settle(400 * time.Millisecond)
	expect("later", true)
	settle(900 * time.Millisecond)
	x.Click("copy") // which starts the time again
	x.Step()
	if _, size := iconOf(t, x); size > 0.8 {
		t.Errorf("another click shows the check mark at size %v", size)
	}
	settle(1000 * time.Millisecond)
	expect("after another click", true)
	settle(600 * time.Millisecond)
	expect("at the end", false)
	x.RunUntilParked()

	text = ""
	x.Click("copy")
	x.Step()
	if s := x.Platform().ReadClipboard(); s != "two" {
		t.Errorf("without a text %q is copied", s)
	}
	expect("without a text", false)

	text = "three"
	x.Platform().SetAppearance(platform.PlatformAppearance{ReduceMotion: true})
	x.Click("copy")
	x.Step()
	expect("without motion", true)
	shown = false
	redrawStage(x)
	shown = true
	redrawStage(x)
	expect("a new button", false)
}

func TestCopyButtonOptions(t *testing.T) {
	copies, clicks, tip, disabled := 0, 0, "Copy the text", false
	x := openStage(t, func(w *gpui.Window, cx *gpui.App) gpui.Element {
		b := CopyButton("copy", "Copy", func() string { copies++; return "text" }).Tooltip(tip).Disabled(disabled).
			OnClick(func(*gpui.Window, *gpui.App) { clicks++ })
		b.Render(w, cx) // an element can be laid out more than once
		return Page(cx).P(gpui.Px(40)).ItemsStart().Child(b)
	})
	// letters returns how many letters the tooltip shows.
	letters := func() int {
		x.Move(scene.Point{X: 390, Y: 290})
		x.Step()
		x.Hover("copy")
		x.Advance(time.Second)
		x.Step()
		return len(x.Scene().MonochromeSprites) - 1
	}
	x.Step()
	if n := letters(); n != len("Copythetext") {
		t.Errorf("the tooltip has %d letters", n)
	}
	x.Click("copy")
	if copies != 1 || clicks != 1 {
		t.Errorf("a click copies %d times and calls OnClick %d times", copies, clicks)
	}
	if n := letters(); n != len("Copied") {
		t.Errorf("after a click the tooltip has %d letters", n)
	}
	x.Advance(time.Second)
	if n := letters(); n != len("Copythetext") {
		t.Errorf("later the tooltip has %d letters", n)
	}

	tip = ""
	x.Click("copy")
	if n := letters(); n != 0 {
		t.Errorf("a button without a tooltip shows one of %d letters", n)
	}
	disabled, copies = true, 0
	x.Advance(2 * time.Second)
	redrawStage(x)
	x.Click("copy")
	if copies != 0 {
		t.Error("a disabled button copies")
	}
}

// The timer of a button ends with the button.
func TestCopyButtonIsDropped(t *testing.T) {
	shown, frames := true, 0
	x := openStage(t, func(_ *gpui.Window, cx *gpui.App) gpui.Element {
		frames++
		page := Page(cx)
		if shown {
			page.Child(CopyButton("copy", "Copy", func() string { return "text" }))
		}
		return page
	})
	x.Step()
	x.Click("copy")
	shown = false
	redrawStage(x)
	redrawStage(x)
	before := frames
	for range 20 {
		x.Advance(100 * time.Millisecond)
		x.Step()
	}
	if frames != before {
		t.Errorf("%d frames are drawn for a button that is gone", frames-before)
	}
}
