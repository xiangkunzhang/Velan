package player

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/danmaku"
	"github.com/xiangkunzhang/Velan/internal/engine/surface"
)

// MiniStage renders the compact always-on-top mini player window with
// hover-only transport controls and one-click restore to full/main window.
func MiniStage(c *ui.Context, st *PlayerViewState, surf surface.VideoSurface) {
	now := c.Now()
	winW, winH := c.Size()
	if surf != nil {
		surf.SetBounds(ui.Rect{X: 0, Y: 0, W: max(1, winW), H: max(1, winH)}, float64(winH))
		surf.Show(true)
	}

	chrome := st.ChromeVisible(now)
	if chrome && !st.Snap.Paused {
		rem := controlsHideDelay - now.Sub(st.LastActivity)
		if rem > 0 {
			c.After(rem)
		}
	}

	viewport := ui.Box(c.Key("mini-viewport")).Fill().Background(ui.Transparent)
	if px, py, ok := viewport.PointerPosition(); ok {
		st.PointerInside = true
		moved := math.Abs(float64(px-st.LastPointerX)) >= 2 || math.Abs(float64(py-st.LastPointerY)) >= 2
		if moved || py <= 46 || py >= winH-56 {
			st.LastPointerX, st.LastPointerY = px, py
			st.Touch(now)
		}
	} else {
		st.PointerInside = false
	}

	viewport.Children(func() {
		canvas := ui.Box(c.Key("mini-canvas")).Absolute().Fill().Background(ui.Transparent).DragWindow()
		if canvas.DoubleClicked() && st.OnToggleMini != nil {
			st.OnToggleMini()
		} else if canvas.Clicked() {
			st.Touch(now)
			if st.OnTogglePlay != nil {
				st.OnTogglePlay()
			}
		}

		canvas.Children(func() {
			if bs, ok := surf.(surface.BitmapSurface); ok {
				ui.Box(c.Key("mini-bitmap-layer")).Absolute().Fill().PassThrough().Background(ui.Hex("#000000")).Children(func() {
					if bmp := bs.Bitmap(); bmp != nil {
						ui.Image(c, bmp).Fill().Fit(ui.Contain)
					}
				})
			}

			if st.DanmakuSched != nil && st.DanmakuRend != nil && st.DanmakuCfg.Enabled {
				posSec := st.Snap.Position
				if !st.Snap.Paused && !st.SnapAt.IsZero() && st.Snap.Loaded {
					spd := st.Snap.Speed
					if spd <= 0 {
						spd = 1
					}
					posSec += now.Sub(st.SnapAt).Seconds() * spd
				}
				if !st.Snap.Paused {
					vr := danmaku.VideoContentRect(ui.Rect{W: winW, H: winH}, st.Snap.VideoWidth, st.Snap.VideoHeight, st.AspectRatio)
					st.DanmakuSched.Step(posSec, vr.W, vr.H, st.DanmakuCfg, st.DanmakuRend.MakeSprite)
					if len(st.DanmakuSched.Active) > 0 {
						c.Invalidate()
					}
				}
				ui.Box(c.Key("mini-dm-layer")).Absolute().Fill().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
					vr := danmaku.VideoContentRect(r, st.Snap.VideoWidth, st.Snap.VideoHeight, st.AspectRatio)
					danmaku.Draw(p, vr, st.DanmakuSched, posSec, st.DanmakuCfg)
				})
			}

			if st.Session != nil && st.Session.Phase == core.PhaseFailed {
				ui.Column(c).Absolute().Fill().Center().Gap(8).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, "播放失败").FontSize(13).Bold().TextColor(theme.White())
					if ui.PrimaryButton(c.Key("mini-retry"), "重试").Clicked() && st.OnRetry != nil {
						st.OnRetry()
					}
				})
			}
		})

		if chrome {
			bar := c.TitleBar()
			leftPad := max(float32(10), bar.Left+6)
			rightPad := max(float32(10), bar.Right+8)
			ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(38).
				Padding(4, rightPad, 0, leftPad).AlignItems(ui.Center).Gap(6).
				Background(ui.RGBA(10, 12, 16, 0.62)).DragWindow().Children(func() {
				if st.OnToggleMini != nil && pillBtn(c, "mini-restore", "还原", false).Tooltip("还原完整播放窗口").Clicked() {
					st.OnToggleMini()
				}
				ui.Spacer(c)
				if st.OnCloseMini != nil && pillBtn(c, "mini-close", "关闭", false).Tooltip("停止并关闭小窗").Clicked() {
					st.OnCloseMini()
				}
			})

			dur := st.Snap.Duration
			pos := st.Snap.Position
			if st.Seeking {
				pos = st.SeekTarget
			}
			ui.Column(c).Absolute().Bottom(8).Left(10).Right(10).
				Padding(6, 10).Radius(10).Background(ui.RGBA(12, 14, 18, 0.84)).
				Border(1, ui.RGBA(255, 255, 255, 0.12)).Gap(4).Children(func() {
				if dur > 0 {
					val := pos
					sl := ui.Slider(c.Key("mini-seek"), &val, 0, dur).FillWidth()
					if sl.Changed() {
						st.Touch(now)
						st.Seeking = true
						st.SeekTarget = val
					}
					if !sl.Pressed() && st.Seeking {
						st.Seeking = false
						if st.OnSeek != nil {
							st.OnSeek(st.SeekTarget)
						}
					}
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
					if dur > 0 {
						ui.Textf(c, "%s/%s", fmtClock(pos), fmtClock(dur)).
							FontSize(10.5).TextColor(ui.RGBA(255, 255, 255, 0.8)).FontFeatures("tnum")
					}
					ui.Spacer(c)
					hasPrev := st.Session != nil && st.Session.Queue != nil && st.Session.Queue.HasPrev()
					hasNext := st.Session != nil && st.Session.Queue != nil && st.Session.Queue.HasNext()
					prevB := iconBtn(c, "mini-prev", theme.IconPrev, "上一集", false)
					if !hasPrev {
						prevB.Disabled(true)
					}
					if prevB.Clicked() && hasPrev && st.OnPrev != nil {
						st.Touch(now)
						st.OnPrev()
					}
					if pillBtn(c, "mini-b10", "-10s", false).Clicked() && st.OnSeekRel != nil {
						st.Touch(now)
						st.OnSeekRel(-10)
					}
					playIc := theme.IconPause
					if st.Snap.Paused {
						playIc = theme.IconPlay
					}
					if iconBtn(c, "mini-play", playIc, "播放/暂停", false).Clicked() && st.OnTogglePlay != nil {
						st.Touch(now)
						st.OnTogglePlay()
					}
					if pillBtn(c, "mini-f10", "+10s", false).Clicked() && st.OnSeekRel != nil {
						st.Touch(now)
						st.OnSeekRel(10)
					}
					nextB := iconBtn(c, "mini-next", theme.IconNext, "下一集", false)
					if !hasNext {
						nextB.Disabled(true)
					}
					if nextB.Clicked() && hasNext && st.OnNext != nil {
						st.Touch(now)
						st.OnNext()
					}
					ui.Spacer(c)
					if st.OnToggleDanmaku != nil && pillBtn(c, "mini-dm", "弹", st.DanmakuCfg.Enabled).Tooltip("开关弹幕").Clicked() {
						st.Touch(now)
						st.OnToggleDanmaku()
					}
				})
			})
		}
	})

	c.OnShortcut(0, ui.KeySpace, func() {
		st.Touch(c.Now())
		if st.OnTogglePlay != nil {
			st.OnTogglePlay()
		}
	})
	c.OnShortcut(0, ui.KeyLeft, func() {
		st.Touch(c.Now())
		if st.OnSeekRel != nil {
			st.OnSeekRel(-5)
		}
	})
	c.OnShortcut(0, ui.KeyRight, func() {
		st.Touch(c.Now())
		if st.OnSeekRel != nil {
			st.OnSeekRel(5)
		}
	})
	c.OnShortcut(0, ui.KeyEscape, func() {
		if st.OnToggleMini != nil {
			st.OnToggleMini()
		}
	})
}
