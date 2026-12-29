package gpui

import (
	"reflect"
	"sync"
	"sync/atomic"
)

// arena allocates the elements of one frame and reuses their memory.
type arena struct {
	slabs map[reflect.Type]resetter
	order []resetter
	typ   reflect.Type // the type used last, and its slab
	slab  resetter
}

type resetter interface{ reset() }

const chunkSize = 64

type slab[T any] struct {
	chunks []*[chunkSize]T
	used   int
	clear  func(*T)
}

func (s *slab[T]) reset() {
	for i := range s.used {
		s.clear(&s.chunks[i/chunkSize][i%chunkSize])
	}
	s.used = 0
}

// current is the arena of the frame being built, or nil. The holder of building uses it.
var current *arena

// building lets one application at a time build a frame, for tests that run in parallel.
// It guards current and keyContexts. An application must not draw inside of another one's
// frame: that waits forever, or panics in debug builds.
var building sync.Mutex

// builder is the goroutine that holds building, in debug builds.
var builder atomic.Uint64

// NewElement returns a zero T that lives until the frame after next. It panics
// unless a window is being drawn.
func NewElement[T any]() *T {
	a := current
	if a == nil {
		panic("gpui: elements can be created only while a window is drawn")
	}
	typ := reflect.TypeFor[T]()
	if a.typ != typ {
		r := a.slabs[typ]
		if r == nil {
			if a.slabs == nil {
				a.slabs = map[reflect.Type]resetter{}
			}
			r = &slab[T]{clear: clearFunc[T]()}
			a.slabs[typ] = r
			a.order = append(a.order, r)
		}
		a.typ, a.slab = typ, r
	}
	s := a.slab.(*slab[T])
	if s.used == len(s.chunks)*chunkSize {
		s.chunks = append(s.chunks, new([chunkSize]T))
	}
	e := &s.chunks[s.used/chunkSize][s.used%chunkSize]
	s.used++
	return e
}

func (a *arena) reset() {
	for _, s := range a.order {
		s.reset()
	}
}

// clearFunc returns how to clear an element of type T. The library's containers
// keep the capacity of their slices.
func clearFunc[T any]() func(*T) {
	for _, f := range []any{clearDiv, clearInteractivity, clearAnchored, clearListBody, clearText} {
		if f, ok := f.(func(*T)); ok {
			return f
		}
	}
	return func(e *T) {
		var zero T
		*e = zero
	}
}
