package gpui

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/cntunglam/gogpui/pkg/scene"
)

// ElementID names an element among its siblings. IDs nest: the IDs of its
// ancestors and its own form a path that is unique in the window.
type ElementID struct {
	Name  string
	Index int
}

func (id ElementID) String() string {
	if id.Index == 0 {
		return id.Name
	}
	return id.Name + " " + strconv.Itoa(id.Index)
}

// scope is the position in the tree where elements are requested or painted.
type scope struct {
	named uint64 // hash of the enclosing IDs
	auto  uint64 // the same, followed by the positions of enclosing elements without IDs
	seal  uint64 // auto, followed by the number of siblings at every level
	in    int32  // index in frame.named of the nearest enclosing ID, or -1
	count uint64 // elements without IDs seen in this scope
}

// namedElement is an element with an ID in a frame.
type namedElement struct {
	id     ElementID
	key    uint64 // hash of the path
	parent int32
	gone   bool // belongs to a replaced layout of LayoutSubtree
	bounds scene.Bounds
	role   Role
	label  string
}

const (
	rootHash = 0xcbf29ce484222325
	prime    = 0x100000001b3
	autoMark = 0x9e3779b97f4a7c15
	viewMark = 0xc2b2ae3d27d4eb4f
	partMark = 0x165667b19e3779f9
)

func mix(h, v uint64) uint64 {
	h ^= v
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	h ^= h >> 32
	return h
}

func (id ElementID) hash(parent uint64) uint64 {
	h := uint64(rootHash)
	for i := range len(id.Name) {
		h = (h ^ uint64(id.Name[i])) * prime
	}
	return mix(mix(parent, h), uint64(id.Index)*autoMark)
}

// enter moves into an element with an ID.
func (w *Window) enter(id ElementID) {
	f := w.next
	key := id.hash(w.scope.named)
	f.named = append(f.named, namedElement{id: id, key: key, parent: w.scope.in})
	w.scope = scope{named: key, auto: key, seal: key, in: int32(len(f.named) - 1)}
	if Debug {
		if f.keys == nil {
			f.keys = map[uint64]bool{}
		}
		if f.keys[key] {
			panic(fmt.Sprintf("gpui: two elements have the ID %q", f.path(w.scope.in)))
		}
		f.keys[key] = true
	}
}

// enterPosition moves into an element that is identified by its position.
func (w *Window) enterPosition() {
	w.scope.count++
	position := w.scope.count * autoMark
	w.scope = scope{named: w.scope.named, auto: mix(w.scope.auto, position), seal: mix(w.scope.seal, position), in: w.scope.in}
}

// part returns a scope for elements that are requested apart from the children
// of the present one.
func (w *Window) part() scope {
	w.scope.count++
	mark := w.scope.count * partMark
	return scope{named: w.scope.named, auto: mix(w.scope.auto, mark), seal: mix(w.scope.seal, mark), in: w.scope.in}
}

// positions returns how many children may be identified by their position.
func positions(children []child) (n uint64) {
	for i := range children {
		switch e := children[i].element.(type) {
		case *TextElement:
			continue
		case *DivElement:
			if e.hasID {
				continue
			}
		}
		n++
	}
	return n
}

// WithID calls f, in which elements and state belong to the given ID.
func (w *Window) WithID(id ElementID, f func()) {
	w.mustDraw()
	outer := w.scope
	w.enter(id)
	f()
	w.scope = outer
}

// path returns the IDs that lead to an element, separated by slashes.
func (f *frame) path(i int32) string {
	var parts []string
	for ; i >= 0; i = f.named[i].parent {
		parts = append([]string{f.named[i].id.String()}, parts...)
	}
	return strings.Join(parts, "/")
}

// FindElement returns the bounds, in the last drawn frame, of the element with
// the last of the given IDs. The IDs before it must belong to its ancestors,
// outermost first.
func (w *Window) FindElement(ids ...ElementID) (scene.Bounds, error) {
	w.app.check()
	f, found := w.shown, int32(-1)
	for i := range f.named {
		k := len(ids) - 1
		if k < 0 || f.named[i].gone || f.named[i].id != ids[k] {
			continue
		}
		for at := int32(i); at >= 0 && k >= 0; at = f.named[at].parent {
			if f.named[at].id == ids[k] {
				k--
			}
		}
		if k >= 0 {
			continue
		}
		if found >= 0 {
			return scene.Bounds{}, fmt.Errorf("gpui: %v matches both %q and %q", ids, f.path(found), f.path(int32(i)))
		}
		found = int32(i)
	}
	if found < 0 {
		return scene.Bounds{}, fmt.Errorf("gpui: no element %v", ids)
	}
	return f.named[found].bounds, nil
}

type stateKey struct {
	element uint64
	typ     reflect.Type
}

type stateEntry struct {
	value any // a pointer
	frame uint64
}

// ElementState returns state that stays with an ID while frames contain it. Call
// it while the window is drawn. init makes the first value. If *S has a method
// Dropped(*Window, *App), it is called after a frame without the ID.
func ElementState[S any](w *Window, id ElementID, init func() S) *S {
	w.mustDraw()
	s, isNew := stateAt[S](w, id.hash(w.scope.named))
	if isNew {
		*s = init()
	}
	return s
}

func stateAt[S any](w *Window, element uint64) (s *S, isNew bool) {
	key := stateKey{element, reflect.TypeFor[S]()}
	e := w.states[key]
	if e == nil {
		e, isNew = &stateEntry{value: new(S)}, true
		w.states[key] = e
	}
	if e.frame != w.next.id {
		e.frame = w.next.id
		w.next.states++
	}
	return e.value.(*S), isNew
}

// dropStates forgets state that the frame just drawn did not use.
func (w *Window) dropStates() {
	if len(w.states) == w.shown.states {
		return
	}
	for k, e := range w.states {
		if e.frame != w.shown.id {
			delete(w.states, k)
			if d, ok := e.value.(interface{ Dropped(*Window, *App) }); ok {
				w.app.Dispatch(func(cx *App) { d.Dropped(w, cx) })
			}
		}
	}
}
