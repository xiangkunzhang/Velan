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

// PosterGridState holds feed and filter state for one online/media-server poster grid.
type PosterGridState struct {
	SourceID     string
	Title        string
	Capabilities core.Capabilities
	Mode         string // "recommend" | "rank" | "new" | "hotsearch" | "category" | "search"
	Category     string
	SubFilter    string // selected 2nd-level board ID (e.g. Hongguo 9 boards)
	SelectedDate string // selected YYYYMMDD date for Hongguo 新剧上线
	SearchQuery  string
	Modes        []core.Section
	Categories   []core.Section
	SubFilters   []core.Section
	Dates        []string

	Items      []core.Item
	Seen       map[string]bool
	NextCursor string
	Total      int
	HasMore    bool
	Started    bool
	Stale      bool
	Loading    bool
	Err        string
	Tries      int
	ErrAt      time.Time
	GridState  ui.GridState

	// CategoryFilter narrows the grid to one category: "" (all), "vod",
	// "live" or "folder". ShowCategoryFilter turns the filter chips on.
	CategoryFilter     string
	ShowCategoryFilter bool
}

// PosterFilterTab is one category filter chip of the poster grid.
type PosterFilterTab struct {
	ID    string
	Label string
}

// PosterFilterTabs are the category filters of the poster grid, in order.
var PosterFilterTabs = []PosterFilterTab{
	{ID: "", Label: "全部"},
	{ID: "vod", Label: "影视剧集"},
	{ID: "live", Label: "直播频道"},
	{ID: "folder", Label: "目录与歌单"},
}

// MatchesCategory reports whether the item belongs to the category: live is
// channels and live rooms, folder is directories and playlists, vod is
// everything else.
func MatchesCategory(it core.Item, category string) bool {
	switch category {
	case "live":
		return it.Ref.Kind == core.KindChannel || it.Ref.Kind == core.KindLiveRoom
	case "folder":
		return it.Ref.Kind == core.KindFolder
	case "vod":
		return it.Ref.Kind != core.KindChannel && it.Ref.Kind != core.KindLiveRoom &&
			it.Ref.Kind != core.KindFolder
	}
	return true
}

// FilterByCategory keeps the items of one category. An empty category keeps
// everything.
func FilterByCategory(items []core.Item, category string) []core.Item {
	if category == "" {
		return items
	}
	out := make([]core.Item, 0, len(items))
	for _, it := range items {
		if MatchesCategory(it, category) {
			out = append(out, it)
		}
	}
	return out
}

func (s *PosterGridState) ResetFeed() {
	s.Items = nil
	s.Seen = make(map[string]bool)
	s.NextCursor = ""
	s.Total = 0
	s.HasMore = true
	s.Started = false
	s.Loading = false
	s.Err = ""
	s.Tries = 0
}

func (s *PosterGridState) AppendPage(p core.Page) {
	if s.Stale {
		s.Items = nil
		s.Seen = make(map[string]bool)
		s.Stale = false
	}
	if s.Seen == nil {
		s.Seen = make(map[string]bool)
	}
	added := 0
	for _, it := range p.Items {
		if it.Ref.ID == "" || s.Seen[it.Ref.ID] {
			continue
		}
		s.Seen[it.Ref.ID] = true
		s.Items = append(s.Items, it)
		added++
	}
	s.NextCursor = p.Next
	if p.Total > 0 {
		s.Total = p.Total
	}
	s.HasMore = p.Next != "" && added > 0
	if len(p.SubFilters) > 0 {
		s.SubFilters = p.SubFilters
		found := false
		for _, sf := range p.SubFilters {
			if sf.ID == s.SubFilter {
				found = true
				break
			}
		}
		if !found {
			s.SubFilter = p.SubFilters[0].ID
		}
	}
	if len(p.Dates) > 0 {
		s.Dates = p.Dates
		if s.SelectedDate == "" {
			today := shanghaiNow(time.Now()).Format("20060102")
			s.SelectedDate = p.Dates[0]
			for _, d := range p.Dates {
				if d == today {
					s.SelectedDate = today
					break
				}
			}
		}
	}
}

type PosterGridActions struct {
	OnLoadMore        func()
	OnSelectMode      func(mode string)
	OnSelectCat       func(cat string)
	OnSelectSubFilter func(sub string)
	OnSelectDate      func(date string)
	OnSearch          func(q string)
	OnOpenDetail      func(item core.Item)
	OnToggleFav       func(item core.Item)
	IsFav             func(ref core.ItemRef) bool
}

// PosterGridPage renders a virtualized 3:4 poster grid inside BrowseShell.
func PosterGridPage(c *ui.Context, st *PosterGridState, img *imageloader.Loader, act PosterGridActions) {
	t := c.Theme()
	pal := theme.ResolvePalette(t, "")
	isHongguo := st.SourceID == "online:hongguo"
	hasCaps := st.Capabilities != (core.Capabilities{})
	hasSubRow := (isHongguo || st.Capabilities.HasRank) && st.Mode == "rank" && len(st.SubFilters) > 0
	hasCatRow := (!hasCaps || st.Capabilities.HasCategories) && len(st.Categories) > 0 && (st.Mode == "rank" || st.Mode == "category")
	hasDateRow := (isHongguo || st.Capabilities.HasReleaseCalendar) && st.Mode == "new" && len(st.Dates) > 0

	controlsH := float32(38)
	if hasSubRow {
		controlsH += 34
	}
	if hasCatRow {
		controlsH += 34
	}
	if hasDateRow {
		controlsH += 34
	}

	Shell(c, st.Title, controlsH,
		func() {
			sf := theme.SearchField(c, "pg-search-"+st.SourceID, pal, &st.SearchQuery, "搜索 "+st.Title).
				Width(220)
			if sf.Submitted() && act.OnSearch != nil {
				act.OnSearch(st.SearchQuery)
			}
		},
		func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				if st.ShowCategoryFilter {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						for _, tab := range PosterFilterTabs {
							active := st.CategoryFilter == tab.ID
							b := ui.ButtonBase(c.Key("pg-cat-" + tab.ID)).Height(26).Padding(0, 12).Radius(6).
								Cursor(ui.CursorPointer)
							if active {
								b.Background(t.Accent.Alpha(0.22)).TextColor(t.Accent)
							} else if b.Hovered() {
								b.Background(t.Text.Alpha(0.07))
							}
							b.Children(func() {
								ui.Text(c, tab.Label).FontSize(12)
							})
							if b.Clicked() {
								st.CategoryFilter = tab.ID
							}
						}
					})
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					for _, m := range st.Modes {
						active := st.Mode == m.ID
						b := ui.ButtonBase(c.Key("mode-"+m.ID)).Height(28).Padding(0, 12).Radius(7).Cursor(ui.CursorPointer)
						if active {
							b.Background(t.Accent).TextColor(t.AccentText)
						} else if b.Hovered() {
							b.Background(t.Text.Alpha(0.08))
						} else {
							b.Background(t.Text.Alpha(0.04))
						}
						b.Children(func() {
							ui.Text(c, m.Label).FontSize(12.5).FontWeight(500)
						})
						if b.Clicked() && act.OnSelectMode != nil {
							act.OnSelectMode(m.ID)
						}
					}
					ui.Spacer(c)
					if len(st.Items) > 0 {
						stat := fmt.Sprintf("已加载 %d 部", len(st.Items))
						if st.Total > 0 {
							stat = fmt.Sprintf("共 %d 部 · 已加载 %d", st.Total, len(st.Items))
						}
						ui.Text(c, stat).FontSize(11.5).TextColor(t.TextMuted).FontFeatures("tnum")
					}
					if st.HasMore && act.OnLoadMore != nil {
						lbl := "加载更多"
						if st.Loading {
							lbl = "加载中…"
						}
						mb := ui.ButtonBase(c.Key("pg-load-more")).Height(24).Padding(0, 10).Radius(6).
							Background(t.Text.Alpha(0.06)).Cursor(ui.CursorPointer)
						mb.Children(func() {
							ui.Text(c, lbl).FontSize(11.5).TextColor(t.TextMuted)
						})
						if mb.Clicked() && !st.Loading {
							act.OnLoadMore()
						}
					}
				})
				if hasSubRow {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						for _, sub := range st.SubFilters {
							active := st.SubFilter == sub.ID
							b := ui.ButtonBase(c.Key("sub-"+sub.ID)).Height(26).Padding(0, 10).Radius(6).Cursor(ui.CursorPointer)
							if active {
								b.Background(t.Accent.Alpha(0.22)).TextColor(t.Accent)
							} else if b.Hovered() {
								b.Background(t.Text.Alpha(0.07))
							}
							b.Children(func() {
								ui.Text(c, sub.Label).FontSize(12)
							})
							if b.Clicked() && act.OnSelectSubFilter != nil {
								act.OnSelectSubFilter(sub.ID)
							}
						}
					})
				}
				if hasDateRow {
					nowCST := shanghaiNow(c.Now())
					ui.Row(c).FillWidth().Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
						for _, d := range st.Dates {
							active := st.SelectedDate == d
							lbl := formatReleaseDateLabel(d, nowCST)
							b := ui.ButtonBase(c.Key("date-"+d)).Height(26).Padding(0, 9).Radius(6).Cursor(ui.CursorPointer)
							if active {
								b.Background(t.Accent.Alpha(0.22)).TextColor(t.Accent)
							} else if b.Hovered() {
								b.Background(t.Text.Alpha(0.07))
							}
							b.Children(func() {
								ui.Text(c, lbl).FontSize(12).FontFeatures("tnum")
							})
							if b.Clicked() && act.OnSelectDate != nil {
								act.OnSelectDate(d)
							}
						}
					})
				}
				if hasCatRow {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						for _, cat := range st.Categories {
							active := st.Category == cat.ID
							b := ui.ButtonBase(c.Key("cat-"+cat.ID)).Height(26).Padding(0, 10).Radius(6).Cursor(ui.CursorPointer)
							if active {
								b.Background(t.Accent.Alpha(0.18)).TextColor(t.Accent)
							} else if b.Hovered() {
								b.Background(t.Text.Alpha(0.07))
							}
							b.Children(func() {
								ui.Text(c, cat.Label).FontSize(12)
							})
							if b.Clicked() && act.OnSelectCat != nil {
								act.OnSelectCat(cat.ID)
							}
						}
					})
				}
			})
		},
		func() {
			topPad := float32(12)
			items := FilterByCategory(st.Items, st.CategoryFilter)
			if len(items) == 0 {
				if len(st.Items) == 0 {
					posterEmptyState(c, st, topPad, act.OnLoadMore)
					return
				}
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Children(func() {
					ui.Text(c, "该分类下没有内容").FontSize(14).TextColor(t.TextMuted)
				})
				return
			}
			w, h := c.Size()
			const cellMinW = float32(176)
			const padX = float32(24)
			gap := c.Theme().Space(2)
			inner := max(cellMinW, w-2*padX)
			cols := max(1, int((inner+gap)/(cellMinW+gap)))
			cellW := (inner - float32(cols-1)*gap) / float32(cols)
			rowH := (cellW-16)*4/3 + 64

			n := len(items)
			rows := (n + cols - 1) / cols
			viewH := max(1, h-topPad-28)
			if float32(rows)*rowH <= viewH+rowH*0.5 && st.HasMore && !st.Loading && act.OnLoadMore != nil {
				act.OnLoadMore()
			}
			ui.GridView(c, &st.GridState, n, cellMinW, rowH, func(i int) {
				posterCard(c, items[i], img, act)
				if i >= n-cols*2 && st.HasMore && !st.Loading && act.OnLoadMore != nil {
					act.OnLoadMore()
				}
			}).Fill().Padding(topPad, padX, 28, padX).ScrollbarInsets(topPad, 0, 0, 0)
		},
	)
}

func posterEmptyState(c *ui.Context, st *PosterGridState, topPad float32, retryFn func()) {
	t := c.Theme()
	pal := theme.ResolvePalette(t, "")
	ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Gap(10).Children(func() {
		switch {
		case st.Err != "" && st.Tries < 4:
			wait := time.Duration(2<<st.Tries) * time.Second
			if since := time.Since(st.ErrAt); since >= wait {
				st.Tries++
				if retryFn != nil {
					retryFn()
				}
			} else {
				c.After(wait - since)
			}
			theme.BrandLoader(c, 64, "网络不稳定，正在重试…", t.TextMuted, true)
		case st.Err != "":
			ui.Text(c, "加载失败").FontSize(15).FontWeight(600)
			ui.Text(c, st.Err).FontSize(12.5).TextColor(t.TextMuted).MaxWidth(400).TextAlign(ui.Center)
			if theme.SecondaryButton(c, "pg-retry", pal, nil, "重试") && retryFn != nil {
				st.Tries = 0
				retryFn()
			}
		case st.Loading || !st.Started:
			ui.Spinner(c).FontSize(22).Label("正在加载")
			if !st.Started && retryFn != nil {
				retryFn()
			}
		default:
			ui.Text(c, "暂无内容").FontSize(14).TextColor(t.TextMuted)
		}
	})
}

func posterCard(c *ui.Context, it core.Item, img *imageloader.Loader, act PosterGridActions) {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("card-" + it.Ref.Source + "-" + it.Ref.ID)).Fill().Label(it.Title).Cursor(ui.CursorPointer)
	fav := act.IsFav != nil && act.IsFav(it.Ref)
	b.ContextMenu(func(m *ui.Menu) {
		lbl := "收藏"
		if fav {
			lbl = "取消收藏"
		}
		if m.Item(lbl).Chosen() && act.OnToggleFav != nil {
			act.OnToggleFav(it)
		}
	})
	b.Children(func() {
		ui.Column(c).Fill().Padding(4, 8, 12, 8).Gap(8).Children(func() {
			poster := ui.Box(c).Grow(1).FillWidth().MinHeight(0).Radius(10).Clip().Background(t.Text.Alpha(0.06))
			if b.Hovered() {
				poster.Border(2, t.Accent)
			}
			poster.Children(func() {
				if bmp, alpha := img.Get(c, it.Poster); bmp != nil {
					ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
				}
				if it.Index > 0 {
					ui.Box(c).Absolute().Top(6).Left(6).Padding(2, 6).Radius(5).
						Background(ui.RGBA(12, 14, 18, 0.78)).Children(func() {
						ui.Textf(c, "#%d", it.Index).FontSize(11).Bold().TextColor(theme.White()).FontFeatures("tnum")
					})
				}
				if fav {
					ui.Box(c).Absolute().Top(6).Right(6).Padding(2, 6).Radius(5).
						Background(ui.RGBA(12, 14, 18, 0.78)).Children(func() {
						ui.Text(c, "★").FontSize(11).TextColor(ui.Hex("#e5a93c"))
					})
				}
			})

			ui.Column(c).Height(38).Shrink(0).Gap(2).Children(func() {
				ui.Text(c, it.Title).FontSize(13.5).FontWeight(500).SingleLine()
				sub := it.Subtitle
				if sub == "" && it.Children > 0 {
					sub = fmt.Sprintf("%d 集", it.Children)
				}
				ui.Text(c, sub).FontSize(11.5).TextColor(t.TextMuted).SingleLine().FontFeatures("tnum")
			})
		})
	})
	if b.Clicked() {
		if strings.HasPrefix(it.Ref.ID, "query:") && act.OnSearch != nil {
			q := it.Extra["query"]
			if q == "" {
				q = strings.TrimPrefix(it.Ref.ID, "query:")
			}
			act.OnSearch(q)
			return
		}
		if act.OnOpenDetail != nil {
			act.OnOpenDetail(it)
		}
	}
}

var shanghaiZone = time.FixedZone("CST", 8*3600)

func shanghaiNow(now time.Time) time.Time {
	if now.IsZero() {
		now = time.Now()
	}
	return now.In(shanghaiZone)
}

func formatReleaseDateLabel(ymd string, nowCST time.Time) string {
	t, err := time.ParseInLocation("20060102", ymd, shanghaiZone)
	if err != nil {
		return ymd
	}
	today := nowCST.Format("20060102")
	yesterday := nowCST.AddDate(0, 0, -1).Format("20060102")
	tomorrow := nowCST.AddDate(0, 0, 1).Format("20060102")
	switch ymd {
	case yesterday:
		return "昨天"
	case today:
		return "今天"
	case tomorrow:
		return "明天"
	default:
		return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
	}
}
