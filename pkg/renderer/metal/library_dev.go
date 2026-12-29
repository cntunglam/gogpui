//go:build darwin && gogpui_devshaders

package metal

import (
	"fmt"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/renderer/metal/shaders"
)

func shaderLibrary(device objc.ID) (objc.ID, error) { return compile(device, shaders.Source) }

func compile(device objc.ID, source string) (objc.ID, error) {
	var failure objc.ID
	lib := device.Send(objcrt.Sel("newLibraryWithSource:options:error:"), objcrt.NSString(source), objc.ID(0), &failure)
	if lib == 0 {
		return 0, fmt.Errorf("metal: cannot compile shaders: %s", description(failure))
	}
	return lib, nil
}
