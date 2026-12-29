// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's keymap/context.rs and changed.

package gpui

import (
	"fmt"
	"strings"
	"unicode"
)

// keyContext describes an element for key bindings: names, and keys with values.
type keyContext []contextEntry

type contextEntry struct {
	key, value string
	hasValue   bool
}

func (c keyContext) find(key string) (contextEntry, bool) {
	for _, e := range c {
		if e.key == key {
			return e, true
		}
	}
	return contextEntry{}, false
}

// contextParser reads the languages of KeyContext and of Bind's contexts.
type contextParser struct {
	rest string
	err  error
}

func isIdentifier(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}

func (p *contextParser) skip() { p.rest = strings.TrimLeftFunc(p.rest, unicode.IsSpace) }

func (p *contextParser) fail(want string) {
	if p.err == nil {
		p.err = fmt.Errorf("expected %s before %q", want, p.rest)
	}
	p.rest = ""
}

// accept skips a symbol if it comes next.
func (p *contextParser) accept(symbol string) bool {
	rest, ok := strings.CutPrefix(p.rest, symbol)
	if ok {
		p.rest = rest
		p.skip()
	}
	return ok
}

func (p *contextParser) identifier() string {
	end := strings.IndexFunc(p.rest, func(r rune) bool { return !isIdentifier(r) })
	if end < 0 {
		end = len(p.rest)
	}
	if end == 0 {
		p.fail("a name")
		return ""
	}
	name := p.rest[:end]
	p.rest = p.rest[end:]
	p.skip()
	return name
}

// keyContexts holds the contexts that elements used, by their text. See building.
var keyContexts = map[string]keyContext{}

const maxKeyContexts = 1000

func keyContextOf(s string) keyContext {
	c, ok := keyContexts[s]
	if !ok {
		var err error
		if c, err = parseKeyContext(s); err != nil {
			panic(err.Error())
		}
		if len(keyContexts) == maxKeyContexts {
			clear(keyContexts)
		}
		keyContexts[s] = c
	}
	return c
}

// parseKeyContext reads names and pairs, such as "Editor mode=full".
func parseKeyContext(s string) (keyContext, error) {
	p := contextParser{rest: s}
	p.skip()
	var c keyContext
	for p.rest != "" {
		e := contextEntry{key: p.identifier()}
		if p.err == nil && p.accept("=") {
			e.value, e.hasValue = p.identifier(), true
		}
		c = append(c, e)
	}
	if p.err != nil {
		return nil, fmt.Errorf("gpui: key context %q: %w", s, p.err)
	}
	return c, nil
}

type predicateKind uint8

const (
	predName predicateKind = iota
	predEqual
	predNotEqual
	predNot
	predAnd
	predOr
	predInside
)

// predicate decides whether a binding applies to a path of contexts.
type predicate struct {
	kind        predicateKind
	name, value string
	left, right *predicate // Not uses only left
}

// parsePredicate reads an expression with the operators !, ==, !=, &&, ||, and >,
// from the tightest to the loosest.
func parsePredicate(s string) (*predicate, error) {
	p := contextParser{rest: s}
	p.skip()
	e := p.inside()
	if p.err == nil && p.rest != "" {
		p.fail("an operator")
	}
	if p.err != nil {
		return nil, fmt.Errorf("gpui: binding context %q: %w", s, p.err)
	}
	return e, nil
}

func (p *contextParser) binary(symbol string, kind predicateKind, operand func() *predicate) *predicate {
	left := operand()
	for p.accept(symbol) {
		left = &predicate{kind: kind, left: left, right: operand()}
	}
	return left
}

func (p *contextParser) inside() *predicate { return p.binary(">", predInside, p.or) }
func (p *contextParser) or() *predicate     { return p.binary("||", predOr, p.and) }
func (p *contextParser) and() *predicate    { return p.binary("&&", predAnd, p.unary) }

func (p *contextParser) unary() *predicate {
	switch {
	case p.accept("!"):
		return &predicate{kind: predNot, left: p.unary()}
	case p.accept("("):
		e := p.inside()
		if p.err == nil && !p.accept(")") {
			p.fail("a )")
		}
		return e
	}
	e := &predicate{name: p.identifier()}
	for _, o := range []struct {
		symbol string
		kind   predicateKind
	}{{"==", predEqual}, {"!=", predNotEqual}} {
		if p.err == nil && p.accept(o.symbol) {
			e.kind, e.value = o.kind, p.identifier()
			break
		}
	}
	return e
}

// matches evaluates the predicate for the last of the contexts, which are a part
// of all, outermost first.
func (e *predicate) matches(contexts, all []keyContext) bool {
	if len(contexts) == 0 {
		return false
	}
	entry, ok := contexts[len(contexts)-1].find(e.name)
	switch e.kind {
	case predName:
		return ok
	case predEqual:
		return entry.hasValue && entry.value == e.value
	case predNotEqual:
		return !entry.hasValue || entry.value != e.value
	case predNot:
		for i := range all {
			if e.left.matches(all[:i+1], all) {
				return false
			}
		}
		return true
	case predAnd:
		return e.left.matches(contexts, all) && e.right.matches(contexts, all)
	case predOr:
		return e.left.matches(contexts, all) || e.right.matches(contexts, all)
	}
	for i := range len(contexts) - 1 {
		if e.left.matches(contexts[:i+1], all) {
			return e.right.matches(contexts[i+1:], contexts[i+1:])
		}
	}
	return false
}

// depth returns how many of the contexts the deepest match needs, or -1.
func (e *predicate) depth(contexts []keyContext) int {
	for n := len(contexts); n > 0; n-- {
		if e.matches(contexts[:n], contexts) {
			return n
		}
	}
	return -1
}
