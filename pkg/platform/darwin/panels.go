//go:build darwin

package darwin

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
)

// showPanel opens a panel or an alert, as a sheet if there is a window. done runs
// on the main thread.
var showPanel = func(panel, window objc.ID, done func(response int)) {
	block := objc.NewBlock(func(_ objc.Block, response int) { objcrt.Pool(func() { done(response) }) })
	defer block.Release() // AppKit keeps its own reference
	if window != 0 {
		panel.Send(objcrt.Sel("beginSheetModalForWindow:completionHandler:"), window, block)
	} else {
		panel.Send(objcrt.Sel("beginWithCompletionHandler:"), block)
	}
}

const modalOK = 1

func parentOf(w platform.PlatformWindow) objc.ID {
	if w, ok := w.(*Window); ok && !w.closed {
		return w.window
	}
	return 0
}

// OpenPanel implements platform.Panels.
func (p *Platform) OpenPanel(o platform.OpenOptions, w platform.PlatformWindow, done func([]string)) {
	objcrt.Pool(func() {
		panel := objcrt.Class("NSOpenPanel").Send(objcrt.Sel("openPanel"))
		panel.Send(objcrt.Sel("setCanChooseFiles:"), o.Files || !o.Folders)
		panel.Send(objcrt.Sel("setCanChooseDirectories:"), o.Folders)
		panel.Send(objcrt.Sel("setAllowsMultipleSelection:"), o.Multiple)
		preparePanel(panel, o.Folder, o.Extensions, o.Message, o.Button)
		showPanel(panel, parentOf(w), func(response int) {
			var paths []string
			if response == modalOK {
				paths = filePaths(panel.Send(objcrt.Sel("URLs")))
			}
			done(paths)
		})
	})
}

// SavePanel implements platform.Panels.
func (p *Platform) SavePanel(o platform.SaveOptions, w platform.PlatformWindow, done func(string)) {
	objcrt.Pool(func() {
		panel := objcrt.Class("NSSavePanel").Send(objcrt.Sel("savePanel"))
		panel.Send(objcrt.Sel("setCanCreateDirectories:"), true)
		if o.Name != "" {
			panel.Send(objcrt.Sel("setNameFieldStringValue:"), objcrt.NSString(o.Name))
		}
		preparePanel(panel, o.Folder, o.Extensions, o.Message, o.Button)
		showPanel(panel, parentOf(w), func(response int) {
			path := ""
			if response == modalOK {
				path = filePath(panel.Send(objcrt.Sel("URL")))
			}
			done(path)
		})
	})
}

func preparePanel(panel objc.ID, folder string, extensions []string, message, button string) {
	if folder != "" {
		panel.Send(objcrt.Sel("setDirectoryURL:"), fileURL(folder))
	}
	if message != "" {
		panel.Send(objcrt.Sel("setMessage:"), objcrt.NSString(message))
	}
	if button != "" {
		panel.Send(objcrt.Sel("setPrompt:"), objcrt.NSString(button))
	}
	types := objcrt.Class("NSMutableArray").Send(objcrt.Sel("array"))
	for _, e := range extensions {
		last := e[strings.LastIndexByte(e, '.')+1:] // the system knows no types for names like tar.gz
		if t := objcrt.Class("UTType").Send(objcrt.Sel("typeWithFilenameExtension:"), objcrt.NSString(last)); t != 0 {
			types.Send(objcrt.Sel("addObject:"), t)
		} else {
			slog.Warn("darwin: a panel cannot ask for files with this extension", "extension", e)
		}
	}
	if len(extensions) > 0 {
		panel.Send(objcrt.Sel("setAllowedContentTypes:"), types)
	}
}

func fileURL(path string) objc.ID {
	return objcrt.Class("NSURL").Send(objcrt.Sel("fileURLWithPath:"), objcrt.NSString(path))
}

// filePath returns the path of a file's URL. A URL decomposes the accents of a path;
// the file's number leads to the name as it is on the disk. A file that does not
// exist gets composed accents, as from a keyboard.
func filePath(url objc.ID) string {
	numbered := func(url objc.ID) string {
		if number := url.Send(objcrt.Sel("fileReferenceURL")); number != 0 {
			return objcrt.GoString(number.Send(objcrt.Sel("filePathURL")).Send(objcrt.Sel("path")))
		}
		return ""
	}
	if path := numbered(url); path != "" {
		return path
	}
	path := objcrt.GoString(url.Send(objcrt.Sel("path")))
	if _, err := os.Lstat(path); err == nil { // on a volume without numbers
		return path
	}
	folder := numbered(url.Send(objcrt.Sel("URLByDeletingLastPathComponent")))
	if folder == "" {
		folder = filepath.Dir(path)
	}
	name := url.Send(objcrt.Sel("lastPathComponent")).Send(objcrt.Sel("precomposedStringWithCanonicalMapping"))
	return filepath.Join(folder, objcrt.GoString(name))
}

func filePaths(urls objc.ID) (paths []string) {
	for i := range objc.Send[uint](urls, objcrt.Sel("count")) {
		if path := filePath(urls.Send(objcrt.Sel("objectAtIndex:"), i)); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// Prompt implements platform.Prompter.
func (w *Window) Prompt(o platform.Prompt, done func(int)) {
	if w.closed {
		return
	}
	objcrt.Pool(func() {
		alert := newAlert(o)
		count := max(len(o.Buttons), 1)
		showPanel(alert, w.window, func(response int) {
			const first = 1000 // NSAlertFirstButtonReturn
			button := response - first
			if button < 0 || button >= count {
				button = -1
			}
			done(button)
		})
	})
}

func newAlert(o platform.Prompt) objc.ID {
	alert := objcrt.Class("NSAlert").Send(objcrt.Sel("new")).Send(objcrt.Sel("autorelease"))
	const warning, informational, critical = 0, 1, 2
	style := map[platform.PromptLevel]uint{platform.PromptInfo: informational, platform.PromptWarning: warning, platform.PromptCritical: critical}
	alert.Send(objcrt.Sel("setAlertStyle:"), style[o.Level])
	alert.Send(objcrt.Sel("setMessageText:"), objcrt.NSString(o.Message))
	alert.Send(objcrt.Sel("setInformativeText:"), objcrt.NSString(o.Detail))
	buttons := o.Buttons
	if len(buttons) == 0 {
		buttons = []string{"OK"}
	}
	for i, label := range buttons {
		b := alert.Send(objcrt.Sel("addButtonWithTitle:"), objcrt.NSString(label))
		switch {
		case i == 0:
			b.Send(objcrt.Sel("setKeyEquivalent:"), objcrt.NSString(keyEquivalents["enter"]))
			if len(buttons) == 1 {
				addEscape(alert, b)
			}
		case i == len(buttons)-1:
			b.Send(objcrt.Sel("setKeyEquivalent:"), objcrt.NSString(keyEquivalents["escape"]))
		}
	}
	return alert
}

// addEscape lets Escape press the only button of an alert too, through an invisible
// second button.
func addEscape(alert, button objc.ID) {
	hidden := objcrt.Class("NSButton").Send(objcrt.Sel("new")).Send(objcrt.Sel("autorelease"))
	hidden.Send(objcrt.Sel("setKeyEquivalent:"), objcrt.NSString(keyEquivalents["escape"]))
	hidden.Send(objcrt.Sel("setTarget:"), button)
	hidden.Send(objcrt.Sel("setAction:"), objcrt.Sel("performClick:"))
	hidden.Send(objcrt.Sel("setAlphaValue:"), float64(0))
	hidden.Send(objcrt.Sel("setAccessibilityElement:"), false)
	alert.Send(objcrt.Sel("window")).Send(objcrt.Sel("contentView")).Send(objcrt.Sel("addSubview:"), hidden)
}

// endSheets closes the panels and questions of a window that closes.
func (w *Window) endSheets() {
	for range 100 { // each can have others waiting behind it
		sheet := w.window.Send(objcrt.Sel("attachedSheet"))
		if sheet == 0 {
			return
		}
		w.window.Send(objcrt.Sel("endSheet:returnCode:"), sheet, 0)
		sheet.Send(objcrt.Sel("orderOut:"), objc.ID(0))
	}
}

// openURL and revealURL start other applications.
var (
	openURL = func(url objc.ID) bool {
		return objc.Send[bool](objcrt.Class("NSWorkspace").Send(objcrt.Sel("sharedWorkspace")), objcrt.Sel("openURL:"), url)
	}
	revealURL = func(url objc.ID) {
		urls := objcrt.Class("NSArray").Send(objcrt.Sel("arrayWithObject:"), url)
		objcrt.Class("NSWorkspace").Send(objcrt.Sel("sharedWorkspace")).Send(objcrt.Sel("activateFileViewerSelectingURLs:"), urls)
	}
)

// OpenURL implements platform.Links.
func (p *Platform) OpenURL(address string) (err error) {
	if err := platform.CheckURL(address); err != nil {
		return err
	}
	objcrt.Pool(func() {
		url := objcrt.Class("NSURL").Send(objcrt.Sel("URLWithString:"), objcrt.NSString(address))
		if url == 0 || !openURL(url) {
			err = errors.New("darwin: no application opens " + address)
		}
	})
	return err
}

// Reveal implements platform.Links.
func (p *Platform) Reveal(path string) error {
	if path == "" {
		return errors.New("darwin: no file to show")
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(full); err != nil {
		return err
	}
	objcrt.Pool(func() { revealURL(fileURL(full)) })
	return nil
}
