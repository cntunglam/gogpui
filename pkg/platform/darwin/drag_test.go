//go:build darwin

package darwin

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// dragInfo stands in for the NSDraggingInfo of the system.
var dragInfo struct {
	class      objc.Class
	pasteboard objc.ID
	location   objcrt.CGPoint
}

func newDragInfo(t *testing.T) objc.ID {
	if dragInfo.class == 0 {
		c, err := objc.RegisterClass("GoGPUITestDrag", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: objcrt.Sel("draggingPasteboard"), Fn: func(objc.ID, objc.SEL) objc.ID { return dragInfo.pasteboard }},
			{Cmd: objcrt.Sel("draggingLocation"), Fn: func(objc.ID, objc.SEL) objcrt.CGPoint { return dragInfo.location }},
		})
		if err != nil {
			t.Fatal(err)
		}
		dragInfo.class = c
	}
	return objc.ID(dragInfo.class).Send(objcrt.Sel("new")).Send(objcrt.Sel("autorelease"))
}

func TestFileDrop(t *testing.T) {
	composed, decomposed := "Ti\u1ebfng Vi\u1ec7t.txt", "Tie\u0302\u0301ng Vie\u0323\u0302t.txt"
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i, name := range []string{composed, decomposed, "100% #1?.txt"} {
		path := filepath.Join(folder, string(rune('a'+i)), name)
		if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	link := filepath.Join(folder, "link")
	if err := os.Symlink(paths[0], link); err != nil {
		t.Fatal(err)
	}
	paths = append(paths, link, folder, filepath.Join(folder, "gone.txt"))
	h := &handler{handled: true}
	hidden(t, h, func(w *Window, _ *fakeRenderer) {
		info := newDragInfo(t)
		board := objcrt.Class("NSPasteboard").Send(objcrt.Sel("pasteboardWithUniqueName"))
		defer board.Send(objcrt.Sel("releaseGlobally"))
		write := func(paths ...string) {
			urls := objcrt.Class("NSMutableArray").Send(objcrt.Sel("array"))
			for _, p := range paths {
				urls.Send(objcrt.Sel("addObject:"), objcrt.Class("NSURL").Send(objcrt.Sel("fileURLWithPath:"), objcrt.NSString(p)))
			}
			board.Send(objcrt.Sel("clearContents"))
			board.Send(objcrt.Sel("writeObjects:"), urls)
		}
		write(paths...)
		dragInfo.pasteboard, dragInfo.location = board, objcrt.CGPoint{X: 30, Y: 180}
		h.events = nil
		send := func(method string) uint { return objc.Send[uint](w.view, objcrt.Sel(method), info) }
		at := scene.Point{X: 30, Y: 20}
		if got := send("draggingEntered:"); got != 1 {
			t.Errorf("entering answers %d", got)
		}
		h.handled = false
		if got := send("draggingUpdated:"); got != 0 {
			t.Errorf("moving over a place that takes no files answers %d", got)
		}
		h.handled = true
		if !objc.Send[bool](w.view, objcrt.Sel("performDragOperation:"), info) {
			t.Error("the drop was refused")
		}
		w.view.Send(objcrt.Sel("draggingExited:"), objc.ID(0))
		want := []platform.FileDropEvent{{Kind: platform.FileEnter, Position: at, Paths: paths}, {Kind: platform.FileMove, Position: at}, {Kind: platform.FileDrop, Position: at}, {Kind: platform.FileExit}}
		if len(h.events) != len(want) {
			t.Fatalf("events %+v", h.events)
		}
		for i, e := range h.events {
			got, _ := e.(platform.FileDropEvent)
			if got.Kind != want[i].Kind || got.Position != want[i].Position || !slices.Equal(got.Paths, want[i].Paths) {
				t.Errorf("event %d: %+v, want %+v", i, got, want[i])
			}
		}

		h.events = nil
		board.Send(objcrt.Sel("clearContents"))
		if got := send("draggingEntered:"); got != 0 || len(h.events) != 0 {
			t.Errorf("a drag without files answers %d with %+v", got, h.events)
		}
	})
}
