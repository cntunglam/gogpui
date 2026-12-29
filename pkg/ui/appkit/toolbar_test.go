//go:build darwin

package appkit

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// runToolbar gives f a window of AppKit that is never shown.
func runToolbar(t *testing.T, f func(x *gpuitest.Test[page], window objc.ID)) {
	t.Helper()
	run(t, func(x *gpuitest.Test[page]) {
		const titled, closable, resizable, fullSize, buffered = 1, 2, 8, 1 << 15, 2
		window := alloc("NSWindow").Send(objcrt.Sel("initWithContentRect:styleMask:backing:defer:"),
			objcrt.CGRect{W: 700, H: 400}, uint(titled|closable|resizable|fullSize), uint(buffered), true)
		window.Send(objcrt.Sel("setReleasedWhenClosed:"), false)
		real := nativeWindow
		nativeWindow = func(*gpui.Window) objc.ID { return window }
		defer func() {
			nativeWindow = real
			window.Send(objcrt.Sel("release"))
		}()
		f(x, window)
	})
}

// shown returns the identifiers of the items in a window's toolbar.
func shown(window objc.ID) (names []string) {
	items := window.Send(objcrt.Sel("toolbar")).Send(objcrt.Sel("items"))
	for i := range objc.Send[uint](items, objcrt.Sel("count")) {
		name := objcrt.GoString(items.Send(objcrt.Sel("objectAtIndex:"), i).Send(objcrt.Sel("itemIdentifier")))
		names = append(names, strings.TrimSuffix(strings.TrimPrefix(name, "gogpui.item."), "ItemIdentifier"))
	}
	return names
}

func TestToolbar(t *testing.T) {
	runToolbar(t, func(x *gpuitest.Test[page], window objc.ID) {
		var got log
		button := ToolbarButton("New", "square.and.pencil", func(w *gpui.Window, _ *gpui.App) { got.add("new %v", w == x.Window()) }).Disabled(true)
		search := ToolbarSearch("Find", func(s string, _ *gpui.Window, _ *gpui.App) { got.add("find %s", s) },
			func(s string, _ *gpui.Window, _ *gpui.App) { got.add("go %s", s) }).SetText("a")
		parts := ToolbarSegments([]Segment{{Label: "A"}, {Label: "B"}, {Label: "C"}}, func(i int, _ *gpui.Window, _ *gpui.App) { got.add("part %d", i) }).Select(2)
		toggle := SidebarToggle(func(*gpui.Window, *gpui.App) { got.add("sidebar") })
		bar := NewToolbar([]*ToolbarItem{toggle, SidebarSeparator(), button, FlexibleSpace(), parts, search, search}, x.Window(), x.App())
		b := bar.Read(x.App())
		got.expect(t, "values set before")

		if s := strings.Join(shown(window), " "); s != "0 1 2 NSToolbarFlexibleSpaceItem 4 5" {
			t.Errorf("the toolbar shows %s", s)
		}
		if objc.Send[bool](button.view, objcrt.Sel("isEnabled")) || search.string("stringValue") != "a" || parts.number("selectedSegment") != 2 {
			t.Error("values set before the items were in a toolbar are lost")
		}
		if h := b.Height(); h < 40 || h > 80 {
			t.Errorf("the titlebar is %v high", h)
		}

		send := func(i *ToolbarItem) { target().Send(objcrt.Sel("gogpuiAct:"), i.view) }
		send(toggle)
		send(button.Disabled(false))
		parts.view.Send(objcrt.Sel("setSelectedSegment:"), 1)
		send(parts)
		search.view.Send(objcrt.Sel("setStringValue:"), objcrt.NSString("tìm"))
		send(search)
		send(search)
		target().Send(objcrt.Sel("control:textView:doCommandBySelector:"), search.view, objc.ID(0), objcrt.Sel("insertNewline:"))
		got.expect(t, "the user", "sidebar", "new true", "part 1", "find tìm", "go tìm")
		search.SetText("b")
		parts.Select(0).Select(7)
		if send(search); parts.number("selectedSegment") != 0 {
			t.Error("a part that does not exist is chosen")
		}
		got.expect(t, "values from Go")

		first := func() float64 {
			panes := b.split.Send(objcrt.Sel("arrangedSubviews"))
			return objc.Send[objcrt.CGRect](panes.Send(objcrt.Sel("objectAtIndex:"), uint(0)), objcrt.Sel("frame")).W
		}
		for _, w := range []float32{240, 180} {
			if b.SidebarWidth(w); first() != float64(w) {
				t.Errorf("the separator is at %v, want %v", first(), w)
			}
		}

		b.Close()
		b.Close()
		b.SidebarWidth(9)
		button.Disabled(true)
		if window.Send(objcrt.Sel("toolbar")) != 0 || len(toolbars) != 0 || b.Height() != 0 {
			t.Error("the toolbar is still there")
		}
	})
}

func TestToolbarClosedByItsButton(t *testing.T) {
	runToolbar(t, func(x *gpuitest.Test[page], window objc.ID) {
		var bar gpui.Entity[Toolbar]
		button := ToolbarButton("Close", "", func(_ *gpui.Window, cx *gpui.App) { bar.Read(cx).Close() })
		bar = NewToolbar([]*ToolbarItem{button}, x.Window(), x.App())
		target().Send(objcrt.Sel("gogpuiAct:"), button.view)
		if window.Send(objcrt.Sel("toolbar")) != 0 {
			t.Error("the toolbar is still there")
		}
	})
}

func TestToolbarReplaced(t *testing.T) {
	runToolbar(t, func(x *gpuitest.Test[page], window objc.ID) {
		first := NewToolbar([]*ToolbarItem{FlexibleSpace()}, x.Window(), x.App()).Read(x.App())
		second := NewToolbar([]*ToolbarItem{FlexibleSpace()}, x.Window(), x.App()).Read(x.App())
		if first.Close(); window.Send(objcrt.Sel("toolbar")) != second.native {
			t.Error("the end of the first toolbar removes the second one")
		}
		second.Close()
	})
}

func TestDroppedToolbar(t *testing.T) {
	runToolbar(t, func(x *gpuitest.Test[page], window objc.ID) {
		entries := len(controls)
		var slots []weakRef
		objcrt.Pool(func() {
			for range 3 { // each replaces the one before
				button := ToolbarButton("A", "star", func(*gpui.Window, *gpui.App) {})
				bar := NewToolbar([]*ToolbarItem{button, SidebarSeparator(), ToolbarSearch("", nil, nil)}, x.Window(), x.App()).Read(x.App())
				slots = append(slots, newWeakRef(bar.native), newWeakRef(button.view), newWeakRef(bar.split))
			}
		})
		for range 50 {
			runtime.GC()
			time.Sleep(2 * time.Millisecond)
			x.Step()
			turnRunLoop()
			if alive(slots) == 0 {
				break
			}
		}
		if n := alive(slots); n != 0 || len(controls) != entries || len(toolbars) != 0 || window.Send(objcrt.Sel("toolbar")) != 0 {
			t.Errorf("%d objects, %d entries, and %d toolbars remain", n, len(controls)-entries, len(toolbars))
		}
	})
}
