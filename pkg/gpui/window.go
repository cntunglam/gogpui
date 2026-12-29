package gpui

import (
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"slices"
	"time"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// Window shows a root view.
type Window struct {
	app       *App
	window    platform.PlatformWindow
	root      func() Element
	size      scene.Size
	scale     float32
	closed    bool
	failing   bool // the last frame could not be drawn
	timers    map[*timer]struct{}
	stale     bool         // the next frame needs new elements
	idle      bool         // only animations out of view asked for the next frame
	idleFrame bool         // and for the one being drawn
	notified  uint64       // grows when something that the window shows calls Notify
	now       time.Time    // of the frame being drawn
	moving    []movingIcon // in the last scene

	scene    scene.Scene
	atlas    *text.Atlas
	tree     layout.Tree
	frames   [2]frame
	shown    *frame // the last complete frame, which receives events
	next     *frame // the frame being built, or the one before shown
	states   map[stateKey]*stateEntry
	pictures windowPictures

	active                   bool
	focus                    uint64     // the FocusHandle that has the focus, or 0
	watched                  focusWatch // was told that it has the focus
	focusMoves               uint64     // see FocusSerial
	restoring, focusRestored bool
	natives                  []*NativeView
	nativeFocus              uint64        // the native view that the platform gave the keyboard, or 0
	nativeAway               uint64        // the native view that has the focus, but is out of sight
	reservedRan              bool          // the key being handled has run its reserved actions
	pressedKey               string        // Enter or Space, held down on the focused element
	path                     []*DivElement // reused by focusPath

	mouse            scene.Point
	mouseInside      bool
	typing           bool // a key was pressed after the mouse moved
	buttonDown       bool
	defaultPrevented bool
	cursor           platform.Cursor
	pressed          []uint64 // elements under the last press of the left button
	released         []uint64 // the same, while its release is handled
	hovering         []uint64 // elements whose OnHover handler was told so
	scrolled         bool     // an element used the scrolling being handled
	claimed          bool     // an element uses the press being handled
	moves            bool     // that press moves the window
	tooltip          tooltip
	shouldClose      func(*Window, *App) bool

	// Set while a frame is built.
	scope     scope
	mask      scene.Bounds
	origin    scene.Point // added to layout positions
	opacity   float32
	text      textStyle
	deferring *DeferredElement // the one in Prepaint
	drag      *drag            // or nil
	press     press
	node      int32             // index in frame.nodes of the enclosing element, or -1
	tabGroups []int             // tab indexes of enclosing groups
	groups    []groupArea       // enclosing groups
	ids       []layout.LayoutID // stack of the children of elements being requested
}

// frame holds what belongs to one drawing of a window.
type frame struct {
	id       uint64
	arena    arena
	entities []EntityID
	named    []namedElement
	keys     map[uint64]bool // paths in use, for debug builds
	states   int             // the number of entries of Window.states in use
	subtrees map[Element]subtree

	nodes      []dispatchNode // the first is the outermost element
	tabs       []tabEntry
	tabPaths   []int
	tabsSorted bool
	inputs     []inputArea
	watches    []focusWatch

	hitboxes  []hitbox
	plain     int                // the number of hitboxes outside deferred elements
	deferred  []*DeferredElement // from the back to the front, once Prepaint is over
	inTooltip []*DeferredElement // the same for those inside the tooltip
	tooltips  []*DivElement      // have a tooltip
	cursors   []cursorArea
	natives   []nativeArea
	listeners []listener
	styled    []*DivElement // look different under the mouse
	hoverers  []*DivElement // have an OnHover handler
	sources   []*DivElement // have OnDrag
	targets   []*DivElement // react to a drag
}

// subtree is an element from LayoutSubtree. Its elements with IDs are
// frame.named[first:last].
type subtree struct {
	child
	first, last int
}

func (f *frame) reset() {
	f.arena.reset()
	clear(f.named)
	clear(f.subtrees)
	clear(f.keys)
	clear(f.listeners)
	clear(f.nodes)
	clear(f.inputs)
	clear(f.watches)
	clear(f.deferred)
	clear(f.inTooltip)
	clear(f.tooltips)
	clear(f.styled)
	clear(f.hoverers)
	clear(f.sources)
	clear(f.targets)
	clear(f.natives)
	f.natives = f.natives[:0]
	f.id, f.states = 0, 0
	f.entities, f.named = f.entities[:0], f.named[:0]
	f.hitboxes, f.cursors, f.listeners = f.hitboxes[:0], f.cursors[:0], f.listeners[:0]
	f.styled, f.hoverers = f.styled[:0], f.hoverers[:0]
	f.sources, f.targets = f.sources[:0], f.targets[:0]
	f.nodes, f.tabs, f.tabPaths, f.inputs = f.nodes[:0], f.tabs[:0], f.tabPaths[:0], f.inputs[:0]
	f.watches = f.watches[:0]
	f.deferred, f.inTooltip, f.tooltips, f.plain = f.deferred[:0], f.inTooltip[:0], f.tooltips[:0], 0
}

// OpenWindow opens a window whose content is the view that build returns.
func (a *App) OpenWindow[T any, V View[T]](o WindowOptions, build func(w *Window, cx *Context[T]) T) (*Window, error) {
	a.check()
	w := &Window{app: a, atlas: a.text.NewAtlas(), states: map[stateKey]*stateEntry{}}
	w.atlas.OnReset(w.Refresh)
	w.shown, w.next = &w.frames[0], &w.frames[1]
	pw, err := a.platform.OpenWindow(o, handler{w})
	if err != nil {
		w.atlas.Close()
		return nil, err
	}
	w.window, w.size, w.scale = pw, pw.Size(), pw.ScaleFactor()
	a.windows = append(a.windows, w)
	a.appearance.known = false // it can have changed while there was no window
	root := NewEntity(a, func(cx *Context[T]) T { return build(w, cx) })
	w.root = func() Element { return ViewOf[T, V](root) }
	w.Refresh()
	return w, nil
}

// handler receives platform calls for a window.
type handler struct{ w *Window }

func (h handler) Frame() {
	if h.w.canMove() {
		h.w.drawMoved()
	} else {
		h.w.draw()
	}
	h.w.app.flush()
}

func (h handler) Resized(size scene.Size, scale float32) {
	h.w.size, h.w.scale = size, scale
	h.w.Refresh()
}

func (h handler) CloseRequested() bool {
	w := h.w
	if f := w.shouldClose; f != nil && !w.closed && !f(w, w.app) {
		return false
	}
	w.Close()
	return true
}

// Size returns the size of the window's content in points.
func (w *Window) Size() scene.Size { w.app.check(); return w.size }

// ScaleFactor returns the number of physical pixels per point.
func (w *Window) ScaleFactor() float32 { w.app.check(); return w.scale }

// Platform returns the platform's window.
func (w *Window) Platform() platform.PlatformWindow { w.app.check(); return w.window }

// NativeHandle returns the content NSView on macOS, and 0 elsewhere.
func (w *Window) NativeHandle() uintptr { w.app.check(); return w.window.NativeHandle() }

// Refresh requests a frame. A view that calls it in Render is drawn
// continuously.
func (w *Window) Refresh() {
	w.app.check()
	if !w.closed && w.window != nil {
		w.stale, w.idle = true, false
		w.window.RequestFrame()
	}
}

// Close closes the window.
func (w *Window) Close() {
	w.app.check()
	if w.closed {
		return
	}
	w.closed = true
	if w.app.drawing != w {
		w.release()
	}
}

// release frees what a closed window holds, once no frame is being built.
func (w *Window) release() {
	w.hideTooltip()
	w.reportFocus()
	a := w.app
	a.windows = slices.DeleteFunc(a.windows, func(o *Window) bool { return o == w })
	if len(a.windows) == 0 {
		a.appearance.known = false // nothing reports a change now
	}
	w.window.Close()
	w.atlas.Close()
	w.dropPictures(true)
	a.placePictures()
	a.planPictures()
	w.root, w.states, w.moving, w.drag, w.shouldClose = nil, nil, nil, nil, nil
	w.frames = [2]frame{}
	for _, n := range w.natives {
		n.detach = nil // the platform releases the view with its window
	}
	w.natives = nil
	for t := range w.timers {
		w.cancel(t)
	}
	w.tree = layout.Tree{}
	for _, c := range slices.Clone(a.onWindowClosed) {
		if c.call != nil { // an earlier function can cancel it
			c.call(a)
		}
	}
}

// timer is a pending call of After.
type timer struct {
	f    func(w *Window, cx *App) // nil once it is over
	stop func()
}

func (w *Window) cancel(t *timer) {
	if t.f != nil {
		t.f = nil
		t.stop()
		delete(w.timers, t)
	}
}

// After calls f on the UI thread once d has passed, unless the window closes or
// cancel is called first.
func (w *Window) After(d time.Duration, f func(w *Window, cx *App)) (cancel func()) {
	w.app.check()
	if w.closed {
		return func() {}
	}
	t := &timer{f: f}
	t.stop = w.app.clock.AfterFunc(d, func() {
		w.app.Dispatch(func(cx *App) {
			if f := t.f; f != nil {
				w.cancel(t)
				f(w, cx)
			}
		})
	})
	if w.timers == nil {
		w.timers = map[*timer]struct{}{}
	}
	w.timers[t] = struct{}{}
	return func() { w.cancel(t) }
}

func (w *Window) mustDraw() {
	if w.app.drawing != w {
		panic("gpui: this can be called only while the window is drawn")
	}
}

// draw builds a frame and shows it.
func (w *Window) draw() {
	w.app.check()
	if w.closed || w.root == nil || !(w.size.W > 0 && w.size.H > 0) || w.app.drawing == w {
		return
	}
	if !w.build() {
		return
	}
	if w.closed { // by a view, while it was drawn
		w.release()
		return
	}
	field := w.InputHandler()
	w.shown, w.next = w.next, w.shown
	if field != nil && w.InputHandler() == nil {
		w.unmark(field)
		w.window.InvalidateCaret()
	}
	w.next.reset()
	w.dropStates()
	again := w.atlas.End()
	err := w.window.Draw(&w.scene)
	for i := range w.scene.ImageUploads {
		w.scene.ImageUploads[i].Pixels = nil // which can be large
	}
	if err != nil && !w.failing && !w.closed {
		slog.Error("gpui: cannot draw a window", "error", err)
	}
	w.failing = err != nil
	if again {
		w.Refresh()
	}
	if !w.closed {
		w.syncNativeFocus()
		w.reportFocus()
	}
	if !w.closed {
		w.frameShown()
	}
}

// build runs the three phases into w.next and w.scene.
func (w *Window) build() (ok bool) {
	if w.app.drawing == nil { // not inside of another window's frame
		if Debug && builder.Load() == w.app.goroutine {
			panic("gpui: an application cannot draw inside of another one's frame")
		}
		building.Lock()
		builder.Store(w.app.goroutine)
		defer func() {
			builder.Store(0)
			building.Unlock()
		}()
	}
	outerArena, outerWindow := current, w.app.drawing
	current, w.app.drawing = &w.next.arena, w
	defer func() {
		current, w.app.drawing = outerArena, outerWindow
		if !ok {
			w.next.reset()
		}
	}()
	w.app.lastFrame++
	w.now, w.stale = w.app.clock.Now(), false
	w.idleFrame, w.idle = w.idle, false
	clear(w.moving)
	w.moving = w.moving[:0]
	w.next.id = w.app.lastFrame
	w.scope = scope{named: rootHash, auto: rootHash, seal: rootHash, in: -1}
	w.mask, w.origin, w.opacity = scene.Bounds{W: w.size.W, H: w.size.H}, scene.Point{}, 1
	w.text, w.ids, w.groups = defaultTextStyle(), w.ids[:0], w.groups[:0]
	w.node, w.tabGroups, w.deferring = -1, w.tabGroups[:0], nil
	w.tree.Reset()
	w.scene.Clear()
	w.beginPictures()

	root := child{element: w.root()}
	page := layout.DefaultStyle()
	page.Size = [2]Length{Px(w.size.W), Px(w.size.H)}
	w.tree.Compute(w.tree.Node(&page, []layout.LayoutID{root.requestLayout(w, w.app)}), layout.Size(w.size))
	root.prepaint(w, w.app)
	w.prepaintDeferred()
	w.next.hitTest(w.mouse, w.mouseInside)
	w.prepaintTooltip()
	w.atlas.Begin(&w.scene, w.scale)
	root.paint(w, w.app)
	w.paintDeferred(w.next.deferred)
	w.paintTooltip()
	w.endPictures()
	return true
}

// Layout adds an element with children to the frame's layout.
func (w *Window) Layout(s *layout.Style, children []layout.LayoutID) layout.LayoutID {
	w.mustDraw()
	return w.tree.Node(s, children)
}

// LayoutLeaf adds an element whose size comes from m.
func (w *Window) LayoutLeaf(s *layout.Style, m layout.Measurer) layout.LayoutID {
	w.mustDraw()
	return w.tree.Leaf(s, m)
}

// LayoutBounds returns an element's place in the window, in points. Its edges lie
// on physical pixels. It is valid in Prepaint; an element keeps what it needs for
// Paint.
func (w *Window) LayoutBounds(id layout.LayoutID) scene.Bounds {
	w.mustDraw()
	r := w.tree.Bounds(id)
	x0, y0 := w.snap(r.X+w.origin.X), w.snap(r.Y+w.origin.Y)
	x1, y1 := w.snap(r.X+w.origin.X+r.W), w.snap(r.Y+w.origin.Y+r.H)
	return scene.Bounds{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// snap rounds a position to a physical pixel.
func (w *Window) snap(v float32) float32 {
	return float32(math.Floor(float64(v*w.scale)+0.5)) / w.scale
}

// LayoutSubtree lays out an element that is not part of the window's layout and
// returns its size. Call it in Prepaint, followed by PrepaintAt. The element must
// be a pointer. Its last layout counts.
func (w *Window) LayoutSubtree(e Element, available scene.Size) scene.Size {
	w.mustDraw()
	if t := reflect.TypeOf(e); t == nil || t.Kind() != reflect.Pointer {
		panic(fmt.Sprintf("gpui: the element of LayoutSubtree must be a pointer, not %v", t))
	}
	f := w.next
	if old, ok := f.subtrees[e]; ok {
		f.forget(old.first, old.last)
	}
	c, inner := subtree{child: child{element: e}, first: len(f.named)}, w.part()
	outer := w.scope
	w.scope = inner
	c.requestLayout(w, w.app)
	w.scope = outer
	c.last = len(f.named)
	w.tree.Compute(c.id, layout.Size(available))
	if f.subtrees == nil {
		f.subtrees = map[Element]subtree{}
	}
	f.subtrees[e] = c
	r := w.tree.Bounds(c.id)
	return scene.Size{W: r.W, H: r.H}
}

// forget drops the elements with IDs of a layout that is not drawn.
func (f *frame) forget(first, last int) {
	for i := first; i < last; i++ {
		f.named[i].gone = true
		delete(f.keys, f.named[i].key)
	}
}

// PrepaintAt runs Prepaint on an element from LayoutSubtree, with its top left
// corner at origin. It returns the bounds to pass to the element's Paint.
func (w *Window) PrepaintAt(e Element, origin scene.Point) scene.Bounds {
	w.mustDraw()
	c, ok := w.next.subtrees[e]
	if !ok {
		panic("gpui: PrepaintAt needs an element from LayoutSubtree")
	}
	outer := w.origin
	w.origin = origin
	c.prepaint(w, w.app)
	w.origin = outer
	return c.bounds
}
