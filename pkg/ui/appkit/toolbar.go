//go:build darwin

package appkit

import (
	"slices"
	"strconv"
	"weak"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/ui"
)

// Toolbar is the row of controls at the top of a window, beside its title. Keep it in
// the state of a view: a toolbar that nothing refers to is removed.
//
// In a window with a transparent titlebar the toolbar lies over the content, which
// begins at the top edge; Height tells how much it covers. Its empty parts belong to
// the content: an element with WindowDrag there lets the user move the window.
type Toolbar struct {
	native, window objc.ID        // 0 once it is closed
	split          objc.ID        // an invisible view whose divider the separator follows
	items          []*ToolbarItem // those that are its own
}

// ToolbarItem is a control in a Toolbar.
type ToolbarItem struct {
	part
	begin func() // puts the keyboard into a search field
	kind  string // of an item that AppKit provides
	make  func(id objc.ID) (item, view objc.ID)
	text  *string // of a search field
	state func(*ToolbarItem)
}

// ToolbarButton returns a button with a picture from Apple's SF Symbols. The label
// is shown when the pointer rests on it.
func ToolbarButton(label, symbol string, click func(w *gpui.Window, cx *gpui.App)) *ToolbarItem {
	i := &ToolbarItem{}
	if click != nil {
		i.act = func() { click(i.window, i.cx) }
	}
	i.make = func(id objc.ID) (objc.ID, objc.ID) {
		item := newItem("NSToolbarItem", id, label)
		if picture := image(symbol); picture != 0 {
			item.Send(objcrt.Sel("setImage:"), picture)
		} else {
			item.Send(objcrt.Sel("setTitle:"), objcrt.NSString(label))
		}
		item.Send(objcrt.Sel("setBordered:"), true)
		return item, item
	}
	return i
}

// SidebarToggle returns the usual button for showing and hiding a sidebar, which
// click has to do.
func SidebarToggle(click func(w *gpui.Window, cx *gpui.App)) *ToolbarItem {
	i := ToolbarButton("Sidebar", "sidebar.leading", click)
	button := i.make
	i.make = func(id objc.ID) (objc.ID, objc.ID) {
		item, view := button(id)
		item.Send(objcrt.Sel("setNavigational:"), true)
		return item, view
	}
	return i
}

// ToolbarSearch returns a search field. change is called with the text after the user
// changed it, and submit when the user presses Enter; both can be nil.
func ToolbarSearch(placeholder string, change, submit func(text string, w *gpui.Window, cx *gpui.App)) *ToolbarItem {
	i := &ToolbarItem{text: new(string)}
	i.act = i.part.changes(i.text, change)
	if submit != nil {
		i.submit = func() { submit(i.string("stringValue"), i.window, i.cx) }
	}
	i.make = func(id objc.ID) (objc.ID, objc.ID) {
		item := newItem("NSSearchToolbarItem", id, "Search")
		field := searchField(objc.ID(toolbarSearchClass()).Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithFrame:"), objcrt.CGRect{W: 100, H: 24}))
		item.Send(objcrt.Sel("setSearchField:"), field)
		field.Send(objcrt.Sel("autorelease"))
		field.Send(objcrt.Sel("setPlaceholderString:"), objcrt.NSString(placeholder))
		i.begin = func() {
			item.Send(objcrt.Sel("beginSearchInteraction"))
			if objc.Send[objc.ID](field, objcrt.Sel("currentEditor")) == 0 { // it does nothing in some windows
				field.Send(objcrt.Sel("window")).Send(objcrt.Sel("makeFirstResponder:"), field)
			}
		}
		return item, field
	}
	return i
}

var searchClass objc.Class

func toolbarSearchClass() objc.Class {
	if searchClass == 0 {
		parent := objc.GetClass("NSSearchField")
		c, err := objc.RegisterClass("GoGPUIToolbarSearchField", parent, nil, nil, keepPresses(parent))
		if err != nil {
			panic(err)
		}
		searchClass = c
	}
	return searchClass
}

// keepPresses are methods of a control that does not pass a press on while it is
// disabled in a toolbar, where the titlebar would move or zoom the window.
func keepPresses(parent objc.Class) (methods []objc.MethodDef) {
	for _, name := range []string{"mouseDown:", "mouseDragged:", "mouseUp:"} {
		methods = append(methods, objc.MethodDef{Cmd: objcrt.Sel(name), Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
			content := self.Send(objcrt.Sel("window")).Send(objcrt.Sel("contentView"))
			if objc.Send[bool](self, objcrt.Sel("isEnabled")) || objc.Send[bool](self, objcrt.Sel("isDescendantOf:"), content) {
				objcrt.SendSuper[objc.ID](self, parent, cmd, event)
			}
		}})
	}
	return methods
}

// ToolbarSegments returns a control in which one part is chosen, at first the first
// one. change is called with the index of the part that the user chose.
func ToolbarSegments(parts []Segment, change func(i int, w *gpui.Window, cx *gpui.App)) *ToolbarItem {
	i, parts := &ToolbarItem{}, slices.Clone(parts)
	if change != nil {
		i.act = func() { change(i.number("selectedSegment"), i.window, i.cx) }
	}
	i.make = func(id objc.ID) (objc.ID, objc.ID) {
		item, view := newItem("NSToolbarItem", id, ""), newSegments(parts)
		item.Send(objcrt.Sel("setView:"), view)
		view.Send(objcrt.Sel("autorelease"))
		return item, view
	}
	return i
}

// FlexibleSpace returns a space that takes what the other items leave.
func FlexibleSpace() *ToolbarItem {
	return &ToolbarItem{kind: "NSToolbarFlexibleSpaceItemIdentifier"}
}

// SidebarSeparator returns a line at the edge of the sidebar, which divides the
// toolbar in two. Toolbar.SidebarWidth moves it.
func SidebarSeparator() *ToolbarItem { return &ToolbarItem{kind: separator} }

const separator = "separator"

// Disabled makes the item gray and ignores the user.
func (i *ToolbarItem) Disabled(on bool) *ToolbarItem {
	if i.live() {
		i.view.Send(objcrt.Sel("setEnabled:"), !on)
	}
	return i.later(func(i *ToolbarItem) { i.Disabled(on) })
}

// Focus gives the keyboard to a search field, and shows the whole field if the toolbar
// had room only for its picture.
func (i *ToolbarItem) Focus() {
	if i.live() && i.begin != nil && i.enabled() {
		objcrt.Pool(i.begin)
	}
}

// SetText changes the text of a search field. It does not call the change handler.
func (i *ToolbarItem) SetText(s string) *ToolbarItem {
	if i.live() && i.text != nil {
		*i.text = s
		objcrt.Pool(func() { i.view.Send(objcrt.Sel("setStringValue:"), objcrt.NSString(s)) })
	}
	return i.later(func(i *ToolbarItem) { i.SetText(s) })
}

// Select chooses a part of ToolbarSegments. It does not call the change handler.
func (i *ToolbarItem) Select(part int) *ToolbarItem {
	if i.live() && objc.Send[bool](i.view, objcrt.Sel("respondsToSelector:"), objcrt.Sel("setSelectedSegment:")) &&
		part >= -1 && part < i.number("segmentCount") {
		i.view.Send(objcrt.Sel("setSelectedSegment:"), part)
	}
	return i.later(func(i *ToolbarItem) { i.Select(part) })
}

// live reports whether the item is in a toolbar. A toolbar that nothing refers to
// releases the views of its items.
func (i *ToolbarItem) live() bool {
	if i.view != 0 && controls[i.view].Value() != &i.part {
		i.view = 0
	}
	return i.view != 0
}

// later repeats a change once the item is in a toolbar.
func (i *ToolbarItem) later(f func(*ToolbarItem)) *ToolbarItem {
	if i.view == 0 {
		before := i.state
		i.state = func(i *ToolbarItem) {
			if before != nil {
				before(i)
			}
			f(i)
		}
	}
	return i
}

func newItem(class string, id objc.ID, label string) objc.ID {
	item := alloc(class).Send(objcrt.Sel("initWithItemIdentifier:"), id).Send(objcrt.Sel("autorelease"))
	item.Send(objcrt.Sel("setLabel:"), objcrt.NSString(label))
	item.Send(objcrt.Sel("setToolTip:"), objcrt.NSString(label))
	item.Send(objcrt.Sel("setAutovalidates:"), false)
	return item
}

// toolbarParts are the items of a toolbar in their order.
type toolbarParts struct{ names, items objc.ID }

var (
	toolbars     = map[objc.ID]toolbarParts{}
	lastToolbar  int
	nativeWindow = func(w *gpui.Window) objc.ID { return objc.ID(w.NativeHandle()).Send(objcrt.Sel("window")) }
)

// NewToolbar puts a toolbar into a window. Each item belongs to one toolbar.
func NewToolbar(items []*ToolbarItem, w *gpui.Window, cx *gpui.App) gpui.Entity[Toolbar] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[Toolbar]) Toolbar {
		var t Toolbar
		objcrt.Pool(func() { t.build(items, w, cx.App) })
		native, window, split, views := t.native, t.window, t.split, t.views()
		gpui.OnRelease(cx, func(*gpui.App) { freeToolbar(native, window, split, views) })
		return t
	})
}

func (t *Toolbar) views() (views []objc.ID) {
	for _, i := range t.items {
		views = append(views, i.view)
	}
	return views
}

func (t *Toolbar) build(items []*ToolbarItem, w *gpui.Window, cx *gpui.App) {
	lastToolbar++
	t.window = nativeWindow(w).Send(objcrt.Sel("retain"))
	t.native = alloc("NSToolbar").Send(objcrt.Sel("initWithIdentifier:"), objcrt.NSString("gogpui."+strconv.Itoa(lastToolbar)))
	parts := toolbarParts{objcrt.Class("NSMutableArray").Send(objcrt.Sel("new")), objcrt.Class("NSMutableDictionary").Send(objcrt.Sel("new"))}
	for n, i := range items {
		name := objcrt.NSString("gogpui.item." + strconv.Itoa(n))
		var item objc.ID
		switch {
		case i.kind == separator:
			item = t.separator(name)
		case i.kind != "":
			name = objcrt.Constant(i.kind)
		case !i.live():
			t.items = append(t.items, i)
			i.window, i.cx = w, cx
			act := i.act
			i.act = func() {
				ui.DismissPopovers(w, cx)
				if act != nil {
					act()
				}
			}
			item, i.view = i.make(name)
			i.view.Send(objcrt.Sel("retain"))
			i.view.Send(objcrt.Sel("setTarget:"), target())
			i.view.Send(objcrt.Sel("setAction:"), objcrt.Sel("gogpuiAct:"))
			controls[i.view] = weak.Make(&i.part)
			if i.state != nil {
				i.state(i)
				i.state = nil
			}
		}
		if item != 0 {
			parts.items.Send(objcrt.Sel("setObject:forKey:"), item, name)
		}
		if item != 0 || i.kind != "" && i.kind != separator {
			parts.names.Send(objcrt.Sel("addObject:"), name)
		}
	}
	toolbars[t.native] = parts
	const iconOnly, unified = 2, 3
	t.native.Send(objcrt.Sel("setDisplayMode:"), uint(iconOnly))
	t.native.Send(objcrt.Sel("setAllowsUserCustomization:"), false)
	t.native.Send(objcrt.Sel("setDelegate:"), target())
	t.window.Send(objcrt.Sel("setToolbarStyle:"), unified)
	t.window.Send(objcrt.Sel("setToolbar:"), t.native)
}

// separator returns an item that follows the divider of an invisible split view.
func (t *Toolbar) separator(name objc.ID) objc.ID {
	content := t.window.Send(objcrt.Sel("contentView"))
	if t.split != 0 || content == 0 {
		return 0
	}
	frame := objc.Send[objcrt.CGRect](content, objcrt.Sel("bounds"))
	t.split = objc.ID(splitClass()).Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithFrame:"), frame)
	t.split.Send(objcrt.Sel("setVertical:"), true)
	t.split.Send(objcrt.Sel("setAlphaValue:"), float64(0))
	t.split.Send(objcrt.Sel("setAutoresizingMask:"), uint(2|16)) // width and height
	for range 2 {
		part := initFrame("NSView")
		t.split.Send(objcrt.Sel("addSubview:"), part)
		part.Send(objcrt.Sel("release"))
	}
	t.split.Send(objcrt.Sel("adjustSubviews")) // before macOS 27, the divider moves only within the parts
	const below = -1
	content.Send(objcrt.Sel("addSubview:positioned:relativeTo:"), t.split, below, objc.ID(0))
	t.SidebarWidth(200)
	return objcrt.Class("NSTrackingSeparatorToolbarItem").Send(objcrt.Sel("trackingSeparatorToolbarItemWithIdentifier:splitView:dividerIndex:"), name, t.split, 0)
}

// SidebarWidth moves the SidebarSeparator to the edge of a sidebar with a width in
// points.
func (t *Toolbar) SidebarWidth(points float32) {
	if t.split != 0 && points-points == 0 {
		sidebars[t.split] = float64(points)
		placeDivider(t.split)
	}
}

// sidebars has the widths that the invisible split views keep.
var sidebars = map[objc.ID]float64{}

func placeDivider(split objc.ID) {
	if width, ok := sidebars[split]; ok {
		split.Send(objcrt.Sel("setPosition:ofDividerAtIndex:"), width, 0)
	}
}

var splitViewClass objc.Class

// splitClass is a split view whose first part keeps its width.
func splitClass() objc.Class {
	if splitViewClass != 0 {
		return splitViewClass
	}
	nsSplitView := objc.GetClass("NSSplitView")
	c, err := objc.RegisterClass("GoGPUISplitView", nsSplitView, nil, nil, []objc.MethodDef{
		{Cmd: objcrt.Sel("setFrameSize:"), Fn: func(self objc.ID, cmd objc.SEL, size objcrt.CGSize) {
			objcrt.SendSuper[objc.ID](self, nsSplitView, cmd, size)
			placeDivider(self)
		}},
	})
	if err != nil {
		panic(err)
	}
	splitViewClass = c
	return c
}

// Height returns how much of the window the titlebar covers together with the
// toolbar, in points.
func (t *Toolbar) Height() float32 {
	if t.window == 0 {
		return 0
	}
	frame := objc.Send[objcrt.CGRect](t.window, objcrt.Sel("frame"))
	free := objc.Send[objcrt.CGRect](t.window, objcrt.Sel("contentLayoutRect"))
	return float32(frame.H - free.H)
}

// Close removes the toolbar from its window.
func (t *Toolbar) Close() {
	if t.native != 0 {
		freeToolbar(t.native, t.window, t.split, t.views())
		for _, i := range t.items {
			i.view = 0
		}
		t.native, t.window, t.split, t.items = 0, 0, 0, nil
	}
}

func freeToolbar(native, window, split objc.ID, views []objc.ID) {
	parts, ok := toolbars[native]
	if !ok {
		return
	}
	delete(toolbars, native)
	delete(sidebars, split)
	objcrt.Pool(func() {
		if window.Send(objcrt.Sel("toolbar")) == native {
			window.Send(objcrt.Sel("setToolbar:"), objc.ID(0))
		}
		native.Send(objcrt.Sel("setDelegate:"), objc.ID(0))
		split.Send(objcrt.Sel("removeFromSuperview"))
	})
	for _, v := range views {
		delete(controls, v)
	}
	releaseLater(append(views, native, split, parts.names, parts.items, window)...)
}

// toolbarMethods answer for the toolbars, as their delegate.
func toolbarMethods() []objc.MethodDef {
	names := func(_ objc.ID, _ objc.SEL, toolbar objc.ID) objc.ID { return toolbars[toolbar].names }
	return []objc.MethodDef{
		{Cmd: objcrt.Sel("toolbarAllowedItemIdentifiers:"), Fn: names},
		{Cmd: objcrt.Sel("toolbarDefaultItemIdentifiers:"), Fn: names},
		{Cmd: objcrt.Sel("toolbar:itemForItemIdentifier:willBeInsertedIntoToolbar:"), Fn: func(_ objc.ID, _ objc.SEL, toolbar, name objc.ID, _ bool) objc.ID {
			return toolbars[toolbar].items.Send(objcrt.Sel("objectForKey:"), name)
		}},
	}
}
