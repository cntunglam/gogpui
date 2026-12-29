//go:build darwin

package darwin

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
)

// acceptFiles lets the user drag files over the window.
func (w *Window) acceptFiles() {
	types := objcrt.Class("NSArray").Send(objcrt.Sel("arrayWithObject:"), objcrt.Constant("NSPasteboardTypeFileURL"))
	w.view.Send(objcrt.Sel("registerForDraggedTypes:"), types)
}

// draggedFiles returns the paths on a drag's pasteboard.
func draggedFiles(pasteboard objc.ID) []string {
	classes := objcrt.Class("NSArray").Send(objcrt.Sel("arrayWithObject:"), objcrt.Class("NSURL"))
	onlyFiles := objcrt.Class("NSDictionary").Send(objcrt.Sel("dictionaryWithObject:forKey:"),
		objcrt.Class("NSNumber").Send(objcrt.Sel("numberWithBool:"), true), objcrt.Constant("NSPasteboardURLReadingFileURLsOnlyKey"))
	urls := pasteboard.Send(objcrt.Sel("readObjectsForClasses:options:"), classes, onlyFiles)
	return filePaths(urls)
}

// dragMethods implements NSDraggingDestination for the drawing view.
func dragMethods() []objc.MethodDef {
	send := func(view, info objc.ID, kind platform.FileDropKind) (welcome bool) {
		w := windows[view]
		if w == nil || w.closed {
			return false
		}
		objcrt.Pool(func() {
			e := platform.FileDropEvent{Kind: kind}
			if info != 0 {
				e.Position = w.position(info, "draggingLocation")
			}
			if kind == platform.FileEnter {
				if e.Paths = draggedFiles(info.Send(objcrt.Sel("draggingPasteboard"))); len(e.Paths) == 0 {
					return
				}
			}
			welcome = w.handler.HandleEvent(e)
		})
		return welcome
	}
	operation := func(kind platform.FileDropKind) func(objc.ID, objc.SEL, objc.ID) uint {
		return func(self objc.ID, _ objc.SEL, info objc.ID) uint {
			const none, copies = 0, 1
			if send(self, info, kind) {
				return copies
			}
			return none
		}
	}
	return []objc.MethodDef{
		{Cmd: objcrt.Sel("draggingEntered:"), Fn: operation(platform.FileEnter)},
		{Cmd: objcrt.Sel("draggingUpdated:"), Fn: operation(platform.FileMove)},
		{Cmd: objcrt.Sel("draggingExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) { send(self, 0, platform.FileExit) }},
		{Cmd: objcrt.Sel("performDragOperation:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) bool {
			return send(self, info, platform.FileDrop)
		}},
	}
}
