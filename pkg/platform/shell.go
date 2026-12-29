package platform

import (
	"errors"
	"net/url"
)

// MenuBar is implemented by platforms on which an application has a menu bar.
type MenuBar interface {
	// SetMenus replaces the menu bar. The first menu belongs to the application and
	// shows its name.
	SetMenus([]Menu, MenuHandler)
}

// MenuHandler answers for the entries of the menu bar that have an ID.
type MenuHandler interface {
	MenuEnabled(id int) bool
	// MenuChosen is called for the shortcut of an entry too. offered tells that the
	// window had the key before and did not use it.
	MenuChosen(id int, offered bool)
}

// Menu is a list of entries under a title.
type Menu struct {
	Title    string
	Entries  []MenuEntry
	Disabled bool // as a submenu
}

// MenuEntry is a line of a menu. An entry with none of ID, System, and Submenu is a
// line between groups.
type MenuEntry struct {
	ID       int // from 1, given to the MenuHandler
	Label    string
	Disabled bool
	Checked  bool
	Shortcut KeyEvent // without Key there is none
	Edit     EditItem // what the entry does while a native view has the keyboard
	System   SystemItem
	Submenu  *Menu
}

// EditItem is an editing action that native text fields know.
type EditItem uint8

const (
	EditUndo EditItem = iota + 1
	EditRedo
	EditCut
	EditCopy
	EditPaste
	EditSelectAll
)

// SystemItem is an entry that the system runs, under its usual label and shortcut.
type SystemItem uint8

const (
	AboutItem SystemItem = iota + 1
	ServicesItem
	HideAppItem
	HideOthersItem
	ShowAllItem
	QuitItem
	CloseWindowItem
	MinimizeItem
	ZoomItem
	FullscreenItem
	BringAllToFrontItem // its menu also lists the windows
)

// Panels is implemented by platforms with windows for choosing files. window is the
// one that a panel belongs to, or nil. done receives nothing if the user cancels,
// or if the window closes.
type Panels interface {
	OpenPanel(o OpenOptions, window PlatformWindow, done func(paths []string))
	SavePanel(o SaveOptions, window PlatformWindow, done func(path string))
}

// OpenOptions describes a panel for choosing files and folders. Without Files and
// Folders the user chooses files.
type OpenOptions struct {
	Files, Folders bool
	Multiple       bool
	Folder         string   // where the panel starts; empty is the last one used
	Extensions     []string // of the files that can be chosen, such as "txt"; none is all
	Message        string   // above the files
	Button         string   // the label of the button; empty is the system's
}

// SaveOptions describes a panel for choosing where to save a file.
type SaveOptions struct {
	Folder     string
	Name       string // the suggested name of the file
	Extensions []string
	Message    string
	Button     string
}

// PromptLevel is how serious a question is.
type PromptLevel uint8

const (
	PromptInfo PromptLevel = iota
	PromptWarning
	PromptCritical
)

// Prompt is a question to the user. Return chooses the first button and Escape the
// last one.
type Prompt struct {
	Level   PromptLevel
	Message string
	Detail  string
	Buttons []string // none is "OK"
}

// Prompter is implemented by windows that can ask the user a question. done
// receives the index of the chosen button, or -1 if the window closes first.
type Prompter interface {
	Prompt(p Prompt, done func(button int))
}

// Links is implemented by platforms that open addresses and files in other
// applications.
type Links interface {
	OpenURL(address string) error
	Reveal(path string) error // in the system's file browser
}

// CheckURL returns an error for an address that OpenURL refuses: an empty or
// malformed one, or one without a scheme such as https.
func CheckURL(address string) error {
	u, err := url.Parse(address)
	switch {
	case err != nil:
		return err
	case u.Scheme == "" || u.Host == "" && u.Path == "" && u.Opaque == "":
		return errors.New("the address " + address + " is not complete")
	}
	return nil
}
