package main

import (
	"slices"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestSetMenus(t *testing.T) {
	p := platform.NewTestPlatform()
	if err := NewApp(p).Run(func(cx *App) {
		if err := open(cx, WindowOptions{}); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	p.Send(platform.FocusEvent{Focused: true})
	p.Step()
	checked := func(want bool) {
		t.Helper()
		if e, _ := p.MenuItem("", "Mode", "Grid"); e.Checked != want {
			t.Errorf("Grid is checked: %v, want %v", e.Checked, want)
		}
	}
	checked(false)
	if !p.ChooseMenuItem("", "Mode", "Grid") {
		t.Error("Grid is gray")
	}
	checked(true)
	if p.ChooseMenuItem("", "Disabled Item") {
		t.Error("the disabled item can be chosen")
	}
	p.Send(platform.KeyEvent{Key: "o", Down: true, Modifiers: platform.ModCommand})
	if o, ok := p.Panel().(OpenOptions); !ok || !o.Multiple {
		t.Errorf("the shortcut opened %+v", p.Panel())
	}
	p.ChoosePaths()
	if !p.ChooseMenuItem("File", "Ask a Question") {
		t.Error("the question is gray")
	}
	p.ChooseButton(1)
	p.ChooseMenuItem("File", "Visit the Go Website")
	if !slices.Equal(p.OpenedURLs(), []string{"https://go.dev"}) {
		t.Errorf("opened %q", p.OpenedURLs())
	}
}
