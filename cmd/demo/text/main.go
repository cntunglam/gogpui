// Command text shows text boxes and text that can be selected, for checking input
// methods and the behavior of editing.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type form struct {
	line, message, password Entity[ui.TextInput]
	sent                    string
}

func newForm(w *Window, cx *Context[form]) form {
	f := form{ui.NewTextInput(cx.App), ui.NewTextInput(cx.App), ui.NewTextInput(cx.App), "Press Enter to send. Then select this text, and copy it."}
	self := cx.Entity()
	send := func(from Entity[ui.TextInput]) func(string, *Window, *App) {
		return func(s string, _ *Window, cx *App) {
			self.Update(cx, func(f *form, cx *Context[form]) {
				f.sent = s
				from.Read(cx.App).SetValue("", cx.App)
				cx.Notify()
			})
		}
	}
	cx.BindKeys(Bind("enter", ui.Submit{}, "TextInput"))
	f.line.Read(cx.App).Placeholder("Type here, for example: việt đường").OnSubmit(send(f.line))
	f.message.Read(cx.App).Placeholder("A message. Enter sends it, Shift-Enter adds a line").Lines(2, 8).OnSubmit(send(f.message))
	f.password.Read(cx.App).Placeholder("Password").Password(true)
	f.line.Read(cx.App).FocusHandle().Focus(w)
	return f
}

func (f *form) Render(*Window, *Context[form]) Element {
	field := func(id string, e Entity[ui.TextInput]) Element {
		return Div().ID(id).Bg(White).Rounded(6).Child(ViewOf(e))
	}
	return Div().SizeFull().Bg(RGB(0xf2f2f5)).TextColor(RGB(0x1a1a1f)).P(Px(32)).FlexCol().Gap(Px(12)).
		Child(Div().TextSize(24).Child(field("line", f.line))).
		Child(Div().TextSize(15).Child(field("message", f.message))).
		Child(field("password", f.password)).
		Child(ui.SelectableText("sent", f.sent))
}

var size = scene.Size{W: 560, H: 420}

func main() { demo.Run("GoGPUI text", size, newForm) }
