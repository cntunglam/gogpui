//go:build darwin

package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func init() { runtime.LockOSThread() }

var onMain = make(chan func())

// AppKit works on the main thread only.
func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-onMain:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

// failing reports a fatal error by a panic: FailNow would end the main thread.
type failing struct{ testing.TB }

func (f failing) Fatal(v ...any)            { panic(fmt.Sprint(v...)) }
func (f failing) Fatalf(s string, v ...any) { panic(fmt.Sprintf(s, v...)) }

func TestMac(t *testing.T) {
	done := make(chan struct{})
	onMain <- func() {
		defer close(done)
		p := platform.NewTestPlatform()
		if err := NewApp(p).Run(func(cx *App) {
			if err := open(cx, WindowOptions{}); err != nil {
				t.Error(err)
			}
		}); err != nil {
			t.Error(err)
		}
		p.Send(platform.FocusEvent{Focused: true})
		p.Step()
		native := func() int { return len(p.LastScene().NativeViews) }
		all := native()
		if all < 7 {
			t.Errorf("%d native views are shown", all)
		}
		p.ChooseMenuItem("View", "Toggle Sidebar")
		if p.Step(); native() != all-1 {
			t.Error("the glass is still shown")
		}
		p.ChooseMenuItem("View", "Toggle Sidebar")
		p.Step()

		p.ChooseMenuItem("File", "New Chat")
		p.ChoosePaths("/tmp/a.md")
		p.Step()
	}
	<-done
}

func TestFiles(t *testing.T) {
	done := make(chan struct{})
	onMain <- func() {
		defer close(done)
		x := gpuitest.New(failing{t}, scene.Size{W: 920, H: 600}, newPage)
		p := x.Root()
		menus(x.App())
		x.Send(platform.FocusEvent{Focused: true})
		x.Step()
		expect := func(what string, open bool) {
			t.Helper()
			if x.Step(); p.popover != open {
				t.Errorf("%s: the list is open: %v", what, p.popover)
			}
		}
		x.Click("show")
		expect("a click on the button", true)
		button, list := x.Bounds("show"), x.Bounds("files")
		if list.X != button.X || list.Y != button.Y+button.H+6 {
			t.Errorf("the list is at %v, the button at %v", list, button)
		}
		x.Click("show")
		expect("a second click", false)
		x.Click("show")
		x.Key("escape")
		expect("Escape", false)

		x.Click("show")
		x.Move(scene.Point{X: 700, Y: 150})
		x.Down(scene.Point{X: 700, Y: 150})
		x.Up(scene.Point{X: 700, Y: 150})
		expect("a click elsewhere", false)
		x.Click("show")
		model := x.Bounds("model")
		at := scene.Point{X: model.X + 20, Y: model.Y + 10}
		x.Move(at)
		if x.Down(at); !p.model.Read(x.App()).FocusHandle().IsFocused(x.Window()) {
			t.Error("the click does not reach Apple's menu")
		}
		x.Up(at)
		expect("a click on Apple's menu", false)

		p.filter.Read(x.App()).FocusHandle().Focus(x.Window())
		x.Step()
		field := objc.ID(x.Platform().FocusedNative()).Send(objc.RegisterName("subviews")).Send(objc.RegisterName("firstObject"))
		target := field.Send(objc.RegisterName("delegate"))
		str := func(s string) objc.ID {
			return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
		}
		enter := func(s string) {
			field.Send(objc.RegisterName("setStringValue:"), str(s))
			target.Send(objc.RegisterName("controlTextDidChange:"),
				objc.ID(objc.GetClass("NSNotification")).Send(objc.RegisterName("notificationWithName:object:"), str("x"), field))
		}
		p.files.SetOffset(500)
		enter("FILE_0042")
		expect("typing", true)
		if len(p.matches) != 10 || fileName(p.matches[0]) != "file_00420.go" || p.files.Offset() != 0 {
			t.Errorf("%d files match, the list is at %v", len(p.matches), p.files.Offset())
		}
		x.Click("filter")
		expect("a click in the field", true)
		x.Click("row/419")
		expect("a click on a file", false)
		if p.status != "Chosen: file_00420.go" {
			t.Errorf("the status is %q", p.status)
		}
		target.Send(objc.RegisterName("control:textView:doCommandBySelector:"), field, objc.ID(0), objc.RegisterName("insertNewline:"))
		expect("Return", true)
		enter("none")
		expect("no match", true)
		x.Bounds("none")
		enter("")
		expect("an empty field", false)

		// The toolbar of a real window takes 52 of the 520 points.
		x = gpuitest.New(failing{t}, scene.Size{W: 720, H: 468}, newPage)
		x.Click("show")
		if button, list := x.Bounds("show"), x.Bounds("files"); list.Y < button.Y+button.H {
			t.Errorf("in the smallest window the list is at %v, the button at %v", list, button)
		}

		q := x.Root()
		q.search("telex")
		q.rows.SetOffset(300)
		x.Window().DispatchAction(newChat{})
		x.Step()
		if len(q.found) != len(q.chats) || q.chosen != 0 || q.rows.Offset() != 0 {
			t.Errorf("after a new chat %d of %d are shown, from %v", len(q.found), len(q.chats), q.rows.Offset())
		}
	}
	<-done
}
