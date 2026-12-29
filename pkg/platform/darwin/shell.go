//go:build darwin

package darwin

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
)

const pasteboardText = "public.utf8-plain-text"

// ReadClipboard implements platform.Platform.
func (p *Platform) ReadClipboard() (s string) {
	objcrt.Pool(func() {
		s = objcrt.GoString(p.pasteboard.Send(objcrt.Sel("stringForType:"), objcrt.NSString(pasteboardText)))
	})
	return s
}

// WriteClipboard implements platform.Platform.
func (p *Platform) WriteClipboard(s string) {
	objcrt.Pool(func() {
		p.pasteboard.Send(objcrt.Sel("clearContents"))
		p.pasteboard.Send(objcrt.Sel("setString:forType:"), objcrt.NSString(s), objcrt.NSString(pasteboardText))
	})
}

var characterPalette = objcrt.Sel("orderFrontCharacterPalette:")

// ShowCharacterPalette implements platform.CharacterPalette.
func (p *Platform) ShowCharacterPalette() {
	objcrt.Class("NSApplication").Send(objcrt.Sel("sharedApplication")).Send(characterPalette, 0)
}

var cursorNames = map[platform.Cursor]string{
	platform.CursorText:            "IBeamCursor",
	platform.CursorCrosshair:       "crosshairCursor",
	platform.CursorClosedHand:      "closedHandCursor",
	platform.CursorOpenHand:        "openHandCursor",
	platform.CursorPointingHand:    "pointingHandCursor",
	platform.CursorResizeLeft:      "resizeLeftCursor",
	platform.CursorResizeRight:     "resizeRightCursor",
	platform.CursorResizeLeftRight: "resizeLeftRightCursor",
	platform.CursorResizeUp:        "resizeUpCursor",
	platform.CursorResizeDown:      "resizeDownCursor",
	platform.CursorResizeUpDown:    "resizeUpDownCursor",
	platform.CursorResizeColumn:    "resizeLeftRightCursor",
	platform.CursorResizeRow:       "resizeUpDownCursor",
	platform.CursorVerticalText:    "IBeamCursorForVerticalLayout",
	platform.CursorNotAllowed:      "operationNotAllowedCursor",
	platform.CursorDragLink:        "dragLinkCursor",
	platform.CursorDragCopy:        "dragCopyCursor",
	platform.CursorContextMenu:     "contextualMenuCursor",
}

func nativeCursor(c platform.Cursor) objc.ID {
	class := objcrt.Class("NSCursor")
	const topLeft, topRight = 1 | 2, 1 | 8 // NSCursorFrameResizePosition
	switch c {
	case platform.CursorResizeUpLeftDownRight:
		return diagonalCursor(class, topLeft)
	case platform.CursorResizeUpRightDownLeft:
		return diagonalCursor(class, topRight)
	}
	if name := cursorNames[c]; name != "" {
		return class.Send(objcrt.Sel(name))
	}
	return class.Send(objcrt.Sel("arrowCursor"))
}

// diagonalCursor returns a resize cursor for a window corner. macOS has them
// since version 15; earlier ones get a crosshair.
func diagonalCursor(class objc.ID, corner uint) objc.ID {
	resize := objcrt.Sel("frameResizeCursorFromPosition:inDirections:")
	if !objc.Send[bool](class, objcrt.Sel("respondsToSelector:"), resize) {
		return class.Send(objcrt.Sel("crosshairCursor"))
	}
	const allDirections = 3
	return class.Send(resize, corner, uint(allDirections))
}
