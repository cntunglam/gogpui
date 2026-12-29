//go:build darwin

// Package maintest runs test bodies on the main thread, which AppKit requires.
package maintest

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
)

func init() { runtime.LockOSThread() }

var calls = make(chan func())

// Main runs the tests while the main thread serves Run. Call it from TestMain.
func Main(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-calls:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

// Run executes f on the main thread and waits for it. Inside f, report failures
// with t.Error; t.Fatal must be called from the test's own goroutine.
func Run(t testing.TB, f func()) {
	t.Helper()
	var failure string
	done := make(chan struct{})
	calls <- func() {
		defer close(done)
		defer func() {
			if r := recover(); r != nil {
				failure = fmt.Sprintf("panic on the main thread: %v\n%s", r, debug.Stack())
			}
		}()
		f()
	}
	<-done
	if failure != "" {
		t.Fatal(failure)
	}
}
