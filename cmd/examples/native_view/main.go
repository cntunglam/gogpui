//go:build darwin

// Command native_view shows a text field of AppKit between elements of GoGPUI, and
// one that a popover covers in part.
package main

import (
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type page struct {
	above, below Entity[ui.TextInput]
	field        *NativeView
	covered      bool
}

// newField returns an NSTextField.
func newField() objc.ID { return objc.ID(objc.GetClass("NSTextField")).Send(objc.RegisterName("new")) }

func newPage(w *Window, cx *Context[page], view uintptr) (page, error) {
	p := page{above: ui.NewTextInput(cx.App), below: ui.NewTextInput(cx.App)}
	p.above.Read(cx.App).Placeholder("GoGPUI, above")
	p.below.Read(cx.App).Placeholder("GoGPUI, below")
	p.above.Read(cx.App).FocusHandle().Focus(w)
	field, err := NewNativeView(view, w)
	if err != nil {
		return p, err
	}
	field.SetBackground(White)
	p.field = field
	return p, nil
}

func (p *page) Render(_ *Window, cx *Context[page]) Element {
	return Div().FlexCol().Gap(14).P(30).SizeFull().Bg(White).TextColor(Black).
		Child(Text("Tab goes through all three fields, and Vietnamese works in each.")).
		Child(ViewOf(p.above)).
		Child(Div().Relative().H(24).ShrinkNone().Child(p.field.Element()).
			When(p.covered, func(d *DivElement) {
				d.Child(Deferred(Div().Absolute().Right(20).Top(-10).W(160).H(44).Occlude().Rounded(8).Bg(RGB(0x3355cc)).TextColor(White).P(10).TextSm().
					Child(Text("Over the field"))))
			})).
		Child(ViewOf(p.below)).
		Child(Div().ID("cover").Flex().Child(Div().P(8).Rounded(6).Bg(RGB(0xe5e5ea)).Child(Text("Cover the field"))).
			OnClick(func(ClickEvent, *Window, *App) { p.covered = !p.covered; cx.Notify() }))
}

// open shows a window with the field.
func open(cx *App, o WindowOptions, field uintptr) error {
	o.Title, o.Size = "Native view", scene.Size{W: 480, H: 320}
	cx.OnWindowClosed(func(cx *App) { cx.Quit() })
	var failed error
	_, err := cx.OpenWindow(o, func(w *Window, cx *Context[page]) page {
		p, err := newPage(w, cx, field)
		failed = err
		return p
	})
	if err != nil {
		return err
	}
	return failed
}

func main() {
	demo.RunApp(func(cx *App, o WindowOptions) error {
		field := newField()
		defer field.Send(objc.RegisterName("release")) // the window keeps it
		return open(cx, o, uintptr(field))
	})
}
