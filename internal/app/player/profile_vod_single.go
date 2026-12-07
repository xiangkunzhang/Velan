package player

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/engine/mpv"
)

// VODSingleProfile implements PlayerProfile for local files and single VOD playback.
type VODSingleProfile struct{}

func NewVODSingleProfile() *VODSingleProfile { return &VODSingleProfile{} }

func (p *VODSingleProfile) ID() string { return "vod_single" }

func (p *VODSingleProfile) DrawerWidth() float32 { return 280 }

func (p *VODSingleProfile) TopBar(c *ui.Context, st *PlayerViewState) {
	white := theme.White()
	title := "Velan"
	if st.Session != nil && st.Session.Source != nil && st.Session.Source.Title != "" {
		title = st.Session.Source.Title
	}
	bar := c.TitleBar()
	leftPad := max(float32(16), bar.Left+8)
	rightPad := max(float32(16), bar.Right+12)
	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(theme.TitleBarHeight+8).
		Padding(8, rightPad, 0, leftPad).AlignItems(ui.Center).Gap(10).
		Background(ui.RGBA(10, 12, 16, 0.58)).DragWindow().Children(func() {
		if iconBtn(c, "top-back", theme.IconBack, "返回", false).Clicked() && st.OnBack != nil {
			st.OnBack()
		}
		if st.OnGoHome != nil && iconBtn(c, "top-home", theme.IconHome, "回到主页", false).Clicked() {
			st.OnGoHome()
		}
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(white).SingleLine().Grow(1).MinWidth(0)
		if st.OnToggleWindowMode != nil {
			wmLabel := "单窗"
			if st.WindowMode == "multi" {
				wmLabel = "多窗"
			}
			if pillBtn(c, "top-winmode", wmLabel, st.WindowMode == "multi").Tooltip("切换单窗口 / 多窗口播放模式").Clicked() {
				st.Touch(c.Now())
				st.OnToggleWindowMode()
			}
		}
		if st.OnToggleMini != nil {
			if pillBtn(c, "top-mini", "小窗", st.IsMini).Tooltip("精简置顶小窗").Clicked() {
				st.Touch(c.Now())
				st.OnToggleMini()
			}
		}
		if iconBtn(c, "top-pin", theme.IconPin, "置顶", st.AlwaysOnTop).Clicked() && st.OnTogglePin != nil {
			st.Touch(c.Now())
			st.OnTogglePin()
		}
		if iconBtn(c, "top-list", theme.IconList, "播放列表", st.DrawerOpen).Clicked() {
			st.Touch(c.Now())
			st.DrawerOpen = !st.DrawerOpen
		}
		if iconBtn(c, "top-fs", theme.IconFullscreen, "全屏", st.Fullscreen).Clicked() && st.OnToggleFullscreen != nil {
			st.Touch(c.Now())
			st.OnToggleFullscreen()
		}
	})
}

func (p *VODSingleProfile) BottomBar(c *ui.Context, st *PlayerViewState) {
	renderVODBottomBar(c, st, nil)
}

func renderVODBottomBar(c *ui.Context, st *PlayerViewState, onRandomNext func()) {
	white := theme.White()
	dur := st.Snap.Duration
	pos := st.Snap.Position
	if st.Seeking {
		pos = st.SeekTarget
	}

	ui.Column(c).Absolute().Bottom(14).Left(18).Right(18).
		Padding(10, 14).Radius(12).Background(ui.RGBA(12, 14, 18, 0.84)).
		Border(1, ui.RGBA(255, 255, 255, 0.1)).Gap(8).Children(func() {
		// Seek bar
		if dur > 0 {
			val := pos
			sl := ui.Slider(c.Key("vod-seek"), &val, 0, dur).FillWidth()
			if sl.Changed() {
				st.Touch(c.Now())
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

		// Transport row (left clock, center transport, right tools)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			// Left: time + volume
			ui.Textf(c, "%s / %s", fmtClock(pos), fmtClock(dur)).
				FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.85)).FontFeatures("tnum").Width(105)

			volIcon := theme.IconVolume
			if st.Snap.Muted || st.Snap.Volume <= 0 {
				volIcon = theme.IconMuted
			}
			if iconBtn(c, "mute-btn", volIcon, "静音", st.Snap.Muted).Clicked() && st.OnToggleMute != nil {
				st.Touch(c.Now())
				st.OnToggleMute()
			}
			vol := st.Snap.Volume
			if vsl := ui.Slider(c.Key("vod-vol"), &vol, 0, 100).Width(78); vsl.Changed() && st.OnVolume != nil {
				st.Touch(c.Now())
				st.OnVolume(vol)
			}

			ui.Spacer(c)

			// Center: Prev / -10s / Play-Pause / +10s / Next
			hasPrev := st.Session != nil && st.Session.Queue != nil && st.Session.Queue.HasPrev()
			hasNext := st.Session != nil && st.Session.Queue != nil && st.Session.Queue.HasNext()
			prevB := iconBtn(c, "prev-btn", theme.IconPrev, "上一集", false)
			if !hasPrev {
				prevB.Disabled(true)
			}
			if prevB.Clicked() && hasPrev && st.OnPrev != nil {
				st.Touch(c.Now())
				st.OnPrev()
			}

			back10B := pillBtn(c, "seek-back-10", "-10s", false).Tooltip("快退 10 秒")
			if back10B.Clicked() && st.OnSeekRel != nil {
				st.Touch(c.Now())
				st.OnSeekRel(-10)
			}

			playIc := theme.IconPause
			if st.Snap.Paused {
				playIc = theme.IconPlay
			}
			playB := ui.ButtonBase(c.Key("play-btn")).Size(34, 34).Radius(17).
				Background(white).TextColor(ui.RGB(18, 20, 24)).Center().Cursor(ui.CursorPointer)
			playB.Children(func() {
				ui.Icon(c, playIc).Size(16, 16)
			})
			if playB.Clicked() && st.OnTogglePlay != nil {
				st.Touch(c.Now())
				st.OnTogglePlay()
			}

			fwd10B := pillBtn(c, "seek-fwd-10", "+10s", false).Tooltip("快进 10 秒")
			if fwd10B.Clicked() && st.OnSeekRel != nil {
				st.Touch(c.Now())
				st.OnSeekRel(10)
			}

			nextB := iconBtn(c, "next-btn", theme.IconNext, "下一集", false)
			if !hasNext {
				nextB.Disabled(true)
			}
			if nextB.Clicked() && hasNext && st.OnNext != nil {
				st.Touch(c.Now())
				st.OnNext()
			}

			ui.Spacer(c)

			// Right: Random Next (for series), Speed, Audio, Subtitles, Aspect, Screenshot
			if onRandomNext != nil {
				if pillBtn(c, "random-next-btn", "随机", false).Clicked() {
					st.Touch(c.Now())
					onRandomNext()
				}
			}
			if st.HasSkipKey {
				skipLabel := "片头/尾"
				if st.SkipConfig.Enabled && (st.SkipConfig.IntroSec > 0 || st.SkipConfig.OutroSec > 0) {
					skipLabel = fmt.Sprintf("跳过 %ds/%ds", int(st.SkipConfig.IntroSec), int(st.SkipConfig.OutroSec))
				}
				if pillBtn(c, "skip-btn", skipLabel, st.SkipConfig.Enabled || st.ActiveMenu == "skip").Clicked() {
					st.Touch(c.Now())
					toggleMenu(st, "skip")
				}
			}
			spdLabel := fmt.Sprintf("%.2gx", st.Snap.Speed)
			if st.Snap.Speed <= 0 {
				spdLabel = "1x"
			}
			if pillBtn(c, "speed-btn", spdLabel, st.Snap.Speed != 1.0 && st.Snap.Speed > 0 || st.ActiveMenu == "speed").Clicked() {
				st.Touch(c.Now())
				toggleMenu(st, "speed")
			}
			if iconBtn(c, "audio-btn", theme.IconAudio, "音轨", st.ActiveMenu == "audio").Clicked() {
				st.Touch(c.Now())
				toggleMenu(st, "audio")
			}
			if iconBtn(c, "sub-btn", theme.IconSubtitles, "字幕", st.ActiveMenu == "sub").Clicked() {
				st.Touch(c.Now())
				toggleMenu(st, "sub")
			}
			if pillBtn(c, "dm-btn", "弹", st.DanmakuCfg.Enabled || st.ActiveMenu == "danmaku").Clicked() {
				st.Touch(c.Now())
				toggleMenu(st, "danmaku")
			}
			aspectLabel := "比例"
			if st.AspectRatio != "" && st.AspectRatio != "auto" {
				aspectLabel = st.AspectRatio
			}
			if pillBtn(c, "aspect-btn", aspectLabel, st.ActiveMenu == "aspect").Clicked() {
				st.Touch(c.Now())
				toggleMenu(st, "aspect")
			}
			if iconBtn(c, "shot-btn", theme.IconCamera, "截图", false).Clicked() && st.OnScreenshot != nil {
				st.Touch(c.Now())
				st.OnScreenshot()
			}
		})
	})

	if st.ActiveMenu != "" {
		bottomOff := float32(72)
		if dur > 0 {
			bottomOff = 96
		}
		renderPopupMenuAt(c, st, bottomOff)
	}
}

func (p *VODSingleProfile) SideOrOverlay(c *ui.Context, st *PlayerViewState) {
	white := theme.White()
	ui.Column(c.Key("vod-playlist-drawer")).Width(280).FillHeight().
		Background(ui.Hex("#14161b")).Border(1, ui.RGBA(255, 255, 255, 0.08)).
		Padding(14, 12, 12, 12).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "播放列表").FontSize(14).FontWeight(600).TextColor(white)
			ui.Spacer(c)
			if pillBtn(c, "close-drawer", "收起", false).Clicked() {
				st.DrawerOpen = false
			}
		})
		if st.Session == nil || st.Session.Queue == nil || len(st.Session.Queue.Items) == 0 {
			ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
				ui.Text(c, "当前仅单文件").FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.5))
			})
			return
		}
		q := st.Session.Queue
		ui.List(c, &st.DrawerList, len(q.Items), func(i int) {
			it := q.Items[i]
			active := i == q.Current
			row := ui.ButtonBase(c.Key(fmt.Sprintf("q-%d-%s", i, it.Ref.ID))).
				FillWidth().Height(34).Padding(0, 10).Radius(7).Cursor(ui.CursorPointer)
			if active {
				row.Background(ui.RGBA(90, 150, 230, 0.25))
			} else if row.Hovered() {
				row.Background(ui.RGBA(255, 255, 255, 0.07))
			}
			row.Children(func() {
				ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Textf(c, "%d", i+1).FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.45)).FontFeatures("tnum").Width(22)
					col := ui.RGBA(255, 255, 255, 0.88)
					if active {
						col = ui.Hex("#7cc0ff")
					}
					ui.Text(c, it.Title).FontSize(12.5).TextColor(col).SingleLine().Grow(1).MinWidth(0)
				})
			})
			if row.Clicked() && st.OnJumpQueue != nil {
				st.Touch(c.Now())
				st.OnJumpQueue(i)
			}
		}).Grow(1).FillWidth()
	})
}

func (p *VODSingleProfile) BindShortcuts(c *ui.Context, st *PlayerViewState) {
	touch := func() { st.Touch(c.Now()) }
	canSeek := func() bool {
		if st.Snap.Duration <= 0 {
			return false
		}
		if st.Session != nil && st.Session.Source != nil && st.Session.Source.Live {
			return false
		}
		return true
	}

	// Long-press Right arrow temporarily boosts playback speed to 2.0x.
	now := c.Now()
	if !c.FocusTakesText() && canSeek() && c.Shortcut(0, ui.KeyRight) && c.ShortcutRepeated() {
		if !st.HoldBoostActive {
			prev := st.Snap.Speed
			if prev <= 0 {
				prev = 1.0
			}
			st.HoldBoostActive = true
			st.HoldBoostPrevSpeed = prev
			if st.OnSpeed != nil {
				st.OnSpeed(2.0)
			}
			st.ShowOSD(now, "2.0x 快进中")
		}
		st.HoldBoostUntil = now.Add(220 * time.Millisecond)
		c.After(220 * time.Millisecond)
	} else if st.HoldBoostActive && (!c.KeyDown(ui.KeyRight) || now.After(st.HoldBoostUntil)) {
		prev := st.HoldBoostPrevSpeed
		if prev <= 0 {
			prev = 1.0
		}
		st.HoldBoostActive = false
		if st.OnSpeed != nil {
			st.OnSpeed(prev)
		}
		st.ShowOSD(now, fmt.Sprintf("恢复 %.2gx", prev))
	}

	BindShortcutsFromKeymap(c, st.Shortcuts, map[core.Action]func(){
		core.ActionPlayPause: func() {
			touch()
			if st.OnTogglePlay != nil {
				st.OnTogglePlay()
			}
		},
		core.ActionSeekBack5: func() {
			touch()
			if canSeek() && st.OnSeekRel != nil {
				st.OnSeekRel(-5)
			}
		},
		core.ActionSeekFwd5: func() {
			if st.HoldBoostActive {
				return
			}
			touch()
			if canSeek() && st.OnSeekRel != nil {
				st.OnSeekRel(5)
			}
		},
		core.ActionSeekBack10: func() {
			touch()
			if canSeek() && st.OnSeekRel != nil {
				st.OnSeekRel(-10)
			}
		},
		core.ActionSeekFwd10: func() {
			touch()
			if canSeek() && st.OnSeekRel != nil {
				st.OnSeekRel(10)
			}
		},
		core.ActionSeekBack30: func() {
			touch()
			if canSeek() && st.OnSeekRel != nil {
				st.OnSeekRel(-30)
			}
		},
		core.ActionSeekFwd30: func() {
			touch()
			if st.OnSeekRel != nil {
				st.OnSeekRel(30)
			}
		},
		core.ActionVolUp: func() {
			touch()
			if st.OnVolume != nil {
				st.OnVolume(min(100, st.Snap.Volume+5))
			}
		},
		core.ActionVolDown: func() {
			touch()
			if st.OnVolume != nil {
				st.OnVolume(max(0, st.Snap.Volume-5))
			}
		},
		core.ActionMute: func() {
			touch()
			if st.OnToggleMute != nil {
				st.OnToggleMute()
			}
		},
		core.ActionFullscreen: func() {
			touch()
			if st.OnToggleFullscreen != nil {
				st.OnToggleFullscreen()
			}
		},
		core.ActionAlwaysOnTop: func() {
			touch()
			if st.OnTogglePin != nil {
				st.OnTogglePin()
			}
		},
		core.ActionToggleMini: func() {
			touch()
			if st.OnToggleMini != nil {
				st.OnToggleMini()
			}
		},
		core.ActionDanmakuToggle: func() {
			touch()
			if st.OnToggleDanmaku != nil {
				st.OnToggleDanmaku()
			}
		},
		core.ActionToggleList: func() {
			touch()
			st.DrawerOpen = !st.DrawerOpen
		},
		core.ActionCycleSub: func() {
			touch()
			if st.OnCycleSub != nil {
				st.OnCycleSub()
			}
		},
		core.ActionCycleAudio: func() {
			touch()
			if st.OnCycleAudio != nil {
				st.OnCycleAudio()
			}
		},
		core.ActionScreenshot: func() {
			touch()
			if st.OnScreenshot != nil {
				st.OnScreenshot()
			}
		},
		core.ActionSpeedDown: func() {
			touch()
			if st.OnSpeed != nil {
				st.OnSpeed(max(0.5, st.Snap.Speed-0.25))
			}
		},
		core.ActionSpeedUp: func() {
			touch()
			if st.OnSpeed != nil {
				st.OnSpeed(min(3.0, st.Snap.Speed+0.25))
			}
		},
		core.ActionSpeedReset: func() {
			touch()
			if st.OnSpeed != nil {
				st.OnSpeed(1.0)
			}
		},
		core.ActionPrevItem: func() {
			touch()
			if st.OnPrev != nil {
				st.OnPrev()
			}
		},
		core.ActionNextItem: func() {
			touch()
			if st.OnNext != nil {
				st.OnNext()
			}
		},
	})
	c.OnShortcut(0, ui.KeyEscape, func() {
		touch()
		switch {
		case st.ActiveMenu != "":
			st.ActiveMenu = ""
		case st.Fullscreen && st.OnToggleFullscreen != nil:
			st.OnToggleFullscreen()
		case st.OnBack != nil:
			st.OnBack()
		}
	})
}

func arLabel(s string) string { return s }

func toggleMenu(st *PlayerViewState, name string) {
	if st.ActiveMenu == name {
		st.ActiveMenu = ""
	} else {
		st.ActiveMenu = name
	}
}

func renderPopupMenuAt(c *ui.Context, st *PlayerViewState, bottomOff float32) {
	white := theme.White()
	menuW := float32(200)
	rightOff := float32(24)
	switch st.ActiveMenu {
	case "speed":
		menuW, rightOff = 156, 176
	case "skip":
		menuW, rightOff = 264, 210
	case "audio":
		menuW, rightOff = 220, 132
	case "sub":
		menuW, rightOff = 220, 102
	case "danmaku":
		menuW, rightOff = 296, 68
	case "aspect":
		menuW, rightOff = 148, 42
	}
	ui.Column(c.Key("popup-menu")).Absolute().Bottom(bottomOff).Right(rightOff).Width(menuW).
		Padding(6, 8).Radius(10).Background(ui.RGBA(20, 22, 28, 0.96)).
		Border(1, ui.RGBA(255, 255, 255, 0.12)).Gap(4).Children(func() {
		switch st.ActiveMenu {
		case "skip":
			cfg := st.SkipConfig
			onLabel := "启用自动跳过：关"
			if cfg.Enabled {
				onLabel = "启用自动跳过：开"
			}
			if menuRow(c, "skip-toggle", onLabel, cfg.Enabled).Clicked() && st.OnUpdateSkip != nil {
				cfg.Enabled = !cfg.Enabled
				st.OnUpdateSkip(cfg)
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(4, 6).Gap(6).Children(func() {
				ui.Text(c, fmt.Sprintf("片头 %ds", int(cfg.IntroSec))).FontSize(12).TextColor(white).Grow(1)
				if menuRow(c, "skip-in-m", "-5s", false).Clicked() && st.OnUpdateSkip != nil {
					cfg.IntroSec = max(0, cfg.IntroSec-5)
					cfg.Enabled = true
					st.OnUpdateSkip(cfg)
				}
				if menuRow(c, "skip-in-p", "+5s", false).Clicked() && st.OnUpdateSkip != nil {
					cfg.IntroSec += 5
					cfg.Enabled = true
					st.OnUpdateSkip(cfg)
				}
				if st.Snap.Position > 0 && menuRow(c, "skip-in-cur", "当前", false).Clicked() && st.OnUpdateSkip != nil {
					cfg.IntroSec = float64(int(st.Snap.Position))
					cfg.Enabled = true
					st.OnUpdateSkip(cfg)
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(4, 6).Gap(6).Children(func() {
				ui.Text(c, fmt.Sprintf("片尾 %ds", int(cfg.OutroSec))).FontSize(12).TextColor(white).Grow(1)
				if menuRow(c, "skip-out-m", "-5s", false).Clicked() && st.OnUpdateSkip != nil {
					cfg.OutroSec = max(0, cfg.OutroSec-5)
					cfg.Enabled = true
					st.OnUpdateSkip(cfg)
				}
				if menuRow(c, "skip-out-p", "+5s", false).Clicked() && st.OnUpdateSkip != nil {
					cfg.OutroSec += 5
					cfg.Enabled = true
					st.OnUpdateSkip(cfg)
				}
			})
			ui.Text(c, "片尾跳过在开启自动下一集且有下集时生效").FontSize(10.5).TextColor(ui.RGBA(255, 255, 255, 0.55)).Padding(2, 6)
		case "speed":
			for _, sp := range []struct {
				v     float64
				label string
			}{
				{0.5, "0.5x"},
				{0.75, "0.75x"},
				{1.0, "1.0x（正常）"},
				{1.25, "1.25x"},
				{1.5, "1.5x"},
				{2.0, "2.0x"},
			} {
				cur := st.Snap.Speed
				if cur <= 0 {
					cur = 1.0
				}
				active := cur > sp.v-0.05 && cur < sp.v+0.05
				if menuRow(c, fmt.Sprintf("spd-%.2f", sp.v), sp.label, active).Clicked() {
					st.ActiveMenu = ""
					if st.OnSpeed != nil {
						st.OnSpeed(sp.v)
					}
				}
			}
		case "aspect":
			for _, opt := range []struct{ id, label string }{
				{"auto", "原始比例"}, {"16:9", "16:9"}, {"4:3", "4:3"}, {"fill", "填充裁切"},
			} {
				active := st.AspectRatio == opt.id || (st.AspectRatio == "" && opt.id == "auto")
				if menuRow(c, "asp-"+opt.id, opt.label, active).Clicked() {
					st.ActiveMenu = ""
					if st.OnAspect != nil {
						st.OnAspect(opt.id)
					}
				}
			}
		case "audio", "sub":
			tracks := filterTracks(st.Snap.Tracks, st.ActiveMenu)
			if len(tracks) == 0 {
				ui.Text(c, "无可用轨道").FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.6)).Padding(4, 6)
			} else {
				for _, tr := range tracks {
					label := formatTrackLabel(tr)
					if menuRow(c, fmt.Sprintf("tr-%s-%d", tr.Type, tr.ID), label, tr.Selected).Clicked() {
						st.ActiveMenu = ""
						if st.OnSelectTrack != nil {
							st.OnSelectTrack(tr.Type, tr.ID)
						}
					}
				}
			}
			if st.ActiveMenu == "sub" {
				if len(tracks) > 0 {
					if menuRow(c, "sub-off", "关闭字幕", false).Clicked() {
						st.ActiveMenu = ""
						if st.OnSelectTrack != nil {
							st.OnSelectTrack("sub", 0)
						}
					}
				}
				if st.OnLoadSubtitleFile != nil {
					if menuRow(c, "sub-load-file", "加载本地字幕 (SRT / ASS / VTT)…", false).Clicked() {
						st.ActiveMenu = ""
						st.OnLoadSubtitleFile()
					}
				}
			}
		case "danmaku":
			dmCount := 0
			if st.DanmakuSched != nil {
				dmCount = st.DanmakuSched.Count()
			}
			onLabel := fmt.Sprintf("弹幕：已开启 · %d 条 (D)", dmCount)
			if !st.DanmakuCfg.Enabled {
				onLabel = fmt.Sprintf("弹幕：已关闭 · %d 条 (D)", dmCount)
			}
			if menuRow(c, "dm-toggle", onLabel, st.DanmakuCfg.Enabled).Clicked() {
				if st.OnToggleDanmaku != nil {
					st.OnToggleDanmaku()
				}
			}
			ui.Row(c).FillWidth().Padding(4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字号").FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.7)).Width(42)
				for _, sz := range []float64{16, 20, 24, 28} {
					if pillBtn(c, fmt.Sprintf("dm-sz-%.0f", sz), fmt.Sprintf("%.0f", sz), st.DanmakuCfg.FontSize == sz).Clicked() {
						st.DanmakuCfg.FontSize = sz
						if st.OnDanmakuChanged != nil {
							st.OnDanmakuChanged()
						}
					}
				}
			})
			ui.Row(c).FillWidth().Padding(4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "透明").FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.7)).Width(42)
				for _, op := range []struct {
					v float64
					l string
				}{{0.5, "50%"}, {0.75, "75%"}, {0.9, "90%"}, {1.0, "100%"}} {
					if pillBtn(c, "dm-op-"+arLabel(op.l), op.l, st.DanmakuCfg.Opacity == op.v).Clicked() {
						st.DanmakuCfg.Opacity = op.v
						if st.OnDanmakuChanged != nil {
							st.OnDanmakuChanged()
						}
					}
				}
			})
			ui.Row(c).FillWidth().Padding(4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "区域").FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.7)).Width(42)
				for _, ar := range []struct {
					v float64
					l string
				}{{0.25, "1/4"}, {0.5, "1/2"}, {1.0, "全屏"}} {
					if pillBtn(c, "dm-ar-"+ar.l, ar.l, st.DanmakuCfg.Area == ar.v).Clicked() {
						st.DanmakuCfg.Area = ar.v
						if st.OnDanmakuChanged != nil {
							st.OnDanmakuChanged()
						}
					}
				}
			})
			ui.Row(c).FillWidth().Padding(4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "速度").FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.7)).Width(42)
				for _, sp := range []float64{0.75, 1.0, 1.5} {
					if pillBtn(c, fmt.Sprintf("dm-sp-%.2f", sp), fmt.Sprintf("%.2gx", sp), st.DanmakuCfg.Speed == sp).Clicked() {
						st.DanmakuCfg.Speed = sp
						if st.OnDanmakuChanged != nil {
							st.OnDanmakuChanged()
						}
					}
				}
			})
			if menuRow(c, "dm-reset", "恢复默认弹幕设置", false).Clicked() {
				st.DanmakuCfg.FontSize = 20
				st.DanmakuCfg.Opacity = 0.88
				st.DanmakuCfg.Speed = 1.0
				st.DanmakuCfg.Area = 0.50
				if st.OnDanmakuChanged != nil {
					st.OnDanmakuChanged()
				}
			}
			if menuRow(c, "dm-load-file", "加载本地 XML / ASS 弹幕…", false).Clicked() {
				st.ActiveMenu = ""
				if st.OnLoadDanmakuFile != nil {
					st.OnLoadDanmakuFile()
				}
			}
		}
		_ = white
	})
}

func filterTracks(tracks []mpv.Track, typ string) []mpv.Track {
	var out []mpv.Track
	for _, t := range tracks {
		if t.Type == typ {
			out = append(out, t)
		}
	}
	return out
}

func formatTrackLabel(tr mpv.Track) string {
	label := tr.Title
	if label == "" {
		if tr.Lang != "" {
			label = fmt.Sprintf("轨道 #%d (%s)", tr.ID, tr.Lang)
		} else {
			label = fmt.Sprintf("轨道 #%d", tr.ID)
		}
	} else if tr.Lang != "" {
		label = fmt.Sprintf("%s [%s]", label, tr.Lang)
	}
	if tr.External {
		label += " · 外挂"
	}
	return label
}

func menuRow(c *ui.Context, key, label string, active bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).FillWidth().Height(28).Padding(0, 10).Radius(6).Cursor(ui.CursorPointer)
	if active {
		b.Background(ui.RGBA(90, 150, 230, 0.28))
	} else if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.08))
	}
	b.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(theme.White()).SingleLine()
		})
	})
	return b
}

func iconBtn(c *ui.Context, key string, ic *ui.SVG, label string, active bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(30, 30).Radius(7).Label(label).Center().Cursor(ui.CursorPointer)
	if active {
		b.Background(ui.RGBA(255, 255, 255, 0.2)).TextColor(ui.Hex("#7cc0ff"))
	} else if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.14)).TextColor(theme.White())
	} else {
		b.TextColor(ui.RGBA(255, 255, 255, 0.88))
	}
	b.Children(func() {
		ui.Icon(c, ic).Size(16, 16)
	})
	return b
}

func pillBtn(c *ui.Context, key, text string, active bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(26).Padding(0, 8).Radius(6).Center().Cursor(ui.CursorPointer)
	if active {
		b.Background(ui.RGBA(255, 255, 255, 0.2)).TextColor(ui.Hex("#7cc0ff"))
	} else if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.14)).TextColor(theme.White())
	} else {
		b.TextColor(ui.RGBA(255, 255, 255, 0.88))
	}
	b.Children(func() {
		ui.Text(c, text).FontSize(11.5).FontWeight(500).FontFeatures("tnum")
	})
	return b
}

func fmtClock(sec float64) string {
	s := int(sec)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}
