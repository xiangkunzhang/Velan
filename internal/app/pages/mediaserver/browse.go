// Package mediaserver renders the Jellyfin/Emby library browser, plugins
// manager, metadata editor, cover picker, and remote rematch modals.
package mediaserver

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/list"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
)

// SubTab identifies a CollectionType-specific sub-view inside a Jellyfin/Emby library.
type SubTab struct {
	ID    string
	Label string
}

// SubTabsForCollection returns the native sub-tabs matching a library's CollectionType
// and optional Emby Subviews list (for mixed-content libraries).
func SubTabsForCollection(collectionType string, subviews ...[]string) []SubTab {
	switch collectionType {
	case "movies":
		return []SubTab{
			{ID: "items", Label: "影片"},
			{ID: "recommend", Label: "推荐"},
			{ID: "genres", Label: "类型"},
			{ID: "tags", Label: "标签"},
			{ID: "favorites", Label: "收藏"},
			{ID: "folders", Label: "文件夹"},
		}
	case "tvshows":
		return []SubTab{
			{ID: "items", Label: "剧集"},
			{ID: "recommend", Label: "推荐"},
			{ID: "genres", Label: "类型"},
			{ID: "tags", Label: "标签"},
			{ID: "favorites", Label: "收藏"},
			{ID: "folders", Label: "文件夹"},
		}
	case "homevideos":
		return []SubTab{
			{ID: "videos", Label: "视频"},
			{ID: "photos", Label: "照片"},
			{ID: "photoalbums", Label: "相册"},
			{ID: "genres", Label: "类型"},
			{ID: "tags", Label: "标签"},
			{ID: "folders", Label: "文件夹"},
		}
	case "music":
		return []SubTab{
			{ID: "albums", Label: "专辑"},
			{ID: "artists", Label: "艺术家"},
			{ID: "albumartists", Label: "专辑艺术家"},
			{ID: "songs", Label: "歌曲"},
			{ID: "playlists", Label: "歌单"},
			{ID: "genres", Label: "流派"},
			{ID: "favorites", Label: "收藏"},
			{ID: "folders", Label: "文件夹"},
		}
	default:
		if len(subviews) > 0 && len(subviews[0]) > 0 {
			labelFor := map[string]SubTab{
				"folders":   {ID: "folders", Label: "文件夹"},
				"series":    {ID: "series", Label: "剧集"},
				"movies":    {ID: "videos", Label: "影片"},
				"videos":    {ID: "videos", Label: "视频"},
				"photos":    {ID: "photos", Label: "照片"},
				"genres":    {ID: "genres", Label: "类型"},
				"tags":      {ID: "tags", Label: "标签"},
				"favorites": {ID: "favorites", Label: "收藏"},
			}
			var out []SubTab
			seen := map[string]bool{}
			// Mixed libraries default to Folders first.
			out = append(out, SubTab{ID: "folders", Label: "文件夹"})
			seen["folders"] = true
			for _, sv := range subviews[0] {
				if st, ok := labelFor[sv]; ok && !seen[st.ID] {
					seen[st.ID] = true
					out = append(out, st)
				}
			}
			if !seen["items"] {
				out = append(out, SubTab{ID: "items", Label: "全部"})
			}
			return out
		}
		return []SubTab{
			{ID: "folders", Label: "文件夹"},
			{ID: "items", Label: "全部"},
			{ID: "genres", Label: "类型"},
			{ID: "tags", Label: "标签"},
			{ID: "favorites", Label: "收藏"},
		}
	}
}

// State holds UI state for one Jellyfin/Emby server view.
type State struct {
	Server         jfemby.ServerConfig
	Views          []jfemby.BaseItemDto
	ActiveTab      string // "resume" | "latest" | <viewID>
	SubTab         string // CollectionType-aware sub-tab ID
	ActiveGenre    string
	ActiveTag      string
	ActiveYear     string
	NameStartsWith string
	SortBy         string // "SortName" | "DateCreated" | "CommunityRating" | "PremiereDate" | "Random"
	SortOrder      string // "Ascending" | "Descending"
	FilterMode     string // "" | "IsUnplayed" | "IsPlayed" | "IsFavorite" | "IsResumable"
	Genres         []string
	Tags           []string
	FolderStack    []core.Item
	Query          string
	Items          []core.Item
	Total          int
	Loading        bool
	LoadingMore    bool
	Err            string
	Notice         string
	Grid           ui.GridState

	PluginsOpen    bool
	PluginsLoading bool
	PluginsErr     string
	Plugins        []jfemby.PluginInfo

	RematchOpen       bool
	RematchItem       core.Item
	RematchQuery      string
	RematchYear       string
	RematchTmdbID     string
	RematchImdbID     string
	RematchReplaceImg bool
	RematchLoading    bool
	RematchErr        string
	RematchResults    []jfemby.RemoteSearchResult

	MetaEditOpen       bool
	MetaEditItem       core.Item
	MetaTitle          string
	MetaSortName       string
	MetaOrigTitle      string
	MetaYear           string
	MetaPremiereDate   string
	MetaOfficialRating string
	MetaRating         string
	MetaGenres         string
	MetaTags           string
	MetaStudios        string
	MetaTmdbID         string
	MetaImdbID         string
	MetaTvdbID         string
	MetaLockData       bool
	MetaLockedFields   string
	MetaPeople         string
	MetaAlbum          string
	MetaAlbumArtist    string
	MetaArtists        string
	MetaDiscNum        string
	MetaTrackNum       string
	MetaOverview       string
	MetaSaving         bool
	MetaErr            string

	CoverOpen    bool
	CoverItem    core.Item
	CoverType    string // "Primary" | "Backdrop" | "Logo" | "Thumb" | "Banner" | "Disc"
	CoverLoading bool
	CoverErr     string
	CoverImages  []jfemby.RemoteImageInfo

	RefreshOpen       bool
	RefreshItem       core.Item
	RefreshMode       string // "scan" | "missing" | "all"
	RefreshReplaceImg bool

	ListModalOpen    bool
	ListModalItem    core.Item
	ListModalKind    string // "collection" | "playlist"
	ListModalItems   []core.Item
	ListModalNewName string
	ListModalBusy    bool
	ListModalErr     string
}

// ActiveCollectionType returns the CollectionType of the currently selected library view.
func (s *State) ActiveCollectionType() string {
	for _, v := range s.Views {
		if v.ID == s.ActiveTab {
			return v.CollectionType
		}
	}
	return ""
}

// ActiveViewSubviews returns Emby's Subviews slice for the currently selected library view.
func (s *State) ActiveViewSubviews() []string {
	for _, v := range s.Views {
		if v.ID == s.ActiveTab {
			return v.Subviews
		}
	}
	return nil
}

// Actions connects the MediaServer browse page to the app shell.
type Actions struct {
	OnSelectTab            func(tabID string)
	OnSelectSubTab         func(subID string)
	OnSelectGenre          func(genre string)
	OnSelectTag            func(tag string)
	OnSelectSort           func(sortBy string)
	OnToggleOrder          func()
	OnCycleFilter          func()
	OnCycleYear            func()
	OnSelectLetter         func(letter string)
	OnLoadMore             func()
	OnSearch               func(query string)
	OnOpenItem             func(it core.Item)
	OnEnterFolder          func(it core.Item)
	OnPopFolder            func()
	OnRefreshLibrary       func()
	OnOpenPlugins          func()
	OnTogglePlugin         func(p jfemby.PluginInfo)
	OnRemoveServer         func()
	OnRemoteSearch         func(item core.Item, query string)
	OnRemoteSearchWithOpts func(item core.Item, query, year, tmdbID, imdbID string)
	OnApplyRematch         func(item core.Item, res jfemby.RemoteSearchResult)
	OnApplyRematchWithOpts func(item core.Item, res jfemby.RemoteSearchResult, replaceImages bool)
	OnSaveMetadata         func(item core.Item, payload jfemby.ItemUpdatePayload)
	OnLoadCovers           func(item core.Item, imgType string)
	OnApplyCover           func(item core.Item, imgType string, img jfemby.RemoteImageInfo)
	OnUploadCover          func(item core.Item, imgType string)
	OnDeleteCover          func(item core.Item, imgType string)
	OnRefreshItemMode      func(item core.Item, mode string, replaceImages bool)
	OnDeleteItem           func(item core.Item)
	OnAddToList            func(kind, listID, itemID string)
	OnCreateList           func(kind, name, itemID string)
}

// Page renders the Jellyfin/Emby library browser.
func Page(c *ui.Context, st *State, img *imageloader.Loader, act Actions) {
	t := c.Theme()
	pal := theme.ResolvePalette(t, "")
	title := st.Server.Name
	if title == "" {
		title = "私有片库"
	}

	isLibView := len(st.FolderStack) == 0 && st.ActiveTab != "resume" && st.ActiveTab != "latest"
	hasChipsRow := isLibView && ((st.SubTab == "genres" && len(st.Genres) > 0) ||
		(st.SubTab == "tags" && len(st.Tags) > 0) ||
		st.ActiveGenre != "" || st.ActiveTag != "")
	controlsH := float32(40)
	if isLibView {
		controlsH = 104
		if hasChipsRow {
			controlsH = 136
		}
	}

	list.Shell(c, title, controlsH,
		func() {
			sf := theme.SearchField(c, "ms-search-"+st.Server.ID, pal, &st.Query, "搜索 "+title).
				Width(180)
			if sf.Submitted() && act.OnSearch != nil {
				act.OnSearch(st.Query)
			}
			if theme.SecondaryButton(c, "ms-refresh-"+st.Server.ID, pal, nil, "刷新库") && act.OnRefreshLibrary != nil {
				act.OnRefreshLibrary()
			}
			if theme.SecondaryButton(c, "ms-plugins-"+st.Server.ID, pal, nil, "插件") && act.OnOpenPlugins != nil {
				act.OnOpenPlugins()
			}
			if theme.SecondaryButton(c, "ms-remove-"+st.Server.ID, pal, nil, "移除") && act.OnRemoveServer != nil {
				act.OnRemoveServer()
			}
		},
		func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				// Row 1: Top-level libraries
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					if len(st.FolderStack) > 0 {
						cur := st.FolderStack[len(st.FolderStack)-1]
						if theme.SecondaryButton(c, "ms-back-folder", pal, nil, "返回上级") && act.OnPopFolder != nil {
							act.OnPopFolder()
						}
						ui.Text(c, cur.Title).FontSize(12.5).FontWeight(600).TextColor(pal.Text).SingleLine()
					} else {
						tabs := []SubTab{
							{ID: "resume", Label: "继续观看"},
							{ID: "latest", Label: "最近入库"},
						}
						for _, v := range st.Views {
							if strings.EqualFold(v.CollectionType, "livetv") {
								continue
							}
							tabs = append(tabs, SubTab{ID: v.ID, Label: v.Name})
						}
						for _, tb := range tabs {
							active := st.ActiveTab == tb.ID
							pillBtn(c, pal, "ms-tab-"+tb.ID, tb.Label, active, func() {
								if act.OnSelectTab != nil {
									act.OnSelectTab(tb.ID)
								}
							})
						}
					}
					if st.Notice != "" {
						ui.Spacer(c)
						ui.Text(c, st.Notice).FontSize(12).TextColor(pal.Accent).SingleLine()
					}
				})

				// Row 2: CollectionType-specific sub-tabs + Sort/Order + Filter
				if isLibView {
					subTabs := SubTabsForCollection(st.ActiveCollectionType(), st.ActiveViewSubviews())
					curSub := st.SubTab
					if curSub == "" && len(subTabs) > 0 {
						curSub = subTabs[0].ID
					}
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						for _, sb := range subTabs {
							pillBtn(c, pal, "ms-sub-"+sb.ID, sb.Label, curSub == sb.ID, func() {
								if act.OnSelectSubTab != nil {
									act.OnSelectSubTab(sb.ID)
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
							if theme.SecondaryButton(c, "ms-load-more", pal, nil, lbl) && !st.LoadingMore {
								act.OnLoadMore()
							}
						}
						filterLbl := "筛选: 全部"
						switch st.FilterMode {
						case "IsUnplayed":
							filterLbl = "筛选: 未播"
						case "IsPlayed":
							filterLbl = "筛选: 已播"
						case "IsFavorite":
							filterLbl = "筛选: 收藏"
						case "IsResumable":
							filterLbl = "筛选: 续播"
						}
						if theme.SecondaryButton(c, "ms-filter-btn", pal, nil, filterLbl) && act.OnCycleFilter != nil {
							act.OnCycleFilter()
						}
						yearLbl := "年份: 全部"
						if st.ActiveYear != "" {
							yearLbl = "年份: " + st.ActiveYear
						}
						if theme.SecondaryButton(c, "ms-year-btn", pal, nil, yearLbl) && act.OnCycleYear != nil {
							act.OnCycleYear()
						}
						sorts := []struct{ id, lbl string }{
							{"SortName", "标题"},
							{"DateCreated", "加入日期"},
							{"CommunityRating", "评分"},
							{"PremiereDate", "发行日期"},
							{"Random", "随机"},
						}
						curSort := st.SortBy
						if curSort == "" {
							curSort = "SortName"
						}
						for _, so := range sorts {
							smallToggleBtn(c, pal, "ms-sort-"+so.id, so.lbl, curSort == so.id, func() {
								if act.OnSelectSort != nil {
									act.OnSelectSort(so.id)
								}
							})
						}
						orderArrow := "↑"
						if st.SortOrder == "Descending" {
							orderArrow = "↓"
						}
						if theme.SecondaryButton(c, "ms-sort-order", pal, nil, orderArrow) && act.OnToggleOrder != nil {
							act.OnToggleOrder()
						}
					})

					// Row 2b: A-Z alphabet quick jump bar
					ui.ScrollHorizontal(c.Key("ms-alpha-scroll")).FillWidth().Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							letters := []string{"", "A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z", "#"}
							for _, lt := range letters {
								lbl := lt
								if lbl == "" {
									lbl = "全部"
								}
								smallToggleBtn(c, pal, "ms-lt-"+lbl, lbl, st.NameStartsWith == lt, func() {
									if act.OnSelectLetter != nil {
										act.OnSelectLetter(lt)
									}
								})
							}
						})
					})
				}

				// Row 3: Genre or Tag chips when active
				if hasChipsRow {
					ui.ScrollHorizontal(c.Key("ms-chips-scroll")).FillWidth().Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							if st.SubTab == "tags" || st.ActiveTag != "" {
								allTags := append([]string{""}, st.Tags...)
								for _, tg := range allTags {
									lbl := tg
									if lbl == "" {
										lbl = "全部标签"
									}
									pillBtn(c, pal, "ms-tg-"+lbl, lbl, st.ActiveTag == tg, func() {
										if act.OnSelectTag != nil {
											act.OnSelectTag(tg)
										}
									})
								}
							} else {
								allGenres := append([]string{""}, st.Genres...)
								for _, g := range allGenres {
									lbl := g
									if lbl == "" {
										lbl = "全部类型"
									}
									pillBtn(c, pal, "ms-gen-"+lbl, lbl, st.ActiveGenre == g, func() {
										if act.OnSelectGenre != nil {
											act.OnSelectGenre(g)
										}
									})
								}
							}
						})
					})
				}
			})
		},
		func() {
			topPad := float32(12)
			switch {
			case st.Loading && len(st.Items) == 0:
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Children(func() {
					theme.BrandLoader(c, 52, "正在加载媒体库…", pal.TextMuted, true)
				})
			case st.Err != "":
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Gap(8).Children(func() {
					ui.Text(c, "加载失败").FontSize(15).FontWeight(600).TextColor(pal.Text)
					ui.Text(c, st.Err).FontSize(12.5).TextColor(pal.DangerText)
					if theme.SecondaryButton(c, "ms-retry", pal, nil, "重试") && act.OnSelectTab != nil {
						act.OnSelectTab(st.ActiveTab)
					}
				})
			case len(st.Items) == 0:
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Children(func() {
					ui.Text(c, "当前视图暂无内容").FontSize(14).TextColor(pal.TextMuted)
				})
			default:
				ui.GridView(c, &st.Grid, len(st.Items), float32(150), float32(248), func(i int) {
					it := st.Items[i]
					card := ui.ButtonBase(c.Key("ms-card-" + it.Ref.ID)).Fill().Radius(10).Cursor(ui.CursorPointer)
					card.Children(func() {
						ui.Column(c).Fill().Gap(6).Children(func() {
							ui.Box(c).FillWidth().Grow(1).MinHeight(0).Radius(10).Clip().
								Background(pal.WashChip).Children(func() {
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
								case core.KindFolder:
									ic = theme.IconFolder
								}
								ui.Box(c).Fill().Center().Children(func() {
									ui.Icon(c, ic).Size(32, 32).TextColor(pal.TextMuted.Alpha(0.5))
								})
							})
							ui.Text(c, it.Title).FontSize(12.5).FontWeight(500).TextColor(pal.Text).SingleLine()
							sub := it.Subtitle
							if sub == "" && it.Ref.Kind == core.KindFolder {
								if it.Extra["dtoType"] == "PhotoAlbum" {
									sub = "相册"
								} else {
									sub = "合集 / 目录"
								}
							}
							if sub != "" {
								ui.Text(c, sub).FontSize(11).TextColor(pal.TextMuted).SingleLine()
							}
						})
					})
					if card.Clicked() {
						if it.Ref.Kind == core.KindFolder {
							if act.OnEnterFolder != nil {
								act.OnEnterFolder(it)
							}
						} else if act.OnOpenItem != nil {
							act.OnOpenItem(it)
						}
					}
				}).Fill().Padding(topPad, 20, 24, 20).ScrollbarInsets(topPad, 0, 0, 0)
			}
		},
	)
}

// RenderModals renders MediaServer management modals at the app-shell overlay level
// so they can open directly over /detail or /ms/<id> without navigating away.
func RenderModals(c *ui.Context, img *imageloader.Loader, st *State, act Actions) {
	if st == nil {
		return
	}
	pal := theme.ResolvePalette(c.Theme(), "")
	if st.PluginsOpen {
		pluginsModal(c, pal, st, act)
	}
	if st.RematchOpen {
		rematchModal(c, pal, st, act)
	}
	if st.MetaEditOpen {
		metaEditModal(c, pal, st, act)
	}
	if st.CoverOpen {
		coverPickerModal(c, pal, img, st, act)
	}
	if st.RefreshOpen {
		refreshModal(c, pal, st, act)
	}
	if st.ListModalOpen {
		listPickerModal(c, pal, st, act)
	}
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

func pluginsModal(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c.Key("ms-plugins-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(480).MaxHeight(460).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "服务端插件管理").FontSize(15.5).FontWeight(600).TextColor(pal.Text).Grow(1)
				if theme.SecondaryButton(c, "ms-pl-close", pal, nil, "关闭") {
					st.PluginsOpen = false
				}
			})
			switch {
			case st.PluginsLoading:
				ui.Row(c).FillWidth().Center().Padding(20, 0).Children(func() {
					ui.Spinner(c).Label("正在读取插件列表…")
				})
			case st.PluginsErr != "":
				ui.Text(c, st.PluginsErr).FontSize(12.5).TextColor(pal.DangerText)
			case len(st.Plugins) == 0:
				ui.Text(c, "暂无已安装插件").FontSize(13).TextColor(pal.TextMuted)
			default:
				ui.Scroll(c.Key("ms-pl-scroll")).FillWidth().MaxHeight(340).Children(func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						for _, p := range st.Plugins {
							ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(pal.WashChip).AlignItems(ui.Center).Gap(10).Children(func() {
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Textf(c, "%s (%s)", p.Name, p.Version).FontSize(13).FontWeight(500).TextColor(pal.Text).SingleLine()
									if p.Description != "" {
										ui.Text(c, p.Description).FontSize(11).TextColor(pal.TextMuted).SingleLine()
									}
								})
								lbl := "启用"
								if p.Status == "Active" {
									lbl = "禁用"
								}
								if theme.SecondaryButton(c, "ms-pl-tog-"+p.ID, pal, nil, lbl) && act.OnTogglePlugin != nil {
									act.OnTogglePlugin(p)
								}
							})
						}
					})
				})
			}
		})
	})
}

func rematchModal(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c.Key("ms-rematch-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(540).MaxHeight(520).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "远程刮削重匹配 · "+st.RematchItem.Title).FontSize(15).FontWeight(600).TextColor(pal.Text).Grow(1).SingleLine()
				if theme.SecondaryButton(c, "ms-rm-close", pal, nil, "关闭") {
					st.RematchOpen = false
				}
			})
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("ms-rm-input"), &st.RematchQuery).Background(pal.WashChip).Border(1, pal.Border).Placeholder("名称").Grow(1)
				ui.TextInput(c.Key("ms-rm-year"), &st.RematchYear).Background(pal.WashChip).Border(1, pal.Border).Placeholder("年份").Width(78)
				if ui.PrimaryButton(c.Key("ms-rm-go"), "搜索").Clicked() {
					if act.OnRemoteSearchWithOpts != nil {
						act.OnRemoteSearchWithOpts(st.RematchItem, st.RematchQuery, st.RematchYear, st.RematchTmdbID, st.RematchImdbID)
					} else if act.OnRemoteSearch != nil {
						act.OnRemoteSearch(st.RematchItem, st.RematchQuery)
					}
				}
			})
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("ms-rm-tmdb"), &st.RematchTmdbID).Background(pal.WashChip).Border(1, pal.Border).Placeholder("TMDB ID (可选)").Grow(1)
				ui.TextInput(c.Key("ms-rm-imdb"), &st.RematchImdbID).Background(pal.WashChip).Border(1, pal.Border).Placeholder("IMDb ID (可选)").Grow(1)
				smallToggleBtn(c, pal, "ms-rm-repimg", "替换图片", st.RematchReplaceImg, func() {
					st.RematchReplaceImg = !st.RematchReplaceImg
				})
			})
			switch {
			case st.RematchLoading:
				ui.Row(c).FillWidth().Center().Padding(20, 0).Children(func() {
					ui.Spinner(c).Label("正在搜索远端元数据…")
				})
			case st.RematchErr != "":
				ui.Text(c, st.RematchErr).FontSize(12.5).TextColor(pal.DangerText)
			case len(st.RematchResults) == 0:
				ui.Text(c, "输入名称并点击搜索，然后选择匹配结果应用").FontSize(12.5).TextColor(pal.TextMuted)
			default:
				ui.Scroll(c.Key("ms-rm-scroll")).FillWidth().MaxHeight(300).Children(func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						for i, r := range st.RematchResults {
							ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(pal.WashChip).AlignItems(ui.Center).Gap(10).Children(func() {
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									title := r.Name
									if r.ProductionYear > 0 {
										title = fmt.Sprintf("%s (%d)", r.Name, r.ProductionYear)
									}
									ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(pal.Text).SingleLine()
									if r.Overview != "" {
										ui.Text(c, r.Overview).FontSize(11).TextColor(pal.TextMuted).SingleLine()
									}
								})
								if ui.PrimaryButton(c.Key(fmt.Sprintf("ms-rm-app-%d", i)), "应用").Clicked() {
									if act.OnApplyRematchWithOpts != nil {
										act.OnApplyRematchWithOpts(st.RematchItem, r, st.RematchReplaceImg)
									} else if act.OnApplyRematch != nil {
										act.OnApplyRematch(st.RematchItem, r)
									}
								}
							})
						}
					})
				})
			}
		})
	})
}

func metaEditModal(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c.Key("ms-meta-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(580).MaxHeight(580).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "编辑媒体信息（安全合并，保留原有结构）").FontSize(15).FontWeight(600).TextColor(pal.Text).Grow(1).SingleLine()
				if theme.SecondaryButton(c, "ms-meta-close", pal, nil, "关闭") {
					st.MetaEditOpen = false
				}
			})
			ui.Scroll(c.Key("ms-meta-scroll")).FillWidth().MaxHeight(440).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.TextInput(c.Key("ms-meta-title"), &st.MetaTitle).Background(pal.WashChip).Border(1, pal.Border).Placeholder("标题").FillWidth()
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						ui.TextInput(c.Key("ms-meta-sort"), &st.MetaSortName).Background(pal.WashChip).Border(1, pal.Border).Placeholder("排序标题（可选）").Grow(1)
						ui.TextInput(c.Key("ms-meta-orig"), &st.MetaOrigTitle).Background(pal.WashChip).Border(1, pal.Border).Placeholder("原标题（可选）").Grow(1)
					})
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						ui.TextInput(c.Key("ms-meta-year"), &st.MetaYear).Background(pal.WashChip).Border(1, pal.Border).Placeholder("年份").Width(80)
						ui.TextInput(c.Key("ms-meta-pdate"), &st.MetaPremiereDate).Background(pal.WashChip).Border(1, pal.Border).Placeholder("发行日期 YYYY-MM-DD").Width(150)
						ui.TextInput(c.Key("ms-meta-orating"), &st.MetaOfficialRating).Background(pal.WashChip).Border(1, pal.Border).Placeholder("分级 (PG-13)").Width(110)
						ui.TextInput(c.Key("ms-meta-crating"), &st.MetaRating).Background(pal.WashChip).Border(1, pal.Border).Placeholder("评分 (0-10)").Grow(1)
					})
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						ui.TextInput(c.Key("ms-meta-tmdb"), &st.MetaTmdbID).Background(pal.WashChip).Border(1, pal.Border).Placeholder("TMDB ID").Grow(1)
						ui.TextInput(c.Key("ms-meta-imdb"), &st.MetaImdbID).Background(pal.WashChip).Border(1, pal.Border).Placeholder("IMDb ID").Grow(1)
						ui.TextInput(c.Key("ms-meta-tvdb"), &st.MetaTvdbID).Background(pal.WashChip).Border(1, pal.Border).Placeholder("TVDb ID").Grow(1)
					})
					dtoType := st.MetaEditItem.Extra["dtoType"]
					if dtoType == "Audio" || dtoType == "MusicAlbum" || st.MetaEditItem.Ref.Kind == core.KindAudio {
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.TextInput(c.Key("ms-meta-album"), &st.MetaAlbum).Background(pal.WashChip).Border(1, pal.Border).Placeholder("专辑").Grow(1)
							ui.TextInput(c.Key("ms-meta-aartist"), &st.MetaAlbumArtist).Background(pal.WashChip).Border(1, pal.Border).Placeholder("专辑艺术家").Grow(1)
						})
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.TextInput(c.Key("ms-meta-artists"), &st.MetaArtists).Background(pal.WashChip).Border(1, pal.Border).Placeholder("艺术家（逗号分隔）").Grow(1)
							ui.TextInput(c.Key("ms-meta-disc"), &st.MetaDiscNum).Background(pal.WashChip).Border(1, pal.Border).Placeholder("碟号").Width(70)
							ui.TextInput(c.Key("ms-meta-track"), &st.MetaTrackNum).Background(pal.WashChip).Border(1, pal.Border).Placeholder("音轨号").Width(70)
						})
					}
					ui.TextInput(c.Key("ms-meta-genres"), &st.MetaGenres).Background(pal.WashChip).Border(1, pal.Border).Placeholder("类型（逗号分隔，如 科幻, 悬疑）").FillWidth()
					ui.TextInput(c.Key("ms-meta-tags"), &st.MetaTags).Background(pal.WashChip).Border(1, pal.Border).Placeholder("标签（逗号分隔）").FillWidth()
					ui.TextInput(c.Key("ms-meta-studios"), &st.MetaStudios).Background(pal.WashChip).Border(1, pal.Border).Placeholder("工作室/出品方（逗号分隔）").FillWidth()
					ui.TextInput(c.Key("ms-meta-people"), &st.MetaPeople).Background(pal.WashChip).Border(1, pal.Border).Placeholder("演职员（逗号分隔，支持 姓名:角色 或 姓名:角色:Actor/Director）").FillWidth()
					ui.TextInput(c.Key("ms-meta-plot"), &st.MetaOverview).Background(pal.WashChip).Border(1, pal.Border).Placeholder("剧情简介").FillWidth()
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						smallToggleBtn(c, pal, "ms-meta-lock", "全局锁定 LockData", st.MetaLockData, func() {
							st.MetaLockData = !st.MetaLockData
						})
						ui.TextInput(c.Key("ms-meta-lockfields"), &st.MetaLockedFields).Background(pal.WashChip).Border(1, pal.Border).Placeholder("锁定字段（如 Name,Overview,Genres,Cast）").Grow(1)
					})
				})
			})
			if st.MetaErr != "" {
				ui.Text(c, st.MetaErr).FontSize(12).TextColor(pal.DangerText)
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				if act.OnDeleteItem != nil {
					if theme.SecondaryButton(c, "ms-meta-del", pal, nil, "删除条目") {
						act.OnDeleteItem(st.MetaEditItem)
					}
				}
				ui.Spacer(c)
				if theme.SecondaryButton(c, "ms-meta-cancel", pal, nil, "取消") {
					st.MetaEditOpen = false
				}
				saveBtn := ui.PrimaryButton(c.Key("ms-meta-save"), "保存")
				if st.MetaSaving {
					saveBtn.Disabled(true)
				}
				if saveBtn.Clicked() && act.OnSaveMetadata != nil {
					yr, _ := strconv.Atoi(strings.TrimSpace(st.MetaYear))
					var ratingPtr *float32
					if rVal, err := strconv.ParseFloat(strings.TrimSpace(st.MetaRating), 32); err == nil && rVal > 0 {
						f := float32(rVal)
						ratingPtr = &f
					}
					lock := st.MetaLockData
					pids := map[string]string{}
					if v := strings.TrimSpace(st.MetaTmdbID); v != "" {
						pids["Tmdb"] = v
					}
					if v := strings.TrimSpace(st.MetaImdbID); v != "" {
						pids["Imdb"] = v
					}
					if v := strings.TrimSpace(st.MetaTvdbID); v != "" {
						pids["Tvdb"] = v
					}
					payload := jfemby.ItemUpdatePayload{
						Name:            strings.TrimSpace(st.MetaTitle),
						SortName:        strings.TrimSpace(st.MetaSortName),
						OriginalTitle:   strings.TrimSpace(st.MetaOrigTitle),
						ProductionYear:  int32(yr),
						PremiereDate:    strings.TrimSpace(st.MetaPremiereDate),
						OfficialRating:  strings.TrimSpace(st.MetaOfficialRating),
						CommunityRating: ratingPtr,
						Genres:          splitCSV(st.MetaGenres),
						Tags:            splitCSV(st.MetaTags),
						Studios:         splitCSV(st.MetaStudios),
						ProviderIds:     pids,
						People:          parsePeopleCSV(st.MetaPeople),
						LockData:        &lock,
						LockedFields:    splitCSV(st.MetaLockedFields),
						Overview:        strings.TrimSpace(st.MetaOverview),
						Album:           strings.TrimSpace(st.MetaAlbum),
						AlbumArtist:     strings.TrimSpace(st.MetaAlbumArtist),
						Artists:         splitCSV(st.MetaArtists),
					}
					if d, err := strconv.Atoi(strings.TrimSpace(st.MetaDiscNum)); err == nil && d > 0 {
						dv := int32(d)
						payload.ParentIndexNumber = &dv
					}
					if tr, err := strconv.Atoi(strings.TrimSpace(st.MetaTrackNum)); err == nil && tr > 0 {
						tv := int32(tr)
						payload.IndexNumber = &tv
					}
					act.OnSaveMetadata(st.MetaEditItem, payload)
				}
			})
		})
	})
}

func coverPickerModal(c *ui.Context, pal theme.Palette, img *imageloader.Loader, st *State, act Actions) {
	ui.Box(c.Key("ms-cov-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(620).MaxHeight(540).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "封面管理 · "+st.CoverItem.Title).FontSize(15).FontWeight(600).TextColor(pal.Text).Grow(1).SingleLine()
				if act.OnUploadCover != nil {
					if ui.PrimaryButton(c.Key("ms-cov-upload"), "本地上传").Clicked() {
						act.OnUploadCover(st.CoverItem, st.CoverType)
					}
				}
				if act.OnDeleteCover != nil {
					if theme.SecondaryButton(c, "ms-cov-delete", pal, nil, "删除当前图") {
						act.OnDeleteCover(st.CoverItem, st.CoverType)
					}
				}
				if theme.SecondaryButton(c, "ms-cov-close", pal, nil, "关闭") {
					st.CoverOpen = false
				}
			})
			ui.ScrollHorizontal(c.Key("ms-cov-types")).FillWidth().Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					types := []struct{ id, lbl string }{
						{"Primary", "主海报"},
						{"Backdrop", "背景图"},
						{"Logo", "Logo"},
						{"Thumb", "缩略图"},
						{"Banner", "横幅"},
						{"Disc", "光盘"},
					}
					for _, tp := range types {
						pillBtn(c, pal, "ms-cov-type-"+tp.id, tp.lbl, st.CoverType == tp.id, func() {
							if act.OnLoadCovers != nil {
								act.OnLoadCovers(st.CoverItem, tp.id)
							}
						})
					}
				})
			})
			switch {
			case st.CoverLoading:
				ui.Row(c).FillWidth().Center().Padding(24, 0).Children(func() {
					ui.Spinner(c).Label("正在获取远端候选封面…")
				})
			case st.CoverErr != "":
				ui.Text(c, st.CoverErr).FontSize(12.5).TextColor(pal.DangerText)
			case len(st.CoverImages) == 0:
				ui.Text(c, "暂无可用候选图片").FontSize(13).TextColor(pal.TextMuted)
			default:
				ui.Scroll(c.Key("ms-cov-scroll")).FillWidth().MaxHeight(380).Children(func() {
					ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
						for i, im := range st.CoverImages {
							preview := im.ThumbnailURL
							if preview == "" {
								preview = im.URL
							}
							ui.Column(c).Width(120).Gap(4).Children(func() {
								ui.Box(c).Width(120).Height(168).Radius(8).Clip().Background(pal.WashChip).Children(func() {
									if img != nil && preview != "" {
										if bmp, alpha := img.Get(c, preview); bmp != nil {
											ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
										}
									}
								})
								ui.Textf(c, "%s %dx%d", im.ProviderName, im.Width, im.Height).
									FontSize(10.5).TextColor(pal.TextMuted).SingleLine()
								if ui.PrimaryButton(c.Key(fmt.Sprintf("ms-cov-use-%d", i)), "设为封面").Clicked() && act.OnApplyCover != nil {
									act.OnApplyCover(st.CoverItem, st.CoverType, im)
								}
							})
						}
					})
				})
			}
		})
	})
}

func splitCSV(raw string) []string {
	var out []string
	for _, s := range strings.Split(strings.ReplaceAll(raw, "，", ","), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parsePeopleCSV(raw string) []jfemby.BaseItemPerson {
	parts := splitCSV(raw)
	if len(parts) == 0 {
		return nil
	}
	out := make([]jfemby.BaseItemPerson, 0, len(parts))
	for _, p := range parts {
		segs := strings.Split(p, ":")
		name := strings.TrimSpace(segs[0])
		if name == "" {
			continue
		}
		role := ""
		typ := "Actor"
		if len(segs) > 1 {
			role = strings.TrimSpace(segs[1])
		}
		if len(segs) > 2 && strings.TrimSpace(segs[2]) != "" {
			typ = strings.TrimSpace(segs[2])
		}
		out = append(out, jfemby.BaseItemPerson{Name: name, Role: role, Type: typ})
	}
	return out
}

func refreshModal(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c.Key("ms-ref-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(420).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "刷新元数据 · "+st.RefreshItem.Title).FontSize(15).FontWeight(600).TextColor(pal.Text).Grow(1).SingleLine()
				if theme.SecondaryButton(c, "ms-ref-close", pal, nil, "关闭") {
					st.RefreshOpen = false
				}
			})
			modes := []struct{ id, lbl string }{
				{"scan", "仅扫描新增/变更文件"},
				{"missing", "搜索缺失的元数据"},
				{"all", "覆盖所有元数据"},
			}
			for _, m := range modes {
				pillBtn(c, pal, "ms-ref-mode-"+m.id, m.lbl, st.RefreshMode == m.id, func() {
					st.RefreshMode = m.id
				})
			}
			smallToggleBtn(c, pal, "ms-ref-repimg", "替换现有图片", st.RefreshReplaceImg, func() {
				st.RefreshReplaceImg = !st.RefreshReplaceImg
			})
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if theme.SecondaryButton(c, "ms-ref-cancel", pal, nil, "取消") {
					st.RefreshOpen = false
				}
				if ui.PrimaryButton(c.Key("ms-ref-go"), "开始刷新").Clicked() && act.OnRefreshItemMode != nil {
					mode := st.RefreshMode
					if mode == "" {
						mode = "missing"
					}
					act.OnRefreshItemMode(st.RefreshItem, mode, st.RefreshReplaceImg)
					st.RefreshOpen = false
				}
			})
		})
	})
}

func listPickerModal(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	title := "加入合集"
	if st.ListModalKind == "playlist" {
		title = "加入歌单 / 播放列表"
	}
	ui.Box(c.Key("ms-list-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(440).MaxHeight(460).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, title+" · "+st.ListModalItem.Title).FontSize(15).FontWeight(600).TextColor(pal.Text).Grow(1).SingleLine()
				if theme.SecondaryButton(c, "ms-list-close", pal, nil, "关闭") {
					st.ListModalOpen = false
				}
			})
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("ms-list-new"), &st.ListModalNewName).Background(pal.WashChip).Border(1, pal.Border).Placeholder("输入新名称创建并加入…").Grow(1)
				if ui.PrimaryButton(c.Key("ms-list-create"), "新建并加入").Clicked() && act.OnCreateList != nil && strings.TrimSpace(st.ListModalNewName) != "" {
					act.OnCreateList(st.ListModalKind, strings.TrimSpace(st.ListModalNewName), st.ListModalItem.Ref.ID)
				}
			})
			if st.ListModalErr != "" {
				ui.Text(c, st.ListModalErr).FontSize(12).TextColor(pal.DangerText)
			}
			if st.ListModalBusy {
				ui.Row(c).FillWidth().Center().Padding(16, 0).Children(func() {
					ui.Spinner(c).Label("正在加载列表…")
				})
			} else if len(st.ListModalItems) == 0 {
				ui.Text(c, "暂无现有列表，可直接输入名称新建").FontSize(12.5).TextColor(pal.TextMuted)
			} else {
				ui.Scroll(c.Key("ms-list-scroll")).FillWidth().MaxHeight(260).Children(func() {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						for _, li := range st.ListModalItems {
							ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(pal.WashChip).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, li.Title).FontSize(13).TextColor(pal.Text).Grow(1).SingleLine()
								if theme.SecondaryButton(c, "ms-list-add-"+li.Ref.ID, pal, nil, "加入") && act.OnAddToList != nil {
									act.OnAddToList(st.ListModalKind, li.Ref.ID, st.ListModalItem.Ref.ID)
								}
							})
						}
					})
				})
			}
		})
	})
}
