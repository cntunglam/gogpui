package platform

import "github.com/cntunglam/gogpui/pkg/scene"

// Event is something the user or system did to a window. Positions are points
// from the top left of the window's content.
type Event interface{ isEvent() }

// Modifiers is a set of held modifier keys.
type Modifiers uint8

const (
	ModShift Modifiers = 1 << iota
	ModControl
	ModOption
	ModCommand
)

// MouseKind is what the mouse did.
type MouseKind uint8

const (
	MouseDown MouseKind = iota
	MouseUp
	MouseMove
	MouseDrag // moved with a button held
	MouseExit // left the window
)

// MouseEvent reports a mouse button or movement.
type MouseEvent struct {
	Kind       MouseKind
	Position   scene.Point
	Button     int // 0 left, 1 right, 2 middle
	ClickCount int
	Modifiers  Modifiers
}

// OpensContextMenu reports whether the event asks for a context menu: a press of the
// right button, or of the left button with Control.
func (e MouseEvent) OpensContextMenu() bool {
	return e.Kind == MouseDown && (e.Button == 1 || e.Button == 0 && e.Modifiers&ModControl != 0)
}

// ScrollEvent reports scrolling. A positive Delta moves content right and down.
type ScrollEvent struct {
	Position, Delta scene.Point // Delta is in points when Precise, otherwise in lines
	Precise         bool
	Modifiers       Modifiers
}

// KeyEvent reports a key. Key is the character it types without modifiers, or a
// name such as "enter", "backspace", "left", or "f1".
type KeyEvent struct {
	Key          string
	Down, Repeat bool
	Modifiers    Modifiers
}

// EditCommand is an editing action chosen by the system's key bindings. The
// commands that move the caret extend the selection when Selecting is added.
type EditCommand uint8

const (
	MoveLeft EditCommand = iota
	MoveRight
	MoveUp
	MoveDown
	MoveWordLeft
	MoveWordRight
	MoveToLineStart
	MoveToLineEnd
	MoveToParagraphStart
	MoveToParagraphEnd
	MoveToTextStart
	MoveToTextEnd

	// These follow the order of the text, while Left and Right follow the screen.
	MoveBackward
	MoveForward
	MoveWordBackward
	MoveWordForward

	MoveToLineLeft // the end of the line on this side of the screen
	MoveToLineRight

	DeleteBackward
	DeleteForward
	DeleteWordBackward
	DeleteWordForward
	DeleteToLineStart
	DeleteToLineEnd
	DeleteToParagraphStart
	DeleteToParagraphEnd
	InsertNewline
	InsertLineBreak // a new line also where Enter does something else
	Cancel

	Selecting EditCommand = 0x80
)

// EditEvent asks the focused text field to run a command.
type EditEvent struct{ Command EditCommand }

// FocusEvent reports that the window gained or lost keyboard focus.
type FocusEvent struct{ Focused bool }

// FileDropKind is what happened to files that the user drags from another
// application.
type FileDropKind uint8

const (
	FileEnter FileDropKind = iota // came over the window
	FileMove
	FileDrop // were let go
	FileExit // left the window, or the user canceled
)

// FileDropEvent reports files dragged over a window. Paths is set for FileEnter.
// The answer to the event tells whether the files are welcome at the position.
type FileDropEvent struct {
	Kind     FileDropKind
	Position scene.Point
	Paths    []string
}

// AppearanceChanged reports new display settings.
type AppearanceChanged struct{ PlatformAppearance }

func (MouseEvent) isEvent()        {}
func (ScrollEvent) isEvent()       {}
func (KeyEvent) isEvent()          {}
func (EditEvent) isEvent()         {}
func (FocusEvent) isEvent()        {}
func (FileDropEvent) isEvent()     {}
func (AppearanceChanged) isEvent() {}
