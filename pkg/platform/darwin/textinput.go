//go:build darwin

package darwin

import (
	"encoding/json"
	"log/slog"
	"math"
	"os"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

var noRange = objcrt.NSRange{Location: objcrt.NSNotFound}

// editCommands maps the selectors that the system's key bindings send. The user
// can change those bindings in ~/Library/KeyBindings/DefaultKeyBinding.dict.
var editCommands = func() map[objc.SEL]platform.EditCommand {
	m := map[objc.SEL]platform.EditCommand{}
	for name, c := range map[string]platform.EditCommand{
		"moveLeft": platform.MoveLeft, "moveBackward": platform.MoveBackward,
		"moveRight": platform.MoveRight, "moveForward": platform.MoveForward,
		"moveUp": platform.MoveUp, "moveDown": platform.MoveDown,
		"moveWordLeft": platform.MoveWordLeft, "moveWordBackward": platform.MoveWordBackward,
		"moveWordRight": platform.MoveWordRight, "moveWordForward": platform.MoveWordForward,
		"moveToBeginningOfLine": platform.MoveToLineStart, "moveToLeftEndOfLine": platform.MoveToLineLeft,
		"moveToEndOfLine": platform.MoveToLineEnd, "moveToRightEndOfLine": platform.MoveToLineRight,
		"moveToBeginningOfParagraph": platform.MoveToParagraphStart, "moveParagraphBackward": platform.MoveToParagraphStart,
		"moveToEndOfParagraph": platform.MoveToParagraphEnd, "moveParagraphForward": platform.MoveToParagraphEnd,
		"moveToBeginningOfDocument": platform.MoveToTextStart, "moveToEndOfDocument": platform.MoveToTextEnd,
	} {
		m[objcrt.Sel(name+":")] = c
		m[objcrt.Sel(name+"AndModifySelection:")] = c | platform.Selecting
	}
	for name, c := range map[string]platform.EditCommand{
		"scrollToBeginningOfDocument": platform.MoveToTextStart, "scrollToEndOfDocument": platform.MoveToTextEnd, // Home and End
		"deleteBackward": platform.DeleteBackward, "deleteBackwardByDecomposingPreviousCharacter": platform.DeleteBackward,
		"deleteForward": platform.DeleteForward, "deleteWordBackward": platform.DeleteWordBackward, "deleteWordForward": platform.DeleteWordForward,
		"deleteToBeginningOfLine": platform.DeleteToLineStart, "deleteToEndOfLine": platform.DeleteToLineEnd,
		"deleteToBeginningOfParagraph": platform.DeleteToParagraphStart, "deleteToEndOfParagraph": platform.DeleteToParagraphEnd,
		"insertNewline": platform.InsertNewline, "insertNewlineIgnoringFieldEditor": platform.InsertLineBreak, "insertLineBreak": platform.InsertLineBreak,
		"cancelOperation": platform.Cancel,
	} {
		m[objcrt.Sel(name+":")] = c
	}
	return m
}()

// fromNS returns nil for a range that starts at NSNotFound.
func fromNS(r objcrt.NSRange) *platform.Range {
	if r.Location >= objcrt.NSNotFound {
		return nil
	}
	end := r.Location + min(r.Length, math.MaxInt-r.Location)
	return &platform.Range{Start: int(r.Location), End: int(end)}
}

func toNS(r platform.Range) objcrt.NSRange {
	return objcrt.NSRange{Location: uint(r.Start), Length: uint(r.End - r.Start)}
}

// input returns the focused text of a view's window, or nil.
func input(view objc.ID) (*Window, platform.PlatformInputHandler) {
	w := windows[view]
	if w == nil || w.renderer == nil {
		return nil, nil
	}
	return w, w.handler.InputHandler()
}

// composing reports whether an input method holds unfinished text.
func (w *Window) composing() bool {
	in := w.handler.InputHandler()
	if in == nil {
		return false
	}
	_, ok := in.MarkedRange()
	return ok
}

// syncComposition makes the input method forget a composition that the handler
// ended.
func (w *Window) syncComposition() {
	if w.marking && !w.closed && !w.composing() {
		w.marking = false
		w.discardMarked()
	}
}

func (w *Window) deliver(e platform.Event) (handled bool) {
	handled = w.handler.HandleEvent(e)
	w.syncComposition()
	return handled
}

// keyDown offers a key to the input method first during a composition, and
// otherwise only when the handler does not use it.
func (w *Window) keyDown(event objc.ID) {
	offered := w.offered == offerOf(event)
	w.offered = offer{}
	if !offered && !w.composing() && w.deliver(key(event, true)) {
		return
	}
	if w.closed {
		return
	}
	if w.handler.InputHandler() != nil {
		w.interpretKeys(event)
	} else {
		w.pressDefault(event)
	}
}

// textInputMethods implements NSTextInputClient for the drawing view.
func textInputMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: objcrt.Sel("insertText:replacementRange:"), Fn: func(self objc.ID, _ objc.SEL, text objc.ID, at objcrt.NSRange) {
			if w, in := input(self); in != nil {
				s := objcrt.GoString(text)
				w.trace(in, traceEntry{Call: "insertText", Text: s, Range: traceRange(at)})
				w.marking = false
				in.Replace(fromNS(at), s)
				w.marking = w.composing()
				w.RequestFrame()
			}
		}},
		{Cmd: objcrt.Sel("setMarkedText:selectedRange:replacementRange:"), Fn: func(self objc.ID, _ objc.SEL, text objc.ID, selected, at objcrt.NSRange) {
			if w, in := input(self); in != nil {
				s := objcrt.GoString(text)
				w.trace(in, traceEntry{Call: "setMarkedText", Text: s, Selected: traceRange(selected), Range: traceRange(at)})
				var sel platform.Range
				if r := fromNS(selected); r != nil {
					sel = *r
				}
				w.marking = s != "" // the handler can end the composition at once
				in.SetMarked(fromNS(at), s, sel)
				w.syncComposition()
				w.RequestFrame()
			}
		}},
		{Cmd: objcrt.Sel("unmarkText"), Fn: func(self objc.ID, _ objc.SEL) {
			if w, in := input(self); in != nil {
				w.trace(in, traceEntry{Call: "unmarkText"})
				w.marking = false
				in.Unmark()
				w.RequestFrame()
			}
		}},
		{Cmd: objcrt.Sel("selectedRange"), Fn: func(self objc.ID, _ objc.SEL) objcrt.NSRange {
			w, in := input(self)
			if in == nil {
				return noRange
			}
			r := toNS(in.SelectedRange())
			w.trace(in, traceEntry{Call: "selectedRange", Answer: traceRange(r)})
			return r
		}},
		{Cmd: objcrt.Sel("markedRange"), Fn: func(self objc.ID, _ objc.SEL) objcrt.NSRange {
			w, in := input(self)
			if in == nil {
				return noRange
			}
			r := noRange
			if m, ok := in.MarkedRange(); ok {
				r = toNS(m)
			}
			w.trace(in, traceEntry{Call: "markedRange", Answer: traceRange(r)})
			return r
		}},
		{Cmd: objcrt.Sel("hasMarkedText"), Fn: func(self objc.ID, _ objc.SEL) bool {
			w, in := input(self)
			if in == nil {
				return false
			}
			_, ok := in.MarkedRange()
			w.trace(in, traceEntry{Call: "hasMarkedText", Has: ok})
			return ok
		}},
		{Cmd: objcrt.Sel("attributedSubstringForProposedRange:actualRange:"), Fn: func(self objc.ID, _ objc.SEL, proposed objcrt.NSRange, actual *objcrt.NSRange) objc.ID {
			w, in := input(self)
			r := fromNS(proposed)
			if in == nil || r == nil {
				return 0
			}
			s, got := in.Text(*r)
			w.trace(in, traceEntry{Call: "attributedSubstring", Range: traceRange(proposed), Answer: traceRange(toNS(got)), AnswerText: s})
			if s == "" {
				return 0
			}
			if actual != nil {
				*actual = toNS(got)
			}
			a := objcrt.Class("NSAttributedString").Send(objcrt.Sel("alloc")).Send(objcrt.Sel("initWithString:"), objcrt.NSString(s))
			return a.Send(objcrt.Sel("autorelease"))
		}},
		{Cmd: objcrt.Sel("validAttributesForMarkedText"), Fn: func(objc.ID, objc.SEL) objc.ID {
			return objcrt.Class("NSArray").Send(objcrt.Sel("array"))
		}},
		{Cmd: objcrt.Sel("firstRectForCharacterRange:actualRange:"), Fn: func(self objc.ID, _ objc.SEL, proposed objcrt.NSRange, actual *objcrt.NSRange) objcrt.CGRect {
			w, in := input(self)
			if in == nil {
				return objcrt.CGRect{}
			}
			r := in.SelectedRange()
			if p := fromNS(proposed); p != nil {
				_, r = in.Text(*p)
			}
			if actual != nil {
				*actual = toNS(r)
			}
			w.trace(in, traceEntry{Call: "firstRect", Range: traceRange(proposed)})
			b := in.BoundsForRange(r)
			rect := objcrt.CGRect{X: float64(b.X), Y: float64(b.Y), W: float64(b.W), H: float64(b.H)}
			rect = objc.Send[objcrt.CGRect](self, objcrt.Sel("convertRect:toView:"), rect, objc.ID(0))
			return objc.Send[objcrt.CGRect](w.window, objcrt.Sel("convertRectToScreen:"), rect)
		}},
		{Cmd: objcrt.Sel("characterIndexForPoint:"), Fn: func(self objc.ID, _ objc.SEL, p objcrt.CGPoint) uint {
			w, in := input(self)
			if in == nil {
				return objcrt.NSNotFound
			}
			w.trace(in, traceEntry{Call: "characterIndex"})
			p = objc.Send[objcrt.CGPoint](w.window, objcrt.Sel("convertPointFromScreen:"), p)
			p = objc.Send[objcrt.CGPoint](self, objcrt.Sel("convertPoint:fromView:"), p, objc.ID(0))
			return uint(max(in.IndexForPoint(scene.Point{X: float32(p.X), Y: float32(p.Y)}), 0))
		}},
		{Cmd: objcrt.Sel("doCommandBySelector:"), Fn: func(self objc.ID, _ objc.SEL, command objc.SEL) {
			w, in := input(self)
			c, known := editCommands[command]
			if in == nil || !known {
				return
			}
			w.trace(in, traceEntry{Call: "doCommand", Text: selectorName(command)})
			w.deliver(platform.EditEvent{Command: c})
			w.RequestFrame()
		}},
	}
}

func selectorName(s objc.SEL) string {
	return objcrt.GoString(objcrt.StringFromSelector(s))
}

// traceEntry is one line of an input trace. Ranges are location and length;
// a missing range is NSNotFound.
type traceEntry struct {
	Call       string   `json:"call"`
	Text       string   `json:"text,omitempty"`
	Selected   *[2]uint `json:"selected,omitempty"`
	Range      *[2]uint `json:"range,omitempty"`
	Answer     *[2]uint `json:"answer,omitempty"`
	AnswerText string   `json:"answer_text,omitempty"`
	Has        bool     `json:"has,omitempty"`
}

func traceRange(r objcrt.NSRange) *[2]uint {
	if r.Location >= objcrt.NSNotFound {
		return nil
	}
	return &[2]uint{r.Location, r.Length}
}

// trace appends e to the file named by GOGPUI_TRACE_INPUT. The file contains
// everything typed, so tracing is off unless the variable is set.
func (w *Window) trace(in platform.PlatformInputHandler, e traceEntry) {
	if w.tracePath == "" {
		return
	}
	if w.traceFile == nil {
		f, err := os.OpenFile(w.tracePath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			slog.Error("darwin: cannot trace text input", "error", err)
			w.tracePath = ""
			return
		}
		w.traceFile = f
		text, _ := in.Text(platform.Range{End: math.MaxInt})
		w.trace(in, traceEntry{Call: "document", Text: text, Range: traceRange(toNS(in.SelectedRange()))})
	}
	if err := json.NewEncoder(w.traceFile).Encode(e); err != nil {
		slog.Error("darwin: cannot trace text input", "error", err)
	}
}
