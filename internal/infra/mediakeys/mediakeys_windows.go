//go:build windows

package mediakeys

import (
	"sync"
	"syscall"
	"unsafe"
)

// Handlers defines callbacks invoked when system media keys are pressed.
type Handlers struct {
	OnPlay   func()
	OnPause  func()
	OnToggle func()
	OnNext   func()
	OnPrev   func()
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	combase                    = syscall.NewLazyDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")

	iidIUnknown    = guid{0x00000000, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIAgile      = guid{0x94ea2b94, 0xe9cc, 0x49e0, [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
	iidSMTCInterop = guid{0xddb0472d, 0xc911, 0x4a1f, [8]byte{0x86, 0xd9, 0xdc, 0x3d, 0x71, 0xa9, 0x5f, 0x5a}}
	iidSMTC        = guid{0x99fa3ff4, 0x1742, 0x42a6, [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
	// ITypedEventHandler<SystemMediaTransportControls, SystemMediaTransportControlsButtonPressedEventArgs>
	iidButtonPressedHandler = guid{0x0557e996, 0x7b23, 0x5bae, [8]byte{0xaa, 0x81, 0xea, 0x0d, 0x67, 0x11, 0x43, 0xa4}}
)

const (
	roInitMultithreaded = 1

	playbackStatusClosed  = 0
	playbackStatusStopped = 2
	playbackStatusPlaying = 3
	playbackStatusPaused  = 4

	mediaTypeMusic = 1

	smtcBtnPlay     = 0
	smtcBtnPause    = 1
	smtcBtnStop     = 2
	smtcBtnNext     = 6
	smtcBtnPrevious = 7
)

var (
	smtcMu      sync.Mutex
	handlers    Handlers
	boundHWND   uintptr
	smtcObj     *comObject
	updaterObj  *comObject
	musicProps  *comObject
	lastTitle   string
	lastPlaying bool
	lastActive  bool
	handlerObj  *comButtonHandler
)

type comObject struct {
	vtbl *[64]uintptr
}

type comButtonHandler struct {
	vtbl *[4]uintptr
}

var buttonHandlerVtbl = [4]uintptr{
	syscall.NewCallback(handlerQueryInterface),
	syscall.NewCallback(handlerAddRef),
	syscall.NewCallback(handlerRelease),
	syscall.NewCallback(handlerInvoke),
}

func handlerQueryInterface(this uintptr, riid *guid, ppv *uintptr) uintptr {
	if riid != nil && (*riid == iidIUnknown || *riid == iidIAgile || *riid == iidButtonPressedHandler) {
		*ppv = this
		return 0
	}
	if ppv != nil {
		*ppv = 0
	}
	return 0x80004002 // E_NOINTERFACE
}

func handlerAddRef(uintptr) uintptr  { return 1 }
func handlerRelease(uintptr) uintptr { return 1 }

func handlerInvoke(_ uintptr, _ uintptr, args *comObject) uintptr {
	if args == nil {
		return 0
	}
	var btn int32
	hr := comCall(args, 6, uintptr(unsafe.Pointer(&btn)))
	if hr != 0 {
		return 0
	}
	smtcMu.Lock()
	h := handlers
	smtcMu.Unlock()

	switch btn {
	case smtcBtnPlay:
		if h.OnPlay != nil {
			h.OnPlay()
		} else if h.OnToggle != nil {
			h.OnToggle()
		}
	case smtcBtnPause, smtcBtnStop:
		if h.OnPause != nil {
			h.OnPause()
		} else if h.OnToggle != nil {
			h.OnToggle()
		}
	case smtcBtnNext:
		if h.OnNext != nil {
			h.OnNext()
		}
	case smtcBtnPrevious:
		if h.OnPrev != nil {
			h.OnPrev()
		}
	}
	return 0
}

// Init registers media key callbacks for Windows SMTC.
func Init(h Handlers) {
	smtcMu.Lock()
	handlers = h
	hwnd := boundHWND
	smtcMu.Unlock()
	if hwnd != 0 {
		ensureSMTC(hwnd)
	}
}

// SetWindowHandle binds SMTC to the main desktop window HWND.
func SetWindowHandle(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	smtcMu.Lock()
	boundHWND = hwnd
	smtcMu.Unlock()
	ensureSMTC(hwnd)
}

func ensureSMTC(hwnd uintptr) {
	smtcMu.Lock()
	defer smtcMu.Unlock()
	if smtcObj != nil || hwnd == 0 {
		return
	}
	_, _, _ = procRoInitialize.Call(roInitMultithreaded)

	classHStr, err := newHString("Windows.Media.SystemMediaTransportControls")
	if err != nil {
		return
	}
	defer deleteHString(classHStr)

	var factory *comObject
	hr, _, _ := procRoGetActivationFactory.Call(
		classHStr,
		uintptr(unsafe.Pointer(&iidSMTCInterop)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if hr != 0 || factory == nil {
		return
	}
	defer comRelease(factory)

	var smtc *comObject
	if comCall(factory, 6, hwnd, uintptr(unsafe.Pointer(&iidSMTC)), uintptr(unsafe.Pointer(&smtc))) != 0 || smtc == nil {
		return
	}
	smtcObj = smtc

	// Enable Play, Pause, Next, Previous buttons.
	_ = comCall(smtcObj, 14, 1) // put_IsEnabled(true)
	_ = comCall(smtcObj, 16, 1) // put_IsPlayEnabled(true)
	_ = comCall(smtcObj, 18, 1) // put_IsPauseEnabled(true)
	_ = comCall(smtcObj, 28, 1) // put_IsPreviousEnabled(true)
	_ = comCall(smtcObj, 30, 1) // put_IsNextEnabled(true)

	handlerObj = &comButtonHandler{vtbl: &buttonHandlerVtbl}
	var token int64
	_ = comCall(smtcObj, 9, uintptr(unsafe.Pointer(handlerObj)), uintptr(unsafe.Pointer(&token)))

	var upd *comObject
	if comCall(smtcObj, 8, uintptr(unsafe.Pointer(&upd))) == 0 && upd != nil {
		updaterObj = upd
		_ = comCall(updaterObj, 7, mediaTypeMusic)
		var mp *comObject
		if comCall(updaterObj, 12, uintptr(unsafe.Pointer(&mp))) == 0 && mp != nil {
			musicProps = mp
		}
	}
}

// UpdateNowPlaying syncs playback state and track title to Windows SMTC.
func UpdateNowPlaying(title string, active, playing bool, _, _ float64) {
	smtcMu.Lock()
	defer smtcMu.Unlock()
	if smtcObj == nil {
		return
	}
	if active == lastActive && playing == lastPlaying && title == lastTitle {
		return
	}
	lastActive = active
	lastPlaying = playing
	lastTitle = title

	status := uintptr(playbackStatusClosed)
	if active {
		if playing {
			status = playbackStatusPlaying
		} else {
			status = playbackStatusPaused
		}
	}
	_ = comCall(smtcObj, 7, status)

	if updaterObj != nil && musicProps != nil && title != "" {
		if hTitle, err := newHString(title); err == nil {
			_ = comCall(musicProps, 7, hTitle)
			deleteHString(hTitle)
			_ = comCall(updaterObj, 16) // Update()
		}
	}
}

func newHString(s string) (uintptr, error) {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var hs uintptr
	hr, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&hs)),
	)
	if hr != 0 {
		return 0, syscall.Errno(hr)
	}
	return hs, nil
}

func deleteHString(hs uintptr) {
	if hs != 0 {
		_, _, _ = procWindowsDeleteString.Call(hs)
	}
}

func comCall(obj *comObject, slot int, args ...uintptr) uintptr {
	fn := obj.vtbl[slot]
	callArgs := make([]uintptr, 0, 1+len(args))
	callArgs = append(callArgs, uintptr(unsafe.Pointer(obj)))
	callArgs = append(callArgs, args...)
	r1, _, _ := syscall.SyscallN(fn, callArgs...)
	return r1
}

func comRelease(obj *comObject) {
	if obj != nil {
		_ = comCall(obj, 2)
	}
}
