// Command cards redraws 600 changing cards on every frame.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func main() {
	demo.Run("GoGPUI cards", scene.Size{W: 1280, H: 800}, func(*gpui.Window, *gpui.Context[cards]) cards {
		return cards{clicked: -1}
	})
}
