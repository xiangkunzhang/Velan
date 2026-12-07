// Package viewer renders the native image viewer page with zoom, pan, rotate,
// and prev/next navigation.
package viewer

import (
	"fmt"
	"image"
	"image/color"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/acrylic"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// State holds the active image and viewport transform state.
type State struct {
	Items    []core.Item
	Index    int
	Loading  bool
	Err      string
	Bitmap   *ui.Bitmap
	RawImage image.Image
	Width    int
	Height   int
	Zoom     float32 // 0 = fit-to-window; >0 = explicit zoom factor
	PanX     float32
	PanY     float32
	Rotation int // 0 | 90 | 180 | 270
	dragging bool
	lastX    float32
	lastY    float32
}

// Actions connects the image viewer back to the app shell.
type Actions struct {
	OnBack func()
	OnPrev func()
	OnNext func()
}

// Clear releases decoded image bitmaps and resets viewport transforms.
func (s *State) Clear() {
	s.Bitmap = nil
	s.RawImage = nil
	s.Width = 0
	s.Height = 0
	s.Zoom = 0
	s.PanX = 0
	s.PanY = 0
	s.Rotation = 0
	s.Err = ""
	s.Loading = false
}

// SetImage assigns a decoded image and resets zoom/pan/rotation.
func (s *State) SetImage(img image.Image) {
	s.Loading = false
	s.Err = ""
	s.RawImage = img
	s.Zoom = 0
	s.PanX = 0
	s.PanY = 0
	s.Rotation = 0
	if img == nil {
		s.Bitmap = nil
		s.Width = 0
		s.Height = 0
		return
	}
	b := img.Bounds()
	s.Width = b.Dx()
	s.Height = b.Dy()
	s.Bitmap = ui.NewBitmap(img)
}

// Rotate90 rotates the current image 90 degrees clockwise.
func (s *State) Rotate90() {
	if s.RawImage == nil {
		return
	}
	s.RawImage = rotateClockwise90(s.RawImage)
	s.Rotation = (s.Rotation + 90) % 360
	b := s.RawImage.Bounds()
	s.Width = b.Dx()
	s.Height = b.Dy()
	s.Bitmap = ui.NewBitmap(s.RawImage)
}

// ZoomBy scales the current zoom level around fitScale (used when Zoom == 0).
func (s *State) ZoomBy(factor, fitScale float32) {
	cur := s.Zoom
	if cur <= 0 {
		cur = fitScale
	}
	if cur <= 0 {
		cur = 1
	}
	next := cur * factor
	if next < 0.1 {
		next = 0.1
	}
	if next > 5.0 {
		next = 5.0
	}
	s.Zoom = next
}

// Page renders the image viewer page.
func Page(c *ui.Context, st *State, act Actions) {
	pal := theme.ResolvePalette(c.Theme(), "")
	winW, winH := c.Size()
	topPad := float32(theme.TitleBarHeight + 8)
	botPad := float32(58)
	viewW := max(float32(100), winW)
	viewH := max(float32(100), winH-topPad-botPad)

	fitScale := float32(1)
	if st.Width > 0 && st.Height > 0 {
		sx := viewW / float32(st.Width)
		sy := viewH / float32(st.Height)
		fitScale = min(sx, sy)
		if fitScale > 1 {
			fitScale = 1
		}
	}

	c.OnShortcut(0, ui.KeyLeft, func() {
		if act.OnPrev != nil {
			act.OnPrev()
		}
	})
	c.OnShortcut(0, ui.KeyRight, func() {
		if act.OnNext != nil {
			act.OnNext()
		}
	})
	c.OnShortcut(0, ui.KeyEscape, func() {
		if act.OnBack != nil {
			act.OnBack()
		}
	})

	ui.Box(c).Fill().Children(func() {
		// Center viewport
		vp := ui.Box(c.Key("img-viewport")).Absolute().Top(topPad).Left(0).Right(0).Bottom(botPad).Clip()
		if st.Zoom > 0 && vp.Pressed() {
			if px, py, ok := vp.PointerPosition(); ok {
				if !st.dragging {
					st.dragging = true
					st.lastX, st.lastY = px, py
				} else {
					st.PanX += px - st.lastX
					st.PanY += py - st.lastY
					st.lastX, st.lastY = px, py
				}
			}
		} else {
			st.dragging = false
		}

		vp.Children(func() {
			switch {
			case st.Loading:
				ui.Column(c).Fill().Center().Gap(8).Children(func() {
					theme.BrandLoader(c, 48, "正在加载图片…", pal.TextMuted, true)
				})
			case st.Err != "":
				ui.Column(c).Fill().Center().Gap(8).Children(func() {
					ui.Text(c, "无法加载图片").FontSize(15).FontWeight(600).TextColor(pal.Text)
					ui.Text(c, st.Err).FontSize(12.5).TextColor(pal.DangerText)
				})
			case st.Bitmap != nil:
				if st.Zoom <= 0 {
					ui.Box(c).Fill().Padding(12, 24).Center().Children(func() {
						ui.Image(c, st.Bitmap).Fill().Fit(ui.Contain)
					})
				} else {
					dw := float32(st.Width) * st.Zoom
					dh := float32(st.Height) * st.Zoom
					left := (viewW-dw)/2 + st.PanX
					top := (viewH-dh)/2 + st.PanY
					ui.Box(c).Absolute().Left(left).Top(top).Size(dw, dh).Children(func() {
						ui.Image(c, st.Bitmap).Fill()
					})
				}
			default:
				ui.Column(c).Fill().Center().Children(func() {
					ui.Text(c, "未选择图片").FontSize(14).TextColor(pal.TextMuted)
				})
			}
		})

		// Top bar
		bar := c.TitleBar()
		leftPad := max(float32(16), bar.Left+12)
		rightPad := max(float32(16), bar.Right+12)
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(theme.TitleBarHeight + 6).
			PassThrough().Material(glass.ScrollEdge{})
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(theme.TitleBarHeight+6).
			Padding(4, rightPad, 0, leftPad).AlignItems(ui.Center).Gap(10).DragWindow().Children(func() {
			backBtn := ui.ButtonBase(c.Key("img-back")).Height(30).Padding(0, 10).Radius(7).Cursor(ui.CursorPointer)
			backBtn.Background(backBtn.AnimateColor("bg", theme.FilledSurface(pal, backBtn.Hovered()),
				ui.Animation{Duration: theme.HoverAnimDuration}))
			backBtn.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Icon(c, theme.IconBack).Size(15, 15).TextColor(pal.Text)
					ui.Text(c, "返回").FontSize(12.5).TextColor(pal.Text)
				})
			})
			if backBtn.Clicked() && act.OnBack != nil {
				act.OnBack()
			}

			title := "图片查看"
			if st.Index >= 0 && st.Index < len(st.Items) {
				title = st.Items[st.Index].Title
			}
			ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(pal.Text).SingleLine().Grow(1).MinWidth(0)

			if st.Width > 0 && st.Height > 0 {
				zoomPct := int(fitScale * 100)
				if st.Zoom > 0 {
					zoomPct = int(st.Zoom * 100)
				}
				ui.Textf(c, "%d×%d · %d%%", st.Width, st.Height, zoomPct).
					FontSize(12).TextColor(pal.TextMuted).FontFeatures("tnum")
			}
			if len(st.Items) > 0 {
				ui.Textf(c, "%d / %d", st.Index+1, len(st.Items)).
					FontSize(12).TextColor(pal.TextMuted).FontFeatures("tnum")
			}
		})

		// Bottom toolbar
		ui.Row(c).Absolute().Bottom(12).Left(0).Right(0).Center().Children(func() {
			acrylic.PopoverSurface(
				ui.Row(c).Padding(6, 12).Radius(12).Gap(8).AlignItems(ui.Center).
					Border(1, pal.Acrylic.HairlineStrong), pal.Acrylic).Children(func() {
				if theme.SecondaryButtonState(c, "img-prev", pal, nil, "上一张", st.Index <= 0) && act.OnPrev != nil {
					act.OnPrev()
				}

				if theme.SecondaryButtonState(c, "img-next", pal, nil, "下一张", st.Index+1 >= len(st.Items)) &&
					act.OnNext != nil {
					act.OnNext()
				}

				if theme.SecondaryButton(c, "img-zoom-out", pal, nil, "−") {
					st.ZoomBy(0.8, fitScale)
				}
				if theme.SecondaryButton(c, "img-fit", pal, nil, "适应") {
					st.Zoom = 0
					st.PanX = 0
					st.PanY = 0
				}
				if theme.SecondaryButton(c, "img-100", pal, nil, "100%") {
					st.Zoom = 1
					st.PanX = 0
					st.PanY = 0
				}
				if theme.SecondaryButton(c, "img-zoom-in", pal, nil, "+") {
					st.ZoomBy(1.25, fitScale)
				}
				if theme.SecondaryButton(c, "img-rotate", pal, nil, fmt.Sprintf("旋转 %d°", st.Rotation)) {
					st.Rotate90()
				}
			})
		})
	})
}

func rotateClockwise90(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			dst.SetNRGBA(h-1-y, x, c)
		}
	}
	return dst
}
