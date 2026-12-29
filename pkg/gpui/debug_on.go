//go:build gogpui_debug

package gpui

import (
	"bytes"
	"runtime"
	"strconv"
)

// Debug reports whether the build checks threads and element IDs.
const Debug = true

func goroutineID() uint64 {
	var buf [64]byte
	s := bytes.TrimPrefix(buf[:runtime.Stack(buf[:], false)], []byte("goroutine "))
	id, _ := strconv.ParseUint(string(s[:bytes.IndexByte(s, ' ')]), 10, 64)
	return id
}
