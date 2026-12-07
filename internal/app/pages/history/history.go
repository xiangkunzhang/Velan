// Package history renders the standalone watch history management page.
package history

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// State holds UI filter/search state for the history page.
type State struct {
	Category string // "all" | "local" | "mediaserver" | "iptv"
	Query    string
	List     ui.ListState
}

// Actions wires history interactions back to the application shell.
type Actions struct {
	OnResume          func(rec core.WatchRecord)
	OnDelete          func(rec core.WatchRecord)
	OnToggleCompleted func(rec core.WatchRecord)
	OnClear           func(category string)
}

var categoryTabs = []struct {
	ID    string
	Label string
}{
	{ID: "all", Label: "全部"},
	{ID: "local", Label: "本地"},
	{ID: "mediaserver", Label: "私有片库"},
	{ID: "iptv", Label: "IPTV"},
}

// Page renders the standalone watch history and resume management view.
func Page(c *ui.Context, h *core.History, st *State, act Actions) {
	pal := theme.ResolvePalette(c.Theme(), "")
	if st.Category == "" {
		st.Category = "all"
	}
	filtered := h.Filter(st.Category, st.Query)

	ui.Column(c).Fill().Padding(16, 24, 24, 24).Gap(14).Children(func() {
		// Header note + category filter tabs + search + clear action
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
			ui.Text(c, "观看记录仅保存在本机").FontSize(12).TextColor(pal.TextMuted)
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, tab := range categoryTabs {
					active := st.Category == tab.ID
					btn := ui.ButtonBase(c.Key("hist-cat-"+tab.ID)).Height(28).Padding(0, 12).Radius(14).Cursor(ui.CursorPointer)
					targetBg := ui.Transparent
					col := pal.TextBody
					if active {
						targetBg = pal.Acrylic.Selection
						col = pal.Acrylic.Accent
					} else if btn.Hovered() {
						targetBg = pal.WashHover // Ghost：静息透明，悬停只上到最轻一级
					}
					btn.Background(btn.AnimateColor("bg", targetBg, ui.Animation{Duration: theme.HoverAnimDuration}))
					btn.Children(func() {
						ui.Box(c).Fill().Center().Children(func() {
							ui.Text(c, tab.Label).FontSize(12).FontWeight(500).TextColor(col)
						})
					})
					if btn.Clicked() {
						st.Category = tab.ID
					}
				}
			})
			ui.Spacer(c)
			theme.SearchField(c, "hist-search", pal, &st.Query, "筛选历史记录").Width(190)
			if len(filtered) > 0 && act.OnClear != nil {
				if theme.SecondaryButton(c, "hist-clear", pal, theme.IconTrash, "清空历史") {
					act.OnClear(st.Category)
				}
			}
		})

		if len(filtered) == 0 {
			desc := "播放任意本地视频、私有片库或 IPTV 后，进度会自动保存在本机"
			if st.Query != "" || st.Category != "all" {
				desc = "当前筛选条件下没有匹配的观看记录"
			}
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				theme.EmptyState(c, pal, theme.IconHistory, "暂无观看记录", desc, "", nil)
			})
			return
		}

		today, yesterday, earlier := groupByDate(filtered, time.Now())
		ui.Scroll(c.Key("hist-scroll")).Grow(1).FillWidth().Gap(16).Children(func() {
			renderGroup(c, pal, "今天", today, act)
			renderGroup(c, pal, "昨天", yesterday, act)
			renderGroup(c, pal, "更早", earlier, act)
		})
	})
}

func groupByDate(records []core.WatchRecord, now time.Time) (today, yesterday, earlier []core.WatchRecord) {
	y, m, d := now.Date()
	startToday := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	startYesterday := startToday.AddDate(0, 0, -1)
	for _, rec := range records {
		switch {
		case !rec.UpdatedAt.Before(startToday):
			today = append(today, rec)
		case !rec.UpdatedAt.Before(startYesterday):
			yesterday = append(yesterday, rec)
		default:
			earlier = append(earlier, rec)
		}
	}
	return today, yesterday, earlier
}

func renderGroup(c *ui.Context, pal theme.Palette, title string, records []core.WatchRecord, act Actions) {
	if len(records) == 0 {
		return
	}
	ui.Column(c.Key("hist-grp-" + title)).FillWidth().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(pal.TextMuted)
		for i, rec := range records {
			renderRecordCard(c, pal, i, rec, act)
		}
	})
}

func renderRecordCard(c *ui.Context, pal theme.Palette, idx int, rec core.WatchRecord, act Actions) {
	key := fmt.Sprintf("hist-row-%d-%s:%s", idx, rec.Ref.Source, rec.Ref.ID)
	card := ui.Row(c.Key(key)).
		FillWidth().Padding(12, 16).Radius(theme.CardRadius).
		Border(1, pal.Border).AlignItems(ui.Center).Gap(14).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	if card.Hovered() {
		targetBg = pal.WashHover // Ghost：静息透明，悬停只上到最轻一级
	}
	card.Background(card.AnimateColor("bg", targetBg, ui.Animation{Duration: theme.HoverAnimDuration}))

	card.Children(func() {
		// Left 44x60 thumbnail / icon well
		ui.Box(c).Size(44, 60).Radius(8).Background(pal.WashHover).Center().Shrink(0).Children(func() {
			ic := theme.IconFilm
			switch rec.Ref.Kind {
			case core.KindChannel:
				ic = theme.IconTV
			case core.KindAudio:
				ic = theme.IconMusic
			case core.KindImage:
				ic = theme.IconImage
			}
			ui.Icon(c, ic).Size(20, 20).TextColor(pal.Accent)
		})

		// Center metadata + 3px progress bar
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, rec.Title).FontSize(14).FontWeight(600).TextColor(pal.Text).SingleLine()
			ui.Text(c, formatProgress(rec)).FontSize(12).TextColor(pal.TextMuted).FontFeatures("tnum").SingleLine()
			pct := progressRatio(rec)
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
			ui.Text(c, sourceLabel(rec.Ref.Source)).FontSize(11).TextColor(pal.TextMuted).SingleLine()
		})

		// Right actions: Resume primary button + remove button
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			if theme.PrimaryButton(c, "hist-play-"+key, pal, theme.IconPlay, "继续播放") && act.OnResume != nil {
				act.OnResume(rec)
			}
			delBtn := ui.ButtonBase(c.Key("hist-del-"+key)).
				Size(30, 30).Radius(8).Border(1, pal.Border).Cursor(ui.CursorPointer).Tooltip("删除记录")
			delBtn.Background(delBtn.AnimateColor("bg", theme.FilledSurface(pal, delBtn.Hovered()),
				ui.Animation{Duration: theme.HoverAnimDuration}))
			delBtn.Children(func() {
				ui.Box(c).Fill().Center().Children(func() {
					ui.Icon(c, theme.IconTrash).Size(14, 14).TextColor(pal.TextMuted)
				})
			})
			if delBtn.Clicked() && act.OnDelete != nil {
				act.OnDelete(rec)
			}
		})
	})

	if card.Clicked() && act.OnResume != nil {
		act.OnResume(rec)
	}
}

func progressRatio(rec core.WatchRecord) float32 {
	if rec.Completed {
		return 1
	}
	if rec.Duration <= 0 || rec.Position <= 0 {
		return 0
	}
	r := float32(rec.Position / rec.Duration)
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return r
}

func sourceLabel(source string) string {
	switch {
	case source == "local":
		return "本地"
	case strings.HasPrefix(source, "localdb:"):
		return "本地媒体库"
	case strings.HasPrefix(source, "mediaserver:"):
		return "私有片库"
	case strings.HasPrefix(source, "fnos:") || strings.HasPrefix(source, "alist:") || strings.HasPrefix(source, "webdav:"):
		return "在线媒体库"
	case source == "iptv":
		return "IPTV"
	default:
		return "其他"
	}
}

func formatProgress(rec core.WatchRecord) string {
	if rec.Completed {
		return "已看完 · " + formatSec(rec.Duration)
	}
	if rec.Duration > 0 {
		return fmt.Sprintf("看到 %s / %s", formatSec(rec.Position), formatSec(rec.Duration))
	}
	return fmt.Sprintf("看到 %s", formatSec(rec.Position))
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
