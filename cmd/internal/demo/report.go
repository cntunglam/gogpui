package demo

import (
	"fmt"
	"slices"
	"time"

	"github.com/cntunglam/gogpui/pkg/platform"
)

// Report prints a window's frame count and GPU time once per second.
type Report struct {
	start  time.Time
	frames int
	gpu    []float64
}

// Frame counts one drawn frame.
func (r *Report) Frame(w platform.PlatformWindow) {
	now := time.Now()
	if r.start.IsZero() {
		r.start = now
	}
	r.frames++
	if now.Sub(r.start) < time.Second {
		return
	}
	if t, ok := w.(platform.FrameTimer); ok {
		r.gpu = t.GPUTimes(r.gpu[:0])
	}
	fmt.Printf("t=%.3f frames=%d gpu_p95_ms=%.2f\n", float64(now.UnixMilli())/1000, r.frames, percentile95(r.gpu))
	r.start, r.frames = now, 0
}

func percentile95(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[min(len(v)*95/100, len(v)-1)]
}
