package list

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
)

type ChannelListState struct {
	Channels     []core.Item
	Groups       []string
	ActiveGroup  string
	SearchQuery  string
	Loading      bool
	Err          string
	Probing      bool
	ProbeDone    int
	ProbeTotal   int
	ManageMode   bool
	StatusNotice string
	ListState    ui.ListState
}

type ChannelListActions struct {
	Images         *imageloader.Loader
	OnAddSub       func()
	OnManageSubs   func()
	OnManageGroups func()
	OnAddChannel   func()
	OnEditChannel  func(item core.Item)
	OnProbeGroup   func()
	OnHideDead     func()
	OnRefresh      func()
	OnSelectGroup  func(group string)
	OnPlayChannel  func(item core.Item)
	OnToggleFav    func(item core.Item)
	IsFav          func(ref core.ItemRef) bool
}

func ChannelListPage(c *ui.Context, st *ChannelListState, act ChannelListActions) {
	pal := theme.ResolvePalette(c.Theme(), "")
	Shell(c, "IPTV 电视直播", 0,
		func() {
			theme.SearchField(c, "iptv-search", pal, &st.SearchQuery, "搜索频道名或分组").Width(190)
			probeLbl := "测活"
			if st.Probing {
				probeLbl = fmt.Sprintf("测活中 %d/%d", st.ProbeDone, st.ProbeTotal)
			}
			if theme.SecondaryButtonState(c, "iptv-probe", pal, nil, probeLbl, st.Probing || len(st.Channels) == 0) &&
				act.OnProbeGroup != nil {
				act.OnProbeGroup()
			}
			if act.OnHideDead != nil && hasFailedProbe(st.Channels) {
				if theme.SecondaryButton(c, "iptv-hide-dead", pal, nil, "隐藏失效") {
					act.OnHideDead()
				}
			}
			editLbl := "编辑"
			if st.ManageMode {
				editLbl = "完成编辑"
			}
			if theme.SecondaryButton(c, "iptv-edit-mode", pal, nil, editLbl) {
				st.ManageMode = !st.ManageMode
			}
			if st.ManageMode && act.OnAddChannel != nil {
				if theme.SecondaryButton(c, "iptv-add-ch", pal, theme.IconPlus, "频道") {
					act.OnAddChannel()
				}
			}
			if act.OnManageGroups != nil && theme.SecondaryButton(c, "iptv-groups-mgr", pal, nil, "分组") {
				act.OnManageGroups()
			}
			if act.OnManageSubs != nil && theme.SecondaryButton(c, "iptv-subs-mgr", pal, nil, "管理订阅") {
				act.OnManageSubs()
			}
			if theme.SecondaryButton(c, "iptv-refresh", pal, nil, "刷新") && act.OnRefresh != nil {
				act.OnRefresh()
			}
			if theme.PrimaryButton(c, "iptv-add", pal, theme.IconPlus, "添加订阅") && act.OnAddSub != nil {
				act.OnAddSub()
			}
		},
		nil,
		func() {
			filtered := filterChannels(st.Channels, st.ActiveGroup, st.SearchQuery, act.IsFav)
			switch {
			case st.Loading && len(st.Channels) == 0:
				ui.Column(c).Fill().Padding(24).Center().Children(func() {
					theme.BrandLoader(c, 58, "正在加载 IPTV 订阅…", pal.TextMuted, true)
				})
			case st.Err != "" && len(st.Channels) == 0:
				theme.EmptyState(c, pal, theme.IconTV, "订阅加载失败", st.Err, "重试", act.OnRefresh)
			case len(st.Channels) == 0:
				theme.EmptyState(c, pal, theme.IconTV, "尚未导入 IPTV 频道列表", "导入 M3U / TXT 订阅地址后即可按分组浏览与观看直播", "添加订阅", act.OnAddSub)
			default:
				groupCounts, favCount := countChannelGroups(st.Channels, act.IsFav)
				ui.Row(c).Fill().Padding(8, 24, 20, 24).Gap(16).Children(func() {
					// Left Group Rail (176px)
					ui.Scroll(c.Key("iptv-grp-scroll")).Width(176).FillHeight().Shrink(0).Gap(4).Children(func() {
						renderGroupRailItem(c, pal, "", "全部频道", len(st.Channels), st.ActiveGroup == "", act.OnSelectGroup)
						if favCount > 0 || st.ActiveGroup == "__fav__" {
							renderGroupRailItem(c, pal, "__fav__", "收藏频道", favCount, st.ActiveGroup == "__fav__", act.OnSelectGroup)
						}
						for _, g := range st.Groups {
							renderGroupRailItem(c, pal, g, g, groupCounts[g], st.ActiveGroup == g, act.OnSelectGroup)
						}
					})

					// Right 2-column Channel Card Grid
					if len(filtered) == 0 {
						ui.Box(c).Grow(1).FillHeight().Children(func() {
							theme.EmptyState(c, pal, theme.IconTV, "没有匹配的频道", "请更换搜索关键词或切换左侧分组", "", nil)
						})
						return
					}
					ui.Scroll(c.Key("iptv-ch-scroll")).Grow(1).FillHeight().Gap(10).Children(func() {
						for rowStart := 0; rowStart < len(filtered); rowStart += 2 {
							ui.Row(c.Key(fmt.Sprintf("iptv-row-%d", rowStart))).FillWidth().Gap(12).Children(func() {
								for col := 0; col < 2; col++ {
									idx := rowStart + col
									if idx < len(filtered) {
										renderChannelCard(c, pal, st, filtered[idx], act)
									} else {
										ui.Box(c).Grow(1).MinWidth(0)
									}
								}
							})
						}
					})
				})
			}
		},
	)
}

func renderGroupRailItem(c *ui.Context, pal theme.Palette, id, label string, count int, active bool, onSelect func(string)) {
	btn := ui.Row(c.Key("iptv-grp-"+id)).
		FillWidth().Height(34).Padding(0, 12).Radius(8).
		AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	textCol := pal.TextBody
	if active {
		targetBg = ui.RGBA(45, 212, 191, 0.12)
		textCol = pal.Accent
		btn.Border(1, pal.Accent.Alpha(0.35))
	} else if btn.Hovered() {
		targetBg = pal.WashHover
	}
	btn.Background(btn.AnimateColor("bg", targetBg, ui.Animation{Duration: 120 * time.Millisecond}))
	btn.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(textCol).Grow(1).SingleLine()
		ui.Text(c, fmt.Sprintf("%d", count)).FontSize(11).TextColor(pal.TextMuted).FontFeatures("tnum")
	})
	if btn.Clicked() && onSelect != nil {
		onSelect(id)
	}
}

func renderChannelCard(c *ui.Context, pal theme.Palette, st *ChannelListState, ch core.Item, act ChannelListActions) {
	card := ui.Row(c.Key("ch-"+ch.Ref.ID)).
		Grow(1).MinWidth(0).Height(68).Padding(10, 14).Radius(10).
		Border(1, pal.Border).AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	if card.Hovered() {
		targetBg = pal.WashHover
	}
	card.Background(card.AnimateColor("bg", targetBg, ui.Animation{Duration: 120 * time.Millisecond}))

	isFav := act.IsFav != nil && act.IsFav(ch.Ref)
	actionClicked := false

	card.Children(func() {
		// Left 36x36 rounded logo tile
		ui.Box(c).Size(36, 36).Radius(8).Background(pal.WashHover).Clip().Center().Shrink(0).Children(func() {
			if act.Images != nil && ch.Poster != "" {
				if bmp, alpha := act.Images.Get(c, ch.Poster); bmp != nil {
					ui.Image(c, bmp).Fill().Fit(ui.Contain).Opacity(alpha)
					return
				}
			}
			ui.Icon(c, theme.IconTV).Size(16, 16).TextColor(pal.TextMuted)
		})

		// Center title + subtitle
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, ch.Title).FontSize(13.5).FontWeight(600).TextColor(pal.Text).SingleLine()
			sub := ch.Subtitle
			if ch.Children > 1 {
				lineInfo := fmt.Sprintf("%d 条线路", ch.Children)
				if sub != "" {
					sub = sub + " · " + lineInfo
				} else {
					sub = lineInfo
				}
			}
			if sub != "" {
				ui.Text(c, sub).FontSize(11.5).TextColor(pal.TextMuted).SingleLine()
			}
		})

		if probe := ch.Extra["probe"]; probe != "" {
			if strings.HasPrefix(probe, "ok:") {
				ms := strings.TrimPrefix(probe, "ok:")
				ui.Box(c).Padding(2, 6).Radius(5).Background(pal.StatusOnline.Alpha(0.14)).Shrink(0).Children(func() {
					ui.Text(c, ms).FontSize(10.5).TextColor(pal.StatusOnline).FontFeatures("tnum")
				})
			} else {
				ui.Box(c).Padding(2, 6).Radius(5).Background(pal.StatusError.Alpha(0.14)).Shrink(0).Children(func() {
					ui.Text(c, "失效").FontSize(10.5).TextColor(pal.StatusError)
				})
			}
		}

		if st.ManageMode && act.OnEditChannel != nil {
			if theme.SecondaryButton(c, "ch-edit-"+ch.Ref.ID, pal, nil, "编辑") {
				actionClicked = true
				act.OnEditChannel(ch)
			}
		}

		if act.OnToggleFav != nil {
			starIcon := theme.IconStar
			starCol := pal.TextMuted
			if isFav {
				starIcon = theme.IconStarFilled
				starCol = pal.Accent
			}
			sb := ui.ButtonBase(c.Key("ch-fav-"+ch.Ref.ID)).Size(28, 28).Radius(6).Center().Cursor(ui.CursorPointer).Shrink(0)
			if sb.Hovered() {
				sb.Background(pal.WashHover)
			}
			sb.Children(func() {
				ui.Icon(c, starIcon).Size(14, 14).TextColor(starCol)
			})
			if sb.Clicked() {
				actionClicked = true
				act.OnToggleFav(ch)
			}
		}
	})

	if !actionClicked && card.Clicked() && act.OnPlayChannel != nil {
		act.OnPlayChannel(ch)
	}
}

func countChannelGroups(items []core.Item, isFav func(core.ItemRef) bool) (map[string]int, int) {
	counts := make(map[string]int)
	favCount := 0
	for _, it := range items {
		if g := it.Extra["group"]; g != "" {
			counts[g]++
		}
		if isFav != nil && isFav(it.Ref) {
			favCount++
		}
	}
	return counts, favCount
}

func filterChannels(items []core.Item, group, query string, isFav func(core.ItemRef) bool) []core.Item {
	q := strings.ToLower(strings.TrimSpace(query))
	var pinned, rest []core.Item
	for _, it := range items {
		fav := isFav != nil && isFav(it.Ref)
		if group == "__fav__" {
			if !fav {
				continue
			}
		} else if group != "" && it.Extra["group"] != group {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.Title), q) &&
			!strings.Contains(strings.ToLower(it.Extra["group"]), q) {
			continue
		}
		if fav {
			pinned = append(pinned, it)
		} else {
			rest = append(rest, it)
		}
	}
	return append(pinned, rest...)
}

func hasFailedProbe(items []core.Item) bool {
	for _, it := range items {
		if strings.HasPrefix(it.Extra["probe"], "fail:") {
			return true
		}
	}
	return false
}
