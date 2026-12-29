//go:build darwin

package metal

import (
	"errors"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

func TestMain(m *testing.M) { maintest.Main(m) }

// TestDevice says in verbose output whether this machine can run the drawing tests.
func TestDevice(t *testing.T) {
	r := offscreen(t, 8, 8)
	objcrt.Pool(func() { t.Log("GPU: " + objcrt.GoString(r.device.Send(objcrt.Sel("name")))) })
}

func TestLayerPresentation(t *testing.T) {
	if defaultDevice() == 0 {
		t.Skip("this machine has no Metal device")
	}
	var initWeak, loadWeak func(slot *objc.ID, id objc.ID) objc.ID
	purego.RegisterLibFunc(&initWeak, purego.RTLD_DEFAULT, "objc_initWeak")
	purego.RegisterLibFunc(&loadWeak, purego.RTLD_DEFAULT, "objc_loadWeakRetained")
	slot := new(objc.ID)
	// Layers belong to the main thread, as in an application.
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			layer := objcrt.Class("CAMetalLayer").Send(objcrt.Sel("new"))
			initWeak(slot, layer)
			surface, err := New(uintptr(layer))
			if err != nil {
				t.Error(err)
				return
			}
			layer.Send(selRelease)
			r := surface.(*Renderer)
			if err := r.Resize(200, 200, 2); err != nil {
				t.Error(err)
			}
			for _, transaction := range []bool{false, true, false, true, false, true, false} {
				r.SetPresentsWithTransaction(transaction)
				for range 12 {
					var s scene.Scene
					backdrop(&s)
					if err := r.Draw(&s); err != nil {
						t.Errorf("transaction %v: %v", transaction, err)
					}
				}
			}
			r.Destroy()
			r.Destroy()
			if n := len(r.GPUTimes(nil)); n != 84 {
				t.Errorf("%d frames completed, want 84", n)
			}
			r.SetOpaque(false)
			r.SetPresentsWithTransaction(true)
			if err := r.Draw(&scene.Scene{}); !errors.Is(err, errDestroyed) {
				t.Errorf("Draw after Destroy = %v", err)
			}
		})
	})
	alive := true
	for range 200 {
		id := loadWeak(slot, 0)
		id.Send(selRelease)
		if alive = id != 0; !alive {
			break
		}
		// Core Animation finishes changes of presentation mode on the main run loop.
		maintest.Run(t, func() {
			objcrt.Pool(func() {
				until := objcrt.Class("NSDate").Send(objcrt.Sel("dateWithTimeIntervalSinceNow:"), 0.01)
				objcrt.Class("NSRunLoop").Send(objcrt.Sel("currentRunLoop")).Send(objcrt.Sel("runUntilDate:"), until)
			})
		})
		time.Sleep(time.Millisecond)
	}
	if alive {
		t.Error("the layer is still alive")
	}
}

// covered counts the pixels that text changed.
func covered(t *testing.T, r *Renderer) (n int) {
	t.Helper()
	img := r.Pixels()
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			n++
		}
	}
	return n
}

func TestTextSurvivesFailedFrames(t *testing.T) {
	system := text.NewSystem()
	line := system.Shape("việt", text.Style{Size: 32})
	draw := func(r *Renderer, a *text.Atlas, s *scene.Scene) error {
		s.Clear()
		a.Begin(s, 1)
		a.Draw(line, 20, 100, black, bounds(full))
		return r.Draw(s)
	}
	reference := offscreen(t, 200, 200)
	if err := draw(reference, system.NewAtlas(), new(scene.Scene)); err != nil {
		t.Fatal(err)
	}
	want := covered(t, reference)

	t.Run("the GPU failed", func(t *testing.T) {
		r, a, s := offscreen(t, 200, 200), system.NewAtlas(), new(scene.Scene)
		failure := errors.New("the GPU failed")
		r.fail(failure)
		if err := draw(r, a, s); !errors.Is(err, failure) || !s.AtlasLost {
			t.Errorf("error %v, atlas lost %v", err, s.AtlasLost)
		}
		if n := covered(t, r); n != want {
			t.Errorf("the reporting frame covers %d pixels, want %d", n, want)
		}
		if err := draw(r, a, s); err != nil {
			t.Error(err)
		}
		if n := covered(t, r); n != want {
			t.Errorf("the next frame covers %d pixels, want %d", n, want)
		}
	})
	t.Run("uploads failed", func(t *testing.T) {
		r, a, s := offscreen(t, 200, 200), system.NewAtlas(), new(scene.Scene)
		s.Clear()
		a.Begin(s, 1)
		a.Draw(line, 20, 100, black, bounds(full))
		s.Uploads[0].Pixels = nil
		if err := r.Draw(s); err == nil || !s.AtlasLost {
			t.Errorf("error %v, atlas lost %v", err, s.AtlasLost)
		}
		if err := draw(r, a, s); err != nil {
			t.Error(err)
		}
		if n := covered(t, r); n != want {
			t.Errorf("the next frame covers %d pixels, want %d", n, want)
		}
	})
	for name, next := range map[string]func(i int, two *[2]scene.Scene) *scene.Scene{
		"one scene":              func(_ int, two *[2]scene.Scene) *scene.Scene { return &two[0] },
		"alternating scenes":     func(i int, two *[2]scene.Scene) *scene.Scene { return &two[i%2] },
		"a new scene each frame": func(int, *[2]scene.Scene) *scene.Scene { return new(scene.Scene) },
	} {
		t.Run(name, func(t *testing.T) {
			r, a := offscreen(t, 200, 200), system.NewAtlas()
			var two [2]scene.Scene
			var reported int
			r.OnFailure(func() { reported++ })
			r.fail(errors.New("the GPU failed"))
			if reported != 1 {
				t.Errorf("the failure was reported %d times", reported)
			}
			if err := draw(r, a, next(0, &two)); err == nil {
				t.Error("Draw hides the failure")
			}
			r.atlases = [scene.AtlasKinds]atlasTexture{} // what the failed frame uploaded is gone
			for i := 1; i < 4; i++ {
				if err := draw(r, a, next(i, &two)); err != nil {
					t.Errorf("frame %d: %v", i, err)
				}
				if n := covered(t, r); n != want {
					t.Errorf("frame %d covers %d pixels, want %d", i, n, want)
				}
			}
		})
	}
}
