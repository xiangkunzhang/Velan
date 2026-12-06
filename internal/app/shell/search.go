package shell

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/acrylic"
	"github.com/xiangkunzhang/Velan/internal/app/pages/search"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
	"github.com/xiangkunzhang/Velan/internal/provider/iptv"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
	msconfig "github.com/xiangkunzhang/Velan/internal/provider/mediaserver"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/alist"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/fnos"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/webdav"
)

func (a *App) renderSearchRoute(c *ui.Context) {
	pal := theme.ResolvePalette(c.Theme(), a.settings.ThemeName)
	search.View(c, pal, &a.searchState, search.Actions{
		OnOpenDetail: func(work core.AggregatedWork, hitIdx int) {
			if hitIdx < 0 || hitIdx >= len(work.Hits) {
				return
			}
			a.openSearchHit(work.Hits[hitIdx])
		},
		OnPlayHit: func(_ core.AggregatedWork, hit core.SourceHit) {
			a.playSearchHit(hit)
		},
	})
}

func (a *App) openSearchHit(hit core.SourceHit) {
	it := hit.Item
	switch {
	case it.Ref.Kind == core.KindSeries || strings.HasPrefix(it.Ref.Source, "mediaserver:") || strings.HasPrefix(it.Ref.Source, "localdb:"):
		a.openDetail(it)
	default:
		a.playSearchHit(hit)
	}
}

func (a *App) playSearchHit(hit core.SourceHit) {
	it := hit.Item
	switch {
	case it.Ref.Source == local.SourceID:
		a.playLocalItem(it)
	case it.Ref.Source == iptv.SourceID:
		a.playIPTVChannel(it)
	case strings.HasPrefix(it.Ref.Source, "mediaserver:"):
		a.openDetail(it)
	case strings.HasPrefix(it.Ref.Source, "fnos:") || strings.HasPrefix(it.Ref.Source, "alist:") || strings.HasPrefix(it.Ref.Source, "webdav:"):
		a.openOnlineLibItem(it)
	case strings.HasPrefix(it.Ref.Source, "localdb:"):
		a.openDetail(it)
	default:
		a.startQueue(core.NewQueue([]core.Item{it}, 0))
	}
}

func (a *App) runAggregateSearch(query string) {
	kw := strings.TrimSpace(query)
	if kw == "" {
		return
	}
	a.searchGen++
	gen := a.searchGen
	a.searchState.Query = kw
	a.searchState.Loading = true
	a.searchState.Works = nil
	a.router.Push(RouteSearch)

	var adapters []core.SearchAdapter

	// 1. Local indexed library
	if a.localIndex != nil {
		idxDB := a.localIndex
		adapters = append(adapters, core.SearchAdapter{
			SourceID:   "localdb",
			SourceName: "本地媒体库",
			Badge:      "本地库",
			Search: func(ctx context.Context, k string) ([]core.Item, error) {
				res, err := idxDB.QueryItems(ctx, local.QueryOpts{Search: k, Limit: 25})
				if err != nil {
					return nil, err
				}
				out := make([]core.Item, 0, len(res.Items))
				for _, row := range res.Items {
					sub := ""
					if row.Year > 0 {
						sub = strconv.Itoa(row.Year)
					}
					out = append(out, core.Item{
						Ref:      core.ItemRef{Source: "localdb:" + row.LibraryID, Kind: row.Kind, ID: row.ID},
						Title:    row.Title,
						Subtitle: sub,
						Overview: row.Overview,
						Poster:   row.PosterPath,
						Playable: row.Kind != core.KindSeries,
					})
				}
				return out, nil
			},
		})
	}

	// 2. Current local folder items
	if len(a.fileBrowser.Items) > 0 {
		snapshot := append([]core.Item(nil), a.fileBrowser.Items...)
		adapters = append(adapters, core.SearchAdapter{
			SourceID:   local.SourceID,
			SourceName: "本地目录",
			Badge:      "本地文件",
			Search: func(_ context.Context, k string) ([]core.Item, error) {
				low := strings.ToLower(k)
				var out []core.Item
				for _, it := range snapshot {
					if strings.Contains(strings.ToLower(it.Title), low) {
						out = append(out, it)
					}
				}
				return out, nil
			},
		})
	}

	// 3. IPTV channels
	if len(a.iptvList.Channels) > 0 {
		chSnap := append([]core.Item(nil), a.iptvList.Channels...)
		adapters = append(adapters, core.SearchAdapter{
			SourceID:   iptv.SourceID,
			SourceName: "IPTV 直播",
			Badge:      "IPTV",
			Search: func(_ context.Context, k string) ([]core.Item, error) {
				low := strings.ToLower(k)
				var out []core.Item
				for _, ch := range chSnap {
					if strings.Contains(strings.ToLower(ch.Title), low) || strings.Contains(strings.ToLower(ch.Subtitle), low) {
						out = append(out, ch)
					}
				}
				return out, nil
			},
		})
	}

	// 4. Emby / Jellyfin servers
	for _, srv := range a.servers {
		s := srv
		cl := jfemby.NewClient(s)
		adapters = append(adapters, core.SearchAdapter{
			SourceID:   s.SourceID(),
			SourceName: s.Name,
			Badge:      s.Name,
			Search: func(ctx context.Context, k string) ([]core.Item, error) {
				res, err := cl.Items(ctx, jfemby.ItemQueryOpts{
					Recursive:        true,
					IncludeItemTypes: "Movie,Series,Episode,Audio,MusicAlbum",
					SearchTerm:       k,
					Limit:            25,
				})
				if err != nil {
					return nil, err
				}
				out := make([]core.Item, 0, len(res.Items))
				for _, d := range res.Items {
					out = append(out, cl.ToCoreItem(d))
				}
				return out, nil
			},
		})
	}

	// 5. fnOS / Alist / WebDAV online libraries
	for _, srv := range a.onlineLibs {
		s := srv
		srcID, base, user, pass, tok := a.onlineLibClientConfig(s)
		adapters = append(adapters, core.SearchAdapter{
			SourceID:   srcID,
			SourceName: s.Name,
			Badge:      s.Name + " · " + strings.ToUpper(string(s.Kind)),
			Search: func(ctx context.Context, k string) ([]core.Item, error) {
				switch s.Kind {
				case msconfig.KindFnOS:
					cl, err := fnos.New(fnos.Config{SourceID: srcID, BaseURL: base, Username: user, Password: pass, Token: tok})
					if err != nil {
						return nil, err
					}
					if tok == "" && (user != "" || pass != "") {
						_ = cl.Login(ctx)
					}
					return cl.Search(ctx, k)
				case msconfig.KindAlist:
					cl, err := alist.New(alist.Config{SourceID: srcID, BaseURL: base, Username: user, Password: pass, Token: tok})
					if err != nil {
						return nil, err
					}
					if tok == "" && (user != "" || pass != "") {
						_ = cl.Login(ctx)
					}
					return cl.Search(ctx, k)
				case msconfig.KindWebDAV:
					cl, err := webdav.New(webdav.Config{SourceID: srcID, BaseURL: base, Username: user, Password: pass, Token: tok})
					if err != nil {
						return nil, err
					}
					items, err := cl.Browse(ctx, "/")
					if err != nil {
						return nil, err
					}
					low := strings.ToLower(k)
					var out []core.Item
					for _, it := range items {
						if strings.Contains(strings.ToLower(it.Title), low) {
							out = append(out, it)
						}
					}
					return out, nil
				default:
					return nil, nil
				}
			},
		})
	}

	safego.Go("aggregate-search", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		works := core.AggregateSearch(ctx, kw, adapters)
		a.update(func() {
			if a.searchGen != gen {
				return
			}
			a.searchState.Loading = false
			a.searchState.Works = works
		})
	})
}

type cmdEntry struct {
	ID       string
	Label    string
	Hint     string
	Icon     *ui.SVG
	Shortcut string
	Run      func()
}

func (a *App) openCmdBar() {
	a.cmdBarOpen = true
	a.cmdBarQuery = ""
	a.cmdBarField.Focus()
}

func (a *App) cmdBarModal(c *ui.Context) {
	if !a.cmdBarOpen {
		return
	}
	pal := theme.ResolvePalette(c.Theme(), a.settings.ThemeName)
	c.OnShortcut(0, ui.KeyEscape, func() { a.cmdBarOpen = false })

	ui.Box(c.Key("cmdbar-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		acrylic.PopoverSurface(
			ui.Box(c.Key("cmdbar-card")).Width(560).Padding(16).Radius(14).
				Border(1, pal.Acrylic.HairlineStrong).Gap(12), pal.Acrylic).Children(func() {
			// Search / command input row
			ui.Row(c).FillWidth().Height(40).Padding(0, 12).Radius(10).
				Background(pal.WashChip).Border(1, pal.Accent.Alpha(0.35)).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, theme.IconSearch).Size(16, 16).TextColor(pal.Accent).Shrink(0)
				inp := ui.TextInput(c.Key("cmdbar-input"), &a.cmdBarQuery).Background(pal.WashChip).Border(1, pal.Border).
					Bind(&a.cmdBarField).
					Placeholder("输入关键词聚合搜索，或粘贴 URL / 本地路径直连播放…").
					FontSize(13.5).TextColor(pal.Text).Grow(1)
				if inp.Submitted() {
					a.executeCmdBarQuery()
				}
				if theme.SecondaryButton(c, "cmdbar-esc", pal, nil, "ESC") {
					a.cmdBarOpen = false
				}
			})

			q := strings.TrimSpace(a.cmdBarQuery)
			isDirect := isDirectMediaInput(q)

			// Direct action row when query is non-empty
			if q != "" {
				if isDirect {
					a.renderCmdRow(c, pal, "cmd-direct-play", theme.IconPlay, "直接播放 / 打开："+q, "直连媒体流或本地路径", "Enter", func() {
						a.executeCmdBarQuery()
					})
				} else {
					a.renderCmdRow(c, pal, "cmd-agg-search", theme.IconSearch, fmt.Sprintf("全库聚合搜索：%q", q), "跨本地库、Emby/Jellyfin、fnOS/Alist/WebDAV 与 IPTV", "Enter", func() {
						a.executeCmdBarQuery()
					})
				}
			}

			// Quick commands filtered by query
			cmds := a.quickCommands()
			low := strings.ToLower(q)
			shown := 0
			ui.Scroll(c).MaxHeight(280).FillWidth().Gap(4).Children(func() {
				for _, cmd := range cmds {
					if low != "" && !strings.Contains(strings.ToLower(cmd.Label+" "+cmd.Hint), low) {
						continue
					}
					shown++
					cc := cmd
					a.renderCmdRow(c, pal, "cmd-"+cc.ID, cc.Icon, cc.Label, cc.Hint, cc.Shortcut, func() {
						a.cmdBarOpen = false
						cc.Run()
					})
				}
				if shown == 0 && q == "" {
					ui.Text(c, "暂无匹配命令").FontSize(12).TextColor(pal.TextMuted)
				}
			})
		})
	})
}

func (a *App) renderCmdRow(c *ui.Context, pal theme.Palette, key string, icon *ui.SVG, label, hint, shortcut string, onClick func()) {
	row := ui.Row(c.Key(key)).FillWidth().Padding(8, 10).Radius(8).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(pal.WashHover)
	} else {
		row.Background(pal.WashChip)
	}
	if row.Clicked() && onClick != nil {
		onClick()
	}
	row.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(pal.Accent).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, label).FontSize(13).TextColor(pal.Text).SingleLine()
			if hint != "" {
				ui.Text(c, hint).FontSize(11).TextColor(pal.TextMuted).SingleLine()
			}
		})
		if shortcut != "" {
			ui.Box(c).Padding(2, 6).Radius(4).Background(pal.WashHover).Children(func() {
				ui.Text(c, shortcut).FontSize(10.5).TextColor(pal.TextMuted)
			})
		}
	})
}

func (a *App) executeCmdBarQuery() {
	q := strings.TrimSpace(a.cmdBarQuery)
	if q == "" {
		return
	}
	a.cmdBarOpen = false
	if isDirectMediaInput(q) {
		if strings.HasPrefix(q, "http://") || strings.HasPrefix(q, "https://") ||
			strings.HasPrefix(q, "rtmp://") || strings.HasPrefix(q, "rtsp://") {
			a.playURL(q)
			return
		}
		if st, err := os.Stat(q); err == nil && st.IsDir() {
			a.loadFolder(q)
			a.router.Push(RouteFolder)
			return
		}
		a.playLocalPath(q)
		return
	}
	a.runAggregateSearch(q)
}

func isDirectMediaInput(q string) bool {
	return strings.HasPrefix(q, "http://") ||
		strings.HasPrefix(q, "https://") ||
		strings.HasPrefix(q, "rtmp://") ||
		strings.HasPrefix(q, "rtsp://") ||
		strings.HasPrefix(q, "/") ||
		strings.HasPrefix(q, "~/")
}

func (a *App) quickCommands() []cmdEntry {
	return []cmdEntry{
		{ID: "open-file", Label: "打开本地视频 / 音频 / 图片", Hint: "选择文件立即播放或查看", Icon: theme.IconPlay, Shortcut: "⌘O", Run: a.openFileDialog},
		{ID: "open-folder", Label: "打开本地文件夹", Hint: "扫描目录并生成播放列表", Icon: theme.IconFolder, Shortcut: "⇧⌘O", Run: a.openFolderDialog},
		{ID: "open-url", Label: "打开网络流 URL", Hint: "HTTP / HLS / RTMP / RTSP", Icon: theme.IconGlobe, Shortcut: "⌘U", Run: func() { a.urlModalOpen = true }},
		{ID: "go-home", Label: "前往首页", Hint: "工作台与快速起播", Icon: theme.IconHome, Run: func() { a.router.Push(RouteHome) }},
		{ID: "go-onlinelib", Label: "前往在线媒体库", Hint: "fnOS · Alist · WebDAV", Icon: theme.IconServer, Run: func() { a.router.Push(RouteOnlineLib) }},
		{ID: "add-ms", Label: "接入 Emby / Jellyfin 服务器", Hint: "连接私有媒体库", Icon: theme.IconServer, Run: func() { a.msModal = msModalState{Open: true} }},
		{ID: "go-locallib", Label: "前往本地媒体库", Hint: "SQLite 海报墙索引", Icon: theme.IconFilm, Run: func() { a.router.Push(RouteLocalLib) }},
		{ID: "go-iptv", Label: "前往 IPTV 直播", Hint: "M3U 频道与 EPG 节目单", Icon: theme.IconTV, Run: func() { a.router.Push(RouteIPTV) }},
		{ID: "go-history", Label: "前往最近观看", Hint: "继续播放历史记录", Icon: theme.IconHistory, Run: func() { a.router.Push(RouteHistory) }},
		{ID: "go-settings", Label: "打开设置与诊断", Hint: "主题、快捷键、缓存与导出", Icon: theme.IconSettings, Shortcut: "⌘,", Run: func() { a.router.Push(RouteSettings) }},
	}
}
