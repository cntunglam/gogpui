package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestOwnershipPost(t *testing.T) {
	if got := run(gpui.NewApp(platform.NewTestPlatform())); got != 4 {
		t.Errorf("the second counter is at %d, want 4", got)
	}
}
