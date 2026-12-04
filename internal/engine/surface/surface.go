// Package surface abstracts native video surface compositing with MyGo UI.
package surface

import (
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/engine/mpv"
)

type OverlayMode int

const (
	OverlaySameCanvas OverlayMode = iota
	OverlayChildWindow
	OverlayBitmap
)

type VideoSurface interface {
	Attach(window uintptr, engine *mpv.Engine) error
	Reparent(window uintptr) error
	SetBounds(r ui.Rect, windowHeight float64)
	Show(visible bool)
	Close()
	OverlayMode() OverlayMode
}

// BitmapSurface is implemented by surfaces that composite decoded video frames
// directly as a MyGo ui.Bitmap inside the UI scene (e.g. Windows).
type BitmapSurface interface {
	VideoSurface
	Bitmap() *ui.Bitmap
	SetOnFrame(fn func())
}
