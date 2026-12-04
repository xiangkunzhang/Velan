package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/detail"
	extpage "github.com/xiangkunzhang/Velan/internal/app/pages/extension"
	"github.com/xiangkunzhang/Velan/internal/app/pages/favorites"
	"github.com/xiangkunzhang/Velan/internal/app/pages/folder"
	"github.com/xiangkunzhang/Velan/internal/app/pages/history"
	"github.com/xiangkunzhang/Velan/internal/app/pages/home"
	iptvpage "github.com/xiangkunzhang/Velan/internal/app/pages/iptv"
	"github.com/xiangkunzhang/Velan/internal/app/pages/locallib"
	"github.com/xiangkunzhang/Velan/internal/app/pages/onlinelib"
	searchpage "github.com/xiangkunzhang/Velan/internal/app/pages/search"
	settingspage "github.com/xiangkunzhang/Velan/internal/app/pages/settings"
	"github.com/xiangkunzhang/Velan/internal/app/player"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/gateway"
	"github.com/xiangkunzhang/Velan/internal/infra/diag"
	"github.com/xiangkunzhang/Velan/internal/infra/keyring"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
	"github.com/xiangkunzhang/Velan/internal/infra/store"
	ext "github.com/xiangkunzhang/Velan/internal/provider/extension"
	"github.com/xiangkunzhang/Velan/internal/provider/iptv"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/alist"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/fnos"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/webdav"
)

// App holds the main window shell state, router, sources, and in-process gateway.
type App struct {
	version          string
	dataDir          string
	win              *mygo.Window
	gw               *gateway.Gateway
	router           *ui.Router
	sidebarCollapsed bool
	darkMode         bool

	commandQuery  string
	commandHandle ui.Handle
	lastActionMsg string

	registry   *core.SourceRegistry
	localDB    *local.IndexDB
	iptvMgr    *iptv.Manager
	srvStore   *store.Store[[]mediaserver.ServerEntry]
	subStore   *store.Store[[]iptv.Subscription]
	bmStore    *store.Store[[]string]
	histStore  *store.Store[[]core.WatchRecord]
	favStore   *store.Store[[]core.FavoriteItem]
	servers    []mediaserver.ServerEntry
	subs       []iptv.Subscription
	hist       *core.History
	favs       *core.Favorites

	homeState      home.State
	folderState    folder.State
	localLibState  locallib.State
	onlineLibState onlinelib.State
	iptvState      iptvpage.State
	searchState    searchpage.State
	detailState    detail.State
	historyState   history.State
	favState       favorites.State
	playerState    player.StageState
	settingsState  settingspage.State
	extManifests   []ext.Manifest
}

// NewApp creates a shell App backed by the given in-process Gateway and dataDir.
func NewApp(version string, gw *gateway.Gateway, dataDir string) *App {
	if version == "" {
		version = "dev"
	}
	if dataDir == "" {
		if cfg, err := os.UserConfigDir(); err == nil {
			dataDir = filepath.Join(cfg, "velan")
		} else {
			dataDir = filepath.Join(os.TempDir(), "velan")
		}
	}
	_ = os.MkdirAll(dataDir, 0o755)

	srvStore, servers := store.Open[[]mediaserver.ServerEntry](filepath.Join(dataDir, "servers.json"), nil)
	subStore, subs := store.Open[[]iptv.Subscription](filepath.Join(dataDir, "iptv_subs.json"), nil)
	bmStore, bookmarks := store.Open[[]string](filepath.Join(dataDir, "bookmarks.json"), nil)
	histStore, histRecs := store.Open[[]core.WatchRecord](filepath.Join(dataDir, "history.json"), nil)
	favStore, favRecs := store.Open[[]core.FavoriteItem](filepath.Join(dataDir, "favorites.json"), nil)

	db, _ := local.OpenIndex(filepath.Join(dataDir, "local_index.db"))
	var libs []local.Library
	if db != nil {
		libs, _ = db.ListLibraries(context.Background())
	}

	app := &App{
		version:     version,
		dataDir:     dataDir,
		gw:          gw,
		router:      ui.NewRouter(RouteHome),
		darkMode:    true,
		registry:    core.NewSourceRegistry(),
		localDB:     db,
		iptvMgr:     iptv.NewManager(filepath.Join(dataDir, "iptv_cache"), subs),
		srvStore:    srvStore,
		subStore:    subStore,
		bmStore:     bmStore,
		histStore:   histStore,
		favStore:    favStore,
		servers:     servers,
		subs:        subs,
		hist:        core.NewHistory(histRecs),
		favs:        core.NewFavorites(favRecs),
		folderState: folder.NewState("", bookmarks),
		localLibState: locallib.State{
			Libraries: libs,
		},
		onlineLibState: onlinelib.State{
			Servers: servers,
		},
		playerState: player.NewStageState(),
	}
	if len(libs) > 0 {
		app.localLibState.SelectedID = libs[0].ID
	}
	if len(servers) > 0 {
		app.onlineLibState.SelectedID = servers[0].ID
	}
	app.rebuildSourceMatrix()
	return app
}

// Run starts the in-process streaming gateway and opens the native Velan window.
func Run(version string, _ []string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gw := gateway.New(gateway.Options{})
	if err := gw.Start(ctx); err != nil {
		return fmt.Errorf("start in-process gateway: %w", err)
	}

	app := NewApp(version, gw, "")
	defer func() {
		if app.localDB != nil {
			_ = app.localDB.Close()
		}
	}()

	mygo.App.OnReady(func() {
		mygo.Theme.SetSource(theme.MygoSource(theme.ModeDark))
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "Velan · 微澜",
			Width:          1240,
			Height:         800,
			MinWidth:       920,
			MinHeight:      600,
			TitleBarStyle:  TitleBarStyleForOS(runtime.GOOS),
			TitleBarHeight: theme.TitleBarHeight,
			Content:        ui.View(app.View),
		})
		app.win = win
		app.probeSourcesAsync()
		win.OnClose(func(_ *mygo.CloseEvent) {
			cancel()
			mygo.App.Quit()
		})
	})
	return mygo.App.Run()
}

func (a *App) updateUI(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *App) rebuildSourceMatrix() {
	var cards []core.SourceCard
	for _, lib := range a.localLibState.Libraries {
		cards = append(cards, core.SourceCard{
			ID:       "local:" + lib.ID,
			Name:     lib.Name,
			Category: core.SourceLocalLib,
			Endpoint: lib.RootPath,
			Status:   core.HealthOnline,
		})
	}
	for _, srv := range a.servers {
		cards = append(cards, core.SourceCard{
			ID:       "ms:" + srv.ID,
			Name:     srv.Name,
			Category: core.SourceCategory(srv.Kind),
			Endpoint: srv.BaseURL,
		})
	}
	for _, sub := range a.subs {
		cards = append(cards, core.SourceCard{
			ID:       "iptv:" + sub.ID,
			Name:     sub.Name,
			Category: core.SourceIPTV,
			Endpoint: sub.URL,
		})
	}
	a.registry.SetSources(cards)
}

func (a *App) probeSourcesAsync() {
	if a.homeState.Probing {
		return
	}
	a.homeState.Probing = true
	safego.Go("probe-sources", nil, func() {
		a.registry.ProbeAll(context.Background(), 2*time.Second, a.probeSingleSource)
		a.updateUI(func() {
			a.homeState.Probing = false
		})
	})
}

func (a *App) probeSingleSource(ctx context.Context, card core.SourceCard) (time.Duration, error) {
	switch card.Category {
	case core.SourceLocalLib:
		start := time.Now()
		if _, err := os.Stat(card.Endpoint); err != nil {
			return 0, err
		}
		return time.Since(start), nil
	case core.SourceWebDAV:
		cl, err := webdav.New(webdav.Config{BaseURL: card.Endpoint})
		if err != nil {
			return 0, err
		}
		return cl.Ping(ctx)
	case core.SourceAlist:
		cl, err := alist.New(alist.Config{BaseURL: card.Endpoint})
		if err != nil {
			return 0, err
		}
		return cl.Ping(ctx)
	case core.SourceFnOS:
		cl, err := fnos.New(fnos.Config{BaseURL: card.Endpoint})
		if err != nil {
			return 0, err
		}
		return cl.Ping(ctx)
	default:
		// Emby / Jellyfin / IPTV lightweight reachability check
		return jfembyPing(ctx, card.Endpoint)
	}
}

func jfembyPing(ctx context.Context, endpoint string) (time.Duration, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return 0, fmt.Errorf("invalid endpoint %q", endpoint)
	}
	cl, err := webdav.New(webdav.Config{BaseURL: endpoint})
	if err != nil {
		return 0, err
	}
	return cl.Ping(ctx)
}

// View renders the complete Velan desktop shell: left navigation rail,
// top global Cmd/Ctrl+K command bar, and routed content area.
func (a *App) View(c *ui.Context) {
	c.SetTheme(theme.BrandTheme(a.darkMode))
	pal := theme.ResolvePalette(c.Theme())
	safe := currentSafeArea(c)

	c.OnWindowShortcut(primaryShortcutMod(), ui.KeyK, func() {
		if el := c.Resolve(a.commandHandle); el.Valid() {
			el.Focus()
		}
	})

	ui.Row(c).Fill().Background(pal.BgCanvas).AlignItems(ui.Stretch).Children(func() {
		a.renderSidebar(c, pal, safe)
		ui.Box(c).Width(1).Background(pal.Border)
		ui.Box(c).Fill().Grow(1).Children(func() {
			a.renderTopBar(c, pal, safe)
			ui.Box(c).Height(1).FillWidth().Background(pal.Border)
			a.renderContent(c, pal)
		})
	})
}

func (a *App) renderSidebar(c *ui.Context, pal theme.Palette, safe SafeAreaMetrics) {
	sideW := float32(theme.SidebarWidth)
	if a.sidebarCollapsed {
		sideW = theme.SidebarCollapsedWidth
	}

	ui.Box(c).Width(sideW).Shrink(0).Background(pal.BgSidebar).FillHeight().Children(func() {
		ui.Row(c).Height(safe.TopHeight).Padding(0, 10, 0, 12).AlignItems(ui.Center).Gap(8).DragWindow().Children(func() {
			if safe.LeftReserved > 0 && !a.sidebarCollapsed {
				ui.Box(c).Width(safe.LeftReserved - 12).Shrink(0)
			}
			if !a.sidebarCollapsed {
				ui.Box(c).Size(8, 8).Radius(4).Background(pal.Accent)
				ui.Text(c, "Velan").FontSize(13.5).FontWeight(600).TextColor(pal.Text)
				ui.Text(c, "微澜").FontSize(11).TextColor(pal.TextMuted)
			}
			ui.Box(c).Grow(1)
			collapseLabel := "‹"
			if a.sidebarCollapsed {
				collapseLabel = "›"
			}
			if ui.Button(c.Key("sb-collapse"), collapseLabel).
				Size(24, 24).
				Radius(6).
				Background(pal.Surface).
				TextColor(pal.TextMuted).
				Tooltip("折叠/展开侧边栏").
				Clicked() {
				a.sidebarCollapsed = !a.sidebarCollapsed
			}
		})

		if a.sidebarCollapsed && safe.LeftReserved > 0 {
			ui.Box(c).Height(6)
		}

		ui.Box(c).Grow(1).FillWidth().Padding(8, 8, 8, 8).Gap(10).Children(func() {
			curPath := a.router.Path()
			for gi, grp := range SidebarGroups() {
				if grp.Title != "" && !a.sidebarCollapsed {
					ui.Text(c, grp.Title).
						FontSize(11).
						FontWeight(600).
						TextColor(pal.TextMuted).
						Padding(4, 10, 2, 10)
				} else if gi > 0 && a.sidebarCollapsed {
					ui.Box(c).Height(1).FillWidth().Background(pal.Border)
				}
				for _, item := range grp.Items {
					a.renderNavItem(c, pal, item, curPath == item.Route)
				}
			}
		})

		ui.Box(c).Height(1).FillWidth().Background(pal.Border)
		ui.Box(c).Padding(8, 8, 10, 8).FillWidth().Children(func() {
			a.renderSettingsFooter(c, pal, a.router.Path() == RouteSettings)
		})
	})
}

func (a *App) renderNavItem(c *ui.Context, pal theme.Palette, item NavItem, active bool) {
	bg := ui.Color{}
	fg := pal.TextBody
	if active {
		bg = pal.SelectedChip
		fg = pal.Accent
	}
	row := ui.Row(c.Key("nav-"+item.Route)).
		FillWidth().
		Height(34).
		Padding(0, 10).
		Radius(theme.ControlRadius).
		AlignItems(ui.Center).
		Gap(10).
		Background(bg).
		Cursor(ui.CursorPointer)
	if a.sidebarCollapsed {
		row = row.Center().Tooltip(item.Label)
	}
	if row.Clicked() {
		a.router.Push(item.Route)
	}
	row.Children(func() {
		if active && !a.sidebarCollapsed {
			ui.Box(c).Size(3, 16).Radius(2).Background(pal.Accent)
		}
		if item.Icon != nil {
			ui.Icon(c, item.Icon).Size(16, 16).TextColor(fg)
		}
		if !a.sidebarCollapsed {
			ui.Text(c, item.Label).FontSize(13).FontWeight(500).TextColor(fg).MaxLines(1)
		}
	})
}

func (a *App) renderSettingsFooter(c *ui.Context, pal theme.Palette, active bool) {
	bg := ui.Color{}
	fg := pal.TextBody
	if active {
		bg = pal.SelectedChip
		fg = pal.Accent
	}

	gwRunning := a.gw != nil && a.gw.Running()
	dotColor := pal.StatusError
	dotTip := "进程内流代理网关未运行"
	if gwRunning {
		dotColor = pal.StatusOnline
		dotTip = "进程内流代理网关就绪 (" + a.gw.Addr() + ")"
	}

	row := ui.Row(c.Key("nav-settings")).
		FillWidth().
		Height(34).
		Padding(0, 10).
		Radius(theme.ControlRadius).
		AlignItems(ui.Center).
		Gap(10).
		Background(bg).
		Cursor(ui.CursorPointer)
	if a.sidebarCollapsed {
		row = row.Center().Tooltip("设置 · " + dotTip)
	}
	if row.Clicked() {
		a.router.Push(RouteSettings)
	}
	row.Children(func() {
		ui.Icon(c, theme.IconSettings).Size(16, 16).TextColor(fg)
		if !a.sidebarCollapsed {
			ui.Text(c, "设置").FontSize(13).FontWeight(500).TextColor(fg)
			ui.Box(c).Grow(1)
			ui.Box(c.Key("gw-status-dot")).
				Size(theme.GatewayStatusDotSize, theme.GatewayStatusDotSize).
				Radius(theme.GatewayStatusDotSize / 2).
				Background(dotColor).
				Tooltip(dotTip)
		}
	})
}

func (a *App) renderTopBar(c *ui.Context, pal theme.Palette, safe SafeAreaMetrics) {
	intent := ClassifyCommandInput(a.commandQuery)
	ui.Row(c).
		Height(safe.TopHeight+10).
		FillWidth().
		Padding(5, 16, 5, 16).
		AlignItems(ui.Center).
		Gap(10).
		Background(pal.BgCanvas).
		DragWindow().
		Children(func() {
			ui.Row(c.Key("cmd-bar")).
				Grow(1).
				MaxWidth(640).
				Height(32).
				Padding(0, 10).
				Radius(theme.ControlRadius).
				Background(pal.Surface).
				Border(1, pal.Border).
				AlignItems(ui.Center).
				Gap(8).
				Children(func() {
					ui.Icon(c, theme.IconSearch).Size(14, 14).TextColor(pal.TextMuted)
					tf := ui.TextInput(c.Key("cmd-input"), &a.commandQuery).
						Bind(&a.commandHandle).
						Grow(1).
						Placeholder("搜索本地/在线媒体、IPTV 频道，或粘贴 URL / 本地路径...").
						TextColor(pal.Text).
						FontSize(12.5)
					if tf.Submitted() {
						a.executeCommand(intent)
					}

					switch intent.Kind {
					case CommandDirectURL, CommandLocalPath:
						if ui.Button(c.Key("cmd-play"), "回车直接播放").
							Height(22).
							Padding(0, 8).
							Radius(6).
							Background(pal.Accent).
							TextColor(pal.AccentText).
							FontSize(11).
							Clicked() {
							a.executeCommand(intent)
						}
						if intent.Kind == CommandDirectURL {
							if ui.Button(c.Key("cmd-import"), "导入为源").
								Height(22).
								Padding(0, 8).
								Radius(6).
								Background(pal.SurfaceHover).
								TextColor(pal.TextBody).
								FontSize(11).
								Clicked() {
								a.lastActionMsg = "准备导入媒体源: " + intent.Value
								a.router.Push(RouteIPTV)
							}
						}
					default:
						ui.Box(c).
							Padding(2, 6).
							Radius(6).
							Background(pal.SurfaceHover).
							Children(func() {
								ui.Text(c, shortcutHintLabel()).FontSize(10.5).TextColor(pal.TextMuted)
							})
					}
				})

			ui.Box(c).Grow(1)

			if safe.RightReserved > 0 {
				ui.Box(c).Width(safe.RightReserved).Shrink(0)
			}
		})
}

func (a *App) executeCommand(intent CommandIntent) {
	switch intent.Kind {
	case CommandSearch:
		a.searchState.Query = intent.Value
		a.router.Push(RouteSearch + "?q=" + url.QueryEscape(intent.Value))
		a.runAggregateSearchAsync(intent.Value)
	case CommandDirectURL:
		a.playExternalURL(intent.Value, "", "", "")
	case CommandLocalPath:
		a.folderState.LoadDir(intent.Value)
		a.router.Push(RouteFolder)
	}
}

func (a *App) runAggregateSearchAsync(keyword string) {
	a.searchState.Loading = true
	safego.Go("aggregate-search", nil, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		var adapters []core.SearchAdapter
		if a.localDB != nil {
			adapters = append(adapters, core.SearchAdapter{
				SourceID:   "local",
				SourceName: "本地媒体库",
				Badge:      "本地库",
				Search: func(ctx context.Context, kw string) ([]core.Item, error) {
					res, err := a.localDB.QueryItems(ctx, local.QueryOpts{Search: kw, Limit: 30})
					if err != nil {
						return nil, err
					}
					out := make([]core.Item, 0, len(res.Items))
					for _, r := range res.Items {
						out = append(out, r.ToCoreItem())
					}
					return out, nil
				},
			})
		}
		for _, srv := range a.servers {
			s := srv
			sec, _ := mediaserver.LoadSecret(keyring.Default(), s.ID)
			adapters = append(adapters, core.SearchAdapter{
				SourceID:   s.ID,
				SourceName: s.Name,
				Badge:      s.Name + " · " + string(s.Kind),
				Search: func(ctx context.Context, kw string) ([]core.Item, error) {
					switch s.Kind {
					case mediaserver.KindAlist:
						cl, err := alist.New(alist.Config{SourceID: "alist:" + s.ID, BaseURL: s.BaseURL, Username: s.Username, Password: sec.Password, Token: sec.Token})
						if err != nil {
							return nil, err
						}
						return cl.Search(ctx, kw)
					case mediaserver.KindFnOS:
						cl, err := fnos.New(fnos.Config{SourceID: "fnos:" + s.ID, BaseURL: s.BaseURL, Username: s.Username, Password: sec.Password, Token: sec.Token})
						if err != nil {
							return nil, err
						}
						return cl.Search(ctx, kw)
					default:
						return nil, nil
					}
				},
			})
		}

		works := core.AggregateSearch(ctx, keyword, adapters)
		a.updateUI(func() {
			a.searchState.Loading = false
			a.searchState.Works = works
		})
	})
}

func (a *App) openPlayerWithTitle(title, epTitle, rawURL string, sources []player.SourceOption) {
	a.playerState.Title = title
	a.playerState.EpisodeTitle = epTitle
	a.playerState.Playing = true
	a.playerState.Paused = false
	a.playerState.Epoch++
	a.playerState.Sources = sources
	a.playerState.TouchActivity(time.Now())
	if rawURL != "" {
		a.lastActionMsg = "正在播放: " + title
	}
	a.router.Push(RoutePlayer)
}

func (a *App) playExternalURL(rawURL, referer, ua, cookie string) {
	if rawURL == "" {
		return
	}
	hdrs := map[string]string{}
	if referer != "" {
		hdrs["Referer"] = referer
	}
	if ua != "" {
		hdrs["User-Agent"] = ua
	}
	if cookie != "" {
		hdrs["Cookie"] = cookie
	}
	if a.gw != nil && a.gw.Running() && len(hdrs) > 0 {
		if proxyURL, _, err := a.gw.RegisterStream(gateway.StreamSpec{
			URL:     rawURL,
			Headers: hdrs,
		}); err == nil {
			a.lastActionMsg = "已通过进程内网关注入 Header 准备起播: " + proxyURL
			return
		}
	}
	a.lastActionMsg = "直连起播: " + rawURL
}

func (a *App) renderContent(c *ui.Context, pal theme.Palette) {
	a.router.View(c, func(r *ui.Route) {
		switch {
		case r.Match(RouteHome), r.Match("/"):
			r.Title("首页")
			home.View(c, pal, &a.homeState, a.registry.List(), home.Actions{
				OnOpenFile:     func() { a.router.Push(RouteFolder) },
				OnOpenFolder:   func() { a.router.Push(RouteFolder) },
				OnPlayURL:      a.playExternalURL,
				OnAddSource:    func() { a.router.Push(RouteOnlineLib); a.onlineLibState.ShowAdd = true },
				OnProbeSources: a.probeSourcesAsync,
				OnOpenSource: func(card core.SourceCard) {
					switch card.Category {
					case core.SourceLocalLib:
						a.router.Push(RouteLocalLib)
					case core.SourceIPTV:
						a.router.Push(RouteIPTV)
					default:
						a.router.Push(RouteOnlineLib)
					}
				},
			})
		case r.Match(RouteFolder):
			r.Title("本地目录")
			folder.View(c, pal, &a.folderState, folder.Actions{
				OnPlayFile: func(p string) { a.lastActionMsg = "本地起播: " + p },
				OnConvertToLib: func(dir string) {
					a.localLibState.NewDir = dir
					a.localLibState.NewName = filepath.Base(dir)
					a.localLibState.ShowCreate = true
					a.router.Push(RouteLocalLib)
				},
				OnSaveBookmarks: func(bms []string) { a.bmStore.Put(bms) },
			})
		case r.Match(RouteLocalLib):
			r.Title("本地媒体库")
			locallib.View(c, pal, &a.localLibState, locallib.Actions{
				OnCreateLib: a.createAndScanLocalLib,
				OnScanLib:   a.scanLocalLibAsync,
				OnSelectLib: a.selectLocalLib,
				OnPlayItem:  func(it core.Item) { a.lastActionMsg = "播放本地媒体: " + it.Title },
			})
		case r.Match(RouteOnlineLib):
			r.Title("在线媒体库")
			onlinelib.View(c, pal, &a.onlineLibState, onlinelib.Actions{
				OnAddServer:    a.addOnlineServer,
				OnSelectServer: a.selectOnlineServer,
				OnOpenItem:     func(it core.Item) { a.lastActionMsg = "打开在线媒体: " + it.Title },
			})
		case r.Match(RouteIPTV):
			r.Title("IPTV")
			iptvpage.View(c, pal, &a.iptvState, iptvpage.Actions{
				OnAddSub:      a.addIPTVSubscription,
				OnSelectGroup: func(g string) { a.iptvState.SelectedGroup = g },
				OnPlayChannel: func(ch core.Item) { a.lastActionMsg = "播放频道: " + ch.Title },
			})
		case r.Match(RouteHistory):
			r.Title("最近播放")
			history.View(c, pal, &a.historyState, a.hist.Records, history.Actions{
				OnResume: func(rec core.WatchRecord) {
					a.openPlayerWithTitle(rec.Title, "", rec.Ref.ID, nil)
				},
				OnDelete: func(ref core.ItemRef) {
					a.hist.Delete(ref)
					a.histStore.Put(a.hist.Records)
				},
				OnTogglePrivate: func() {
					a.historyState.Incognito = !a.historyState.Incognito
				},
			})
		case r.Match(RouteFavorites):
			r.Title("收藏")
			favorites.View(c, pal, &a.favState, a.favs.Items, favorites.Actions{
				OnOpen: func(fav core.FavoriteItem) {
					a.detailState.Item = fav.Item
					a.router.Push(RouteDetail)
				},
				OnRemove: func(ref core.ItemRef) {
					a.favs.Toggle(core.Item{Ref: ref})
					a.favStore.Put(a.favs.Items)
				},
			})
		case r.Match(RouteExtension):
			r.Title("扩展")
			extpage.View(c, pal, a.extManifests)
		case r.Match(RouteSearch):
			r.Title("聚合搜索")
			if q := r.Query("q"); q != "" {
				a.searchState.Query = q
			}
			searchpage.View(c, pal, &a.searchState, searchpage.Actions{
				OnOpenDetail: func(work core.AggregatedWork, hitIdx int) {
					var opts []player.SourceOption
					for _, h := range work.Hits {
						opts = append(opts, player.SourceOption{SourceID: h.SourceID, Label: h.Badge})
					}
					a.detailState.Item = core.Item{Title: work.Title, Poster: work.Poster, Overview: work.Overview}
					a.detailState.Sources = opts
					a.detailState.ActiveSourceIdx = hitIdx
					a.detailState.ActiveEpisode = 0
					a.router.Push(RouteDetail)
				},
				OnPlayHit: func(work core.AggregatedWork, hit core.SourceHit) {
					var opts []player.SourceOption
					for _, h := range work.Hits {
						opts = append(opts, player.SourceOption{SourceID: h.SourceID, Label: h.Badge})
					}
					a.openPlayerWithTitle(work.Title, "", hit.Item.Ref.ID, opts)
				},
			})
		case r.Match(RouteDetail):
			r.Title("媒体详情")
			detail.View(c, pal, &a.detailState, detail.Actions{
				OnBack: func() { a.router.Back() },
				OnPlayEpisode: func(epIdx int) {
					epTitle := fmt.Sprintf("第 %d 集", epIdx+1)
					a.openPlayerWithTitle(a.detailState.Item.Title, epTitle, "", a.detailState.Sources)
				},
				OnSwitchSource: func(srcIdx int) {
					a.playerState.ActiveSourceIdx = srcIdx
				},
				OnToggleFav: func() {
					a.detailState.Favorited = a.favs.Toggle(a.detailState.Item)
					a.favStore.Put(a.favs.Items)
				},
			})
		case r.Match(RoutePlayer):
			r.Title(a.playerState.Title)
			player.View(c, pal, &a.playerState, player.StageActions{
				OnBack:         func() { a.router.Back() },
				OnTogglePlay:   func() { a.playerState.Paused = !a.playerState.Paused },
				OnToggleMute:   func() { a.playerState.Muted = !a.playerState.Muted },
				OnToggleDanmaku: func() { a.playerState.DanmakuEnabled = !a.playerState.DanmakuEnabled },
				OnUserActivity: func() { a.playerState.TouchActivity(time.Now()) },
				OnSwitchSource: func(idx int, _ player.SourceOption) {
					a.playerState.ActiveSourceIdx = idx
					a.playerState.Epoch++
				},
				OnSetHostMode: func(mode player.HostMode) {
					a.playerState.HostMode = mode
				},
				OnCycleSpeed: func() {
					speeds := []float64{0.5, 1.0, 1.25, 1.5, 2.0, 3.0}
					for i, sp := range speeds {
						if a.playerState.Speed == sp {
							a.playerState.Speed = speeds[(i+1)%len(speeds)]
							return
						}
					}
					a.playerState.Speed = 1.0
				},
			})
		case r.Match(RouteSettings):
			r.Title("设置")
			a.settingsState.Version = a.version
			a.settingsState.DarkMode = a.darkMode
			a.settingsState.SubtitleSafe = a.playerState.DanmakuSubtitleSafe
			if a.gw != nil {
				a.settingsState.GatewayStats = a.gw.Stats()
			}
			settingspage.View(c, pal, &a.settingsState, settingspage.Actions{
				OnToggleTheme: func() {
					a.darkMode = !a.darkMode
					if a.darkMode {
						mygo.Theme.SetSource(theme.MygoSource(theme.ModeDark))
					} else {
						mygo.Theme.SetSource(theme.MygoSource(theme.ModeLight))
					}
				},
				OnToggleSubtitleSafe: func() {
					a.playerState.DanmakuSubtitleSafe = !a.playerState.DanmakuSubtitleSafe
				},
				OnResetGatewayCache: func() {
					if a.gw != nil {
						a.gw.ResetCache()
						a.settingsState.DiagExportStatus = "已重置进程内流代理路由与空闲连接池"
					}
				},
				OnExportDiag:   a.exportDiagnosticsAsync,
				OnCheckUpdates: a.checkForUpdatesAsync,
			})
		default:
			a.renderPlaceholderPage(c, pal, "首页", "")
		}
	})
}

func (a *App) createAndScanLocalLib(name, dir, colType string) {
	if a.localDB == nil || strings.TrimSpace(dir) == "" {
		return
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(dir)
	}
	lib, err := a.localDB.AddLibrary(context.Background(), name, dir, colType)
	if err != nil {
		a.localLibState.StatusMsg = err.Error()
		return
	}
	a.localLibState.Libraries, _ = a.localDB.ListLibraries(context.Background())
	a.localLibState.SelectedID = lib.ID
	a.rebuildSourceMatrix()
	a.scanLocalLibAsync(lib.ID)
}

func (a *App) selectLocalLib(libID string) {
	a.localLibState.SelectedID = libID
	if a.localDB == nil {
		return
	}
	res, err := a.localDB.QueryItems(context.Background(), local.QueryOpts{LibraryID: libID, Limit: 100})
	if err != nil {
		a.localLibState.StatusMsg = err.Error()
		return
	}
	items := make([]core.Item, 0, len(res.Items))
	for _, r := range res.Items {
		items = append(items, r.ToCoreItem())
	}
	a.localLibState.Items = items
}

func (a *App) scanLocalLibAsync(libID string) {
	if a.localDB == nil || libID == "" {
		return
	}
	a.localLibState.Scanning = true
	safego.Go("scan-local-lib", nil, func() {
		stats, err := a.localDB.ScanLibrary(context.Background(), libID)
		a.updateUI(func() {
			a.localLibState.Scanning = false
			if err != nil {
				a.localLibState.StatusMsg = err.Error()
				return
			}
			a.localLibState.StatusMsg = fmt.Sprintf("扫描完成: 扫描 %d / 更新 %d / 移除 %d", stats.ScannedFiles, stats.Upserted, stats.Removed)
			a.selectLocalLib(libID)
		})
	})
}

func (a *App) addOnlineServer(name string, kind mediaserver.ServerKind, baseURL, user, pass string) {
	if strings.TrimSpace(baseURL) == "" {
		return
	}
	if strings.TrimSpace(name) == "" {
		name = string(kind)
	}
	id := fmt.Sprintf("%s-%d", kind, time.Now().UnixNano())
	entry := mediaserver.ServerEntry{
		ID:        id,
		Name:      name,
		Kind:      kind,
		BaseURL:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Username:  user,
		CreatedAt: time.Now().UTC(),
	}
	_ = mediaserver.SaveSecret(keyring.Default(), id, mediaserver.Secret{Password: pass})
	a.servers = append(a.servers, entry)
	a.srvStore.Put(a.servers)
	a.onlineLibState.Servers = a.servers
	a.onlineLibState.SelectedID = id
	a.onlineLibState.StatusMsg = "已保存服务器并将凭据写入系统密钥链"
	a.rebuildSourceMatrix()
	a.probeSourcesAsync()
}

func (a *App) selectOnlineServer(serverID string) {
	a.onlineLibState.SelectedID = serverID
	var target *mediaserver.ServerEntry
	for i := range a.servers {
		if a.servers[i].ID == serverID {
			target = &a.servers[i]
			break
		}
	}
	if target == nil {
		return
	}
	sec, _ := mediaserver.LoadSecret(keyring.Default(), target.ID)
	safego.Go("browse-online", nil, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var items []core.Item
		var err error
		switch target.Kind {
		case mediaserver.KindWebDAV:
			var cl *webdav.Client
			cl, err = webdav.New(webdav.Config{
				SourceID: "webdav:" + target.ID,
				BaseURL:  target.BaseURL,
				Username: target.Username,
				Password: sec.Password,
				Token:    sec.Token,
			})
			if err == nil {
				items, err = cl.Browse(ctx, "/")
			}
		case mediaserver.KindAlist:
			var cl *alist.Client
			cl, err = alist.New(alist.Config{
				SourceID: "alist:" + target.ID,
				BaseURL:  target.BaseURL,
				Username: target.Username,
				Password: sec.Password,
				Token:    sec.Token,
			})
			if err == nil {
				if sec.Token == "" && target.Username != "" {
					_ = cl.Login(ctx)
				}
				items, err = cl.Browse(ctx, "/")
			}
		case mediaserver.KindFnOS:
			var cl *fnos.Client
			cl, err = fnos.New(fnos.Config{
				SourceID: "fnos:" + target.ID,
				BaseURL:  target.BaseURL,
				Username: target.Username,
				Password: sec.Password,
				Token:    sec.Token,
			})
			if err == nil {
				if sec.Token == "" && target.Username != "" {
					_ = cl.Login(ctx)
				}
				items, err = cl.ListItems(ctx, 1, 60)
			}
		default:
			cl := jfemby.NewClient(jfemby.ServerConfig{
				ID:          target.ID,
				Name:        target.Name,
				Type:        string(target.Kind),
				BaseURL:     target.BaseURL,
				Username:    target.Username,
				AccessToken: sec.Token,
			})
			if sec.Token == "" && sec.Password != "" {
				if authRes, aerr := cl.AuthenticateByName(ctx, target.Username, sec.Password); aerr == nil {
					_ = mediaserver.SaveSecret(keyring.Default(), target.ID, mediaserver.Secret{
						Password: sec.Password,
						Token:    authRes.AccessToken,
					})
				}
			}
			var views []jfemby.BaseItemDto
			views, err = cl.UserViews(ctx)
			if err == nil {
				for _, v := range views {
					items = append(items, cl.ToCoreItem(v))
				}
			}
		}
		a.updateUI(func() {
			if err != nil {
				a.onlineLibState.StatusMsg = err.Error()
				return
			}
			a.onlineLibState.Items = items
			a.onlineLibState.StatusMsg = fmt.Sprintf("已加载 %d 项", len(items))
		})
	})
}

func (a *App) addIPTVSubscription(name, m3uURL, epgURL string) {
	if strings.TrimSpace(m3uURL) == "" {
		return
	}
	if strings.TrimSpace(name) == "" {
		name = "IPTV 订阅"
	}
	sub := iptv.Subscription{
		ID:     fmt.Sprintf("sub-%d", time.Now().UnixNano()),
		Name:   name,
		URL:    strings.TrimSpace(m3uURL),
		EPGURL: strings.TrimSpace(epgURL),
	}
	a.subs = append(a.subs, sub)
	a.subStore.Put(a.subs)
	a.iptvState.StatusMsg = "已添加订阅: " + sub.Name
	a.rebuildSourceMatrix()
	a.probeSourcesAsync()
}

func (a *App) exportDiagnosticsAsync() {
	a.settingsState.DiagExportStatus = "正在导出脱敏诊断包..."
	safego.Go("export-diag", nil, func() {
		dest := filepath.Join(a.dataDir, fmt.Sprintf("velan-diag-%s.zip", time.Now().Format("20060102-150405")))
		var gwStats gateway.Stats
		if a.gw != nil {
			gwStats = a.gw.Stats()
		}
		err := diag.ExportZip(dest, diag.Options{
			AppVersion:        a.version,
			GatewayRunning:    gwStats.Running,
			GatewayAddr:       gwStats.Addr,
			MediaServersCount: len(a.servers),
			DataDir:           a.dataDir,
		})
		a.updateUI(func() {
			if err != nil {
				a.settingsState.DiagExportStatus = "导出失败: " + err.Error()
				return
			}
			a.settingsState.DiagExportStatus = "已导出脱敏诊断包: " + dest
		})
	})
}

func (a *App) checkForUpdatesAsync() {
	if a.settingsState.CheckingUpdate {
		return
	}
	a.settingsState.CheckingUpdate = true
	a.settingsState.UpdateStatus = ""
	safego.Go("check-updates", nil, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/xiangkunzhang/Velan/releases/latest", nil)
		if err != nil {
			a.updateUI(func() {
				a.settingsState.CheckingUpdate = false
				a.settingsState.UpdateStatus = err.Error()
			})
			return
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
		if err != nil {
			a.updateUI(func() {
				a.settingsState.CheckingUpdate = false
				a.settingsState.UpdateStatus = "检查更新失败: " + err.Error()
			})
			return
		}
		defer resp.Body.Close()
		var rel struct {
			TagName string `json:"tag_name"`
			HTMLURL string `json:"html_url"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&rel)
		a.updateUI(func() {
			a.settingsState.CheckingUpdate = false
			if rel.TagName == "" {
				a.settingsState.UpdateStatus = "当前已是最新版本 (" + a.version + ")"
				return
			}
			a.settingsState.UpdateStatus = fmt.Sprintf("最新版本: %s (%s)", rel.TagName, rel.HTMLURL)
		})
	})
}

func (a *App) renderPlaceholderPage(c *ui.Context, pal theme.Palette, title, subtitle string) {
	ui.Box(c).Fill().Padding(24, 24).Gap(16).Children(func() {
		ui.Text(c, title).FontSize(22).FontWeight(700).TextColor(pal.Text)
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(13.5).TextColor(pal.TextBody)
		}
		if a.lastActionMsg != "" {
			ui.Box(c).
				Padding(10, 14).
				Radius(theme.ControlRadius).
				Background(pal.NoticeBg).
				Children(func() {
					ui.Text(c, a.lastActionMsg).FontSize(12.5).TextColor(pal.NoticeText)
				})
		}
	})
}
