// Command list shows 100,000 rows beside a chat whose answers arrive bit by bit.
// With -scroll both lists move in every frame, for measuring.
package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

const (
	files    = 100_000
	messages = 100_000
)

var scroll = flag.Bool("scroll", false, "scroll both lists in every frame")

type message struct {
	text string
	mine bool
}

type chat struct {
	files     UniformListHandle
	list      ListState
	messages  []message
	input     Entity[ui.TextInput]
	chosen    int
	answering bool
	frames    int
	report    demo.Report
}

var words = strings.Fields("The list builds only the rows in view, so a long chat stays fast. Tiếng Việt có dấu, emoji 🎉, and long paragraphs wrap to the width of the window. Scroll up while an answer arrives, and the text you read stays where it is. Scroll back to the end to follow the answer again.")

// text returns n words.
func text(from, n int) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(words[(from+i)%len(words)])
	}
	return b.String()
}

func newChat(w *Window, cx *Context[chat]) chat {
	c := chat{files: NewUniformListHandle(), list: NewListState(messages, AlignBottom, 200), input: ui.NewTextInput(cx.App), chosen: -1}
	for i := range messages {
		c.messages = append(c.messages, message{text(i*7, 4+i*31%90), i%3 == 0})
	}
	self := cx.Entity()
	c.input.Read(cx.App).Placeholder("Write a message, and press Enter").OnSubmit(func(s string, _ *Window, cx *App) {
		self.Update(cx, func(c *chat, cx *Context[chat]) { c.send(s, cx) })
	})
	c.input.Read(cx.App).FocusHandle().Focus(w)
	return c
}

func (c *chat) add(m message) {
	c.messages = append(c.messages, m)
	c.list.Splice(len(c.messages)-1, len(c.messages)-1, 1)
}

// send adds a message and an answer, which a goroutine completes word by word.
func (c *chat) send(s string, cx *Context[chat]) {
	if s = strings.TrimSpace(s); s == "" || c.answering {
		return
	}
	c.input.Read(cx.App).SetValue("", cx.App)
	c.add(message{s, true})
	c.add(message{"", false})
	c.list.ScrollToEnd()
	c.answering = true
	cx.Notify()
	answer, self := len(c.messages)-1, cx.Entity().Downgrade()
	update := func(f func(c *chat)) {
		cx.Dispatch(func(cx *App) {
			if e, ok := self.Upgrade(); ok {
				e.Update(cx, func(c *chat, cx *Context[chat]) { f(c); cx.Notify() })
			}
		})
	}
	cx.Spawn(func() {
		for n := range 150 {
			time.Sleep(30 * time.Millisecond)
			update(func(c *chat) { c.messages[answer].text = text(0, n+1) })
		}
		update(func(c *chat) { c.answering = false })
	})
}

func (c *chat) Render(w *Window, cx *Context[chat]) Element {
	if *scroll {
		c.report.Frame(w.Platform())
		c.frames++
		c.files.SetOffset(float64(c.frames) * 7)
		c.list.ScrollBy(-7)
		w.Refresh()
	}
	ink, muted, line := RGB(0x1a1a1f), RGB(0x6e6e78), RGB(0xe2e2e8)
	return Div().SizeFull().FlexRow().Bg(White).TextColor(ink).TextSm().
		Child(Div().W(220).HFull().ShrinkNone().Child(UniformList("files", files, func(from, to int, w *Window, _ *App) []Element {
			rows := make([]Element, 0, to-from)
			for i := from; i < to; i++ {
				row := Div().ID("file", i).H(28).Px(Px(12)).Flex().ItemsCenter().
					OnClick(Listener(cx, func(c *chat, _ ClickEvent, _ *Window, cx *Context[chat]) { c.chosen = i; cx.Notify() })).
					Child(Text(fmt.Sprintf("file_%06d.go", i+1)))
				if i == c.chosen {
					row.Bg(RGB(0x3478f6)).TextColor(White)
				} else {
					row.Hover(func(s *StyleBuilder) { s.Bg(RGB(0xe8e8ee)) })
				}
				rows = append(rows, row)
			}
			return rows
		}).TrackScroll(c.files).SizeFull().Bg(RGB(0xf5f5f8)).BorderR(1).BorderColor(line)).
			Child(ui.Scrollbar("files-bar", c.files))).
		Child(Div().Flex1().MinW(Px(0)).FlexCol().
			Child(List("chat", c.list, c.message).Flex1().MinH(Px(0)).Px(Px(24))).
			Child(ui.Scrollbar("chat-bar", ui.ListScroll(c.list))).
			Child(Div().P(Px(12)).BorderT(1).BorderColor(line).Child(ViewOf(c.input))).
			Child(Div().Px(Px(16)).Pb(Px(8)).TextXs().TextColor(muted).Child(Text(c.status()))))
}

func (c *chat) status() string {
	if c.answering && !c.list.Following() {
		return fmt.Sprintf("%d messages. An answer is arriving below.", len(c.messages))
	}
	return fmt.Sprintf("%d messages", len(c.messages))
}

func (c *chat) message(i int, _ *Window, _ *App) Element {
	m := c.messages[i]
	body := Div().Py(Px(10)).Px(Px(14)).Rounded(12)
	if m.mine {
		return Div().ID("message", i).Py(Px(6)).Flex().JustifyEnd().Child(body.MaxW(Rel(0.75)).Bg(RGB(0xe9f0fe)).Child(Text(m.text)))
	}
	return Div().ID("message", i).Py(Px(6)).Child(body.Child(Text(m.text)))
}

var size = scene.Size{W: 960, H: 640}

func main() { demo.Run("GoGPUI lists", size, newChat) }
