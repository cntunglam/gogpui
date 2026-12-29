//go:build darwin

package darwin

import (
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestDisplayOptionsChange(t *testing.T) {
	for _, c := range []struct {
		name   string
		center func() objc.ID
	}{
		{"NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification", workspaceCenter},
		{"NSSystemColorsDidChangeNotification", colorCenter},
		{"NSPreferredScrollerStyleDidChangeNotification", colorCenter},
	} {
		h := &handler{}
		hidden(t, h, func(w *Window, _ *fakeRenderer) {
			post := func() {
				c.center().Send(objcrt.Sel("postNotificationName:object:"), objcrt.Constant(c.name), c.center())
			}
			h.events = nil
			post()
			if len(h.events) == 0 { // AppKit can answer one change with the other
				t.Errorf("%s: events %+v", c.name, h.events)
				return
			}
			if _, ok := h.events[0].(platform.AppearanceChanged); !ok {
				t.Errorf("%s: event %+v", c.name, h.events[0])
			}
			w.Close()
			h.events = nil
			if post(); len(h.events) != 0 {
				t.Errorf("%s: a closed window received %+v", c.name, h.events)
			}
		})
	}
}
