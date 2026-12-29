//go:build darwin && !gogpui_devshaders

package metal

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/cntunglam/gogpui/pkg/renderer/metal/shaders"
)

func TestLibraryFile(t *testing.T) {
	const macOS = 0x81
	h := []byte(shaders.Library[:16])
	if string(h[:4]) != "MTLB" || h[11] != macOS {
		t.Fatalf("not a Metal library for macOS: % x", h)
	}
	if major, minor := binary.LittleEndian.Uint16(h[12:]), binary.LittleEndian.Uint16(h[14:]); major != 14 || minor != 0 {
		t.Errorf("built for macOS %d.%d, want 14.0", major, minor)
	}
	if len(shaders.Library) > 100_000 {
		t.Errorf("%d bytes, want at most 100000", len(shaders.Library))
	}
}

func TestLibraryMatchesItsSource(t *testing.T) {
	source, err := os.ReadFile("shaders/shaders.metal")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("shaders/shaders.sha256")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(source)); got != strings.TrimSpace(string(want)) {
		t.Error("shaders.metal changed after shaders.metallib was built; run make shaders")
	}
}
