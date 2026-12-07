// Package home renders the Velan Launchpad with a centered brand hero,
// 4-column quick-launch cards, a recent-playback rail, and the media source
// matrix (with an optional favorites column).
package home

import (
	"fmt"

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
	Sources         []SourceCard
	LatestResume    *core.WatchRecord
	RecentRecords   []core.WatchRecord
	Favorites       []core.FavoriteItem
	OnOpenFile      func()
	OnOpenFolder    func()
	OnOpenURL       func()
	OnQuickLib      func()
	OnResume        func(rec core.WatchRecord)
	OnOpenHistory   func()
	OnOpenFavorite  func(it core.Item)
	OnOpenFavorites func()
	OnOpenSource    func(route string)
	OnAddSource     func()
}

func Page(c *ui.Context, _ int, act Actions) {
	pal := theme.ResolvePalette(c.Theme(), "")

	recent := act.RecentRecords
	if len(recent) == 0 && act.LatestResume != nil {
		recent = []core.WatchRecord{*act.LatestResume}
	}
	if len(recent) > 4 {
		recent = recent[:4]
	}

	ui.Scroll(c).Fill().Children(func() {
		// 内容区上限 1280 并居中：超宽窗口不再把卡片拉成横条（§3.1）。
		ui.Box(c).FillWidth().Center().Children(func() {
			// 内容宽 1280 - 56 - 56 = 1168：正好等于四张 280 卡 + 3×16 间距，
			// 也等于最近播放四卡与媒体源三列的容器宽度。三组卡共用同一条
			// 左右对齐线，不再出现「每组各留各的余量」的阶梯状边界。
			ui.Column(c).FillWidth().MaxWidth(1280).Padding(24, 56, 32, 56).Gap(24).Children(func() {
				// Brand hero: centered emblem → title → subtitle. Purely typographic:
				// the sidebar / content split already carries the structure, and adding
				// a source belongs to the source-matrix card, not a right-hand button.
				ui.Column(c).FillWidth().Center().Gap(14).Padding(28, 0, 24, 0).Children(func() {
					if badge := theme.BrandBadge(); badge != nil {
						ui.Box(c).Size(64, 64).Radius(16).Clip().Shrink(0).Children(func() {
							ui.Image(c, badge).Size(64, 64)
						})
					} else {
						ui.Box(c).Size(64, 64).Radius(16).Background(pal.WashChip).Border(1, pal.Border).Center().Shrink(0).Children(func() {
							ui.Icon(c, theme.IconVelan).Size(34, 34).TextColor(pal.Accent)
						})
					}
					ui.Text(c, "Velan · 微澜").FontSize(28).FontWeight(700).TextColor(pal.Text).TextAlign(ui.Center).SingleLine()
					ui.Text(c, "本地影音 · 私有片库 · fnOS / Alist / WebDAV · 原生弹幕 · IPTV").
						FontSize(14).TextColor(pal.TextMuted).TextAlign(ui.Center).SingleLine()
				})

				// Section 1: 4-column equal-width quick launch cards
				ui.Column(c).FillWidth().Gap(12).Children(func() {
					ui.Text(c, "极速起播").FontSize(14).FontWeight(600).TextColor(pal.Text)
					// 4×280 + 3×16 = 1168，正好铺满内容区，左右余量为 0；
					// Justify 此刻不产生位移，但窗口变窄、卡片被压缩时仍让卡组居中。
					// 用 Justify 而非 Center：Center 会连交叉轴一起设成 Center，
					// 这里子卡都有固定 Height(134)，没必要动垂直对齐。
					ui.Row(c).FillWidth().Gap(16).Justify(ui.Center).Children(func() {
						quickCard(c, pal, "home-open-file", theme.IconPlay, "打开文件", "拖放或选择视频、音频与 M3U", true, act.OnOpenFile)
						quickCard(c, pal, "home-open-folder", theme.IconFolder, "打开文件夹", "浏览本地目录或连续播放", false, act.OnOpenFolder)
						quickCard(c, pal, "home-open-url", theme.IconGlobe, "粘贴网络 URL", "支持自定义 Referer / UA / Cookie", false, act.OnOpenURL)
						quickCard(c, pal, "home-quick-lib", theme.IconDatabase, "快速建库", "选定本地目录一键生成独立影视库", false, act.OnQuickLib)
					})
				})

				// Section 2: Recent playback horizontal rail (replaces redundant single top card per §3.1)
				if len(recent) > 0 {
					renderRecentRail(c, pal, recent, act.OnResume, act.OnOpenHistory)
				}

				// Section 3: Connected media sources + optional Favorites highlight
				if len(act.Favorites) > 0 {
					ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Stretch).Children(func() {
						// Left (60%): Connected media sources matrix (2 columns)
						ui.Column(c).Grow(3).MinWidth(0).Gap(12).Children(func() {
							renderSourcesGrid(c, pal, act.Sources, 2, act.OnOpenSource, act.OnAddSource)
						})
						// Right (40%): Favorites highlight
						ui.Column(c).Grow(2).MinWidth(0).Gap(12).Children(func() {
							renderFavoritesSummary(c, pal, act.Favorites, act.OnOpenFavorite, act.OnOpenFavorites)
						})
					})
				} else {
					ui.Column(c).FillWidth().Gap(12).Children(func() {
						renderSourcesGrid(c, pal, act.Sources, 3, act.OnOpenSource, act.OnAddSource)
					})
				}

				ui.Text(c, "提示：支持直接将视频、音频或图片文件拖入窗口，或按 ⌘K / Ctrl+K 呼出全局命令栏").
					FontSize(11.5).TextColor(pal.TextMuted)
			})
		})
	})
}

func renderRecentRail(c *ui.Context, pal theme.Palette, records []core.WatchRecord, onResume func(core.WatchRecord), onHistory func()) {
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "最近播放").FontSize(14).FontWeight(600).TextColor(pal.Text)
			ui.Spacer(c)
			if onHistory != nil {
				histBtn := ui.ButtonBase(c.Key("home-open-history")).Height(24).Padding(0, 6).Radius(6).Cursor(ui.CursorPointer)
				histBtn.Children(func() {
					ui.Row(c).Fill().AlignItems(ui.Center).Gap(4).Children(func() {
						ui.Text(c, "查看全部").FontSize(12).TextColor(pal.TextMuted)
						ui.Icon(c, theme.IconChevronRight).Size(12, 12).TextColor(pal.TextMuted)
					})
				})
				if histBtn.Clicked() {
					onHistory()
				}
			}
		})

		// 与快捷卡同一条栅格：4×280 + 3×16 = 1168，铺满内容区。
		ui.Row(c).FillWidth().Gap(16).Children(func() {
			for i, rec := range records {
				card := ui.Column(c.Key(fmt.Sprintf("home-rec-%d", i))).
					Grow(1).MinWidth(0).MaxWidth(280).Padding(12, 14).Radius(theme.CardRadius).
					Gap(8).Cursor(ui.CursorPointer)
				hov := card.Hovered()
				card.Background(card.AnimateColor("bg", theme.FilledSurface(pal, hov), ui.Animation{Duration: theme.HoverAnimDuration}))
				card = theme.RaisedCard(card, pal, hov)
				card.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Box(c).Size(32, 32).Radius(8).Background(pal.WashSelected).Center().Shrink(0).Children(func() {
							ui.Icon(c, theme.IconPlay).Size(14, 14).TextColor(pal.Accent)
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, rec.Title).FontSize(13).FontWeight(600).TextColor(pal.Text).SingleLine()
							progText := "看到 " + formatSec(rec.Position)
							if rec.Duration > 0 {
								progText = fmt.Sprintf("%s / %s", formatSec(rec.Position), formatSec(rec.Duration))
							}
							ui.Text(c, progText).FontSize(11).TextColor(pal.TextMuted).FontFeatures("tnum").SingleLine()
						})
					})
					var pct float32
					if rec.Duration > 0 {
						pct = float32(rec.Position / rec.Duration)
						if pct > 1 {
							pct = 1
						} else if pct < 0 {
							pct = 0
						}
					}
					ui.Row(c).FillWidth().Height(3).Radius(2).Background(pal.WashHover).Clip().Children(func() {
						if pct > 0 {
							ui.Box(c).Grow(pct).FillHeight().Radius(2).Background(pal.Accent)
						}
						if pct < 1 {
							ui.Box(c).Grow(1 - pct).FillHeight()
						}
					})
				})
				if card.Clicked() && onResume != nil {
					onResume(rec)
				}
			}
		})
	})
}

func renderFavoritesSummary(c *ui.Context, pal theme.Palette, favs []core.FavoriteItem, onOpen func(core.Item), onAll func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, "收藏精选").FontSize(14).FontWeight(600).TextColor(pal.Text)
		ui.Spacer(c)
		if onAll != nil {
			btn := ui.ButtonBase(c.Key("home-open-favs")).Height(24).Padding(0, 6).Radius(6).Cursor(ui.CursorPointer)
			btn.Children(func() {
				ui.Row(c).Fill().AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Text(c, "全部收藏").FontSize(12).TextColor(pal.TextMuted)
					ui.Icon(c, theme.IconChevronRight).Size(12, 12).TextColor(pal.TextMuted)
				})
			})
			if btn.Clicked() {
				onAll()
			}
		}
	})
	limit := len(favs)
	if limit > 4 {
		limit = 4
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		for i := 0; i < limit; i++ {
			it := favs[i].Item
			row := ui.Row(c.Key("home-fav-"+it.Ref.ID)).
				FillWidth().Padding(10, 12).Radius(10).
				AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
			hov := row.Hovered()
			row.Background(row.AnimateColor("bg", theme.FilledSurface(pal, hov), ui.Animation{Duration: theme.HoverAnimDuration}))
			row = theme.RaisedCard(row, pal, hov)
			row.Children(func() {
				ui.Icon(c, theme.IconStarFilled).Size(14, 14).TextColor(pal.Accent).Shrink(0)
				ui.Text(c, it.Title).FontSize(13).FontWeight(500).TextColor(pal.Text).Grow(1).SingleLine()
				if it.Subtitle != "" {
					ui.Text(c, it.Subtitle).FontSize(11).TextColor(pal.TextMuted).SingleLine()
				}
			})
			if row.Clicked() && onOpen != nil {
				onOpen(it)
			}
		}
	})
}

func renderSourcesGrid(c *ui.Context, pal theme.Palette, sources []SourceCard, cols int, onOpen func(string), onAdd func()) {
	ui.Text(c, "已接入媒体源").FontSize(14).FontWeight(600).TextColor(pal.Text)
	total := len(sources) + 1
	for rowStart := 0; rowStart < total; rowStart += cols {
		ui.Row(c.Key(fmt.Sprintf("home-src-row-%d", rowStart))).FillWidth().Gap(12).Children(func() {
			for col := 0; col < cols; col++ {
				idx := rowStart + col
				switch {
				case idx < len(sources):
					renderSourceCard(c, pal, sources[idx], onOpen)
				case idx == len(sources):
					renderAddSourceCard(c, pal, onAdd)
				default:
					// 空槽纯透明、不画任何可见内容，右侧就是画布留白。
					// Padding(14, 16) 必须与实体卡一致：框架的 Grow 是在 flex
					// base（min-content，下限为 padding）之上再均分剩余空间；
					// 空 Box 若没有 padding，base 会比实体卡少 32，末行两张卡
					// 各被拉宽约 10、空槽窄约 21，分割线就与上一行错开。
					ui.Box(c).Grow(1).MinWidth(0).Height(92).Padding(14, 16)
				}
			}
		})
	}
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
		Grow(1).MinWidth(0).MaxWidth(280).Height(134).Padding(18, 14).Radius(theme.CardRadius).
		Cursor(ui.CursorPointer)
	hov := card.Hovered()
	card.Background(card.AnimateColor("bg", theme.FilledSurface(pal, hov), ui.Animation{Duration: theme.HoverAnimDuration}))
	card = theme.RaisedCard(card, pal, hov)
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
		Gap(12).Cursor(ui.CursorPointer)
	hov := card.Hovered()
	card.Background(card.AnimateColor("bg", theme.FilledSurface(pal, hov), ui.Animation{Duration: theme.HoverAnimDuration}))
	card = theme.RaisedCard(card, pal, hov)
	if card.Clicked() && onOpen != nil {
		onOpen(sc.Route)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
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
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					latText := fmt.Sprintf("在线 · %dms", sc.LatencyMs)
					dot := pal.StatusOnline
					txtCol := pal.StatusOnlineText
					if !sc.Online {
						dot = pal.StatusWarn
						txtCol = pal.StatusWarnText
						latText = "离线"
					}
					ui.Text(c, latText).FontSize(11).TextColor(txtCol).FontFeatures("tnum")
					ui.Box(c).Size(6, 6).Radius(3).Background(dot)
				})
			})
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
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
		Center().Gap(8).Cursor(ui.CursorPointer)
	hov := card.Hovered()
	card.Background(card.AnimateColor("bg", theme.FilledSurface(pal, hov), ui.Animation{Duration: theme.HoverAnimDuration}))
	card = theme.RaisedCard(card, pal, hov)
	if card.Clicked() && onAdd != nil {
		onAdd()
	}
	card.Children(func() {
		ui.Box(c).Size(28, 28).Radius(14).Background(pal.WashHover).Center().Children(func() {
			ui.Icon(c, theme.IconPlus).Size(14, 14).TextColor(pal.Accent)
		})
		ui.Text(c, "添加媒体源").FontSize(13).FontWeight(600).TextColor(pal.Text)
		ui.Text(c, "接入本地库 / Emby / fnOS / IPTV").FontSize(11).TextColor(pal.TextMuted).SingleLine()
	})
}
