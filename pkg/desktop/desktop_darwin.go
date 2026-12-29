// Package desktop provides the platform for the computer the program runs on.
package desktop

import (
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/platform/darwin"
	"github.com/cntunglam/gogpui/pkg/renderer/metal"
)

// NewPlatform returns the native platform. Call it from the main goroutine.
func NewPlatform() platform.Platform { return darwin.New(metal.New) }
