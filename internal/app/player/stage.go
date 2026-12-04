// Package player implements Velan's immersive video/live playback stage,
// 2.5s auto-hiding HUD, 2px bottom progress line, subtitle-safe danmaku
// overlay, hot source switching, and single/multi/mini-top window modes.
package player

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
)

// HUDIdleTimeout is the inactivity duration before hiding player controls.
const HUDIdleTimeout = 2500 * time.Millisecond

// HostMode selects how the player stage is hosted.
type HostMode uint8

const (
	HostEmbedded HostMode = iota
	HostStandalone
	HostMiniTop
)

// SourceOption represents one selectable playback source for the current item.
type SourceOption struct {
	SourceID string
	Label    string
	URL      string
	Headers  map[string]string
}

// StageActions wires player stage controls back to the app shell / engine.
type StageActions struct {
	OnBack          func()
	OnTogglePlay    func()
	OnPrevEpisode   func()
	OnNextEpisode   func()
	OnSeekRatio     func(ratio float64)
	OnCycleSpeed    func()
	OnToggleMute    func()
	OnToggleDanmaku func()
	OnSwitchSource  func(idx int, opt SourceOption)
	OnSetHostMode   func(mode HostMode)
	OnToggleFull    func()
	OnUserActivity  func()
}

// StageState holds the UI-thread playback stage state.
type StageState struct {
	Title        string
	EpisodeIndex int
	EpisodeTitle string
	Live         bool

	Playing bool
	Paused  bool
	PosSec  float64
	DurSec  float64
	Speed   float64
	Muted   bool

	// Epoch & EOFHandledEpoch prevent stale EOF callbacks from double-advancing episodes.
	Epoch           uint64
	EOFHandledEpoch uint64

	LastActivity        time.Time
	DanmakuEnabled      bool
	DanmakuSubtitleSafe bool

	Sources         []SourceOption
	ActiveSourceIdx int
	HostMode        HostMode
	Fullscreen      bool
}

// NewStageState initializes a StageState with Milestone 5 defaults.
func NewStageState() StageState {
	return StageState{
		Speed:               1.0,
		DanmakuEnabled:      true,
		DanmakuSubtitleSafe: true,
		LastActivity:        time.Now(),
	}
}

// TouchActivity resets the 2.5s HUD auto-hide timer.
func (s *StageState) TouchActivity(now time.Time) {
	s.LastActivity = now
}

// HUDVisible reports whether the player HUD should be shown at now.
func (s *StageState) HUDVisible(now time.Time) bool {
	if s.Paused || !s.Playing {
		return true
	}
	if s.LastActivity.IsZero() {
		return true
	}
	return now.Sub(s.LastActivity) < HUDIdleTimeout
}

// ShouldAdvanceOnEOF deduplicates EOF auto-advance using monotonic Epoch.
func (s *StageState) ShouldAdvanceOnEOF(snapEpoch uint64) bool {
	if snapEpoch == 0 || snapEpoch != s.Epoch || snapEpoch == s.EOFHandledEpoch {
		return false
	}
	s.EOFHandledEpoch = snapEpoch
	return true
}

// EffectiveDanmakuArea caps vertical danmaku area to 0.85 when subtitle-safe
// mode is enabled (protecting the bottom 15% subtitle zone).
func (s *StageState) EffectiveDanmakuArea(configured float64) float64 {
	if configured <= 0 || configured > 1 {
		configured = 0.85
	}
	if s.DanmakuSubtitleSafe && configured > 0.85 {
		return 0.85
	}
	return configured
}

// ProgressRatio returns clamped [0, 1] playback progress.
func (s *StageState) ProgressRatio() float64 {
	if s.DurSec <= 0 || s.PosSec <= 0 {
		return 0
	}
	r := s.PosSec / s.DurSec
	if r > 1 {
		return 1
	}
	return r
}

// FormatClock formats seconds as MM:SS or HH:MM:SS for tabular-nums display.
func FormatClock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// View renders the immersive player stage, danmaku safe-zone indicator,
// auto-hiding HUD, and 2px bottom progress line.
func View(c *ui.Context, pal theme.Palette, st *StageState, act StageActions) {
	hudOn := st.HUDVisible(c.Now())
	if st.Speed <= 0 {
		st.Speed = 1.0
	}

	root := ui.Box(c).Fill().Background(ui.RGB(6, 8, 12)).Children(func() {
		// Video + Danmaku stage area
		ui.Box(c).Fill().Children(func() {
			// Center stage placeholder / playback status when no native surface is attached
			ui.Box(c).Fill().Center().Gap(8).Children(func() {
				title := st.Title
				if title == "" {
					title = "Velan 沉浸播放舞台"
				}
				ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(theme.White())
				if st.EpisodeTitle != "" {
					ui.Text(c, st.EpisodeTitle).FontSize(13).TextColor(pal.TextMuted)
				}
				if st.DanmakuEnabled {
					safeTag := "弹幕开启 · 底部 15% 防挡字幕区已启用"
					if !st.DanmakuSubtitleSafe {
						safeTag = "弹幕开启"
					}
					ui.Text(c, safeTag).FontSize(11).TextColor(pal.Accent)
				}
			})

			if hudOn {
				renderTopHUD(c, pal, st, act)
				renderBottomHUD(c, pal, st, act)
			} else if !st.Live {
				// Minimal 2px bottom progress line when HUD is auto-hidden after 2.5s
				renderThinProgressLine(c, pal, st.ProgressRatio())
			}
		})
	})
	if root.Clicked() && act.OnUserActivity != nil {
		act.OnUserActivity()
	}
}

func renderTopHUD(c *ui.Context, pal theme.Palette, st *StageState, act StageActions) {
	ui.Row(c).
		Absolute().Top(0).Left(0).Right(0).
		Height(52).Padding(0, 16).
		Background(pal.BgOverlay).
		AlignItems(ui.Center).Gap(10).
		Children(func() {
			if ui.Button(c.Key("pl-back"), "返回").
				Height(28).Padding(0, 10).Radius(6).
				Background(pal.Surface).TextColor(pal.Text).FontSize(12).Clicked() && act.OnBack != nil {
				act.OnBack()
			}
			ui.Text(c, st.Title).FontSize(14).FontWeight(600).TextColor(theme.White()).MaxLines(1)
			ui.Box(c).Grow(1)

			// Hot source switcher pills
			for idx, opt := range st.Sources {
				bg := pal.Surface
				fg := pal.TextBody
				if idx == st.ActiveSourceIdx {
					bg = pal.Accent
					fg = pal.AccentText
				}
				if ui.Button(c.Key("pl-src-"+opt.SourceID), opt.Label).
					Height(26).Padding(0, 10).Radius(6).
					Background(bg).TextColor(fg).FontSize(11.5).Clicked() && act.OnSwitchSource != nil {
					act.OnSwitchSource(idx, opt)
				}
			}

			// Single / Multi-window / Always-on-top mini-window controls
			modeLabel := "独立窗"
			nextMode := HostStandalone
			if st.HostMode == HostStandalone {
				modeLabel = "嵌入窗"
				nextMode = HostEmbedded
			}
			if ui.Button(c.Key("pl-winmode"), modeLabel).
				Height(26).Padding(0, 10).Radius(6).
				Background(pal.Surface).TextColor(pal.TextBody).FontSize(11.5).Clicked() && act.OnSetHostMode != nil {
				act.OnSetHostMode(nextMode)
			}

			miniBg := pal.Surface
			miniFg := pal.TextBody
			if st.HostMode == HostMiniTop {
				miniBg = pal.SelectedChip
				miniFg = pal.Accent
			}
			if ui.Button(c.Key("pl-minitop"), "置顶小窗").
				Height(26).Padding(0, 10).Radius(6).
				Background(miniBg).TextColor(miniFg).FontSize(11.5).Clicked() && act.OnSetHostMode != nil {
				if st.HostMode == HostMiniTop {
					act.OnSetHostMode(HostEmbedded)
				} else {
					act.OnSetHostMode(HostMiniTop)
				}
			}
		})
}

func renderBottomHUD(c *ui.Context, pal theme.Palette, st *StageState, act StageActions) {
	ui.Box(c).
		Absolute().Bottom(0).Left(0).Right(0).
		Padding(10, 16, 12, 16).
		Background(pal.BgOverlay).
		Gap(8).
		Children(func() {
			if !st.Live {
				renderThinProgressLine(c, pal, st.ProgressRatio())
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				playLabel := "暂停"
				if st.Paused || !st.Playing {
					playLabel = "播放"
				}
				if ui.Button(c.Key("pl-play"), playLabel).
					Height(28).Padding(0, 12).Radius(6).
					Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() && act.OnTogglePlay != nil {
					act.OnTogglePlay()
				}
				if ui.Button(c.Key("pl-prev"), "上一集").
					Height(26).Padding(0, 8).Radius(6).
					Background(pal.Surface).TextColor(pal.TextBody).FontSize(11.5).Clicked() && act.OnPrevEpisode != nil {
					act.OnPrevEpisode()
				}
				if ui.Button(c.Key("pl-next"), "下一集").
					Height(26).Padding(0, 8).Radius(6).
					Background(pal.Surface).TextColor(pal.TextBody).FontSize(11.5).Clicked() && act.OnNextEpisode != nil {
					act.OnNextEpisode()
				}

				if !st.Live {
					timeText := FormatClock(st.PosSec) + " / " + FormatClock(st.DurSec)
					ui.Text(c, timeText).FontSize(12).TextColor(pal.TextBody)
				} else {
					ui.Text(c, "LIVE").FontSize(11.5).FontWeight(600).TextColor(pal.StatusOnline)
				}

				ui.Box(c).Grow(1)

				dmBg := pal.Surface
				dmFg := pal.TextBody
				if st.DanmakuEnabled {
					dmBg = pal.SelectedChip
					dmFg = pal.Accent
				}
				if ui.Button(c.Key("pl-dm"), "弹幕").
					Height(26).Padding(0, 10).Radius(6).
					Background(dmBg).TextColor(dmFg).FontSize(11.5).Clicked() && act.OnToggleDanmaku != nil {
					act.OnToggleDanmaku()
				}

				if ui.Button(c.Key("pl-speed"), fmt.Sprintf("%.2gx", st.Speed)).
					Height(26).Padding(0, 10).Radius(6).
					Background(pal.Surface).TextColor(pal.TextBody).FontSize(11.5).Clicked() && act.OnCycleSpeed != nil {
					act.OnCycleSpeed()
				}

				muteLabel := "静音"
				if st.Muted {
					muteLabel = "取消静音"
				}
				if ui.Button(c.Key("pl-mute"), muteLabel).
					Height(26).Padding(0, 10).Radius(6).
					Background(pal.Surface).TextColor(pal.TextBody).FontSize(11.5).Clicked() && act.OnToggleMute != nil {
					act.OnToggleMute()
				}

				if ui.Button(c.Key("pl-full"), "全屏").
					Height(26).Padding(0, 10).Radius(6).
					Background(pal.Surface).TextColor(pal.TextBody).FontSize(11.5).Clicked() && act.OnToggleFull != nil {
					act.OnToggleFull()
				}
			})
		})
}

func renderThinProgressLine(c *ui.Context, pal theme.Palette, ratio float64) {
	pct := float32(ratio * 100)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(2).Background(ui.RGBA(255, 255, 255, 36)).Children(func() {
		ui.Box(c).Height(2).WidthPercent(pct).Background(pal.Accent)
	})
}
