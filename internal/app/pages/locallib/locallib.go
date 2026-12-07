// Package locallib renders the persistent SQLite-backed local media library browser.
package locallib

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/list"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
)

// State holds UI state for the SQLite-backed local media library browser.
type State struct {
	Libraries   []local.Library
	ActiveLibID string // "" = all libraries
	Query       string
	FilterMode  string // "" | "unplayed" | "played" | "favorite"
	ActiveGenre string
	ActiveYear  int
	SortBy      string // "title" | "year" | "recent"
	Genres      []string
	Years       []int
	Items       []core.Item
	Total       int
	Loading     bool
	LoadingMore bool
	Scanning    bool
	Notice      string
	Err         string
	Grid        ui.GridState

	AddOpen bool
	AddName string
	AddPath string
	AddType string // "movies" | "tvshows" | "music" | "homevideos"
}

// Actions connects the local media library page to the app shell.
type Actions struct {
	OnSelectLib     func(libID string)
	OnSearch        func(q string)
	OnCycleFilter   func()
	OnSelectGenre   func(g string)
	OnCycleYear     func()
	OnSelectSort    func(sortBy string)
	OnLoadMore      func()
	OnScan          func()
	OnRemoveLib     func()
	OnBrowseLib     func(libID string)
	OnScanLib       func(libID string)
	OnRemoveLibByID func(libID string)
	OnOpenItem      func(it core.Item)
	OnOpenAdd       func()
	OnPickFolder    func()
	OnSubmitAdd     func()
}

// Page renders the local SQLite media library browser.
func Page(c *ui.Context, st *State, img *imageloader.Loader, act Actions) {
	t := c.Theme()
	pal := theme.ResolvePalette(t, "")

	controlsH := float32(72)
	if len(st.Genres) > 0 {
		controlsH = 104
	}

	list.Shell(c, "本地媒体库", controlsH,
		func() {
			sf := theme.SearchField(c, "ll-search", pal, &st.Query, "搜索本地媒体库").Width(190)
			if sf.Submitted() && act.OnSearch != nil {
				act.OnSearch(st.Query)
			}
			if theme.PrimaryButton(c, "ll-add", pal, theme.IconPlus, "添加库") && act.OnOpenAdd != nil {
				act.OnOpenAdd()
			}
			scanLbl := "扫描刷新"
			if st.Scanning {
				scanLbl = "扫描中…"
			}
			if theme.SecondaryButtonState(c, "ll-scan", pal, nil, scanLbl, st.Scanning || len(st.Libraries) == 0) &&
				!st.Scanning && act.OnScan != nil {
				act.OnScan()
			}
			if st.ActiveLibID != "" && act.OnRemoveLib != nil {
				if theme.SecondaryButton(c, "ll-del", pal, nil, "移除库") {
					act.OnRemoveLib()
				}
			}
		},
		func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				// Row 1: Libraries
				ui.ScrollHorizontal(c.Key("ll-libs-scroll")).FillWidth().Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						pillBtn(c, pal, "ll-lib-all", "全部", st.ActiveLibID == "", func() {
							if act.OnSelectLib != nil {
								act.OnSelectLib("")
							}
						})
						for _, lb := range st.Libraries {
							pillBtn(c, pal, "ll-lib-"+lb.ID, lb.Name, st.ActiveLibID == lb.ID, func() {
								if act.OnSelectLib != nil {
									act.OnSelectLib(lb.ID)
								}
							})
						}
						if st.Notice != "" {
							ui.Text(c, st.Notice).FontSize(12).TextColor(pal.Accent).SingleLine()
						}
					})
				})

				// Row 2: Filters + Sort + Count/LoadMore
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					filterLbl := "筛选: 全部"
					switch st.FilterMode {
					case "unplayed":
						filterLbl = "筛选: 未播"
					case "played":
						filterLbl = "筛选: 已播"
					case "favorite":
						filterLbl = "筛选: 收藏"
					}
					if theme.SecondaryButton(c, "ll-filter", pal, nil, filterLbl) && act.OnCycleFilter != nil {
						act.OnCycleFilter()
					}
					yearLbl := "年份: 全部"
					if st.ActiveYear > 0 {
						yearLbl = fmt.Sprintf("年份: %d", st.ActiveYear)
					}
					if theme.SecondaryButton(c, "ll-year", pal, nil, yearLbl) && act.OnCycleYear != nil {
						act.OnCycleYear()
					}
					sorts := []struct{ id, lbl string }{
						{"title", "名称"},
						{"year", "年份"},
						{"recent", "最近扫描"},
					}
					curSort := st.SortBy
					if curSort == "" {
						curSort = "title"
					}
					for _, so := range sorts {
						smallToggleBtn(c, pal, "ll-sort-"+so.id, so.lbl, curSort == so.id, func() {
							if act.OnSelectSort != nil {
								act.OnSelectSort(so.id)
							}
						})
					}
					ui.Spacer(c)
					if st.Total > 0 {
						ui.Textf(c, "%d/%d 项", len(st.Items), st.Total).FontSize(11).TextColor(pal.TextMuted).FontFeatures("tnum")
					}
					if len(st.Items) < st.Total && act.OnLoadMore != nil {
						lbl := "加载更多"
						if st.LoadingMore {
							lbl = "加载中…"
						}
						if theme.SecondaryButton(c, "ll-more", pal, nil, lbl) && !st.LoadingMore {
							act.OnLoadMore()
						}
					}
				})

				// Row 3: Genres
				if len(st.Genres) > 0 {
					ui.ScrollHorizontal(c.Key("ll-genres-scroll")).FillWidth().Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							allG := append([]string{""}, st.Genres...)
							for _, g := range allG {
								lbl := g
								if lbl == "" {
									lbl = "全部类型"
								}
								pillBtn(c, pal, "ll-gen-"+lbl, lbl, st.ActiveGenre == g, func() {
									if act.OnSelectGenre != nil {
										act.OnSelectGenre(g)
									}
								})
							}
						})
					})
				}
			})
		},
		func() {
			topPad := float32(12)
			switch {
			case len(st.Libraries) == 0:
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Gap(10).Children(func() {
					ui.Text(c, "尚未添加本地媒体库").FontSize(15).FontWeight(600).TextColor(pal.Text)
					ui.Text(c, "支持电影、剧集、音乐及家庭照片视频目录，基于 SQLite 离线索引与 .nfo 识别").
						FontSize(12.5).TextColor(pal.TextMuted)
					if theme.PrimaryButton(c, "ll-empty-add", pal, theme.IconPlus, "添加本地媒体库") && act.OnOpenAdd != nil {
						act.OnOpenAdd()
					}
				})
			case st.Loading && len(st.Items) == 0:
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Children(func() {
					theme.BrandLoader(c, 52, "正在查询本地索引…", pal.TextMuted, true)
				})
			case st.Err != "":
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Gap(8).Children(func() {
					ui.Text(c, "查询失败").FontSize(15).FontWeight(600).TextColor(pal.Text)
					ui.Text(c, st.Err).FontSize(12.5).TextColor(pal.DangerText)
				})
			case len(st.Items) == 0:
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Children(func() {
					ui.Text(c, "当前筛选暂无内容，可尝试点击「扫描刷新」").FontSize(13.5).TextColor(pal.TextMuted)
				})
			default:
				ui.GridView(c, &st.Grid, len(st.Items), float32(150), float32(248), func(i int) {
					it := st.Items[i]
					card := ui.ButtonBase(c.Key("ll-card-" + it.Ref.ID)).Fill().Radius(10).Cursor(ui.CursorPointer)
					card.Children(func() {
						ui.Column(c).Fill().Gap(6).Children(func() {
							ui.Box(c).FillWidth().Grow(1).MinHeight(0).Radius(10).Clip().Background(pal.WashChip).Children(func() {
								if img != nil && it.Poster != "" {
									if bmp, alpha := img.Get(c, it.Poster); bmp != nil {
										ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
										return
									}
								}
								ic := theme.IconFilm
								switch it.Ref.Kind {
								case core.KindAudio:
									ic = theme.IconMusic
								case core.KindImage:
									ic = theme.IconImage
								}
								ui.Box(c).Fill().Center().Children(func() {
									ui.Icon(c, ic).Size(32, 32).TextColor(pal.TextMuted.Alpha(0.5))
								})
							})
							ui.Text(c, it.Title).FontSize(12.5).FontWeight(500).TextColor(pal.Text).SingleLine()
							if it.Subtitle != "" {
								ui.Text(c, it.Subtitle).FontSize(11).TextColor(pal.TextMuted).SingleLine()
							}
						})
					})
					if card.Clicked() && act.OnOpenItem != nil {
						act.OnOpenItem(it)
					}
				}).Fill().Padding(topPad, 20, 24, 20).ScrollbarInsets(topPad, 0, 0, 0)
			}
		},
	)
}

// ManagePage renders the Local Media Library management page (/local-lib).
func ManagePage(c *ui.Context, st *State, act Actions) {
	pal := theme.ResolvePalette(c.Theme(), "")
	ui.Column(c).Fill().Padding(20, 28, 24, 28).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "媒体库管理").FontSize(20).FontWeight(700).TextColor(pal.Text)
				ui.Text(c, "管理本地影视、剧集、音乐与家庭照片目录索引，左侧栏可直达各个库").
					FontSize(12).TextColor(pal.TextMuted)
			})
			scanLbl := "全部扫描"
			if st.Scanning {
				scanLbl = "扫描中…"
			}
			if theme.SecondaryButtonState(c, "llm-scan-all", pal, nil, scanLbl, st.Scanning || len(st.Libraries) == 0) &&
				!st.Scanning && act.OnScan != nil {
				act.OnScan()
			}
			if theme.PrimaryButton(c, "llm-add", pal, theme.IconPlus, "添加库") && act.OnOpenAdd != nil {
				act.OnOpenAdd()
			}
		})

		if st.Notice != "" {
			ui.Text(c, st.Notice).FontSize(12).TextColor(pal.Accent)
		}

		if st.AddOpen {
			renderInlineAddCard(c, pal, st, act)
		}

		ui.Scroll(c.Key("llm-scroll")).Grow(1).FillWidth().Gap(10).Children(func() {
			if len(st.Libraries) == 0 {
				theme.EmptyState(c, pal, theme.IconFilm, "尚未添加本地媒体库",
					"点击右上角「添加库」选择本地目录，即可生成独立海报墙并自动同步至左侧栏",
					"添加库", act.OnOpenAdd)
				return
			}
			for _, lb := range st.Libraries {
				lib := lb
				row := ui.Row(c.Key("llm-row-"+lib.ID)).
					FillWidth().Padding(14, 16).Radius(theme.CardRadius).
					Background(pal.WashChip).Border(1, pal.Border).AlignItems(ui.Center).Gap(14)
				row.Children(func() {
					ui.Box(c).Size(36, 36).Radius(9).Background(pal.Acrylic.Selection).Center().Shrink(0).Children(func() {
						ui.Icon(c, theme.IconFilm).Size(18, 18).TextColor(pal.Accent)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, lib.Name).FontSize(14).FontWeight(600).TextColor(pal.Text).SingleLine()
							ui.Box(c).Padding(2, 7).Radius(5).Background(pal.WashHover).Children(func() {
								ui.Text(c, libTypeLabel(lib.CollectionType)).FontSize(10.5).TextColor(pal.Accent)
							})
						})
						ui.Text(c, lib.RootPath).FontSize(11.5).TextColor(pal.TextMuted).SingleLine()
					})
					ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
						if theme.SecondaryButton(c, "llm-browse-"+lib.ID, pal, nil, "浏览") && act.OnBrowseLib != nil {
							act.OnBrowseLib(lib.ID)
						}
						if theme.SecondaryButtonState(c, "llm-scan-"+lib.ID, pal, nil, "扫描", st.Scanning) && act.OnScanLib != nil {
							act.OnScanLib(lib.ID)
						}
						if theme.SecondaryButton(c, "llm-del-"+lib.ID, pal, theme.IconTrash, "移除") && act.OnRemoveLibByID != nil {
							act.OnRemoveLibByID(lib.ID)
						}
					})
				})
			}
		})
	})
}

func libTypeLabel(colType string) string {
	switch colType {
	case "movies":
		return "电影"
	case "tvshows":
		return "剧集"
	case "music":
		return "音乐"
	case "homevideos":
		return "照片与视频"
	default:
		return "综合"
	}
}

func renderInlineAddCard(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Column(c.Key("llm-add-card")).FillWidth().Padding(16, 18).Radius(theme.CardRadius).
		Background(pal.WashChip).Border(1, pal.Accent.Alpha(0.35)).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "添加本地媒体库").FontSize(14).FontWeight(600).TextColor(pal.Text).Grow(1)
			if theme.SecondaryButton(c, "llm-add-close", pal, nil, "取消") {
				st.AddOpen = false
			}
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.TextInput(c.Key("llm-add-name"), &st.AddName).Background(pal.WashChip).Border(1, pal.Border).Placeholder("媒体库名称（如：本地电影）").Grow(1)
			ui.TextInput(c.Key("llm-add-path"), &st.AddPath).Background(pal.WashChip).Border(1, pal.Border).Placeholder("本地目录路径…").Grow(2)
			if theme.SecondaryButton(c, "llm-add-pick", pal, theme.IconFolder, "选择目录") && act.OnPickFolder != nil {
				act.OnPickFolder()
			}
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "类型:").FontSize(12).TextColor(pal.TextMuted)
			types := []struct{ id, lbl string }{
				{"movies", "电影"},
				{"tvshows", "剧集"},
				{"music", "音乐"},
				{"homevideos", "照片与视频"},
			}
			if st.AddType == "" {
				st.AddType = "movies"
			}
			for _, tp := range types {
				pillBtn(c, pal, "llm-type-"+tp.id, tp.lbl, st.AddType == tp.id, func() {
					st.AddType = tp.id
				})
			}
			ui.Spacer(c)
			if theme.PrimaryButton(c, "llm-add-save", pal, theme.IconPlus, "添加并扫描") && act.OnSubmitAdd != nil {
				act.OnSubmitAdd()
			}
		})
	})
}

// RenderAddModal renders the "Add Local Media Library" modal overlay when opened from outside /local-lib.
func RenderAddModal(c *ui.Context, st *State, act Actions) {
	if st == nil || !st.AddOpen {
		return
	}
	pal := theme.ResolvePalette(c.Theme(), "")
	ui.Box(c.Key("ll-add-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(480).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "添加本地媒体库").FontSize(15.5).FontWeight(600).TextColor(pal.Text).Grow(1)
				if theme.SecondaryButton(c, "ll-add-close", pal, nil, "关闭") {
					st.AddOpen = false
				}
			})
			ui.TextInput(c.Key("ll-add-name"), &st.AddName).Background(pal.WashChip).Border(1, pal.Border).Placeholder("媒体库名称（如：本地电影）").FillWidth()
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("ll-add-path"), &st.AddPath).Background(pal.WashChip).Border(1, pal.Border).Placeholder("选择本地目录路径…").Grow(1)
				if theme.SecondaryButton(c, "ll-add-pick", pal, nil, "选择目录") && act.OnPickFolder != nil {
					act.OnPickFolder()
				}
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "类型:").FontSize(12.5).TextColor(pal.TextMuted)
				types := []struct{ id, lbl string }{
					{"movies", "电影"},
					{"tvshows", "剧集"},
					{"music", "音乐"},
					{"homevideos", "照片与视频"},
				}
				if st.AddType == "" {
					st.AddType = "movies"
				}
				for _, tp := range types {
					pillBtn(c, pal, "ll-type-"+tp.id, tp.lbl, st.AddType == tp.id, func() {
						st.AddType = tp.id
					})
				}
			})
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if theme.SecondaryButton(c, "ll-add-cancel", pal, nil, "取消") {
					st.AddOpen = false
				}
				if theme.PrimaryButton(c, "ll-add-save", pal, theme.IconPlus, "添加并扫描") && act.OnSubmitAdd != nil {
					act.OnSubmitAdd()
				}
			})
		})
	})
}

func pillBtn(c *ui.Context, pal theme.Palette, key, label string, active bool, onClick func()) {
	btn := ui.ButtonBase(c.Key(key)).Height(26).Padding(0, 11).Radius(13).Cursor(ui.CursorPointer)
	col := pal.Text
	if active {
		btn.Background(pal.Acrylic.Selection)
		col = pal.Acrylic.Accent
	} else {
		btn.Background(btn.AnimateColor("bg", theme.FilledSurface(pal, btn.Hovered()),
			ui.Animation{Duration: theme.HoverAnimDuration}))
	}
	btn.Children(func() {
		ui.Box(c).Fill().Center().Children(func() {
			ui.Text(c, label).FontSize(11.5).TextColor(col)
		})
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}

func smallToggleBtn(c *ui.Context, pal theme.Palette, key, label string, active bool, onClick func()) {
	sb := ui.ButtonBase(c.Key(key)).Height(24).Padding(0, 8).Radius(6).Cursor(ui.CursorPointer)
	col := pal.TextMuted
	if active {
		sb.Background(pal.Acrylic.Selection)
		col = pal.Acrylic.Accent
	} else if sb.Hovered() {
		sb.Background(pal.WashHover)
	}
	sb.Children(func() {
		ui.Box(c).Fill().Center().Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(col)
		})
	})
	if sb.Clicked() && onClick != nil {
		onClick()
	}
}
