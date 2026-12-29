package gpui

import (
	"slices"
	"testing"

	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestBeforeGlobal(t *testing.T) {
	type (
		outer  struct{}
		dialog struct{}
		own    struct{}
		inner  struct{}
		global struct{}
	)
	a := &App{
		bindings: []KeyBinding{Bind("escape", inner{}, "Field"), Bind("escape", outer{}, "Page"), Bind("escape", own{}, "Dialog"),
			Bind("escape", global{}, "")},
		defaultKeys: []KeyBinding{Bind("escape", dialog{}, "Dialog").BeforeGlobal()},
	}
	path := func(names ...string) (contexts []keyContext) {
		for _, n := range names {
			contexts = append(contexts, keyContextOf(n))
		}
		return contexts
	}
	for _, c := range []struct {
		contexts []keyContext
		want     []Action
	}{
		{path("Page", "Dialog", "Field"), []Action{inner{}, own{}, dialog{}, global{}, outer{}}},
		{path("Page", "Field"), []Action{global{}, inner{}, outer{}}},
	} {
		if got := a.actionsFor(platform.KeyEvent{Key: "escape"}, c.contexts); !slices.Equal(got, c.want) {
			t.Errorf("the order is %T", got)
		}
	}
}
