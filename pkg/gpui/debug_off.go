//go:build !gogpui_debug

package gpui

// Debug reports whether the build checks threads and element IDs.
const Debug = false

func goroutineID() uint64 { return 0 }
