// Package settings renders Velan's preferences and diagnostics page.
package settings

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/acrylic"
	"github.com/xiangkunzhang/Velan/internal/app/player"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/gateway"
	"github.com/xiangkunzhang/Velan/internal/infra/cache"
)

type Diagnostics struct {
	AppVersion  string
	MpvPath     string
	Hwdec       string
	Gateway     gateway.Stats
	Cache       cache.Stats
	CacheNotice string
	DiagNotice  string
}

type Actions struct {
	OnSave              func()
	OnThemeChange       func()
	OnResetGatewayCache func()
	OnClearCache        func()
	OnExportDiagnostics func()
	EditingShortcut     *string
	ShortcutsModalOpen  *bool
}

func Page(c *ui.Context, cfg *core.Settings, diag Diagnostics, act Actions) {
	topPad := float32(20)
	pal := theme.ResolvePalette(c.Theme(), "")
	ui.Box(c).Fill().Children(func() {
		ui.Scroll(c.Key("settings-scroll")).Fill().Padding(topPad, 32, 32, 32).Children(func() {
			ui.Column(c).FillWidth().Gap(22).Children(func() {
// Appearance & theme
			section(c, "外观与主题", func() {
				row(c, "主题模式", "支持亮色、暗色或跟随系统外观", func() {
					idx := 0
					switch cfg.NormalizedThemeMode() {
					case theme.ModeLight:
						idx = 1
					case theme.ModeDark:
						idx = 2
					}
					if theme.SegmentedText(c, "cfg-theme", pal, &idx, "跟随系统", "亮色", "暗色").Changed() {
						switch idx {
						case 1:
							cfg.ThemeMode = theme.ModeLight
						case 2:
							cfg.ThemeMode = theme.ModeDark
						default:
							cfg.ThemeMode = theme.ModeSystem
						}
						if act.OnThemeChange != nil {
							act.OnThemeChange()
						}
						if act.OnSave != nil {
							act.OnSave()
						}
					}
				})
				row(c, "亚克力不透明度", fmt.Sprintf("%.0f%%", acrylic.NormalizeOpacity(cfg.AcrylicOpacity)*100), func() {
					v := acrylic.NormalizeOpacity(cfg.AcrylicOpacity)
					sl := ui.Slider(c.Key("cfg-acrylic-opacity"), &v, acrylic.OpacityMin, acrylic.OpacityMax).Width(170)
					if sl.Changed() {
						cfg.AcrylicOpacity = acrylic.NormalizeOpacity(v)
						if act.OnSave != nil {
							act.OnSave()
						}
					}
				})
				row(c, "亚克力模糊", blurHint(acrylic.NormalizeBlur(cfg.AcrylicBlur)), func() {
					idx := blurIndex(acrylic.NormalizeBlur(cfg.AcrylicBlur))
					if theme.SegmentedText(c, "cfg-acrylic-blur", pal, &idx, "无", "柔和", "标准", "强力").Changed() {
						cfg.AcrylicBlur = string(acrylic.Blurs[idx])
						if act.OnSave != nil {
							act.OnSave()
						}
					}
				})
			})

				// Playback preferences
				section(c, "播放设置", func() {
					row(c, "默认音量", fmt.Sprintf("%.0f%%", cfg.Volume), func() {
						v := cfg.Volume
						sl := ui.Slider(c.Key("cfg-vol"), &v, 0, 100).Width(170)
						if sl.Changed() {
							cfg.Volume = v
							if act.OnSave != nil {
								act.OnSave()
							}
						}
					})
					row(c, "自动播放下一集", "目录播放列表播完自动切换", func() {
						v := cfg.AutoNext
						if ui.Switch(c.Key("cfg-autonext"), &v).Changed() {
							cfg.AutoNext = v
							if act.OnSave != nil {
								act.OnSave()
							}
						}
					})
					row(c, "播放时防止休眠", "视频播放阻止息屏与休眠，纯音频仅阻止系统休眠", func() {
						v := cfg.AllowPreventSleep()
						if ui.Switch(c.Key("cfg-wakelock"), &v).Changed() {
							b := v
							cfg.PreventSleep = &b
							if act.OnSave != nil {
								act.OnSave()
							}
						}
					})
row(c, "硬件解码", "auto-safe（推荐）或 no（软解）", func() {
					label := "自动硬解 (auto-safe)"
					if cfg.Hwdec == "no" {
						label = "软件解码 (no)"
					}
					if theme.SecondaryButton(c, "cfg-hwdec", pal, nil, label) {
						if cfg.Hwdec == "no" {
							cfg.Hwdec = "auto-safe"
						} else {
							cfg.Hwdec = "no"
						}
						if act.OnSave != nil {
							act.OnSave()
						}
					}
				})
				row(c, "播放窗口模式", "单窗口（回主页自动置顶小窗）或多窗口（独立完整播放窗）", func() {
					lbl := "单窗口模式"
					if cfg.WindowMode() == "multi" {
						lbl = "多窗口模式"
					}
					if theme.SecondaryButton(c, "cfg-winmode", pal, nil, lbl) {
						if cfg.WindowMode() == "multi" {
							cfg.PlayerWindowMode = "single"
						} else {
							cfg.PlayerWindowMode = "multi"
						}
						if act.OnSave != nil {
							act.OnSave()
						}
					}
				})
				})

				// Gateway & engine diagnostics (in-process)
				section(c, "进程内流代理与引擎诊断", func() {
					gwState := "未运行"
					if diag.Gateway.Running {
						gwState = fmt.Sprintf("运行中 · %s · 活跃流 %d · 累计请求 %d", diag.Gateway.Addr, diag.Gateway.ActiveStreams, diag.Gateway.TotalRequests)
					}
					row(c, "进程内流代理网关", gwState, func() {
						if theme.SecondaryButton(c, "diag-reset-gw", pal, nil, "重置代理缓存") && act.OnResetGatewayCache != nil {
							act.OnResetGatewayCache()
						}
					})
					mpvPath := diag.MpvPath
					if mpvPath == "" {
						mpvPath = "未加载（进入播放时加载）"
					}
					row(c, "libmpv 动态库", mpvPath, nil)
					row(c, "当前版本", diag.AppVersion, nil)
					cacheSub := fmt.Sprintf("共 %.1f MB（封面 %.1f MB · 弹幕 %.1f MB · 首屏/EPG %.1f MB）",
						float64(diag.Cache.Total)/(1<<20),
						float64(diag.Cache.Covers)/(1<<20),
						float64(diag.Cache.Danmaku)/(1<<20),
						float64(diag.Cache.Feeds+diag.Cache.EPG)/(1<<20),
					)
					if diag.CacheNotice != "" {
						cacheSub = diag.CacheNotice
					}
					row(c, "本地缓存", cacheSub, func() {
						if theme.SecondaryButton(c, "diag-clear-cache", pal, nil, "清理缓存") && act.OnClearCache != nil {
							act.OnClearCache()
						}
					})
					diagSub := "包含轮转日志、运行环境摘要及脱敏配置文件（.zip）"
					if diag.DiagNotice != "" {
						diagSub = diag.DiagNotice
					}
					row(c, "诊断包一键导出", diagSub, func() {
						if theme.SecondaryButton(c, "diag-export-zip", pal, nil, "导出诊断包…") && act.OnExportDiagnostics != nil {
							act.OnExportDiagnostics()
						}
					})
				})

				section(c, "快捷操作与键盘导航", func() {
					shortcuts := []struct{ k, desc string }{
						{"⌘K / Ctrl+K", "呼出全局搜索与命令面板"},
						{"⌘O", "打开本地视频或音频文件"},
						{"⌘⇧O", "打开本地文件夹连续播放"},
						{"⌘U", "打开网络流 URL / M3U8"},
						{"⌘,", "打开应用设置与外观调节"},
					}
					for _, sc := range shortcuts {
						ui.Row(c).FillWidth().MinHeight(40).AlignItems(ui.Center).Padding(4, 14).Gap(12).Children(func() {
							ui.Box(c).Padding(3, 8).Radius(6).Background(pal.WashKbd).Shrink(0).Children(func() {
								ui.Text(c, sc.k).FontSize(11.5).FontWeight(600).TextColor(pal.Text).FontFeatures("tnum")
							})
							ui.Text(c, sc.desc).FontSize(13).TextColor(pal.TextBody).Grow(1).SingleLine()
						})
					}
					row(c, "播放快捷键", "自定义播放控制、快进退、截图与倍速等按键", func() {
						if theme.SecondaryButton(c, "cfg-edit-shortcuts", pal, nil, "编辑快捷键") &&
							act.ShortcutsModalOpen != nil {
							*act.ShortcutsModalOpen = true
						}
					})
				})
			})
		})
	})
}

// RenderShortcutsModal renders the shortcut customization modal overlay.
func RenderShortcutsModal(c *ui.Context, cfg *core.Settings, act Actions) {
	if cfg == nil || act.ShortcutsModalOpen == nil || !*act.ShortcutsModalOpen {
		return
	}
	pal := theme.ResolvePalette(c.Theme(), "")

	if act.EditingShortcut != nil && *act.EditingShortcut != "" {
		editing := *act.EditingShortcut
		for _, k := range c.KeysDown() {
			if k == ui.KeyEscape {
				*act.EditingShortcut = ""
				break
			}
			if spec, ok := player.FormatShortcut(c.Modifiers(), k); ok {
				if cfg.Shortcuts == nil {
					cfg.Shortcuts = core.DefaultShortcuts()
				}
				cfg.Shortcuts[editing] = spec
				*act.EditingShortcut = ""
				if act.OnSave != nil {
					act.OnSave()
				}
				break
			}
		}
	}

	defs := core.DefaultShortcuts()
	ui.Box(c.Key("cfg-sc-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(520).MaxHeight(560).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "播放快捷键设置").FontSize(15.5).FontWeight(600).TextColor(pal.Text).Grow(1)
				if theme.SecondaryButton(c, "cfg-keys-reset", pal, nil, "恢复默认") {
					cfg.Shortcuts = core.DefaultShortcuts()
					if act.EditingShortcut != nil {
						*act.EditingShortcut = ""
					}
					if act.OnSave != nil {
						act.OnSave()
					}
				}
				if theme.SecondaryButton(c, "cfg-sc-close", pal, nil, "关闭") {
					if act.EditingShortcut != nil {
						*act.EditingShortcut = ""
					}
					*act.ShortcutsModalOpen = false
				}
			})

			ui.Scroll(c.Key("cfg-sc-scroll")).FillWidth().MaxHeight(440).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for _, meta := range core.ShortcutCatalog() {
						keyStr := ""
						if cfg.Shortcuts != nil {
							keyStr = cfg.Shortcuts[string(meta.Action)]
						}
						if keyStr == "" {
							keyStr = defs[string(meta.Action)]
						}
						isEditing := act.EditingShortcut != nil && *act.EditingShortcut == string(meta.Action)
						conflict, hasConflict := core.FindShortcutConflict(cfg.Shortcuts, meta.Action, keyStr)
						scopeTag := "通用"
						switch meta.Scope {
						case core.ScopeVOD:
							scopeTag = "点播"
						case core.ScopeIPTV:
							scopeTag = "IPTV"
						}
						sub := scopeTag
						if hasConflict {
							sub = fmt.Sprintf("%s · 与「%s」键位冲突", scopeTag, conflict.Label)
						}
						row(c, meta.Label, sub, func() {
							lbl := keyStr
							if isEditing {
								lbl = "请按键… (Esc 取消)"
							}
							if theme.SecondaryButton(c, "sc-"+string(meta.Action), pal, nil, lbl) &&
								act.EditingShortcut != nil {
								if isEditing {
									*act.EditingShortcut = ""
								} else {
									*act.EditingShortcut = string(meta.Action)
								}
							}
						})
					}
				})
			})
		})
	})
}

func section(c *ui.Context, title string, body func()) {
	pal := theme.ResolvePalette(c.Theme(), "")
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(pal.TextMuted)
		// A section groups rows with a subtle translucent wash instead of wireframe borders.
		ui.Column(c).FillWidth().Padding(4, 4).Radius(theme.CardRadius).
			Background(pal.WashChip).Children(body)
	})
}

// blurIndex maps a blur tier to its position in the segmented control.
func blurIndex(b acrylic.Blur) int {
	for i, tier := range acrylic.Blurs {
		if tier == b {
			return i
		}
	}
	return 0
}

// blurHint describes a blur tier in one line.
func blurHint(b acrylic.Blur) string {
	switch b {
	case acrylic.BlurNone:
		return "不挂材质：窗口底实铺"
	case acrylic.BlurMedium:
		return "浮层材质：中等模糊"
	case acrylic.BlurDeep:
		return "强力：Acrylic / HUD"
	}
	return "柔和：侧栏材质（默认）"
}

func row(c *ui.Context, title, sub string, right func()) {
	t := c.Theme()
	ui.Row(c).MinHeight(50).AlignItems(ui.Center).Padding(8, 14).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(500)
			if sub != "" {
				ui.Text(c, sub).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
			}
		})
		if right != nil {
			right()
		}
	})
}
