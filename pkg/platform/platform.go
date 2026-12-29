// Package platform defines what GoGPUI needs from an operating system.
package platform

import (
	"time"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// Platform runs the application's event loop and opens windows. Except for
// WakeUp, its methods must be called on the main thread.
type Platform interface {
	// Run blocks until Quit. onWake runs at least once after any WakeUp; several
	// wakes may merge. It runs with no window open and while drawing is paused.
	Run(onReady, onWake func()) error
	Quit()
	OpenWindow(WindowOptions, WindowHandler) (PlatformWindow, error)
	WakeUp() // safe from any goroutine
	Appearance() PlatformAppearance
	ReadClipboard() string
	WriteClipboard(string)
}

// Clock is implemented by platforms that control time, for tests. AfterFunc calls
// f on any goroutine.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) (stop func())
}

// CharacterPalette is implemented by platforms with a window for choosing emoji
// and symbols. What the user chooses arrives like typed text.
type CharacterPalette interface{ ShowCharacterPalette() }

// PlatformAppearance holds the user's display settings.
type PlatformAppearance struct {
	Dark                    bool
	ReduceMotion            bool
	ScrollbarsAlwaysVisible bool       // and not only while the user scrolls
	Accent                  [4]float32 // sRGB RGBA, not premultiplied
	SystemFontPath          string     // empty when unavailable
}

// Range is a span of text in UTF-16 offsets. End is exclusive.
type Range struct{ Start, End int }

// Cursor is a mouse pointer shape.
type Cursor uint8

const (
	CursorArrow Cursor = iota
	CursorText
	CursorCrosshair
	CursorClosedHand
	CursorOpenHand
	CursorPointingHand
	CursorResizeLeft
	CursorResizeRight
	CursorResizeLeftRight
	CursorResizeUp
	CursorResizeDown
	CursorResizeUpDown
	CursorResizeUpLeftDownRight
	CursorResizeUpRightDownLeft
	CursorResizeColumn
	CursorResizeRow
	CursorVerticalText
	CursorNotAllowed
	CursorDragLink
	CursorDragCopy
	CursorContextMenu
)

// WindowHandler receives what happens to a window, on the main thread.
type WindowHandler interface {
	HandleEvent(Event) (handled bool)
	// Frame draws the window. It is called after RequestFrame, when the window
	// becomes visible, and while the user resizes it.
	Frame()
	// Resized reports a change of size or scale after the window has opened.
	Resized(size scene.Size, scale float32)
	InputHandler() PlatformInputHandler // nil when no text field has focus
	CloseRequested() bool               // the user wants to close the window
}

// PlatformWindow is an open window.
type PlatformWindow interface {
	Size() scene.Size // points
	ScaleFactor() float32
	RequestFrame()
	// Draw shows a scene. After an error the window requests another frame, with
	// growing delays of up to a second while the errors continue.
	Draw(*scene.Scene) error
	SetCursor(Cursor)
	NativeHandle() uintptr // the content NSView on macOS, 0 elsewhere
	InvalidateCaret()      // the caret or marked text moved
	Close()
}

// ContextMenus is implemented by windows that can open a menu of the system.
type ContextMenus interface {
	// ShowContextMenu opens a menu whose corner is at a point of the window, once the
	// event being handled is done. The application keeps running while the menu is
	// open. closed receives the index of the chosen item, or -1, unless the window
	// closes before the menu opens. A window has one menu at a time: ShowContextMenu
	// does nothing and returns false while one is open.
	ShowContextMenu(items []MenuItem, at scene.Point, closed func(chosen int)) bool
}

// MenuItem is an entry of a menu. One without a label is a line between groups.
type MenuItem struct {
	Label    string
	Disabled bool
}

// PlatformInputHandler gives an input method access to the focused text. It
// uses UTF-16 offsets. A nil range means the marked text if there is any, and
// the selection if there is none.
type PlatformInputHandler interface {
	SelectedRange() Range
	MarkedRange() (r Range, ok bool)
	Text(r Range) (text string, actual Range) // clamps r to the document
	Replace(r *Range, text string)
	SetMarked(r *Range, text string, selected Range) // selected is relative to text
	Unmark()
	BoundsForRange(Range) scene.Bounds // points, window coordinates
	IndexForPoint(scene.Point) int
}

// NativeViewHost is implemented by windows that can embed platform views. view
// is an NSView pointer on macOS.
type NativeViewHost interface {
	AttachNativeView(id uint64, view uintptr) (detach func(), err error)
	// SetFocusedNativeView gives the keyboard to a view, or with 0 to the window's
	// content. again tells that the view had it until it went out of sight, and
	// continues with the same selection.
	SetFocusedNativeView(id uint64, again bool)
}

// OutsideContent stands for a control of the system that is no embedded view, such as
// a field in the toolbar of the window. The window gets the keys that it does not use.
const OutsideContent = ^uint64(0)

// NativeViewHandler is implemented by window handlers that show native views.
type NativeViewHandler interface {
	HitTestNativeView(scene.Point) (id uint64, ok bool)
	NativeViewFocused(id uint64)                 // the system moved the keyboard to a view, to the content (0), or to OutsideContent
	KeyBeforeNativeView(KeyEvent) (handled bool) // for the view with the keyboard, unless it holds unfinished text
	MouseDownElsewhere(MouseEvent)               // before a press that a native view, the toolbar, or the titlebar gets
	TabIntoContent(back bool)                    // Tab, or Shift-Tab, left a control outside of the content
}

// SceneRenderer draws scenes onto one window's surface.
type SceneRenderer interface {
	Resize(width, height uint32, scaleFactor float32) error // physical pixels
	Draw(*scene.Scene) error                                // sets the scene's Drawn and AtlasLost
	Destroy()
}

// SurfaceOptions is implemented by renderers whose surface can be composited
// with other window content.
type SurfaceOptions interface {
	SetOpaque(bool)
	// SetPresentsWithTransaction shows frames together with changes to the
	// window's own layout, which keeps them in step during a resize.
	SetPresentsWithTransaction(bool)
}

// FailureNotifier is implemented by renderers that notice after Draw that a frame
// failed. They call f on any thread; the next Draw returns the error.
type FailureNotifier interface {
	OnFailure(f func())
}

// FrameTimer is implemented by windows that measure GPU time. GPUTimes appends
// the milliseconds of frames completed since the last call.
type FrameTimer interface {
	GPUTimes(dst []float64) []float64
}

// RendererFactory creates a renderer for a native surface, such as a CAMetalLayer.
type RendererFactory func(surface uintptr) (SceneRenderer, error)
