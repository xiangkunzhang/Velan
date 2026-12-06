// Package home renders the Velan Launchpad with compact brand banner,
// continue-watching hero card, 4-column quick-launch cards, and 3-column media source matrix.
package home

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// SourceCard describes an active media source shown in the home source matrix.
type SourceCard struct {
	ID        string
	Name      string
	Kind      string
	Address   string
	Online    bool
	LatencyMs int
	Route     string
}

type Actions struct {
	Sources       []SourceCard
	LatestResume  *core.WatchRecord
	OnOpenFile    func()
	OnOpenFolder  func()
	OnOpenURL     func()
	OnQuickLib    func()
	OnResume      func(rec core.WatchRecord)
	OnOpenHistory func()
	OnOpenSource  func(route string)
	OnAddSource   func()
}

func Page(c *ui.Context, _ int, act Actions) {
	pal := theme.ResolvePalette(c.Theme(), "")

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().MaxWidth(1120).Padding(24, 32, 32, 32).Gap(22).Children(func() {
			// Compact single-line brand banner
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				if badge := theme.BrandBadge(); badge != nil {
					ui.Box(c).Size(36, 36).Radius(10).Clip().Shrink(0).Children(func() {
						ui.Image(c, badge).Size(36, 36)
					})
				} else {
					ui.Box(c).Size(36, 36).Radius(10).Background(pal.WashChip).Border(1, pal.Border).Center().Shrink(0).Children(func() {
						ui.Icon(c, theme.IconVelan).Size(20, 20).TextColor(pal.Accent)
					})
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, "Velan · 微澜").FontSize(20).FontWeight(700).TextColor(pal.Text).SingleLine()
					ui.Text(c, "本地影音 · 私有片库 · fnOS / Alist / WebDAV · 原生弹幕 · IPTV").
						FontSize(12.5).TextColor(pal.TextMuted).SingleLine()
				})
				if theme.SecondaryButton(c, "home-banner-add", pal, theme.IconPlus, "添加媒体源") && act.OnAddSource != nil {
					act.OnAddSource()
				}
			})

			// Optional Continue Watching hero card when recent history exists
			if act.LatestResume != nil {
				renderContinueWatching(c, pal, *act.LatestResume, act.OnResume, act.OnOpenHistory)
			}

			// 4-column equal-width quick launch cards
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				ui.Text(c, "极速起播").FontSize(14).FontWeight(600).TextColor(pal.Text)
				ui.Row(c).FillWidth().Gap(16).Children(func() {
					quickCard(c, pal, "home-open-file", theme.IconPlay, "打开文件", "拖放或选择视频、音频与 M3U", true, act.OnOpenFile)
					quickCard(c, pal, "home-open-folder", theme.IconFolder, "打开文件夹", "浏览本地目录或连续播放", false, act.OnOpenFolder)
					quickCard(c, pal, "home-open-url", theme.IconGlobe, "粘贴网络 URL", "支持自定义 Referer / UA / Cookie", false, act.OnOpenURL)
					quickCard(c, pal, "home-quick-lib", theme.IconDatabase, "快速建库", "选定本地目录一键生成独立影视库", false, act.OnQuickLib)
				})
			})

			// 3-column connected media sources matrix
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				ui.Text(c, "已接入媒体源").FontSize(14).FontWeight(600).TextColor(pal.Text)

				// Build cells: entity cards + trailing add-source card
				total := len(act.Sources) + 1
				for rowStart := 0; rowStart < total; rowStart += 3 {
					ui.Row(c.Key(fmt.Sprintf("home-src-row-%d", rowStart))).FillWidth().Gap(16).Children(func() {
						for col := 0; col < 3; col++ {
							idx := rowStart + col
							switch {
							case idx < len(act.Sources):
								renderSourceCard(c, pal, act.Sources[idx], act.OnOpenSource)
							case idx == len(act.Sources):
								renderAddSourceCard(c, pal, act.OnAddSource)
							default:
								ui.Box(c).Grow(1).MinWidth(0)
							}
						}
					})
				}
			})

			ui.Text(c, "提示：支持直接将视频、音频或图片文件拖入窗口，或按 ⌘K / Ctrl+K 呼出全局命令栏").
				FontSize(11.5).TextColor(pal.TextMuted.Alpha(0.75))
		})
	})
}

func renderContinueWatching(c *ui.Context, pal theme.Palette, rec core.WatchRecord, onResume func(core.WatchRecord), onHistory func()) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "继续观看").FontSize(14).FontWeight(600).TextColor(pal.Text)
			ui.Spacer(c)
			if onHistory != nil {
				histBtn := ui.ButtonBase(c.Key("home-open-history")).Height(24).Padding(0, 6).Radius(6).Cursor(ui.CursorPointer)
				histBtn.Children(func() {
					ui.Row(c).Fill().AlignItems(ui.Center).Gap(3).Children(func() {
						ui.Text(c, "播放历史").FontSize(12).TextColor(pal.TextMuted)
						ui.Icon(c, theme.IconChevronRight).Size(12, 12).TextColor(pal.TextMuted)
					})
				})
				if histBtn.Clicked() {
					onHistory()
				}
			}
		})

		card := ui.Row(c.Key("home-resume-card")).
			FillWidth().Padding(14, 16).Radius(theme.CardRadius).
			Border(1, pal.Border).AlignItems(ui.Center).Gap(14).Cursor(ui.CursorPointer)
		targetBg := ui.Transparent
		if card.Hovered() {
			targetBg = pal.WashHover
		}
		card.Background(card.AnimateColor("bg", targetBg, ui.Animation{Duration: 120 * time.Millisecond}))

		card.Children(func() {
			ui.Box(c).Size(48, 64).Radius(8).Background(pal.WashHover).Center().Shrink(0).Children(func() {
				ui.Icon(c, theme.IconFilm).Size(20, 20).TextColor(pal.Accent)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, rec.Title).FontSize(14.5).FontWeight(600).TextColor(pal.Text).SingleLine()
				progText := formatSec(rec.Position)
				var pct float32
				if rec.Duration > 0 {
					progText = fmt.Sprintf("看到 %s / %s", formatSec(rec.Position), formatSec(rec.Duration))
					pct = float32(rec.Position / rec.Duration)
					if pct > 1 {
						pct = 1
					} else if pct < 0 {
						pct = 0
					}
				} else {
					progText = "看到 " + progText
				}
				ui.Text(c, progText).FontSize(12).TextColor(pal.TextMuted).FontFeatures("tnum").SingleLine()
				ui.Row(c).FillWidth().Height(3).Radius(2).Background(ui.RGBA(255, 255, 255, 0.08)).Clip().Children(func() {
					if pct > 0 {
						ui.Box(c).Grow(pct).FillHeight().Radius(2).LinearGradient(ui.LinearGradient{
							From:  pal.Accent,
							To:    pal.AccentSecondary,
							Angle: 90,
							Oklab: true,
						})
					}
					if pct < 1 {
						ui.Box(c).Grow(1 - pct).FillHeight()
					}
				})
			})
			if theme.PrimaryButton(c, "home-resume-btn", pal, theme.IconPlay, "继续播放") && onResume != nil {
				onResume(rec)
			}
		})
		if card.Clicked() && onResume != nil {
			onResume(rec)
		}
	})
}

func formatSec(sec float64) string {
	s := int(sec)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func quickCard(c *ui.Context, pal theme.Palette, key string, icon *ui.SVG, title, desc string, highlight bool, onClick func()) {
	card := ui.ButtonBase(c.Key(key)).
		Grow(1).MinWidth(0).Height(134).Padding(18, 14).Radius(theme.CardRadius).
		Border(1, pal.Border).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	if card.Hovered() {
		targetBg = pal.WashHover
	}
	card.Background(card.AnimateColor("bg", targetBg, ui.Animation{Duration: 120 * time.Millisecond}))
	card.Children(func() {
		ui.Column(c).Fill().Center().Gap(12).Children(func() {
			if highlight {
				ui.Box(c).Size(44, 44).Radius(22).
					LinearGradient(ui.LinearGradient{
						From:  pal.Accent,
						To:    pal.AccentSecondary,
						Angle: 135,
						Oklab: true,
					}).Center().Shrink(0).Children(func() {
					ui.Icon(c, icon).Size(18, 18).TextColor(pal.AccentText)
				})
			} else {
				ui.Box(c).Size(44, 44).Radius(12).
					Background(pal.Accent.Alpha(0.10)).Center().Shrink(0).Children(func() {
					ui.Icon(c, icon).Size(22, 22).TextColor(pal.AccentSecondary)
				})
			}
			ui.Column(c).FillWidth().Center().Gap(4).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(pal.Text).SingleLine()
				ui.Text(c, desc).FontSize(11).TextColor(pal.TextMuted).TextAlign(ui.Center).SingleLine()
			})
		})
	})
	if card.Clicked() && onClick != nil {
		onClick()
	}
}

func renderSourceCard(c *ui.Context, pal theme.Palette, sc SourceCard, onOpen func(route string)) {
	card := ui.Column(c.Key("home-src-"+sc.ID)).
		Grow(1).MinWidth(0).Height(92).Padding(14, 16).Radius(theme.CardRadius).
		Border(1, pal.Border).Gap(10).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	if card.Hovered() {
		targetBg = pal.WashHover
	}
	card.Background(card.AnimateColor("bg", targetBg, ui.Animation{Duration: 120 * time.Millisecond}))
	if card.Clicked() && onOpen != nil {
		onOpen(sc.Route)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			protoIcon := theme.IconServer
			switch sc.Kind {
			case "Local":
				protoIcon = theme.IconFolder
			case "IPTV":
				protoIcon = theme.IconTV
			}
			ui.Box(c).Size(28, 28).Radius(7).Background(pal.WashHover).Center().Shrink(0).Children(func() {
				ui.Icon(c, protoIcon).Size(15, 15).TextColor(pal.TextBody)
			})
			ui.Text(c, sc.Name).FontSize(14).FontWeight(600).TextColor(pal.Text).Grow(1).SingleLine()
			ui.Column(c).AlignItems(ui.End).Gap(4).Shrink(0).Children(func() {
				ui.Box(c).Padding(2, 7).Radius(5).Background(pal.WashHover).Children(func() {
					ui.Text(c, sc.Kind).FontSize(10.5).TextColor(pal.TextBody)
				})
				ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
					latText := fmt.Sprintf("%dms", sc.LatencyMs)
					dot := pal.StatusOnline
					if !sc.Online {
						dot = pal.StatusWarn
						latText = "离线"
					}
					ui.Text(c, latText).FontSize(10.5).TextColor(dot)
					ui.Box(c).Size(6, 6).Radius(3).Background(dot)
				})
			})
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			addrIcon := theme.IconGlobe
			switch sc.Kind {
			case "Local":
				addrIcon = theme.IconFolder
			case "IPTV":
				addrIcon = theme.IconTV
			}
			ui.Icon(c, addrIcon).Size(12, 12).TextColor(pal.TextMuted).Shrink(0)
			ui.Text(c, sc.Address).FontSize(11.5).TextColor(pal.TextMuted).Grow(1).SingleLine()
		})
	})
}

func renderAddSourceCard(c *ui.Context, pal theme.Palette, onAdd func()) {
	card := ui.Column(c.Key("home-add-src")).
		Grow(1).MinWidth(0).Height(92).Padding(14, 16).Radius(theme.CardRadius).
		Border(1, pal.Border).Center().Gap(6).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	if card.Hovered() {
		targetBg = pal.WashHover
	}
	card.Background(card.AnimateColor("bg", targetBg, ui.Animation{Duration: 120 * time.Millisecond}))
	if card.Clicked() && onAdd != nil {
		onAdd()
	}
	card.Children(func() {
		ui.Box(c).Size(28, 28).Radius(14).Background(pal.WashChip).Border(1, pal.Border).Center().Children(func() {
			ui.Icon(c, theme.IconPlus).Size(14, 14).TextColor(pal.Accent)
		})
		ui.Text(c, "添加媒体源").FontSize(13).FontWeight(600).TextColor(pal.Text)
		ui.Text(c, "接入本地库 / Emby / fnOS / IPTV").FontSize(11).TextColor(pal.TextMuted).SingleLine()
	})
}
