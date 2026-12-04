// Package settings implements Velan's de-daemonized Settings & Diagnostics page.
package settings

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/gateway"
)

// Actions wires settings & diagnostics callbacks to the app shell.
type Actions struct {
	OnToggleTheme        func()
	OnToggleSubtitleSafe func()
	OnResetGatewayCache  func()
	OnExportDiag         func()
	OnCheckUpdates       func()
}

// State holds Settings & Diagnostics UI state.
type State struct {
	Version          string
	DarkMode         bool
	SubtitleSafe     bool
	GatewayStats     gateway.Stats
	CheckingUpdate   bool
	UpdateStatus     string
	DiagExportStatus string
}

// EngineLabel returns the human-readable playback backend for the host OS.
func EngineLabel() string {
	switch runtime.GOOS {
	case "android":
		return "Media3 / ExoPlayer"
	case "ios":
		return "AVPlayer"
	default:
		return "libmpv (purego · 零 CGO)"
	}
}

// View renders the Settings & Diagnostics page without any child-process PID
// or daemon restart controls.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Scroll(c).Fill().Padding(20, 24).Gap(20).Children(func() {
		ui.Text(c, "设置与系统诊断").FontSize(22).FontWeight(700).TextColor(pal.Text)

		// Appearance & Playback preferences
		ui.Box(c).FillWidth().Padding(16, 18).Radius(theme.CardRadius).
			Background(pal.Surface).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Text(c, "外观与播放").FontSize(15).FontWeight(600).TextColor(pal.Text)

			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "深海微澜主题模式").FontSize(13.5).TextColor(pal.TextBody)
				ui.Box(c).Grow(1)
				modeLabel := "暗色影院 (Dark)"
				if !st.DarkMode {
					modeLabel = "浅色模式 (Light)"
				}
				if ui.Button(c.Key("set-theme"), modeLabel).
					Height(28).Padding(0, 12).Radius(6).
					Background(pal.SurfaceHover).TextColor(pal.Accent).FontSize(12).Clicked() && act.OnToggleTheme != nil {
					act.OnToggleTheme()
				}
			})

			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "弹幕底部 15% 防挡字幕区").FontSize(13.5).TextColor(pal.TextBody)
				ui.Box(c).Grow(1)
				dmLabel := "已开启"
				if !st.SubtitleSafe {
					dmLabel = "已关闭"
				}
				if ui.Button(c.Key("set-dm-safe"), dmLabel).
					Height(28).Padding(0, 12).Radius(6).
					Background(pal.SurfaceHover).TextColor(pal.Accent).FontSize(12).Clicked() && act.OnToggleSubtitleSafe != nil {
					act.OnToggleSubtitleSafe()
				}
			})
		})

		// In-Process Gateway & Engine Diagnostics (de-daemonized)
		ui.Box(c).FillWidth().Padding(16, 18).Radius(theme.CardRadius).
			Background(pal.Surface).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "进程内流代理与播放内核诊断").FontSize(15).FontWeight(600).TextColor(pal.Text)
				ui.Box(c).Grow(1)
				dot := pal.StatusError
				stateLabel := "未启动"
				if st.GatewayStats.Running {
					dot = pal.StatusOnline
					stateLabel = "运行中"
				}
				ui.Box(c).Size(7, 7).Radius(4).Background(dot)
				ui.Text(c, stateLabel).FontSize(12).TextColor(pal.TextMuted)
			})

			diagRow(c, pal, "进程内流代理监听地址", nonEmpty(st.GatewayStats.Addr, "未绑定"))
			diagRow(c, pal, "当前端播放内核", EngineLabel())
			diagRow(c, pal, "活跃代理流 / 累计请求", fmt.Sprintf("%d / %d", st.GatewayStats.ActiveStreams, st.GatewayStats.TotalRequests))
			diagRow(c, pal, "累计代理流量", fmt.Sprintf("%.2f MiB", float64(st.GatewayStats.BytesProxied)/(1024*1024)))

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				if ui.Button(c.Key("set-gw-reset"), "重置流代理缓存").
					Height(30).Padding(0, 14).Radius(theme.ControlRadius).
					Background(pal.SurfaceHover).TextColor(pal.TextBody).FontSize(12).Clicked() && act.OnResetGatewayCache != nil {
					act.OnResetGatewayCache()
				}
				if ui.Button(c.Key("set-diag-zip"), "一键导出脱敏诊断包").
					Height(30).Padding(0, 14).Radius(theme.ControlRadius).
					Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() && act.OnExportDiag != nil {
					act.OnExportDiag()
				}
			})
			if st.DiagExportStatus != "" {
				ui.Text(c, st.DiagExportStatus).FontSize(12).TextColor(pal.NoticeText)
			}
		})

		// Version & In-App Update Check
		ui.Box(c).FillWidth().Padding(16, 18).Radius(theme.CardRadius).
			Background(pal.Surface).Border(1, pal.Border).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Box(c).Gap(4).Children(func() {
					ui.Text(c, "关于 Velan · 微澜").FontSize(15).FontWeight(600).TextColor(pal.Text)
					ui.Text(c, "当前版本: "+st.Version+" · MIT License").FontSize(12).TextColor(pal.TextMuted)
				})
				ui.Box(c).Grow(1)
				btnText := "检查更新"
				if st.CheckingUpdate {
					btnText = "检查中..."
				}
				if ui.Button(c.Key("set-update"), btnText).
					Height(30).Padding(0, 14).Radius(theme.ControlRadius).
					Background(pal.SurfaceHover).TextColor(pal.TextBody).FontSize(12).Clicked() && act.OnCheckUpdates != nil {
					act.OnCheckUpdates()
				}
			})
			if st.UpdateStatus != "" {
				ui.Text(c, st.UpdateStatus).FontSize(12).TextColor(pal.NoticeText)
			}
		})
	})
}

func diagRow(c *ui.Context, pal theme.Palette, k, v string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, k).FontSize(12.5).TextColor(pal.TextMuted)
		ui.Box(c).Grow(1)
		ui.Text(c, v).FontSize(12.5).TextColor(pal.Text)
	})
}

func nonEmpty(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
