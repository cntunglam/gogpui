// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Parts are translated from GPUI's key_dispatch.rs and keymap.rs and changed.

package gpui

import (
	"slices"
	"weak"

	"github.com/cntunglam/gogpui/pkg/platform"
)

// Action is a request to do something, such as a value of a struct type Save. Its
// type names the action and its fields are the arguments.
type Action any

// Actions that every window handles. Tab and Shift-Tab are bound to the first two.
type (
	FocusNext struct{}
	FocusPrev struct{}
	Quit      struct{}
)

// KeyBinding connects a key combination to an action.
type KeyBinding struct {
	key     string
	mods    platform.Modifiers
	action  Action
	context *predicate // nil matches everywhere
	first   bool       // goes before bindings that match everywhere
	err     error
	from    *Subscription // of the call of BindKeys, or nil
}

// Bind returns a binding for keys such as "cmd-shift-p"; see ParseKey. context
// limits it to elements inside a matching KeyContext:
//
//	Editor                    the name of a context
//	mode == full, mode != x   a value
//	Workspace > Editor        an Editor inside a Workspace
//	!Menu && (List || Tree)   combinations
//
// ! binds the tightest, followed by == and !=, &&, ||, and > as the loosest. The
// empty context matches everywhere.
func Bind(keys string, a Action, context string) KeyBinding {
	e, err := ParseKey(keys)
	b := KeyBinding{key: e.Key, mods: e.Modifiers, action: a, err: err}
	if context != "" && err == nil {
		b.context, b.err = parsePredicate(context)
	}
	return b
}

// BeforeGlobal returns the binding with precedence over those with the empty context. It
// is for something open, such as a dialog, that takes a key from the rest of the app. A
// default binding then takes its place by context among those of the app.
func (b KeyBinding) BeforeGlobal() KeyBinding {
	b.first = true
	return b
}

// BindKeys adds bindings. If several match a key, the one whose context is the
// nearest to the focus runs, and among those the one added last. The empty context counts
// as the nearest; see BeforeGlobal. It panics on a malformed key or context.
//
// The bindings belong to the application, not to a window or view, and last until Cancel
// is called on the result. Call it once, such as in the function given to Run.
func (a *App) BindKeys(bindings ...KeyBinding) *Subscription {
	a.check()
	mustBind(bindings)
	s := &Subscription{app: weak.Make(a)}
	s.remove = func(a *App) {
		a.bindings = slices.DeleteFunc(a.bindings, func(b KeyBinding) bool { return b.from == s })
		a.keysChanged()
	}
	for _, b := range bindings {
		b.from = s
		a.bindings = append(a.bindings, b)
	}
	a.keysChanged()
	return s
}

// BindDefaultKeys adds the bindings that a component comes with. Any matching
// binding from BindKeys takes precedence over them, except as BeforeGlobal says. Only the
// first call for each owner, such as an import path, has an effect.
func (a *App) BindDefaultKeys(owner string, bindings ...KeyBinding) {
	a.check()
	mustBind(bindings)
	if a.keyOwners[owner] {
		return
	}
	if a.keyOwners == nil {
		a.keyOwners = map[string]bool{}
	}
	a.keyOwners[owner] = true
	a.defaultKeys = append(a.defaultKeys, bindings...)
	a.keysChanged()
}

func mustBind(bindings []KeyBinding) {
	for _, b := range bindings {
		if b.err != nil {
			panic(b.err.Error())
		}
	}
}

var defaultBindings = []KeyBinding{Bind("tab", FocusNext{}, ""), Bind("shift-tab", FocusPrev{}, "")}

// actionsFor returns the actions bound to a key, the most specific first.
func (a *App) actionsFor(e platform.KeyEvent, contexts []keyContext) (actions []Action) {
	actions = appendActions(actions, a.bindings, a.defaultKeys, false, e, contexts)
	actions = appendActions(actions, a.defaultKeys, nil, true, e, contexts)
	return appendActions(actions, defaultBindings, nil, false, e, contexts)
}

// appendActions appends the actions of bindings, together with those of defaults that go
// before global ones. rest leaves such bindings out of the first.
func appendActions(actions []Action, bindings, defaults []KeyBinding, rest bool, e platform.KeyEvent, contexts []keyContext) []Action {
	type match struct {
		depth  int
		action Action
	}
	var found []match
	everywhere := 2 * len(contexts) // depths are doubled, which leaves places between them
	add := func(b *KeyBinding) {
		if b.key != e.Key || b.mods != e.Modifiers {
			return
		}
		depth := -1
		if b.context != nil {
			if depth = 2 * b.context.depth(contexts); depth < 0 {
				return
			}
			if b.first {
				everywhere = min(everywhere, depth-1)
			}
		}
		found = append(found, match{depth, b.action})
	}
	for i := len(bindings) - 1; i >= 0; i-- {
		if !rest || !bindings[i].first {
			add(&bindings[i])
		}
	}
	for i := len(defaults) - 1; i >= 0; i-- {
		if defaults[i].first {
			add(&defaults[i])
		}
	}
	for i := range found {
		if found[i].depth < 0 {
			found[i].depth = everywhere
		}
	}
	slices.SortStableFunc(found, func(x, y match) int { return y.depth - x.depth })
	for _, m := range found {
		actions = append(actions, m.action)
	}
	return actions
}

type actionHandler interface {
	handles(a Action) bool
	run(a Action, w *Window, cx *App) (ran bool)
}

// appAction is a handler of the application.
type appAction struct {
	actionHandler
	ended bool
}

type actionFunc[A any] func(A, *Window, *App)

func (f actionFunc[A]) handles(a Action) bool { _, ok := a.(A); return ok }

func (f actionFunc[A]) run(a Action, w *Window, cx *App) bool {
	v, ok := a.(A)
	if ok {
		cx.propagate = false
		f(v, w, cx)
	}
	return ok
}

// OnAction calls f for actions of type A while the focus is on the element or
// inside it. The action goes no further unless f calls Propagate.
func (d *DivElement) OnAction[A any](f func(a A, w *Window, cx *App)) *DivElement {
	a := d.interactive()
	a.actions = append(a.actions, actionFunc[A](f))
	return d
}

// KeyContext describes the element and its content for key bindings. It has
// names and pairs, such as "Editor mode=full". It panics on a malformed text.
func (d *DivElement) KeyContext(s string) *DivElement {
	d.interactive().keyContext = keyContextOf(s)
	return d
}

// OnKeyDown calls f for keys that no binding used while the focus is on the
// element or inside it. StopPropagation keeps the key from outer elements and
// from the focused text field.
func (d *DivElement) OnKeyDown(f func(e KeyEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onKeyDown, 0, f)
}

// OnKeyUp calls f when a key is released while the focus is on the element or
// inside it.
func (d *DivElement) OnKeyUp(f func(e KeyEvent, w *Window, cx *App)) *DivElement {
	return d.handle(onKeyUp, 0, f)
}

// dispatchNode is an element that takes part in the dispatch of keys, or a row of a
// list.
type dispatchNode struct {
	parent int32
	focus  uint64
	div    *DivElement // nil for a row
}

// focusPath returns the elements from the focused one outwards. Without a focused
// element it holds the outermost one.
func (w *Window) focusPath() []*DivElement {
	f := w.shown
	if len(f.nodes) == 0 {
		return nil
	}
	at := int32(0)
	if w.focus != 0 {
		if i := f.nodeOf(w.focus); i >= 0 {
			at = i
		}
	}
	path := w.path[:0]
	for ; at >= 0; at = f.nodes[at].parent {
		if d := f.nodes[at].div; d != nil {
			path = append(path, d)
		}
	}
	w.path = nil // a handler may dispatch another action
	return path
}

func (f *frame) nodeOf(focus uint64) int32 {
	return int32(slices.IndexFunc(f.nodes, func(n dispatchNode) bool { return n.focus == focus }))
}

// DispatchAction runs the handler of an action that is nearest to the focus.
func (w *Window) DispatchAction(action Action) {
	w.app.check()
	if w.closed {
		return
	}
	a := w.app
	outer := a.propagate
	a.propagate = true
	path := w.focusPath()
	w.runAction(path, action)
	w.path, a.propagate = path, outer
}

// runAction calls the handlers on a path until one keeps the action. It reports
// whether the shown frame is still the same.
func (w *Window) runAction(path []*DivElement, action Action) bool {
	a, id := w.app, w.shown.id
	for _, d := range path {
		if d.act == nil {
			continue
		}
		for i := len(d.act.actions) - 1; i >= 0; i-- {
			ran := d.act.actions[i].run(action, w, a)
			if !w.live(id) {
				return false
			}
			if ran && !a.propagate {
				return true
			}
		}
	}
	if a.runAction(action) || !w.live(id) {
		return w.live(id)
	}
	switch action.(type) {
	case FocusNext:
		w.FocusNext()
	case FocusPrev:
		w.FocusPrev()
	default:
		return true
	}
	a.propagate = false
	return true
}

// runForKey runs the action of a key. It reports whether the key is used, and
// remembers an action that is not.
func (w *Window) runForKey(path []*DivElement, action Action) (used bool) {
	if !w.runAction(path, action) || !w.app.propagate {
		return true
	}
	w.app.passedOn = append(w.app.passedOn, action)
	return false
}

// keyEvent runs bindings, then the key handlers of the elements around the
// focus. A key that remains goes to the focused text field.
func (w *Window) keyEvent(e KeyEvent) (handled bool) {
	a := w.app
	outer, path := a.propagate, w.focusPath()
	a.propagate, w.defaultPrevented = true, false
	defer func() { w.path, a.propagate = path[:0], outer }()
	pressed := w.pressedKey
	w.pressedKey = ""

	kind := onKeyUp
	if e.Down {
		kind = onKeyDown
		n := w.nativeByFocus(w.focus)
		tried := n != nil && n.id == w.nativeFocus && w.reservedRan
		w.reservedRan = false
		if !tried {
			w.app.passedOn = nil
		}
		for _, action := range a.actionsFor(e, contextsOf(path)) {
			if tried && n.reserves(action) {
				continue
			}
			if w.runForKey(path, action) {
				return true
			}
		}
	}
	for _, d := range path {
		if d.act == nil {
			continue
		}
		if !call(d, kind, 0, e, w, a) || !a.propagate {
			return true
		}
	}
	if w.defaultPrevented || e.Modifiers != 0 || e.Key != "enter" && e.Key != "space" || w.InputHandler() != nil {
		return false
	}
	target := path[:min(len(path), 1)]
	if len(target) == 0 || target[0].act == nil || w.focus == 0 || target[0].act.focus.id != w.focus || !target[0].has(onClick) {
		return false
	}
	switch {
	case e.Down && (!e.Repeat || pressed == e.Key):
		w.pressedKey = e.Key
	case !e.Down && pressed == e.Key:
		d := target[0]
		b := d.hitbox.in(w).bounds
		call(d, onClick, 0, ClickEvent{Position: center(b), Count: 1, Keyboard: true}, w, a)
	}
	return true
}

// contextsOf returns the key contexts of a path, outermost first.
func contextsOf(path []*DivElement) []keyContext {
	var out []keyContext
	for _, d := range slices.Backward(path) {
		if d.act != nil && len(d.act.keyContext) > 0 {
			out = append(out, d.act.keyContext)
		}
	}
	return out
}
