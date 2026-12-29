//go:build darwin && !gogpui_devshaders

package metal

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/renderer/metal/shaders"
)

func shaderLibrary(device objc.ID) (objc.ID, error) { return load(device, shaders.Library) }
