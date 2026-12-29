// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's keymap.rs and platform/keystroke.rs and changed.

package gpui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cntunglam/gogpui/pkg/platform"
)

var modifierNames = map[string]platform.Modifiers{
	"cmd": platform.ModCommand, "ctrl": platform.ModControl, "alt": platform.ModOption, "shift": platform.ModShift,
	"secondary": platform.ModCommand, // the main shortcut key: Command on macOS
}

var keyNames = func() map[string]bool {
	names := map[string]bool{}
	for _, n := range []string{"enter", "tab", "space", "backspace", "delete", "escape", "left", "right", "up", "down", "home", "end", "pageup", "pagedown"} {
		names[n] = true
	}
	for i := range 35 {
		names["f"+strconv.Itoa(i+1)] = true
	}
	return names
}()

// ParseKey reads a key combination such as "enter", "cmd-shift-p", or "ctrl--".
// The modifiers are cmd, ctrl, alt, shift, and secondary, which is the system's
// main shortcut key. Case does not matter, except that a capital letter alone
// stands for Shift and the letter: "cmd-S" is "cmd-shift-s". A symbol that needs
// Shift is written as the key that types it: "cmd-shift-/" for Command and "?" on
// a US keyboard.
func ParseKey(s string) (e platform.KeyEvent, err error) {
	rest := s
	for {
		name, after, ok := strings.Cut(rest, "-")
		m := modifierNames[strings.ToLower(name)]
		if !ok || m == 0 || after == "" {
			break
		}
		e.Modifiers |= m
		rest = after
	}
	r, size := utf8.DecodeRuneInString(rest)
	if size < len(rest) && !keyNames[strings.ToLower(rest)] || size == len(rest) && (size == 0 || !unicode.IsGraphic(r) || unicode.IsSpace(r)) {
		return e, fmt.Errorf("gpui: %q is not a key combination", s)
	}
	e.Key = strings.ToLower(rest)
	if e.Key != rest && utf8.RuneCountInString(rest) == 1 {
		e.Modifiers |= platform.ModShift
	}
	return e, nil
}
