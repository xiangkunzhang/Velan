//go:build darwin

package wakelock

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type platformState struct {
	assertionID uint32
	active      bool
}

var (
	iokitOnce sync.Once
	iokitOK   bool

	ioPMCreate  func(assertionType uintptr, level uint32, reason uintptr, assertionID *uint32) int32
	ioPMRelease func(assertionID uint32) int32

	cfDisplaySleep uintptr
	cfSystemSleep  uintptr
	cfReason       uintptr
)

const kIOPMAssertionLevelOn uint32 = 255

func initIOKit() {
	iokitOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&ioPMCreate, lib, "IOPMAssertionCreateWithName")
		purego.RegisterLibFunc(&ioPMRelease, lib, "IOPMAssertionRelease")

		clsNSString := objc.GetClass("NSString")
		if clsNSString == 0 {
			return
		}
		selAlloc := objc.RegisterName("alloc")
		selInitUTF8 := objc.RegisterName("initWithUTF8String:")

		mkCFStr := func(s string) uintptr {
			b := append([]byte(s), 0)
			obj := objc.ID(clsNSString).Send(selAlloc).Send(selInitUTF8, &b[0])
			return uintptr(obj)
		}
		cfDisplaySleep = mkCFStr("PreventUserIdleDisplaySleep")
		cfSystemSleep = mkCFStr("PreventUserIdleSystemSleep")
		cfReason = mkCFStr("Velan media playback")
		iokitOK = cfDisplaySleep != 0 && cfSystemSleep != 0 && cfReason != 0
	})
}

func applyPlatform(mode Mode, st *platformState) {
	initIOKit()
	if !iokitOK {
		return
	}
	if st.active {
		_ = ioPMRelease(st.assertionID)
		st.assertionID = 0
		st.active = false
	}
	var typ uintptr
	switch mode {
	case ModeDisplay:
		typ = cfDisplaySleep
	case ModeSystem:
		typ = cfSystemSleep
	default:
		return
	}
	var id uint32
	if ioPMCreate(typ, kIOPMAssertionLevelOn, cfReason, &id) == 0 {
		st.assertionID = id
		st.active = true
	}
}
