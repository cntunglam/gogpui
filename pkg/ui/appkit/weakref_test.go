//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// weakRef tells whether an object still exists.
type weakRef struct{ slot *objc.ID }

var (
	initWeak, loadWeak func(slot *objc.ID, id objc.ID) objc.ID
	weakSlots          [4096]objc.ID // the runtime keeps their addresses
	usedSlots          int
)

func init() {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&initWeak, lib, "objc_initWeak")
	purego.RegisterLibFunc(&loadWeak, lib, "objc_loadWeakRetained")
}

func newWeakRef(id objc.ID) weakRef {
	slot := &weakSlots[usedSlots]
	usedSlots++
	initWeak(slot, id)
	return weakRef{slot}
}

func (r weakRef) alive() bool {
	id := loadWeak(r.slot, 0)
	if id == 0 {
		return false
	}
	id.Send(objcrt.Sel("release"))
	return true
}

func turnRunLoop() {
	objcrt.Pool(func() {
		date := objcrt.Class("NSDate").Send(objcrt.Sel("dateWithTimeIntervalSinceNow:"), 0.01)
		objcrt.Class("NSRunLoop").Send(objcrt.Sel("currentRunLoop")).Send(objcrt.Sel("runUntilDate:"), date)
	})
}
