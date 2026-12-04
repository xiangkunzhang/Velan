//go:build windows

package surface

import (
	"errors"
	"fmt"
	"image"
	"math"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/engine/mpv"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
)

var (
	swWakeups sync.Map
	swCbOnce  sync.Once
	swCbPtr   uintptr
)

func initSWCallback() {
	swCbOnce.Do(func() {
		swCbPtr = syscall.NewCallback(func(ctx uintptr) uintptr {
			if ch, ok := swWakeups.Load(ctx); ok {
				select {
				case ch.(chan struct{}) <- struct{}{}:
				default:
				}
			}
			return 0
		})
	})
}

type winSurface struct {
	mu      sync.Mutex
	api     mpv.RenderAPI
	render  uintptr
	done    chan struct{}
	updates chan struct{}
	visible bool
	targetW int32
	targetH int32

	front  *image.RGBA
	back   *image.RGBA
	dirty  bool
	bmp    *ui.Bitmap
	bmpW   int
	bmpH   int
	closed bool

	onFrame func()
}

func New() VideoSurface { return &winSurface{visible: true} }

func (s *winSurface) OverlayMode() OverlayMode { return OverlayBitmap }

func (s *winSurface) SetOnFrame(fn func()) {
	s.mu.Lock()
	s.onFrame = fn
	s.mu.Unlock()
}

func (s *winSurface) Attach(_ uintptr, engine *mpv.Engine) error {
	if engine == nil || engine.Handle() == 0 {
		return errors.New("surface: invalid mpv engine")
	}
	initSWCallback()

	api := engine.RenderAPI()
	apiType := [...]byte{'s', 'w', 0}
	params := [...]mpv.RenderParam{
		{Kind: 1, Data: unsafe.Pointer(&apiType[0])}, // MPV_RENDER_PARAM_API_TYPE
		{},
	}
	var render uintptr
	rc := api.Create(&render, engine.Handle(), &params[0])
	if rc < 0 || render == 0 {
		return fmt.Errorf("surface: mpv_render_context_create(sw) failed: %d", rc)
	}

	s.mu.Lock()
	s.api = api
	s.render = render
	s.done = make(chan struct{})
	s.updates = make(chan struct{}, 1)
	s.closed = false
	s.mu.Unlock()

	swWakeups.Store(render, s.updates)
	api.Callback(render, swCbPtr, render)
	safego.Go("win-sw-render", nil, s.renderLoop)
	return nil
}

// Reparent is a no-op on Windows because OverlayBitmap renders into a
// window-independent ui.Bitmap; the active host window pulls Bitmap() on frame.
func (s *winSurface) Reparent(_ uintptr) error { return nil }

func (s *winSurface) SetBounds(r ui.Rect, _ float64) {
	w := int32(math.Round(float64(r.W)))
	h := int32(math.Round(float64(r.H)))
	if w <= 0 || h <= 0 {
		return
	}
	if w > 1920 {
		h = int32(float64(h) * 1920 / float64(w))
		w = 1920
	}
	if h > 1080 {
		w = int32(float64(w) * 1080 / float64(h))
		h = 1080
	}
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	s.mu.Lock()
	changed := s.targetW != w || s.targetH != h
	s.targetW, s.targetH = w, h
	ch := s.updates
	s.mu.Unlock()
	if changed && ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *winSurface) Show(visible bool) {
	s.mu.Lock()
	s.visible = visible
	ch := s.updates
	s.mu.Unlock()
	if visible && ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Bitmap returns the latest video frame bitmap on the main UI thread.
func (s *winSurface) Bitmap() *ui.Bitmap {
	s.mu.Lock()
	if s.dirty && s.front != nil {
		w, h := s.front.Bounds().Dx(), s.front.Bounds().Dy()
		if s.bmp == nil || s.bmpW != w || s.bmpH != h {
			s.bmp = ui.NewBitmap(s.front)
			s.bmpW, s.bmpH = w, h
		} else {
			s.bmp.Update(s.front)
		}
		s.dirty = false
	}
	bmp := s.bmp
	s.mu.Unlock()
	return bmp
}

func (s *winSurface) renderLoop() {
	swFmt := [...]byte{'r', 'g', 'b', 'a', 0}
	for {
		select {
		case <-s.done:
			return
		case <-s.updates:
		}

		s.mu.Lock()
		if s.closed || s.render == 0 {
			s.mu.Unlock()
			return
		}
		if !s.visible || s.targetW <= 0 || s.targetH <= 0 {
			s.mu.Unlock()
			continue
		}
		w, h := int(s.targetW), int(s.targetH)
		render := s.render
		api := s.api
		back := s.back
		s.mu.Unlock()

		flags := api.Update(render)
		if (flags & 1) == 0 {
			continue
		}

		if back == nil || back.Bounds().Dx() != w || back.Bounds().Dy() != h {
			back = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		size := [2]int32{int32(w), int32(h)}
		stride := uintptr(w * 4)
		params := [...]mpv.RenderParam{
			{Kind: 17, Data: unsafe.Pointer(&size[0])},     // MPV_RENDER_PARAM_SW_SIZE
			{Kind: 18, Data: unsafe.Pointer(&swFmt[0])},    // MPV_RENDER_PARAM_SW_FORMAT
			{Kind: 19, Data: unsafe.Pointer(&stride)},      // MPV_RENDER_PARAM_SW_STRIDE
			{Kind: 20, Data: unsafe.Pointer(&back.Pix[0])}, // MPV_RENDER_PARAM_SW_POINTER
			{},
		}
		if rc := api.Draw(render, &params[0]); rc < 0 {
			continue
		}

		s.mu.Lock()
		s.back = s.front
		s.front = back
		s.dirty = true
		onFrame := s.onFrame
		s.mu.Unlock()

		if onFrame != nil {
			onFrame()
		} else {
			mygo.RunOnMain(func() {})
		}
	}
}

func (s *winSurface) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	render := s.render
	api := s.api
	done := s.done
	s.render = 0
	s.mu.Unlock()

	if done != nil {
		close(done)
	}
	if render != 0 {
		swWakeups.Delete(render)
		api.Callback(render, 0, 0)
		api.Free(render)
	}
}
