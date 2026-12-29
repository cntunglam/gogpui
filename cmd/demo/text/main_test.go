package main

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func TestForm(t *testing.T) {
	x := gpuitest.New(t, size, newForm)
	x.Send(platform.FocusEvent{Focused: true})
	x.Type("việt đường")
	x.Key("enter")
	if f := x.Root(); f.sent != "việt đường" || f.line.Read(x.App()).Value() != "" {
		t.Errorf("sent %q", f.sent)
	}

	x.Click("message")
	x.Type("một")
	x.Edit(platform.InsertNewline)
	x.Type("hai")
	x.Key("enter")
	if f := x.Root(); f.sent != "một\nhai" || f.message.Read(x.App()).Value() != "" {
		t.Errorf("the message box sent %q", f.sent)
	}
}
