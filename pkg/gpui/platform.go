package gpui

import (
	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
)

// Types of packages layout and platform that elements and components need.
type (
	LayoutID    = layout.LayoutID
	LayoutSize  = layout.Size
	LayoutStyle = layout.Style

	Cursor             = platform.Cursor
	Modifiers          = platform.Modifiers
	PlatformAppearance = platform.PlatformAppearance

	// InputHandler edits text for the keyboard and input methods.
	InputHandler = platform.PlatformInputHandler
	// Range is a span of text in UTF-16 offsets. End is exclusive.
	Range = platform.Range
	// EditCommand is an editing action chosen by the system's key bindings.
	EditCommand = platform.EditCommand
)

// DefaultLayoutStyle returns the style of an element that sets nothing.
func DefaultLayoutStyle() LayoutStyle { return layout.DefaultStyle() }

const (
	DisplayNone      = layout.None     // takes no space and is not drawn
	PositionAbsolute = layout.Absolute // takes no space

	ModShift   = platform.ModShift
	ModControl = platform.ModControl
	ModOption  = platform.ModOption
	ModCommand = platform.ModCommand

	MouseDown = platform.MouseDown
	MouseUp   = platform.MouseUp
	MouseMove = platform.MouseMove
	MouseDrag = platform.MouseDrag
	MouseExit = platform.MouseExit
)

// Editing commands. Those that move the caret extend the selection when Selecting
// is added.
const (
	MoveLeft             = platform.MoveLeft
	MoveRight            = platform.MoveRight
	MoveUp               = platform.MoveUp
	MoveDown             = platform.MoveDown
	MoveWordLeft         = platform.MoveWordLeft
	MoveWordRight        = platform.MoveWordRight
	MoveToLineStart      = platform.MoveToLineStart
	MoveToLineEnd        = platform.MoveToLineEnd
	MoveToParagraphStart = platform.MoveToParagraphStart
	MoveToParagraphEnd   = platform.MoveToParagraphEnd
	MoveToTextStart      = platform.MoveToTextStart
	MoveToTextEnd        = platform.MoveToTextEnd
	MoveBackward         = platform.MoveBackward
	MoveForward          = platform.MoveForward
	MoveWordBackward     = platform.MoveWordBackward
	MoveWordForward      = platform.MoveWordForward
	MoveToLineLeft       = platform.MoveToLineLeft
	MoveToLineRight      = platform.MoveToLineRight

	DeleteBackward         = platform.DeleteBackward
	DeleteForward          = platform.DeleteForward
	DeleteWordBackward     = platform.DeleteWordBackward
	DeleteWordForward      = platform.DeleteWordForward
	DeleteToLineStart      = platform.DeleteToLineStart
	DeleteToLineEnd        = platform.DeleteToLineEnd
	DeleteToParagraphStart = platform.DeleteToParagraphStart
	DeleteToParagraphEnd   = platform.DeleteToParagraphEnd
	InsertNewline          = platform.InsertNewline
	InsertLineBreak        = platform.InsertLineBreak
	Cancel                 = platform.Cancel

	Selecting = platform.Selecting
)
