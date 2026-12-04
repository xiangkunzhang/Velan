//go:build windows

package imageloader

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"sync"
	"syscall"
	"unsafe"

	_ "golang.org/x/image/webp"
	"golang.org/x/sys/windows"
)

var (
	modOle32         = windows.NewLazySystemDLL("ole32.dll")
	modShlwapi       = windows.NewLazySystemDLL("shlwapi.dll")
	modWindowscodecs = windows.NewLazySystemDLL("windowscodecs.dll")

	procCoCreateInstance      = modOle32.NewProc("CoCreateInstance")
	procSHCreateMemStream     = modShlwapi.NewProc("SHCreateMemStream")
	procWICConvertBitmapSrc   = modWindowscodecs.NewProc("WICConvertBitmapSource")
	wicInitOnce               sync.Once
	wicInitErr                error
	clsidWICImagingFactory    = windows.GUID{Data1: 0xcacaf262, Data2: 0x9370, Data3: 0x4615, Data4: [8]byte{0xa1, 0x3b, 0x9f, 0x55, 0x39, 0xda, 0x4c, 0x0a}}
	iidIWICImagingFactory     = windows.GUID{Data1: 0xec5ec8a9, Data2: 0xc395, Data3: 0x4314, Data4: [8]byte{0x9c, 0x77, 0x54, 0xd7, 0xa9, 0x35, 0xff, 0x70}}
	guidWICPixelFormat32bppBG = windows.GUID{Data1: 0x6fddc324, Data2: 0x4e03, Data3: 0x4bfe, Data4: [8]byte{0xb1, 0x85, 0x3d, 0x77, 0x76, 0x8d, 0xc9, 0x0f}}
)

func initWIC() error {
	wicInitOnce.Do(func() {
		for _, p := range []*windows.LazyProc{procCoCreateInstance, procSHCreateMemStream, procWICConvertBitmapSrc} {
			if err := p.Find(); err != nil {
				wicInitErr = err
				return
			}
		}
	})
	return wicInitErr
}

// decodeAndScalePlatform decodes JPEG/PNG/GIF/WebP via Go first and falls back to
// Windows Imaging Component (WIC) for HEIC/HEIF/AVIF without CGO.
func decodeAndScalePlatform(data []byte, maxWidth int) (image.Image, error) {
	if len(data) == 0 {
		return nil, errors.New("empty image data")
	}
	if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		return img, nil
	}
	return decodeWIC(data, maxWidth)
}

func decodeWIC(data []byte, maxWidth int) (image.Image, error) {
	if err := initWIC(); err != nil {
		return nil, err
	}

	const rpcEChangedMode = 0x80010106
	coErr := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	if coErr != nil && !errors.Is(coErr, syscall.Errno(rpcEChangedMode)) {
		return nil, fmt.Errorf("CoInitializeEx: %w", coErr)
	}
	if coErr == nil {
		defer windows.CoUninitialize()
	}

	const clsctxInprocServer = 1
	var factory uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidWICImagingFactory)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIWICImagingFactory)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if hrFailed(hr) || factory == 0 {
		return nil, fmt.Errorf("CoCreateInstance(WICImagingFactory) failed: %#08x", uint32(hr))
	}
	defer comRelease(factory)

	stream, _, _ := procSHCreateMemStream.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	if stream == 0 {
		return nil, errors.New("SHCreateMemStream failed")
	}
	defer comRelease(stream)

	// IWICImagingFactory::CreateDecoderFromStream (slot 4)
	var decoder uintptr
	if hr = comCall(factory, 4, stream, 0, 0, uintptr(unsafe.Pointer(&decoder))); hrFailed(hr) || decoder == 0 {
		return nil, fmt.Errorf("WIC CreateDecoderFromStream failed: %#08x", uint32(hr))
	}
	defer comRelease(decoder)

	// IWICBitmapDecoder::GetFrame (slot 13)
	var frame uintptr
	if hr = comCall(decoder, 13, 0, uintptr(unsafe.Pointer(&frame))); hrFailed(hr) || frame == 0 {
		return nil, fmt.Errorf("WIC GetFrame failed: %#08x", uint32(hr))
	}
	defer comRelease(frame)

	// IWICBitmapSource::GetSize (slot 3)
	var fw, fh uint32
	if hr = comCall(frame, 3, uintptr(unsafe.Pointer(&fw)), uintptr(unsafe.Pointer(&fh))); hrFailed(hr) || fw == 0 || fh == 0 {
		return nil, fmt.Errorf("WIC GetSize failed: %#08x", uint32(hr))
	}

	w, h := int(fw), int(fh)
	src := frame
	if maxWidth > 0 {
		limit := maxWidth * 2
		if w > limit || h > limit {
			if w >= h {
				h = max(1, h*limit/w)
				w = limit
			} else {
				w = max(1, w*limit/h)
				h = limit
			}
			// IWICImagingFactory::CreateBitmapScaler (slot 11)
			var scaler uintptr
			if hr = comCall(factory, 11, uintptr(unsafe.Pointer(&scaler))); !hrFailed(hr) && scaler != 0 {
				defer comRelease(scaler)
				// IWICBitmapScaler::Initialize (slot 8), WICBitmapInterpolationModeFant = 3
				if hr = comCall(scaler, 8, frame, uintptr(w), uintptr(h), 3); !hrFailed(hr) {
					src = scaler
				} else {
					w, h = int(fw), int(fh)
				}
			} else {
				w, h = int(fw), int(fh)
			}
		}
	}

	var bgra uintptr
	hr, _, _ = procWICConvertBitmapSrc.Call(
		uintptr(unsafe.Pointer(&guidWICPixelFormat32bppBG)),
		src,
		uintptr(unsafe.Pointer(&bgra)),
	)
	if hrFailed(hr) || bgra == 0 {
		return nil, fmt.Errorf("WICConvertBitmapSource failed: %#08x", uint32(hr))
	}
	defer comRelease(bgra)

	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	// IWICBitmapSource::CopyPixels (slot 7)
	if hr = comCall(bgra, 7, 0, uintptr(rgba.Stride), uintptr(len(rgba.Pix)), uintptr(unsafe.Pointer(&rgba.Pix[0]))); hrFailed(hr) {
		return nil, fmt.Errorf("WIC CopyPixels failed: %#08x", uint32(hr))
	}

	// Convert BGRA (WIC) -> RGBA (image.RGBA) in-place.
	for i := 0; i+3 < len(rgba.Pix); i += 4 {
		rgba.Pix[i], rgba.Pix[i+2] = rgba.Pix[i+2], rgba.Pix[i]
	}
	return rgba, nil
}

func hrFailed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func ptrAt(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(ptrAt(obj))
	fn := *(*uintptr)(unsafe.Add(ptrAt(vtbl), slot*int(unsafe.Sizeof(uintptr(0)))))
	var a [16]uintptr
	a[0] = obj
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:n+1]...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}
