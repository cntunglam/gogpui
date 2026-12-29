//go:build darwin

package darwin

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/cntunglam/gogpui/pkg/renderer/metal"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// footprint returns the memory that the system counts for this program.
func footprint(t *testing.T) uint64 {
	var usage func(pid, flavor int32, buffer unsafe.Pointer) int32
	purego.RegisterLibFunc(&usage, purego.RTLD_DEFAULT, "proc_pid_rusage")
	var info struct {
		_         [16]byte
		_         [7]uint64
		footprint uint64
		_         [2]uint64
	}
	if usage(int32(os.Getpid()), 0, unsafe.Pointer(&info)) != 0 {
		t.Error("cannot read the use of memory")
	}
	return info.footprint
}

// graphicsDevice returns the name of the GPU.
func graphicsDevice() (name string) {
	var device func() objc.ID
	purego.RegisterLibFunc(&device, purego.RTLD_DEFAULT, "MTLCreateSystemDefaultDevice")
	objcrt.Pool(func() {
		d := device()
		name = objcrt.GoString(d.Send(objcrt.Sel("name")))
		d.Send(objcrt.Sel("release"))
	})
	return name
}

type page struct{}

func (*page) Render(*gpui.Window, *gpui.Context[page]) gpui.Element {
	return gpui.Div().SizeFull().Bg(gpui.White).Child(gpui.Text("Tiếng Việt"))
}

func TestWindowsReleaseTheirMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("opens many windows")
	}
	const warmUp, count, most = 100, 100, 3 // AppKit keeps some of the first windows
	device, limit := graphicsDevice(), 5.0  // in MB
	if strings.Contains(device, "Paravirtual") {
		limit = 20 // the driver of virtual machines keeps memory for each pipeline
	}
	var app *gpui.App
	open := func(n int) {
		for range n {
			maintest.Run(t, func() {
				objcrt.Pool(func() {
					if app == nil {
						app = gpui.NewApp(newPlatform(metal.New))
						app.UseBundledFonts()
					}
					var system interface{ AtlasBytes() int }
					w, err := app.OpenWindow[page](gpui.WindowOptions{Size: scene.Size{W: 400, H: 300}, Hidden: true}, func(*gpui.Window, *gpui.Context[page]) page { return page{} })
					if err != nil {
						t.Error(err)
						return
					}
					system = w.TextSystem()
					w.Platform().(*Window).handler.Frame()
					if system.AtlasBytes() == 0 {
						t.Error("nothing was drawn")
					}
					if w.Close(); system.AtlasBytes() != 0 {
						t.Errorf("%d bytes of textures remain", system.AtlasBytes())
					}
				})
			})
		}
		maintest.Run(t, turnRunLoop)
		for range 3 {
			runtime.GC()
		}
	}
	// settled waits for buffers that Metal frees late.
	settled := func(enough uint64) (least uint64) {
		least = footprint(t)
		for try := 0; try < 20 && least > enough; try++ {
			maintest.Run(t, turnRunLoop)
			least = min(least, footprint(t))
		}
		return least
	}
	open(warmUp)
	before := settled(0)
	var growth []float64
	// Metal keeps or frees one large block at times, so most of the rounds decide.
	for within, above := 0, 0; within < most; {
		open(count)
		after := settled(before + uint64(limit*(1<<20)))
		growth = append(growth, (float64(after)-float64(before))/(1<<20))
		if before = after; growth[len(growth)-1] <= limit {
			within++
		} else if above++; above == most {
			t.Fatalf("each %d windows left %.1f MB on %s", count, growth, device)
		}
	}
	t.Logf("each %d windows left %.1f MB on %s", count, growth, device)
}
