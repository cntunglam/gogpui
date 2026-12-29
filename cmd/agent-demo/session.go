package main

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/markdown"
	"github.com/cntunglam/gogpui/pkg/ui"
)

type entryKind uint8

const (
	userEntry    entryKind = iota
	textEntry              // of the agent
	toolEntry              // a card that opens
	changesEntry           // files to review
	noteEntry              // about the reply
)

// entry is a row of a conversation.
type entry struct {
	kind     entryKind
	text     string
	growing  bool
	document *markdown.Document // of the text, once it was shown
	tool     Tool
	open     bool
	review   *review

	// Made once, so that a frame creates none.
	toggle func(*Window, *App)
	copies func() string // what the copy button copies
}

// Session is a conversation with an agent.
type Session struct {
	title   string
	model   int
	entries []*entry
	list    ListState
	input   Entity[ui.TextInput]
	unread  bool    // a reply ended while the session was not shown
	review  *review // the changes that the review shows
	next    *review // newer ones, for when the user opens the review again

	agent   func(ctx context.Context, prompt string, emit func(Event) bool)
	cx      *App
	stop    context.CancelFunc // ends the running reply; nil if there is none
	changed func(s *Session)   // redraws the window
}

func newSession(title string, cx *App, changed func(s *Session)) *Session {
	s := &Session{title: title, model: 1, list: NewListState(0, AlignBottom, 400), agent: runAgent, cx: cx, changed: changed}
	s.list.FollowEnd(true)
	s.input = ui.NewTextInput(cx)
	s.input.Read(cx).Placeholder("Ask the agent").Lines(1, 10).
		OnChange(func(string, *Window, *App) { s.changed(s) }).
		OnSubmit(func(_ string, _ *Window, cx *App) { s.send(cx) }).
		Style(func(box *DivElement) { box.Border(0).Bg(Transparent).Focus(func(*StyleBuilder) {}) })
	return s
}

func (s *Session) running() bool { return s.stop != nil }

// canSend reports whether the text box has something to send, and the agent has time.
func (s *Session) canSend(cx *App) bool {
	return !s.running() && strings.TrimSpace(s.input.Read(cx).Value()) != ""
}

func (s *Session) send(cx *App) {
	if !s.canSend(cx) {
		return
	}
	input := s.input.Read(cx)
	prompt := input.Value()
	input.SetValue("", cx)
	s.Submit(prompt)
}

// Submit adds a message of the user and starts the reply.
func (s *Session) Submit(prompt string) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || s.running() {
		return
	}
	if len(s.entries) == 0 {
		s.title = titleOf(prompt)
	}
	s.add(&entry{kind: userEntry, text: prompt})
	s.list.FollowEnd(true)
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	app, agent := s.cx, s.agent
	// What the agent still reports after the end of its context is dropped.
	run := func(f func()) {
		app.Dispatch(func(*App) {
			if ctx.Err() == nil {
				f()
			}
		})
	}
	app.Spawn(func() {
		agent(ctx, prompt, func(e Event) bool {
			run(func() { s.receive(e) })
			return ctx.Err() == nil
		})
		run(func() { s.finish("") })
	})
	s.changed(s)
}

// openReview shows changes, or the last ones for nil.
func (s *Session) openReview(r *review) {
	if r == nil {
		r = s.next
	}
	if r == nil {
		return
	}
	if s.review = r; r == s.next {
		s.next = nil
	}
}

// titleOf returns the start of a message on one line.
func titleOf(prompt string) string {
	const most = 80
	end := min(len(prompt), 20*most)
	for !between(prompt, end) {
		end--
	}
	start := prompt[:end]
	title := strings.Join(strings.Fields(strings.ToValidUTF8(start, "")), " ")
	at := 0
	for range most {
		if at++; at >= len(title) {
			if len(start) < len(prompt) {
				title += "…"
			}
			return title
		}
		for !between(title, at) {
			at++
		}
	}
	return title[:at] + "…"
}

// Stop ends the reply. What has arrived stays.
func (s *Session) Stop() {
	if s.running() {
		s.finish("Stopped")
	}
}

func (s *Session) finish(note string) {
	s.stop()
	s.stop = nil
	for _, e := range s.entries {
		e.growing = false
		if e.kind == toolEntry && !e.tool.Done {
			e.tool.Done, e.tool.Stopped = true, true
		}
	}
	if s.unread = note == ""; !s.unread {
		s.add(&entry{kind: noteEntry, text: note})
	}
	s.changed(s)
}

func (s *Session) receive(e Event) {
	var last *entry
	if n := len(s.entries); n > 0 {
		last = s.entries[n-1]
	}
	switch {
	case e.Tool != nil:
		for _, o := range slices.Backward(s.entries) {
			if o.kind == toolEntry && !o.tool.Done && o.tool.ID == e.Tool.ID {
				o.tool = *e.Tool
				s.changed(s)
				return
			}
		}
		s.add(&entry{kind: toolEntry, tool: *e.Tool})
	case len(e.Changes) > 0:
		r := newReview(e.Changes)
		if s.review == nil {
			s.review = r
		} else {
			s.next = r
		}
		s.add(&entry{kind: changesEntry, review: r})
	case last != nil && last.kind == textEntry:
		last.text += e.Text
	default:
		s.add(&entry{kind: textEntry, text: e.Text, growing: true})
	}
	s.changed(s)
}

func (s *Session) add(e *entry) {
	if n := len(s.entries); n > 0 {
		s.entries[n-1].growing = false
	}
	e.copies = func() string { return s.answer(e) }
	if e.kind == userEntry {
		e.copies = func() string { return e.text }
	}
	e.toggle = func(*Window, *App) { e.open = !e.open; s.changed(s) }
	n := len(s.entries)
	s.entries = append(s.entries, e)
	s.list.Splice(n, n, 1)
}

// endsAnswer reports whether an entry is the last one of a complete reply with text.
func (s *Session) endsAnswer(i int) bool {
	if last := i == len(s.entries)-1; last && s.running() || !last && s.entries[i+1].kind != userEntry {
		return false
	}
	for ; i >= 0 && s.entries[i].kind != userEntry; i-- {
		if s.entries[i].hasText() {
			return true
		}
	}
	return false
}

func (e *entry) hasText() bool { return e.kind == textEntry && strings.TrimSpace(e.text) != "" }

// answer returns the texts of the reply that ends with an entry, without the tools.
func (s *Session) answer(last *entry) string {
	var texts []string
	for i := slices.Index(s.entries, last); i >= 0 && s.entries[i].kind != userEntry; i-- {
		if e := s.entries[i]; e.hasText() {
			texts = append(texts, strings.Trim(e.text, "\r\n"))
		}
	}
	slices.Reverse(texts)
	return strings.Join(texts, "\n\n")
}

// markdown returns the document of a message of the agent.
func (e *entry) markdown() *markdown.Document {
	if e.document == nil {
		e.document = markdown.New()
		e.document.OnLink(func(url string, _ *Window, cx *App) {
			if opens(url) {
				_ = cx.OpenURL(url)
			}
		})
	}
	if e.growing {
		e.document.Stream(e.text)
	} else {
		e.document.Set(e.text)
	}
	return e.document
}

// opens reports whether an address in the text of an agent may be opened. Others can
// start programs.
func opens(address string) bool {
	u, err := url.Parse(address)
	return err == nil && slices.Contains([]string{"https", "http", "mailto"}, u.Scheme)
}

// examples returns the sessions at the start of the demo.
func examples(cx *App, changed func(*Session)) []*Session {
	fix := newSession("Fix the Telex input", cx, changed)
	fix.add(&entry{kind: userEntry, text: "Gõ “vietje” bị mất dấu. Can you find out why?"})
	fix.add(&entry{kind: toolEntry, tool: Tool{Name: "Search", Target: "func compose", Output: searchOutput, Done: true}})
	fix.add(&entry{kind: toolEntry, tool: Tool{Name: "Read", Target: "telex/compose.go", Output: composeOld, Done: true}})
	fix.add(&entry{kind: textEntry, text: explanation})
	fix.review = newReview(exampleChanges())
	fix.add(&entry{kind: changesEntry, review: fix.review})
	fix.add(&entry{kind: textEntry, text: closing})

	long := newSession("A conversation with 2,000 messages", cx, changed)
	answers := []string{
		"Yes. The list builds only the rows near the view, so the number of messages does not matter.",
		"Three things help:\n\n1. Measure *once*.\n2. Keep what did not change.\n3. Draw nothing while nothing happens.\n",
		"Tiếng Việt, 日本語, and emoji 👋🏽 stand in the same line without a gap.",
		"```go\nfor i := range rows {\n\tdraw(rows[i])\n}\n```\n\nThat is all of it.",
		"> Performance is a feature.\n\nThe frame has **8 ms** on a display with 120 Hz.",
	}
	for i := range 1000 {
		long.add(&entry{kind: userEntry, text: fmt.Sprintf("Question %d: how does this stay fast?", i+1)})
		long.add(&entry{kind: textEntry, text: answers[i%len(answers)]})
	}
	return []*Session{fix, long, newSession("Plan the release", cx, changed), newSession("Viết tài liệu", cx, changed)}
}
