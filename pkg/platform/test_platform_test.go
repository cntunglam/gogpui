package platform

import (
	"slices"
	"sync"
	"testing"

	"github.com/cntunglam/gogpui/pkg/scene"
)

type recorder struct {
	calls  []string
	events []Event
	size   scene.Size
	scale  float32
	onDraw func()
}

func (r *recorder) HandleEvent(e Event) bool { r.events = append(r.events, e); return true }
func (r *recorder) Frame() {
	r.calls = append(r.calls, "frame")
	if r.onDraw != nil {
		r.onDraw()
	}
}
func (r *recorder) Resized(s scene.Size, f float32) {
	r.calls, r.size, r.scale = append(r.calls, "resized"), s, f
}
func (r *recorder) InputHandler() PlatformInputHandler { return nil }
func (r *recorder) CloseRequested() bool               { return true }

func open(t *testing.T, p *TestPlatform, h WindowHandler) PlatformWindow {
	t.Helper()
	w, err := p.OpenWindow(WindowOptions{Size: scene.Size{W: 300, H: 200}}, h)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestHeadlessPlatform(t *testing.T) {
	t.Run("one frame per request and step", func(t *testing.T) {
		p, r := NewTestPlatform(), &recorder{}
		w := open(t, p, r)
		p.Step()
		w.RequestFrame()
		w.RequestFrame()
		p.Step()
		p.Step()
		if !slices.Equal(r.calls, []string{"frame"}) {
			t.Errorf("calls = %v", r.calls)
		}
		r.onDraw = w.RequestFrame // an animation asks for its next frame while drawing
		w.RequestFrame()
		p.Step()
		p.Step()
		if len(r.calls) != 3 {
			t.Errorf("%d frames, want 3", len(r.calls))
		}
		w.Close()
		p.Step()
		if len(r.calls) != 3 {
			t.Error("a closed window drew a frame")
		}
	})
	t.Run("wake up without a window", func(t *testing.T) {
		p := NewTestPlatform()
		ready, woken := 0, 0
		if err := p.Run(func() { ready++ }, func() { woken++ }); err != nil {
			t.Fatal(err)
		}
		p.Step()
		if ready != 1 || woken != 0 {
			t.Errorf("ready %d, woken %d before WakeUp", ready, woken)
		}
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(p.WakeUp)
		}
		wg.Wait()
		p.Step()
		if woken < 1 {
			t.Error("onWake did not run")
		}
		before := woken
		p.Step()
		if woken != before {
			t.Error("onWake ran again without a WakeUp")
		}
	})
	t.Run("resize comes before the frame", func(t *testing.T) {
		p, r := NewTestPlatform(), &recorder{}
		w := open(t, p, r)
		p.Resize(scene.Size{W: 50, H: 60}, 1)
		p.Step()
		if !slices.Equal(r.calls, []string{"resized", "frame"}) || r.scale != 1 {
			t.Errorf("calls = %v, scale %v", r.calls, r.scale)
		}
		if want := (scene.Size{W: 50, H: 60}); w.Size() != want || r.size != want || w.ScaleFactor() != 1 {
			t.Errorf("sizes = %v, %v", w.Size(), r.size)
		}
	})
	t.Run("events, scenes and the clipboard", func(t *testing.T) {
		p, r := NewTestPlatform(), &recorder{}
		w := open(t, p, r)
		if !p.Send(KeyEvent{Key: "a", Down: true}) || len(r.events) != 1 {
			t.Errorf("events = %v", r.events)
		}
		var sc scene.Scene
		if err := w.Draw(&sc); err != nil || p.LastScene() != &sc {
			t.Error("the drawn scene was not kept")
		}
		p.WriteClipboard("chữ")
		if p.ReadClipboard() != "chữ" {
			t.Errorf("clipboard = %q", p.ReadClipboard())
		}
	})
}
