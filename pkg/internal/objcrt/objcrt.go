//go:build darwin

// Package objcrt holds the Objective-C runtime helpers shared by the macOS packages.
package objcrt

import (
	"reflect"
	"runtime"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// NSNotFound marks a missing position in a range.
const NSNotFound = 1<<63 - 1

const utf8Encoding uint = 4 // NSUTF8StringEncoding

type (
	NSRange struct{ Location, Length uint }
	CGPoint struct{ X, Y float64 }
	CGSize  struct{ W, H float64 }
	CGRect  struct{ X, Y, W, H float64 }
)

var (
	msgSend, msgSendSuper, msgSendSuperStret uintptr
	poolPush                                 func() uintptr
	poolPop                                  func(uintptr)

	// StringFromSelector returns a selector's name as an NSString.
	StringFromSelector func(objc.SEL) objc.ID

	loaded, selectors sync.Map
)

func init() {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	msgSend = symbol(lib, "objc_msgSend")
	msgSendSuper = symbol(lib, "objc_msgSendSuper")
	if runtime.GOARCH == "amd64" {
		msgSendSuperStret = symbol(lib, "objc_msgSendSuper_stret")
	}
	purego.RegisterLibFunc(&poolPush, lib, "objc_autoreleasePoolPush")
	purego.RegisterLibFunc(&poolPop, lib, "objc_autoreleasePoolPop")
	Load("Foundation")
	purego.RegisterLibFunc(&StringFromSelector, purego.RTLD_DEFAULT, "NSStringFromSelector")
}

func symbol(lib uintptr, name string) uintptr {
	p, err := purego.Dlsym(lib, name)
	if err != nil {
		panic(err)
	}
	return p
}

// Load makes the classes and functions of system frameworks available.
// It panics if one is missing.
func Load(frameworks ...string) {
	for _, f := range frameworks {
		if _, ok := loaded.Load(f); ok {
			continue
		}
		path := "/System/Library/Frameworks/" + f + ".framework/" + f
		if _, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
			panic("objcrt: cannot load " + f + ": " + err.Error())
		}
		loaded.Store(f, true)
	}
}

// Sel returns the selector with the given name.
func Sel(name string) objc.SEL {
	if s, ok := selectors.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selectors.Store(name, s)
	return s
}

// Class returns a class as a message receiver. It panics if the class is missing.
func Class(name string) objc.ID {
	c := objc.GetClass(name)
	if c == 0 {
		panic("objcrt: no class " + name)
	}
	return objc.ID(c)
}

// Constant returns the object in a framework's exported constant, such as an
// NSString key. It panics if the constant is missing.
func Constant(name string) objc.ID {
	p := symbol(purego.RTLD_DEFAULT, name)
	return **(**objc.ID)(unsafe.Pointer(&p))
}

// NSString returns an autoreleased copy of s. Each invalid byte becomes U+FFFD.
func NSString(s string) objc.ID {
	if !utf8.ValidString(s) {
		s = string([]rune(s))
	}
	str := Class("NSString").Send(Sel("alloc")).
		Send(Sel("initWithBytes:length:encoding:"), unsafe.StringData(s+"\x00"), uint(len(s)), utf8Encoding)
	return str.Send(Sel("autorelease"))
}

// GoString copies an NSString or NSAttributedString. A nil id gives "".
func GoString(id objc.ID) string {
	if id == 0 {
		return ""
	}
	if objc.Send[bool](id, Sel("isKindOfClass:"), Class("NSAttributedString")) {
		id = id.Send(Sel("string"))
	}
	n := objc.Send[uint](id, Sel("lengthOfBytesUsingEncoding:"), utf8Encoding)
	p := objc.Send[*byte](id, Sel("UTF8String"))
	if n != 0 && p != nil {
		return string(unsafe.Slice(p, n))
	}
	// Strings with half a surrogate pair have no UTF-8 form.
	units := make([]uint16, objc.Send[uint](id, Sel("length")))
	if len(units) == 0 {
		return ""
	}
	id.Send(Sel("getCharacters:range:"), &units[0], NSRange{Length: uint(len(units))})
	return string(utf16.Decode(units))
}

// Pool runs f and then releases the objects autoreleased during it.
func Pool(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := poolPush()
	defer poolPop(p)
	f()
}

type objcSuper struct {
	receiver objc.ID
	class    objc.Class
}

// SendSuper calls the implementation of sel in super. Use it for every super
// call: AppKit may replace an object's runtime class with a hidden subclass, so
// super cannot be derived from the object. On Intel, T needs the _stret entry
// point when it is a struct larger than 16 bytes.
func SendSuper[T any](id objc.ID, super objc.Class, sel objc.SEL, args ...any) T {
	entry := msgSendSuper
	if t := reflect.TypeFor[T](); runtime.GOARCH == "amd64" && t.Kind() == reflect.Struct && t.Size() > 16 {
		entry = msgSendSuperStret
	}
	var fn func(s *objcSuper, sel objc.SEL, args ...any) T
	purego.RegisterFunc(&fn, entry)
	return fn(&objcSuper{id, super}, sel, args...)
}

// Caller sends messages whose arguments and result are integers or pointers,
// without allocating. Each Caller belongs to one goroutine at a time.
type Caller struct{ words [15]uintptr }

// NewCaller returns a Caller.
func NewCaller() *Caller { return new(Caller) }

// Send calls sel on id. Pass at most 13 arguments. An argument written as
// uintptr(unsafe.Pointer(p)) stays valid during the call.
//
//go:uintptrescapes
func (c *Caller) Send(id objc.ID, sel objc.SEL, args ...uintptr) uintptr {
	if len(args) > len(c.words)-2 {
		panic("objcrt: too many arguments")
	}
	c.words[0], c.words[1] = uintptr(id), uintptr(sel)
	n := 2 + copy(c.words[2:], args)
	r, _, _ := purego.SyscallN(msgSend, c.words[:n]...)
	return r
}
