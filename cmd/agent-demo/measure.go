//go:build darwin

package main

import (
	"context"
	"flag"
	"fmt"
	"slices"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
)

var measured = flag.String("measure", "", "draw in every frame and report it: chat, diff, or reply")

// measure makes the page scroll a long chat, scroll a long diff, or show a reply that
// never ends, of which the last messages stay.
func (p *page) measure(what string) error {
	var move func()
	switch what {
	case "chat":
		p.open(p.sessions[1])
		move = func() { back(p.current.list, -7) }
	case "diff":
		p.current.review.current, p.changes = 3, true
		move = func() {
			f := p.current.review.files[3]
			for _, c := range []*column{f.new, f.both} { // of which one is shown
				if c == nil {
					continue
				}
				at := c.scroll.Offset() + 7
				if c.scroll.AtEnd() {
					at = 0
				}
				c.scroll.SetOffset(at)
			}
		}
	case "reply":
		s := p.current
		s.agent = func(ctx context.Context, prompt string, emit func(Event) bool) {
			for ctx.Err() == nil {
				runAgent(ctx, prompt, emit)
			}
		}
		s.Submit("Reply without an end")
		move = func() {
			const most = 60
			if n := len(s.entries) - most; n >= most { // the memory stays level
				s.entries = slices.Delete(s.entries, 0, n)
				s.list.Splice(0, n, 0)
			}
		}
	default:
		return fmt.Errorf("unknown -measure %q", what)
	}
	var report demo.Report
	p.tick = func(w *Window) {
		report.Frame(w.Platform())
		move()
		w.Refresh()
	}
	p.redraw()
	return nil
}

// back scrolls towards the start of a list, and begins again at its end.
func back(l ListState, by float32) {
	if l.Top() == (ListOffset{}) {
		l.ScrollToEnd()
		return
	}
	l.ScrollBy(by)
}
