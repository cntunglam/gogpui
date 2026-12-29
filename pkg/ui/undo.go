package ui

import (
	"slices"
	"time"
	"unicode"
)

const (
	pause     = time.Second // ends an undo step
	maxSteps  = 1000
	maxMemory = 8 << 20 // bytes of text in all steps
)

// editKind says how an edit came about, which decides whether it joins the step
// before it.
type editKind uint8

const (
	typed    editKind = iota
	composed          // the first letters of an input method's unfinished text
	revised           // an input method replaced letters that were there already
	deleted
	single // a step of its own
)

type selection struct{ anchor, head int }

// step replaces old with new at an offset.
type step struct {
	at            int
	old, new      []uint16
	before, after selection
	kind          editKind
	last          time.Time // when its last edit was made
	sealed        bool      // later edits start a step of their own
}

func (s *step) end() int { return s.at + len(s.new) }

func (s *step) size() int { return 2*(len(s.old)+len(s.new)) + 128 }

// join makes s do what s and then e do. The text that e replaces has to touch
// the text that s left.
func (s *step) join(e *step) {
	end := e.at + len(e.old)
	if e.at == s.end() && len(e.old) == 0 {
		s.new = append(s.new, e.new...)
	} else {
		left, right := e.old[:max(0, s.at-e.at)], e.old[len(e.old)-max(0, end-s.end()):]
		head, tail := s.new[:max(0, e.at-s.at)], s.new[len(s.new)-max(0, s.end()-end):]
		s.at, s.old, s.new = min(s.at, e.at), slices.Concat(left, s.old, right), slices.Concat(head, e.new, tail)
	}
	s.after, s.last = e.after, e.last
}

// history holds the steps that undo and redo walk through.
type history struct {
	done, undone []step
	memory       int
}

func (h *history) top() *step {
	if len(h.done) == 0 {
		return nil
	}
	return &h.done[len(h.done)-1]
}

// seal keeps later edits out of the last step.
func (h *history) seal() {
	if s := h.top(); s != nil {
		s.sealed = true
	}
}

func (h *history) clear() { *h = history{} }

func (h *history) add(e step) {
	if slices.Equal(e.old, e.new) {
		if s := h.top(); s != nil && !s.sealed {
			s.after = e.after
		}
		return
	}
	for _, s := range h.undone {
		h.memory -= s.size()
	}
	h.undone = nil
	if s := h.top(); s != nil && s.takes(&e) {
		h.memory -= s.size()
		s.join(&e)
		h.memory += s.size()
		// A word that was typed with a pause in it can lie in several steps.
		for e.kind == revised && len(h.done) > 1 {
			previous := &h.done[len(h.done)-2]
			if previous.sealed || s.kind == deleted || e.at >= previous.end() || s.at > previous.end() || s.at+len(s.old) < previous.at {
				break
			}
			h.memory -= previous.size() + s.size()
			previous.join(s)
			h.memory += previous.size()
			h.done = h.done[:len(h.done)-1]
			s = previous
		}
		if slices.Equal(s.old, s.new) {
			h.memory -= s.size()
			h.done = h.done[:len(h.done)-1]
			h.seal()
		}
	} else {
		h.done = append(h.done, e)
		h.memory += e.size()
	}
	drop := 0
	for drop < len(h.done) && (len(h.done)-drop > maxSteps || h.memory > maxMemory) {
		h.memory -= h.done[drop].size()
		drop++
	}
	h.done = slices.Delete(h.done, 0, drop)
}

// takes reports whether e belongs to the same step as s.
func (s *step) takes(e *step) bool {
	if s.sealed || e.kind == single {
		return false
	}
	end := e.at + len(e.old)
	if e.kind == revised {
		return e.at < s.end() && end > s.at || s.kind != deleted && e.at == s.end() && len(e.old) == 0
	}
	if e.last.Sub(s.last) >= pause {
		return false
	}
	if e.kind == deleted {
		if s.kind == deleted {
			return end == s.at || e.at == s.at
		}
		return e.at >= s.at && end <= s.end()
	}
	return s.kind != deleted && e.at == s.end() && len(e.old) == 0 && !startsStep(s, e)
}

// startsStep reports whether the text of e, written after that of s, begins a new
// word. Scripts without spaces have a step for each composition.
func startsStep(s, e *step) bool {
	if len(s.new) == 0 || len(e.new) == 0 {
		return false
	}
	last, first := s.new[len(s.new)-1], rune(e.new[0])
	if unicode.IsSpace(rune(last)) {
		return !unicode.IsSpace(first)
	}
	return e.kind == composed && unicode.In(rune(last), unicode.Han, unicode.Hiragana, unicode.Katakana)
}
