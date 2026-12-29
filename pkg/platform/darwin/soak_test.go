//go:build darwin

package darwin

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/renderer/metal"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const soakRows = 100_000

// soakPage scrolls a list of equal rows and a list of wrapped texts.
type soakPage struct {
	frames int
	files  gpui.UniformListHandle
	chat   gpui.ListState
}

func (p *soakPage) Render(*gpui.Window, *gpui.Context[soakPage]) gpui.Element {
	p.frames++
	p.files.SetOffset(float64(p.frames) * 41)
	p.chat.ScrollBy(97)
	return gpui.Div().SizeFull().Flex().Bg(gpui.White).
		Child(gpui.UniformList("files", soakRows, func(from, to int, _ *gpui.Window, _ *gpui.App) (rows []gpui.Element) {
			for i := from; i < to; i++ {
				rows = append(rows, gpui.Div().ID("file", i).H(gpui.Px(24)).Hover(func(s *gpui.StyleBuilder) { s.Bg(gpui.Red) }).Child(gpui.Text(fmt.Sprintf("tệp_%06d.go", i))))
			}
			return rows
		}).TrackScroll(p.files).W(gpui.Px(200)).HFull()).
		Child(gpui.List("chat", p.chat, func(i int, _ *gpui.Window, _ *gpui.App) gpui.Element {
			return gpui.Div().ID("message", i).P(gpui.Px(8)).Child(gpui.Text(fmt.Sprintf("%d: %s", i, strings.Repeat("Tiếng Việt có dấu 🎉 ", 1+i%17))))
		}).Flex1().HFull())
}

// fillDrawables makes the layer create every drawable that it may keep. It creates
// the last one when frames overlap, which can happen at any time.
func fillDrawables(t *testing.T, w *Window) {
	maintest.Run(t, func() {
		objcrt.Pool(func() {
			for range objc.Send[uint](w.layer, objcrt.Sel("maximumDrawableCount")) {
				if w.layer.Send(objcrt.Sel("nextDrawable")) == 0 {
					t.Error("the layer has no drawable")
				}
			}
		})
	})
}

// soakSize is small, because macOS decides when it uses another drawable, and each takes
// the memory of all pixels of the window.
var soakSize = scene.Size{W: 400, H: 300}

// TestSoak runs with "make soak": memory stays level while long lists scroll.
func TestSoak(t *testing.T) {
	if os.Getenv("GOGPUI_SOAK") == "" {
		t.Skip("takes long; run make soak")
	}
	const warmUp, count, limit = 3_000, 20_000, 8 << 20 // the caches of text are full after the warm-up
	var w *gpui.Window
	maintest.Run(t, func() {
		app := gpui.NewApp(newPlatform(metal.New))
		app.UseBundledFonts()
		var err error
		w, err = app.OpenWindow[soakPage](gpui.WindowOptions{Size: soakSize, Hidden: true}, func(*gpui.Window, *gpui.Context[soakPage]) soakPage {
			return soakPage{files: gpui.NewUniformListHandle(), chat: gpui.NewListState(soakRows, gpui.AlignTop, 200)}
		})
		if err != nil {
			t.Error(err)
		}
	})
	if t.Failed() {
		return
	}
	measure := func(frame int) uint64 {
		for range 3 {
			runtime.GC()
		}
		maintest.Run(t, turnRunLoop)
		use := footprint(t)
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		t.Logf("frame %5d: %6.1f MB, Go heap %5.1f MB, atlas %4.1f MB, %d allocations", frame, float64(use)/1e6, float64(m.HeapAlloc)/1e6, float64(w.TextSystem().AtlasBytes())/1e6, m.Mallocs)
		return use
	}
	// macOS drops pieces of graphics memory and brings them back, so the highest of several
	// measurements counts.
	const pause, times = 250, 5
	var before, after uint64
	for frame := 1; frame <= count; frame++ {
		maintest.Run(t, func() {
			objcrt.Pool(func() {
				w.Refresh()
				w.Platform().(*Window).handler.Frame()
			})
		})
		if frame == warmUp {
			fillDrawables(t, w.Platform().(*Window))
		}
		switch {
		case frame%pause != 0:
		case frame >= warmUp && frame < warmUp+times*pause:
			before = max(before, measure(frame))
		case frame > count-times*pause:
			after = max(after, measure(frame))
		}
	}
	if after > before+limit {
		t.Errorf("memory grew by %.1f MB", float64(after-before)/1e6)
	}
	maintest.Run(t, w.Close)
}
