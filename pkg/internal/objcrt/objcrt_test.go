//go:build darwin

package objcrt

import (
	"strconv"
	"testing"
	"unsafe"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
	"github.com/ebitengine/purego/objc"
)

func TestMain(m *testing.M) {
	Load("AppKit")
	maintest.Main(m)
}

var registered int

// register adds a number to name, because a class name can be used only once per process.
func register(t *testing.T, name, super string, methods ...objc.MethodDef) objc.ID {
	t.Helper()
	registered++
	c, err := objc.RegisterClass(name+strconv.Itoa(registered), objc.GetClass(super), nil, nil, methods)
	if err != nil {
		t.Fatal(err)
	}
	return objc.ID(c)
}

func TestStringRoundTrip(t *testing.T) {
	Pool(func() {
		for _, s := range []string{"", "việt đường 👍", "a\x00b"} {
			if got := GoString(NSString(s)); got != s {
				t.Errorf("round trip of %q = %q", s, got)
			}
		}
		if got := GoString(0); got != "" {
			t.Errorf("GoString(nil) = %q", got)
		}
		a := Class("NSAttributedString").Send(Sel("alloc")).Send(Sel("initWithString:"), NSString("chữ"))
		if got := GoString(a); got != "chữ" {
			t.Errorf("attributed string = %q", got)
		}
		a.Send(Sel("release"))
	})
}

func TestStructCallbacks(t *testing.T) {
	var ranges [2]NSRange
	var point CGPoint
	c := register(t, "GoStructView", "NSView",
		objc.MethodDef{Cmd: Sel("takeRange:other:"), Fn: func(_ objc.ID, _ objc.SEL, a, b NSRange) { ranges = [2]NSRange{a, b} }},
		objc.MethodDef{Cmd: Sel("takePoint:"), Fn: func(_ objc.ID, _ objc.SEL, p CGPoint) { point = p }},
		objc.MethodDef{Cmd: Sel("giveRange"), Fn: func(objc.ID, objc.SEL) NSRange { return NSRange{NSNotFound, 5} }},
		objc.MethodDef{Cmd: Sel("giveRect"), Fn: func(objc.ID, objc.SEL) CGRect { return CGRect{1, 2, 3, 4} }},
	)
	maintest.Run(t, func() {
		v := c.Send(Sel("alloc")).Send(Sel("init"))
		defer v.Send(Sel("release"))
		v.Send(Sel("takeRange:other:"), NSRange{1, 2}, NSRange{3, 4})
		v.Send(Sel("takePoint:"), CGPoint{5.5, 6.5})
		if ranges != [2]NSRange{{1, 2}, {3, 4}} || point != (CGPoint{5.5, 6.5}) {
			t.Errorf("arguments = %v %v", ranges, point)
		}
		if r := objc.Send[NSRange](v, Sel("giveRange")); r != (NSRange{NSNotFound, 5}) {
			t.Errorf("range result = %v", r)
		}
		if r := objc.Send[CGRect](v, Sel("giveRect")); r != (CGRect{1, 2, 3, 4}) {
			t.Errorf("rect result = %v", r)
		}
	})
}

func TestMainThread(t *testing.T) {
	maintest.Run(t, func() {
		if !objc.Send[bool](Class("NSThread"), Sel("isMainThread")) {
			t.Error("Run did not use the main thread")
		}
	})
}

func TestPoolReleases(t *testing.T) {
	freed := 0
	c := register(t, "GoPooled", "NSObject", objc.MethodDef{Cmd: Sel("dealloc"), Fn: func(id objc.ID, s objc.SEL) {
		freed++
		SendSuper[objc.ID](id, objc.GetClass("NSObject"), s)
	}})
	maintest.Run(t, func() {
		Pool(func() {
			c.Send(Sel("alloc")).Send(Sel("init")).Send(Sel("autorelease"))
			if freed != 0 {
				t.Error("released before the pool ended")
			}
		})
	})
	if freed != 1 {
		t.Errorf("released %d times, want 1", freed)
	}
}

func TestSendSuper(t *testing.T) {
	freed := 0
	window := register(t, "GoSuperWindow", "NSWindow", objc.MethodDef{Cmd: Sel("dealloc"), Fn: func(id objc.ID, s objc.SEL) {
		freed++
		SendSuper[objc.ID](id, objc.GetClass("NSWindow"), s)
	}})
	observer := register(t, "GoObserver", "NSObject")
	var got CGPoint
	parent := register(t, "GoSuperParent", "NSObject", objc.MethodDef{Cmd: Sel("at:"), Fn: func(_ objc.ID, _ objc.SEL, p CGPoint) CGRect {
		got = p
		return CGRect{p.X, p.Y, 7, 8}
	}})
	registered++
	child, err := objc.RegisterClass("GoSuperChild"+strconv.Itoa(registered), objc.Class(parent), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	maintest.Run(t, func() {
		Pool(func() {
			Class("NSApplication").Send(Sel("sharedApplication"))
			w := objc.Send[objc.ID](window.Send(Sel("alloc")), Sel("initWithContentRect:styleMask:backing:defer:"),
				CGRect{0, 0, 100, 100}, uint(1), uint(2), false)
			w.Send(Sel("setReleasedWhenClosed:"), false)
			o := observer.Send(Sel("alloc")).Send(Sel("init"))
			key := NSString("title")
			w.Send(Sel("addObserver:forKeyPath:options:context:"), o, key, uint(0), uintptr(0))
			w.Send(Sel("removeObserver:forKeyPath:"), o, key)
			w.Send(Sel("release"))
			o.Send(Sel("release"))
		})
		if freed != 1 {
			t.Errorf("window released %d times, want 1", freed)
		}
		c := objc.ID(child).Send(Sel("alloc")).Send(Sel("init"))
		r := SendSuper[CGRect](c, objc.Class(parent), Sel("at:"), CGPoint{3, 4})
		if got != (CGPoint{3, 4}) || r != (CGRect{3, 4, 7, 8}) {
			t.Errorf("super received %v and returned %v", got, r)
		}
		c.Send(Sel("release"))
	})
}

func TestCallerMatchesSend(t *testing.T) {
	s := NSString("abc")
	if got := NewCaller().Send(s, Sel("characterAtIndex:"), 1); got&0xffff != 'b' {
		t.Errorf("characterAtIndex: = %d", got)
	}
}

func BenchmarkCaller(b *testing.B) {
	c, o, hash := NewCaller(), Class("NSObject"), Sel("hash")
	b.ReportAllocs()
	for b.Loop() {
		c.Send(o, hash)
	}
}

func TestBrokenSurrogate(t *testing.T) {
	units := []uint16{'x', 0xD83D, 'y'}
	s := Class("NSString").Send(Sel("alloc")).Send(Sel("initWithCharacters:length:"), &units[0], uint(3))
	defer s.Send(Sel("release"))
	if got := GoString(s); got != "x\uFFFDy" {
		t.Errorf("GoString = %q", got)
	}
}

//go:noinline
func sendLocal(c *Caller, class objc.ID, sel objc.SEL, depth int) byte {
	var pad [64]byte
	pad[depth%64] = 1
	if depth > 0 {
		return sendLocal(c, class, sel, depth-1) + pad[(depth+1)%64]
	}
	local := [4]uint64{1, 2, 3, 4}
	// Nothing else is called first, so the stack may have to grow inside Send.
	d := objc.ID(c.Send(class, sel, uintptr(unsafe.Pointer(&local)), 32))
	return *objc.Send[*byte](d, Sel("bytes"))
}

// Run with GODEBUG=efence=1 to make a stale stack address crash.
func TestCallerKeepsLocals(t *testing.T) {
	c, class, sel := NewCaller(), Class("NSData"), Sel("dataWithBytes:length:")
	for depth := range 400 {
		done := make(chan byte)
		go func() {
			done <- sendLocal(c, class, sel, depth)
		}()
		if b := <-done; b != 1 {
			t.Fatalf("depth %d: Objective-C read %d, want 1", depth, b)
		}
	}
}

func TestInvalidUTF8(t *testing.T) {
	Pool(func() {
		// One mark for each bad byte, as when Go ranges over the string.
		if got := GoString(NSString("a\xff\xfeb")); got != "a\uFFFD\uFFFDb" {
			t.Errorf("round trip = %q", got)
		}
	})
}
