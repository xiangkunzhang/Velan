// Package shell wires the Velan main window, sidebar navigation, router,
// local & online playback lifecycle, and the supervised VelanGateway child process.
package shell

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/acrylic"
	"github.com/xiangkunzhang/Velan/internal/app/pages/detail"
	"github.com/xiangkunzhang/Velan/internal/app/pages/extension"
	"github.com/xiangkunzhang/Velan/internal/app/pages/history"
	"github.com/xiangkunzhang/Velan/internal/app/pages/home"
	"github.com/xiangkunzhang/Velan/internal/app/pages/list"
	"github.com/xiangkunzhang/Velan/internal/app/pages/locallib"
	"github.com/xiangkunzhang/Velan/internal/app/pages/mediaserver"
	"github.com/xiangkunzhang/Velan/internal/app/pages/onlinelib"
	"github.com/xiangkunzhang/Velan/internal/app/pages/search"
	"github.com/xiangkunzhang/Velan/internal/app/pages/settings"
	"github.com/xiangkunzhang/Velan/internal/app/pages/viewer"
	"github.com/xiangkunzhang/Velan/internal/app/player"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/danmaku"
	"github.com/xiangkunzhang/Velan/internal/engine/mpv"
	"github.com/xiangkunzhang/Velan/internal/engine/surface"
	"github.com/xiangkunzhang/Velan/internal/gateway"
	"github.com/xiangkunzhang/Velan/internal/infra/cache"
	"github.com/xiangkunzhang/Velan/internal/infra/diag"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
	"github.com/xiangkunzhang/Velan/internal/infra/logx"
	"github.com/xiangkunzhang/Velan/internal/infra/mediakeys"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
	"github.com/xiangkunzhang/Velan/internal/infra/store"
	"github.com/xiangkunzhang/Velan/internal/infra/wakelock"
	"github.com/xiangkunzhang/Velan/internal/provider/iptv"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
	msconfig "github.com/xiangkunzhang/Velan/internal/provider/mediaserver"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
)

// detailCommentLimit is how many reviews the detail page asks for in one go.
const detailCommentLimit = 20

// platformNotices names the platforms with a known, still open defect.
// All 5 online platforms now have working covers and playback (Yeguo covers
// are proxied and decrypted through VelanGateway /s/<token>/cover).
var platformNotices = map[string]string{}

type detailCacheEntry struct {
	Detail  *core.Detail
	Related []core.Item
}

type App struct {
	version string
	dataDir string
	win     *mygo.Window
	router  *ui.Router
	logger  *logx.Logger

	registry      *core.Registry
	local         *local.Provider
	localIndex    *local.IndexDB
	localLibState locallib.State
	iptvMgr       *iptv.Manager
	gw            *gateway.Gateway
	gwCancel      context.CancelFunc

	settingsStore      *store.Store[core.Settings]
	settings           core.Settings
	historyStore       *store.Store[[]core.WatchRecord]
	history            *core.History
	favoritesStore     *store.Store[[]core.FavoriteItem]
	favorites          *core.Favorites
	sourcesStore       *store.Store[[]iptv.Subscription]
	iptvOverridesStore *store.Store[iptv.Overrides]
	iptvManage         iptvManageState
	serversStore       *store.Store[[]jfemby.ServerConfig]
	servers            []jfemby.ServerConfig
	onlineLibsStore    *store.Store[[]msconfig.ServerEntry]
	onlineLibs         []msconfig.ServerEntry
	onlineLibState     onlinelib.State
	msStates           map[string]*mediaserver.State
	msModal            msModalState
	msSession          *msActiveSession
	searchState        search.State
	searchGen          int64
	topSearchQuery     string
	cmdBarOpen         bool
	cmdBarQuery        string
	cmdBarField        ui.Handle
	img                *imageloader.Loader
	diskCache          *cache.DiskManager
	detailCache        *cache.MemLRU[string, detailCacheEntry]
	epCommentsCache    *cache.MemLRU[string, core.ReviewPage]
	cacheStats         cache.Stats
	cacheStatsAt       time.Time
	cacheNotice        string

	section        string
	lastBrowsePath string
	sideShown      float32
	appliedBlur    acrylic.Blur
	historyState   history.State
	viewerState    viewer.State
	viewerGen      int64
	fileBrowser    list.FileBrowserState
	iptvList       list.ChannelListState

	favGrid         list.PosterGridState
	detailState     detail.State
	detailCancel    context.CancelFunc
	detailGen       int64
	noticeDismissed map[string]bool

	// Open URL / IPTV subscription modals
	urlModalOpen       bool
	urlInput           string
	urlField           ui.Handle
	iptvModalOpen      bool
	iptvSubName        string
	iptvSubURL         string
	iptvSubEPG         string
	editingShortcut    string
	shortcutsModalOpen bool
	diagNotice         string

	// Active player
	mpv                     *mpv.Engine
	surf                    surface.VideoSurface
	playerWin               *mygo.Window
	hostMode                PlayerHostMode
	savedFullBounds         mygo.Rectangle
	hasSavedFullBounds      bool
	savedFullPin            bool
	miniClosingProgrammatic bool
	wasMainOnPlayer         bool
	keepMiniNext            bool
	autoAdvancing           bool
	playEpoch               uint64
	eofHandledEpoch         uint64
	playerState             player.PlayerViewState
	vodProfile              *player.VODSingleProfile
	seriesProfile           *player.VODSeriesProfile
	iptvProfile             *player.IPTVProfile
	liveChatCancel          context.CancelFunc
	iptvPrevChannel         string
	iptvCurChannel          string
	onPlayer                bool

	// Gateway proxy, 30s stall detection, source health memory, and cross-source routeWalk
	sourceMemStore       *store.Store[map[string]core.SourceMemoryEntry]
	sourceMemory         *core.SourceMemory
	searchCache          *core.SearchCache
	playbackWait         core.PlaybackWait
	playbackEnd          core.PlaybackEnd
	introSkippedEpoch    uint64
	outroSkippedEpoch    uint64
	routeWalk            routeWalkState
	altSources           []core.SourceHit
	activeGatewayRouteID string
	recordedPlaySuccess  bool
}

// Run starts the Velan desktop GUI.
func Run(version string, initialFiles []string) error {
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}

	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		dataDir = "."
	}
	cacheDir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		cacheDir = filepath.Join(dataDir, "cache")
	}
	logDir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		logDir = dataDir
	}
	logger := logx.Open(filepath.Join(logDir, "velan.log"))
	defer logger.Close()

	a := NewApp(version, dataDir, cacheDir, logger)

	mygo.App.OnSecondInstance(func(args []string, _ string) {
		a.update(func() {
			if a.win != nil {
				a.win.Show()
				a.win.Focus()
			}
			for _, arg := range args {
				if !strings.HasPrefix(arg, "-") && local.IsVideoFile(arg) {
					a.playLocalPath(arg)
					break
				}
			}
		})
	})

	mygo.App.OnOpenFile(func(path string) {
		a.update(func() {
			a.playLocalPath(path)
		})
	})

	mygo.App.OnActivate(func(_ bool) {
		a.update(func() {
			if a.playerWin != nil && !a.playerWin.IsDestroyed() && (a.hostMode == HostStandaloneFull || a.hostMode == HostMini) {
				a.playerWin.Show()
				a.playerWin.Focus()
				return
			}
			if a.win != nil && !a.win.IsDestroyed() {
				a.win.Show()
				a.win.Focus()
			}
		})
	})

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.shutdown()
	})

	mygo.App.WhenReady(func() {
		a.applyThemeMode()
		a.installMenu()
		opts := mygo.WindowOptions{
			Title:          "Velan",
			Width:          1180,
			Height:         740,
			MinWidth:       960,
			MinHeight:      600,
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: theme.TitleBarHeight,
			StateKey:       "main",
			Content:        ui.View(a.view),
		}
		theme.ApplyAcrylicWindow(&opts, a.settings.NormalizedThemeMode() != "light",
			acrylic.NormalizeBlur(a.settings.AcrylicBlur))
		a.win = mygo.NewWindow(opts)
		a.win.OnEnterFullScreen(func() {
			a.update(func() { a.playerState.Fullscreen = true })
		})
		a.win.OnLeaveFullScreen(func() {
			a.update(func() { a.playerState.Fullscreen = false })
		})
		mediakeys.SetWindowHandle(a.win.NativeHandle())

		a.startGateway()
		a.loadFolder(a.settings.LastFolder)
		if len(a.iptvMgr.Subscriptions()) > 0 {
			a.refreshIPTV()
		}

		for _, f := range initialFiles {
			if !strings.HasPrefix(f, "-") && local.IsVideoFile(f) {
				a.playLocalPath(f)
				break
			}
		}
	})

	if err := mygo.App.Run(); err != nil {
		logger.Printf("app run error: %v", err)
		return err
	}
	return nil
}

// NewApp constructs an App with persisted stores and registered providers (also used in headless UI tests).
func NewApp(version, dataDir, cacheDir string, logger *logx.Logger) *App {
	cfgStore, cfg := store.Open(filepath.Join(dataDir, "settings.json"), core.DefaultSettings())
	histStore, recs := store.Open(filepath.Join(dataDir, "history.json"), []core.WatchRecord(nil))
	favStore, favs := store.Open(filepath.Join(dataDir, "favorites.json"), []core.FavoriteItem(nil))
	srcStore, subs := store.Open(filepath.Join(dataDir, "sources.json"), []iptv.Subscription(nil))
	iptvOvStore, iptvOv := store.Open(filepath.Join(dataDir, "iptv_overrides.json"), iptv.Overrides{})
	srvStore, srvs := store.Open(filepath.Join(dataDir, "servers.json"), []jfemby.ServerConfig(nil))
	olStore, olSrvs := store.Open(filepath.Join(dataDir, "online_libs.json"), []msconfig.ServerEntry(nil))
	smStore, smEntries := store.Open(filepath.Join(dataDir, "source_memory.json"), map[string]core.SourceMemoryEntry(nil))

	reg := core.NewRegistry()
	loc := local.New()
	iptvMgr := iptv.NewManager(filepath.Join(cacheDir, "epg"), subs)
	iptvMgr.SetOverrides(iptvOv)
	reg.Register(loc)
	reg.Register(iptvMgr)

	a := &App{
		version:            version,
		dataDir:            dataDir,
		router:             ui.NewRouter(RouteHome),
		logger:             logger,
		registry:           reg,
		local:              loc,
		iptvMgr:            iptvMgr,
		settingsStore:      cfgStore,
		settings:           cfg,
		historyStore:       histStore,
		history:            core.NewHistory(recs),
		favoritesStore:     favStore,
		favorites:          core.NewFavorites(favs),
		sourcesStore:       srcStore,
		iptvOverridesStore: iptvOvStore,
		serversStore:       srvStore,
		servers:            srvs,
		onlineLibsStore:    olStore,
		onlineLibs:         olSrvs,
		sourceMemStore:     smStore,
		sourceMemory:       core.NewSourceMemory(smEntries),
		searchCache:        core.NewSearchCache(),
		msStates:           make(map[string]*mediaserver.State),
		section:            RouteHome,
		lastBrowsePath:     RouteHome,
		sideShown:          1,
		favGrid: list.PosterGridState{
			SourceID:           "favorites",
			Title:              "我的收藏",
			Started:            true,
			ShowCategoryFilter: true,
		},
		vodProfile:    player.NewVODSingleProfile(),
		seriesProfile: player.NewVODSeriesProfile(),
		iptvProfile:   player.NewIPTVProfile(),
	}
	a.fileBrowser.Bookmarks = append([]string(nil), cfg.Bookmarks...)
	a.diskCache = cache.NewDiskManager(cacheDir)
	a.detailCache = cache.NewMemLRU[string, detailCacheEntry](50, 15*time.Minute)
	a.epCommentsCache = cache.NewMemLRU[string, core.ReviewPage](30, 5*time.Minute)
	a.img = imageloader.New(a.diskCache.Dir("covers"), a.update)
	safego.Go("cache-prune", logger.Printf, func() {
		a.diskCache.Prune()
	})
	a.seriesProfile.Images = a.img
	a.seriesProfile.OnOpenRelated = func(it core.Item) {
		a.openDetail(it)
	}
	a.seriesProfile.OnSelectSeason = func(se core.Item) {
		a.switchPlayerSeason(se)
	}
	a.seriesProfile.OnRandomNext = func() {
		if a.playerState.Session != nil && a.playerState.Session.Queue != nil {
			if it, ok := a.playerState.Session.Queue.Active(); ok {
				a.playNextRecommendedSeries(it.Ref.Source, it.Extra["seriesId"])
			}
		}
	}
	a.seriesProfile.OnLoadComments = func(more bool) {
		a.loadSeriesEpisodeComments(more)
	}
	a.playerState.Shortcuts = a.settings.Shortcuts
	a.initIPTVCallbacks()
	a.initPlayerCallbacks()
	mediakeys.Init(mediakeys.Handlers{
		OnPlay: func() {
			a.update(func() {
				if a.onPlayer && a.mpv != nil && a.playerState.Snap.Paused {
					a.mpv.SetProperty("pause", "no")
				}
			})
		},
		OnPause: func() {
			a.update(func() {
				if a.onPlayer && a.mpv != nil && !a.playerState.Snap.Paused {
					a.mpv.SetProperty("pause", "yes")
				}
			})
		},
		OnToggle: func() {
			a.update(func() {
				if a.onPlayer && a.playerState.OnTogglePlay != nil {
					a.playerState.OnTogglePlay()
				}
			})
		},
		OnNext: func() {
			a.update(func() {
				if a.onPlayer && a.playerState.OnNext != nil {
					a.playerState.OnNext()
				}
			})
		},
		OnPrev: func() {
			a.update(func() {
				if a.onPlayer && a.playerState.OnPrev != nil {
					a.playerState.OnPrev()
				}
			})
		},
	})
	a.initLocalIndex()
	a.initOnlineLibs()
	return a
}

func (a *App) update(fn func()) {
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	a.win.Update(func() {
		fn()
		if a.playerWin != nil && !a.playerWin.IsDestroyed() && (a.hostMode == HostStandaloneFull || a.hostMode == HostMini) {
			a.playerWin.Invalidate()
		}
	})
}

func (a *App) startGateway() {
	ctx, cancel := context.WithCancel(context.Background())
	a.gwCancel = cancel
	a.gw = gateway.New(gateway.Options{})
	if err := a.gw.Start(ctx); err != nil && a.logger != nil {
		a.logger.Printf("in-process gateway start failed: %v", err)
	}
}

func (a *App) shutdown() {
	a.savePlaybackProgress()
	a.closePlayerWindowProgrammatic()
	if a.detailCancel != nil {
		a.detailCancel()
	}
	if a.surf != nil {
		a.surf.Close()
		a.surf = nil
	}
	if a.mpv != nil {
		a.mpv.Close()
		a.mpv = nil
	}
	if a.gw != nil {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = a.gw.Shutdown(shutCtx)
		shutCancel()
	}
	if a.gwCancel != nil {
		a.gwCancel()
	}
	if a.sourcesStore != nil {
		a.sourcesStore.Close()
	}
	if a.iptvOverridesStore != nil {
		a.iptvOverridesStore.Close()
	}
	if a.localIndex != nil {
		_ = a.localIndex.Close()
	}
	if a.serversStore != nil {
		a.serversStore.Close()
	}
	if a.onlineLibsStore != nil {
		a.onlineLibsStore.Close()
	}
	if a.sourceMemStore != nil {
		a.sourceMemStore.Close()
	}
	if a.activeGatewayRouteID != "" && a.gw != nil {
		a.gw.UnregisterStream(a.activeGatewayRouteID)
		a.activeGatewayRouteID = ""
	}
	if a.favoritesStore != nil {
		a.favoritesStore.Close()
	}
	if a.historyStore != nil {
		a.historyStore.Close()
	}
	if a.settingsStore != nil {
		a.settingsStore.Close()
	}
}

func (a *App) installMenu() {
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "打开视频文件…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.openFileDialog() }},
			{Label: "打开文件夹…", Accelerator: "CmdOrCtrl+Shift+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.openFolderDialog() }},
			{Label: "打开网络 URL…", Accelerator: "CmdOrCtrl+U", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.update(func() { a.urlModalOpen = true })
			}},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (a *App) applyThemeMode() {
	// The native side (material, menus, title bar) follows the app's light /
	// dark choice: c.SetTheme only reaches the Go side, so a fixed dark app
	// would still show a light material.
	acrylic.SetAppearance(a.settings.NormalizedThemeMode())
}

// applyAcrylicMaterial pushes the material settings to the native window.
// The blur tier swaps the material itself; the opacity is recomputed every
// frame, so it only needs a repaint.
func (a *App) applyAcrylicMaterial() {
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	blur := acrylic.NormalizeBlur(a.settings.AcrylicBlur)
	if blur != a.appliedBlur {
		a.appliedBlur = blur
		a.win.SetVibrancy(blur.Vibrancy())
	}
	a.win.Invalidate()
}

func (a *App) view(c *ui.Context) {
	pal := theme.ResolvePalette(c.Theme(), a.settings.ThemeName)
	c.SetTheme(theme.BrandTheme(pal.Dark))
	if a.settings.ThemeName != "" && a.settings.ThemeName != "default" {
		c.SetTheme(theme.ApplyPreset(c.Theme(), a.settings.ThemeName))
	}
	path := a.router.Path()
	onPlayer := path == RoutePlayer
	onVideoPlayer := onPlayer && !a.isAudioPlayback()
	onDetail := path == RouteDetail
	onImage := path == RouteViewer
	if onVideoPlayer {
		c.Root().Background(ui.Transparent)
	} else {
		// The window ground is the material itself, veiled with the brand
		// color — not an opaque canvas painted over it.
		acrylic.Ground(c, pal.Acrylic)
	}
	if dropped := c.Root().DroppedFiles(); len(dropped) > 0 {
		for _, f := range dropped {
			if st, err := os.Stat(f); err == nil && st.IsDir() {
				a.loadFolder(f)
				a.router.Push(RouteFolder)
				break
			}
			if local.IsVideoFile(f) || local.IsAudioFile(f) || local.IsImageFile(f) {
				a.playLocalPath(f)
				break
			}
		}
	}
	if a.wasMainOnPlayer && !onPlayer && a.hostMode == HostEmbedded {
		a.leavePlayerCleanup()
	}
	if !a.wasMainOnPlayer && onPlayer {
		if a.img != nil {
			// Release UI poster bitmaps during playback to cap memory.
			a.img.ClearMemory()
		}
		// Scheme B: Forward navigation back to /play resumes the previous queue from history.
		if a.playerState.Session != nil && a.playerState.Session.Phase == core.PhaseIdle && a.playerState.Session.Queue != nil {
			q := a.playerState.Session.Queue
			a.update(func() {
				if a.router.Path() == RoutePlayer && a.playerState.Session != nil && a.playerState.Session.Phase == core.PhaseIdle {
					a.startQueue(q)
				}
			})
		}
	}
	a.wasMainOnPlayer = onPlayer
	a.onPlayer = onPlayer || a.hostMode == HostStandaloneFull || a.hostMode == HostMini
	if a.onPlayer && a.playerState.Session != nil &&
		(a.playerState.Session.Phase == core.PhaseLoading || a.playerState.Session.Phase == core.PhaseBuffering) {
		if msg := a.playbackWait.Check(time.Now(), a.playerState.Snap.Loaded, a.playerState.Snap.Buffering, a.playerState.Snap.Paused, a.playerState.Snap.Position); msg != "" {
			a.handlePlaybackFailure(msg)
		}
	}
	if !onPlayer && !onDetail && !onImage {
		a.section = path
		if path != RouteSettings {
			a.lastBrowsePath = path
		}
	}

	row := ui.Row(c).Fill().AlignItems(ui.Stretch)
	targetSide := float32(1)
	if onPlayer {
		targetSide = 0
	}
	a.sideShown = row.Animate("sidebar", targetSide, 200*time.Millisecond)
	sideW := theme.SidebarWidth * a.sideShown

	row.Children(func() {
		if sideW > 0.5 {
			ui.Row(c).Width(sideW).Shrink(0).AlignItems(ui.Stretch).Clip().Children(func() {
				// The sidebar sits straight on the window ground: painting a
				// ground of its own would hide the material behind it.
				side := ui.Column(c).Width(theme.SidebarWidth).Shrink(0).Margin(0, 0, 0, sideW-theme.SidebarWidth)
				side.Children(func() { a.sidebar(c, pal) })
			})
			// 侧栏与工作卡靠各自的底色差已经足够区分，不再画 1px 竖分隔线。
		}

		var rightPane ui.Element
		if onVideoPlayer {
			rightPane = ui.Column(c).Grow(1).MinWidth(0).Background(ui.Transparent)
			rightPane.Children(func() {
				a.rightPaneContent(c, pal, path, sideW, onPlayer, onImage)
			})
		} else {
			// The working card: the one opaque layer of the app, at the
			// opacity the user chose.
			rightPane = ui.Column(c).Grow(1).FillHeight().MinWidth(0).
				Padding(acrylic.CardGap).Children(func() {
				acrylic.Card(c, pal.Acrylic, a.settings.AcrylicOpacity).Children(func() {
					a.rightPaneContent(c, pal, path, sideW, onPlayer, onImage)
				})
			})
		}
	})

	a.shellOverlays(c)

	c.OnShortcut(ui.Cmd, ui.KeyK, a.openCmdBar)
	c.OnShortcut(ui.Cmd, ui.KeyO, a.openFileDialog)
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyO, a.openFolderDialog)
	c.OnShortcut(ui.Cmd, ui.KeyU, func() { a.urlModalOpen = true })
	c.OnShortcut(ui.Cmd, ui.KeyComma, func() { a.router.Push(RouteSettings) })
}

// rightPaneContent renders the title bar and the routed page inside the
// working card.
func (a *App) rightPaneContent(c *ui.Context, pal theme.Palette, path string, sideW float32, onPlayer, onImage bool) {
	if !onPlayer && !onImage {
		a.topTitleBar(c, pal, path, sideW)
	}

	a.router.View(c, func(r *ui.Route) {
		switch {
		case r.Match(RouteHome):
			r.Title("首页")
			var latest *core.WatchRecord
			if len(a.history.Records) > 0 {
				rec := a.history.Records[0]
				latest = &rec
			}
			home.Page(c, len(a.history.Records), home.Actions{
				Sources:         a.homeSourceCards(),
				LatestResume:    latest,
				RecentRecords:   a.history.Records,
				Favorites:       a.favorites.Items,
				OnOpenFile:      a.openFileDialog,
				OnOpenFolder:    a.openFolderDialog,
				OnOpenURL:       func() { a.urlModalOpen = true },
				OnQuickLib:      func() { a.localLibState.AddOpen = true; a.router.Push(RouteLocalLib) },
				OnResume:        a.resumeWatchRecord,
				OnOpenHistory:   func() { a.router.Push(RouteHistory) },
				OnOpenFavorite:  func(it core.Item) { a.openDetail(it) },
				OnOpenFavorites: func() { a.router.Push(RouteFavorites) },
				OnOpenSource:    func(route string) { a.router.Push(route) },
				OnAddSource: func() {
					a.onlineLibState.ShowAdd = true
					a.router.Push(RouteOnlineLib)
				},
			})
		case r.Match(RouteOnlineLib):
			r.Title("在线媒体库")
			a.renderOnlineLibManageRoute(c)
		case strings.HasPrefix(r.Path(), RouteOnlineLib+"/"):
			sid := strings.TrimPrefix(r.Path(), RouteOnlineLib+"/")
			r.Title(a.onlineLibTitle(sid))
			a.renderOnlineLibBrowseRoute(c, sid)
		case r.Match(RouteExtension):
			r.Title("扩展")
			extension.View(c, pal, nil)
		case r.Match(RouteSearch):
			r.Title("聚合搜索")
			a.renderSearchRoute(c)
		case r.Match(RouteHistory):
			r.Title("最近观看")
			history.Page(c, a.history, &a.historyState, history.Actions{
				OnResume: a.resumeWatchRecord,
				OnDelete: func(rec core.WatchRecord) {
					if a.history.Delete(rec.Ref) {
						a.historyStore.Put(a.history.Records)
					}
				},
				OnToggleCompleted: func(rec core.WatchRecord) {
					if a.history.MarkCompleted(rec.Ref, !rec.Completed) {
						a.historyStore.Put(a.history.Records)
					}
				},
				OnClear: func(cat string) {
					if a.history.Clear(cat) > 0 {
						a.historyStore.Put(a.history.Records)
					}
				},
			})
		case r.Match(RouteLocalLib):
			r.Title("本地媒体库")
			a.renderLocalLibManageRoute(c)
		case r.Match(RouteLocalLib + "/all"):
			r.Title("全部媒体库")
			a.renderLocalLibBrowseRoute(c, "")
		case strings.HasPrefix(r.Path(), RouteLocalLib+"/"):
			libID := strings.TrimPrefix(r.Path(), RouteLocalLib+"/")
			r.Title(a.localLibTitle(libID))
			a.renderLocalLibBrowseRoute(c, libID)
		case r.Match(RouteFolder):
			r.Title("本地目录")
			list.FileBrowserPage(c, &a.fileBrowser, list.FileBrowserActions{
				Images:             a.img,
				OnOpenFileDialog:   a.openFileDialog,
				OnOpenFolderDialog: a.openFolderDialog,
				OnNavigateDir:      a.loadFolder,
				OnPlayFile:         a.playLocalItem,
				OnSaveBookmarks:    a.saveBookmarks,
				OnConvertToLib:     a.convertFolderToLib,
			})
		case r.Match(RouteFavorites):
			r.Title("收藏")
			a.syncFavGrid()
			list.PosterGridPage(c, &a.favGrid, a.img, list.PosterGridActions{
				OnOpenDetail: a.openDetail,
				OnToggleFav:  a.toggleFav,
				IsFav:        a.favorites.Has,
			})
		case r.Match(RouteIPTV):
			r.Title("IPTV 电视直播")
			list.ChannelListPage(c, &a.iptvList, list.ChannelListActions{
				Images:         a.img,
				OnAddSub:       func() { a.iptvModalOpen = true },
				OnManageSubs:   func() { a.iptvManage.SubsOpen = true },
				OnManageGroups: func() { a.iptvManage.GroupsOpen = true },
				OnAddChannel:   a.openAddIPTVChannel,
				OnEditChannel:  a.openEditIPTVChannel,
				OnProbeGroup:   a.probeIPTVGroup,
				OnHideDead:     a.hideDeadIPTVChannels,
				OnRefresh:      a.refreshIPTV,
				OnSelectGroup:  func(g string) { a.iptvList.ActiveGroup = g },
				OnPlayChannel:  a.playIPTVChannel,
				OnToggleFav:    a.toggleFav,
				IsFav:          a.favorites.Has,
			})
		case strings.HasPrefix(r.Path(), "/ms/"):
			sid := strings.TrimPrefix(r.Path(), "/ms/")
			r.Title("私有片库")
			a.renderMediaServerRoute(c, sid)
		case r.Match(RouteDetail):
			r.Title(a.detailState.Item.Title)
			resumeEp := a.resumeEpisodeIndex(a.detailState.Item)
			var onRefreshMeta, onRematch, onEditMeta, onManageCover func()
			var onSelectTag func(string)
			if strings.HasPrefix(a.detailState.Item.Ref.Source, "mediaserver:") {
				it := a.detailState.Item
				sid := strings.TrimPrefix(it.Ref.Source, "mediaserver:")
				onRefreshMeta = func() {
					st := a.getMediaServerState(sid)
					st.RefreshItem = it
					if st.RefreshMode == "" {
						st.RefreshMode = "missing"
					}
					st.RefreshOpen = true
				}
				onRematch = func() {
					st := a.getMediaServerState(sid)
					st.RematchItem = it
					st.RematchQuery = it.Title
					st.RematchYear = it.Extra["year"]
					st.RematchTmdbID = ""
					st.RematchImdbID = ""
					st.RematchReplaceImg = true
					st.RematchResults = nil
					st.RematchErr = ""
					st.RematchOpen = true
				}
				onEditMeta = func() {
					st := a.getMediaServerState(sid)
					st.MetaEditItem = it
					st.MetaTitle = it.Title
					st.MetaSortName = ""
					st.MetaOrigTitle = ""
					st.MetaYear = it.Extra["year"]
					st.MetaPremiereDate = ""
					st.MetaOfficialRating = ""
					if it.Rating > 0 {
						st.MetaRating = fmt.Sprintf("%.1f", it.Rating)
					} else {
						st.MetaRating = ""
					}
					st.MetaGenres = strings.Join(it.Tags, ", ")
					st.MetaTags = ""
					st.MetaStudios = ""
					st.MetaTmdbID = ""
					st.MetaImdbID = ""
					st.MetaTvdbID = ""
					st.MetaLockData = false
					st.MetaLockedFields = ""
					st.MetaPeople = ""
					st.MetaAlbum = ""
					st.MetaAlbumArtist = ""
					st.MetaArtists = ""
					st.MetaDiscNum = ""
					st.MetaTrackNum = ""
					st.MetaOverview = it.Overview
					st.MetaErr = ""
					st.MetaEditOpen = true
					if cl := a.mediaServerClient(it.Ref.Source); cl != nil {
						safego.Go("ms-load-meta", a.logger.Printf, func() {
							ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
							defer cancel()
							if dto, err := cl.ItemDetail(ctx, it.Ref.ID); err == nil {
								var studios []string
								for _, s := range dto.Studios {
									if s.Name != "" {
										studios = append(studios, s.Name)
									}
								}
								var peopleStrs []string
								for _, p := range dto.People {
									if p.Name == "" {
										continue
									}
									s := p.Name
									if p.Role != "" || (p.Type != "" && p.Type != "Actor") {
										s += ":" + p.Role
										if p.Type != "" && p.Type != "Actor" {
											s += ":" + p.Type
										}
									}
									peopleStrs = append(peopleStrs, s)
								}
								pdate := dto.PremiereDate
								if len(pdate) >= 10 {
									pdate = pdate[:10]
								}
								a.update(func() {
									st.MetaTitle = dto.Name
									st.MetaSortName = dto.SortName
									st.MetaOrigTitle = dto.OriginalTitle
									if dto.ProductionYear > 0 {
										st.MetaYear = strconv.Itoa(int(dto.ProductionYear))
									}
									st.MetaPremiereDate = pdate
									st.MetaOfficialRating = dto.OfficialRating
									if dto.CommunityRating > 0 {
										st.MetaRating = fmt.Sprintf("%.1f", dto.CommunityRating)
									}
									st.MetaGenres = strings.Join(dto.Genres, ", ")
									st.MetaTags = strings.Join(dto.Tags, ", ")
									st.MetaStudios = strings.Join(studios, ", ")
									st.MetaTmdbID = dto.ProviderIds["Tmdb"]
									st.MetaImdbID = dto.ProviderIds["Imdb"]
									st.MetaTvdbID = dto.ProviderIds["Tvdb"]
									st.MetaLockData = dto.LockData
									st.MetaLockedFields = strings.Join(dto.LockedFields, ", ")
									st.MetaPeople = strings.Join(peopleStrs, ", ")
									st.MetaAlbum = dto.Album
									st.MetaAlbumArtist = dto.AlbumArtist
									st.MetaArtists = strings.Join(dto.Artists, ", ")
									if dto.ParentIndexNumber > 0 {
										st.MetaDiscNum = strconv.Itoa(int(dto.ParentIndexNumber))
									}
									if dto.IndexNumber > 0 {
										st.MetaTrackNum = strconv.Itoa(int(dto.IndexNumber))
									}
									st.MetaOverview = dto.Overview
								})
							}
						})
					}
				}
				onManageCover = func() {
					st := a.getMediaServerState(sid)
					a.loadMediaServerCovers(st, it, "Primary")
				}
				onSelectTag = func(tag string) {
					st := a.getMediaServerState(sid)
					if st.ActiveTab == "resume" || st.ActiveTab == "latest" {
						for _, v := range st.Views {
							if v.CollectionType == "movies" || v.CollectionType == "tvshows" {
								st.ActiveTab = v.ID
								break
							}
						}
					}
					st.ActiveGenre = tag
					a.loadMediaServerViewsAndTab(st, st.ActiveTab)
					a.router.Push("/ms/" + sid)
				}
			}
			var onTogglePlayed func()
			var onSelectPerson func(string)
			var onAddToCollection func()
			var onAddToPlaylist func()
			if strings.HasPrefix(a.detailState.Item.Ref.Source, "localdb:") {
				it := a.detailState.Item
				onTogglePlayed = func() {
					next := !a.detailState.IsPlayed
					a.detailState.IsPlayed = next
					if a.localIndex != nil {
						safego.Go("ll-played-sync", a.logger.Printf, func() {
							ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
							defer cancel()
							_ = a.localIndex.SetPlayed(ctx, it.Ref.ID, next)
						})
					}
				}
			}
			if strings.HasPrefix(a.detailState.Item.Ref.Source, "mediaserver:") {
				it := a.detailState.Item
				sid := strings.TrimPrefix(it.Ref.Source, "mediaserver:")
				onTogglePlayed = func() {
					next := !a.detailState.IsPlayed
					a.detailState.IsPlayed = next
					if cl := a.mediaServerClient(it.Ref.Source); cl != nil {
						safego.Go("ms-played-sync", a.logger.Printf, func() {
							ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
							defer cancel()
							_ = cl.SetPlayed(ctx, it.Ref.ID, next)
						})
					}
				}
				onSelectPerson = func(name string) {
					st := a.getMediaServerState(sid)
					st.Query = name
					a.searchMediaServer(st, name)
					a.router.Push("/ms/" + sid)
				}
				onAddToCollection = func() {
					st := a.getMediaServerState(sid)
					a.openMediaServerListModal(st, it, "collection")
				}
				onAddToPlaylist = func() {
					st := a.getMediaServerState(sid)
					a.openMediaServerListModal(st, it, "playlist")
				}
			}
			detail.Page(c, &a.detailState, a.img, a.favorites.Has(a.detailState.Item.Ref), resumeEp, detail.Actions{
				OnRefreshMeta:     onRefreshMeta,
				OnRematch:         onRematch,
				OnEditMeta:        onEditMeta,
				OnManageCover:     onManageCover,
				OnSelectTag:       onSelectTag,
				OnTogglePlayed:    onTogglePlayed,
				OnSelectPerson:    onSelectPerson,
				OnAddToCollection: onAddToCollection,
				OnAddToPlaylist:   onAddToPlaylist,
				OnSelectVersion: func(verID string) {
					a.detailState.SelectedVersionID = verID
					for _, v := range a.detailState.MediaVersions {
						if v.ID == verID {
							if len(v.AudioTracks) > 0 {
								a.detailState.SelectedAudioIdx = v.AudioTracks[0].Index
							} else {
								a.detailState.SelectedAudioIdx = -1
							}
							a.detailState.SelectedSubIdx = -1
							break
						}
					}
				},
				OnSelectAudio: func(idx int32) { a.detailState.SelectedAudioIdx = idx },
				OnSelectSub:   func(idx int32) { a.detailState.SelectedSubIdx = idx },
				OnBack: func() {
					a.router.Back()
					if a.router.Path() == RouteDetail {
						a.goHome()
					}
				},
				OnGoHome:       a.goHome,
				OnPlayEpisode:  a.playDetailEpisode,
				OnSelectSeason: a.openDetail,
				OnToggleFav:    func() { a.toggleFav(a.detailState.Item) },
				OnOpenRelated:  a.openDetail,
				OnRetry:        func() { a.openDetail(a.detailState.Item) },
				OnLoadComments: func() {
					a.loadDetailComments(a.detailState.Item, false)
				},
				OnLoadMoreComments: func() {
					a.loadDetailComments(a.detailState.Item, true)
				},
				OnToggleReplies: func(reviewID string) {
					if a.detailState.ExpandedReplies == nil {
						a.detailState.ExpandedReplies = map[string]bool{}
					}
					a.detailState.ExpandedReplies[reviewID] = !a.detailState.ExpandedReplies[reviewID]
				},
				OnDismissNotice: a.dismissPlatformNotice,
			})
		case r.Match(RouteSettings):
			r.Title("设置")
			if a.diskCache != nil && (a.cacheStatsAt.IsZero() || time.Since(a.cacheStatsAt) > 10*time.Second) {
				a.cacheStats = a.diskCache.Stats()
				a.cacheStatsAt = time.Now()
			}
			mpvPath, hwdec := "", ""
			if a.mpv != nil {
				mpvPath = a.mpv.LibraryPath()
				hwdec = a.mpv.Snapshot().Hwdec
			}
			var gwStats gateway.Stats
			if a.gw != nil {
				gwStats = a.gw.Stats()
			}
			settings.Page(c, &a.settings, settings.Diagnostics{
				AppVersion:  a.version,
				MpvPath:     mpvPath,
				Hwdec:       hwdec,
				Gateway:     gwStats,
				Cache:       a.cacheStats,
				CacheNotice: a.cacheNotice,
				DiagNotice:  a.diagNotice,
			}, settings.Actions{
				OnSave: func() {
					a.settingsStore.Put(a.settings)
					a.playerState.Shortcuts = a.settings.Shortcuts
					a.syncWakeLock()
					a.applyAcrylicMaterial()
				},
				OnThemeChange: a.applyThemeMode,
				OnResetGatewayCache: func() {
					if a.gw != nil {
						a.gw.ResetCache()
					}
				},
				OnClearCache: func() {
					if a.diskCache != nil {
						_ = a.diskCache.ClearAll()
						a.cacheStats = a.diskCache.Stats()
						a.cacheStatsAt = time.Now()
					}
					if a.img != nil {
						a.img.ClearMemory()
					}
					if a.detailCache != nil {
						a.detailCache.Clear()
					}
					if a.epCommentsCache != nil {
						a.epCommentsCache.Clear()
					}
					a.cacheNotice = "已清理全部本地缓存"
				},
				OnExportDiagnostics: a.exportDiagnostics,
				EditingShortcut:     &a.editingShortcut,
				ShortcutsModalOpen:  &a.shortcutsModalOpen,
			})
		case r.Match(RouteViewer):
			r.Title("图片查看")
			viewer.Page(c, &a.viewerState, viewer.Actions{
				OnBack: func() {
					a.viewerState.Clear()
					a.router.Back()
				},
				OnPrev: func() { a.stepImageViewer(-1) },
				OnNext: func() { a.stepImageViewer(1) },
			})
		case r.Match(RoutePlayer):
			r.Title("播放")
			if a.isAudioPlayback() {
				if a.surf != nil {
					a.surf.Show(false)
				}
				player.AudioStage(c, &a.playerState, a.img)
				break
			}
			var prof player.PlayerProfile = a.vodProfile
			switch {
			case a.isIPTVPlayback():
				prof = a.iptvProfile
			case a.isOnlinePlayback():
				prof = a.seriesProfile
			}
			player.Stage(c, &a.playerState, prof, a.surf, sideW)
		}
	}).Grow(1).MinWidth(0).Background(ui.Transparent)
}

// shellOverlays renders the modal layers of the shell. They live outside the
// working card: the card clips its contents to its rounded corners, and a
// dialog clipped to a card is a dialog you cannot read to the edge.
func (a *App) shellOverlays(c *ui.Context) {
	a.openURLModal(c)
	a.openIPTVModal(c)
	a.iptvManageModals(c)
	a.mediaServerModalView(c)
	a.renderMediaServerModals(c)
	a.renderOnlineLibModal(c)
	settings.RenderShortcutsModal(c, &a.settings, settings.Actions{
		OnSave:             func() { a.settingsStore.Put(a.settings) },
		EditingShortcut:    &a.editingShortcut,
		ShortcutsModalOpen: &a.shortcutsModalOpen,
	})
	if a.router.Path() != RouteLocalLib {
		locallib.RenderAddModal(c, &a.localLibState, a.localLibActions())
	}
	a.cmdBarModal(c)
}

func (a *App) topTitleBar(c *ui.Context, pal theme.Palette, path string, sideW float32) {
	bar := c.TitleBar()
	leftPad := float32(20)
	if sideW < 10 {
		leftPad = max(float32(20), bar.Left+16)
	}
	rightPad := max(float32(20), bar.Right+16)
	title := a.routeTitle(path)

	ui.Row(c).FillWidth().Height(theme.TitleBarHeight).Padding(0, rightPad, 0, leftPad).
		AlignItems(ui.Center).Gap(12).Background(ui.Transparent).DragWindow().Children(func() {
		ui.Row(c).Width(120).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(pal.Text).SingleLine()
		})

		ui.Box(c).Grow(1).Center().Children(func() {
			ui.Row(c.Key("topbar-search")).
				FillWidth().MaxWidth(460).Height(32).Padding(0, 10).Radius(8).
				Background(pal.WashChip).Border(1, pal.Border).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, theme.IconSearch).Size(14, 14).TextColor(pal.TextMuted).Shrink(0)
				inp := ui.TextInput(c.Key("topbar-search-input"), &a.topSearchQuery).Background(pal.WashChip).Border(1, pal.Border).
					Placeholder("搜索本地/在线媒体、IPTV 频道，或粘贴 URL…").
					FontSize(12.5).TextColor(pal.Text).Background(ui.Transparent).Grow(1)
				if inp.Submitted() {
					q := strings.TrimSpace(a.topSearchQuery)
					if q != "" {
						a.cmdBarQuery = q
						a.executeCmdBarQuery()
					}
				}
				if theme.SecondaryButton(c, "topbar-cmdk", pal, nil, "⌘K") {
					a.openCmdBar()
				}
			})
		})

		ui.Box(c).Width(120).Shrink(0)
	})
}

func (a *App) routeTitle(path string) string {
	switch {
	case path == RouteHome:
		return "首页"
	case path == RouteHistory:
		return "最近播放"
	case path == RouteFavorites:
		return "收藏"
	case path == RouteFolder:
		return "本地目录"
	case path == RouteLocalLib:
		return "本地媒体库"
	case path == RouteLocalLib+"/all":
		return "全部媒体库"
	case strings.HasPrefix(path, RouteLocalLib+"/"):
		return a.localLibTitle(strings.TrimPrefix(path, RouteLocalLib+"/"))
	case path == RouteOnlineLib:
		return "在线媒体库"
	case strings.HasPrefix(path, RouteOnlineLib+"/"):
		return a.onlineLibTitle(strings.TrimPrefix(path, RouteOnlineLib+"/"))
	case path == RouteIPTV:
		return "IPTV"
	case path == RouteExtension:
		return "扩展"
	case path == RouteSearch:
		return "聚合搜索"
	case path == RouteSettings:
		return "设置"
	case path == RouteDetail:
		return a.detailState.Item.Title
	case strings.HasPrefix(path, RouteMediaServer+"/"):
		return "私有片库"
	default:
		return "Velan"
	}
}

func (a *App) sidebar(c *ui.Context, pal theme.Palette) {
	bar := c.TitleBar()
	leftPad := max(float32(16), bar.Left+16)
	ui.Row(c).Height(theme.TitleBarHeight).Padding(0, 14, 0, leftPad).AlignItems(ui.Center).Gap(8).Shrink(0).DragWindow().Children(func() {
		if badge := theme.BrandBadge(); badge != nil {
			ui.Box(c).Size(22, 22).Radius(6).Clip().Children(func() {
				ui.Image(c, badge).Size(22, 22)
			})
		} else {
			ui.Icon(c, theme.IconVelan).Size(20, 20).TextColor(pal.Accent)
		}
		ui.Text(c, "Velan · 微澜").FontSize(13.5).FontWeight(600).TextColor(pal.Text)
	})

	ui.Scroll(c).Grow(1).FillWidth().Padding(8, 10).Gap(4).Children(func() {
		for _, group := range SidebarGroups() {
			if group.Title != "" {
				a.sidebarGroupLabel(c, pal, group.Title)
			}
			for _, item := range group.Items {
				a.sidebarItem(c, pal, item.Route, item.Icon, item.Label, false)
				switch item.Route {
				case RouteLocalLib:
					a.sidebarSubItem(c, pal, RouteLocalLib+"/all", "全部媒体库")
					for _, lb := range a.localLibState.Libraries {
						a.sidebarSubItem(c, pal, RouteLocalLib+"/"+lb.ID, lb.Name)
					}
				case RouteOnlineLib:
					for _, srv := range a.servers {
						a.sidebarSubItem(c, pal, RouteMediaServer+"/"+srv.ID, srv.Name)
					}
					for _, srv := range a.onlineLibs {
						a.sidebarSubItem(c, pal, RouteOnlineLib+"/"+srv.ID, srv.Name)
					}
				}
			}
		}
	})

	// 「设置」与上方导航靠留白分组，不画 1px 横分隔线。
	ui.Box(c).FillWidth().Padding(8, 10, 10, 10).Children(func() {
		a.sidebarItem(c, pal, RouteSettings, theme.IconSettings, "设置", true)
	})
}

func (a *App) sidebarGroupLabel(c *ui.Context, pal theme.Palette, title string) {
	ui.Row(c).FillWidth().Padding(14, 10, 4, 10).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(pal.TextMuted)
	})
}

func (a *App) sidebarItem(c *ui.Context, pal theme.Palette, route string, icon *ui.SVG, label string, showGatewayDot bool) {
	active := a.section == route
	row := ui.Row(c.Key("sb-"+route)).
		FillWidth().Height(34).Padding(0, 10, 0, 0).Radius(8).
		AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	if active {
		targetBg = ui.RGBA(45, 212, 191, 0.12)
	} else if row.Hovered() {
		targetBg = ui.RGBA(255, 255, 255, 0.04)
	}
	row.Background(row.AnimateColor("bg", targetBg, ui.Animation{Duration: theme.HoverAnimDuration}))
	if row.Clicked() {
		a.router.Push(route)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(3).Height(18).Radius(2).Background(pal.Accent)
		} else {
			ui.Box(c).Width(3).Height(18)
		}
		iconCol := pal.TextMuted
		textCol := pal.TextBody
		if active {
			iconCol = pal.Accent
			textCol = pal.Text
		}
		ui.Icon(c, icon).Size(16, 16).TextColor(iconCol).Shrink(0)
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(textCol).Grow(1).SingleLine()
		if showGatewayDot {
			dot := pal.StatusOnline
			if a.gw == nil || !a.gw.Running() {
				dot = pal.StatusWarn
			}
			ui.Box(c).Size(theme.GatewayStatusDotSize, theme.GatewayStatusDotSize).Radius(3).Background(dot).Shrink(0)
		}
	})
}

func (a *App) sidebarSubItem(c *ui.Context, pal theme.Palette, route, label string) {
	active := a.section == route
	row := ui.Row(c.Key("sb-sub-"+route)).
		FillWidth().Height(28).Padding(0, 10, 0, 0).Radius(7).
		AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	if active {
		targetBg = ui.RGBA(45, 212, 191, 0.12)
	} else if row.Hovered() {
		targetBg = ui.RGBA(255, 255, 255, 0.04)
	}
	row.Background(row.AnimateColor("bg", targetBg, ui.Animation{Duration: theme.HoverAnimDuration}))
	if row.Clicked() {
		a.router.Push(route)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(3).Height(14).Radius(2).Background(pal.Accent)
		} else {
			ui.Box(c).Width(3).Height(14)
		}
		ui.Box(c).Width(16).Shrink(0)
		dotCol := pal.TextMuted.Alpha(0.55)
		textCol := pal.TextMuted
		if active {
			dotCol = pal.Accent
			textCol = pal.Text
		}
		ui.Box(c).Size(5, 5).Radius(3).Background(dotCol).Shrink(0)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(textCol).Grow(1).SingleLine()
	})
}

func (a *App) syncFavGrid() {
	items := make([]core.Item, 0, len(a.favorites.Items))
	for _, f := range a.favorites.Items {
		items = append(items, f.Item)
	}
	a.favGrid.Items = items
}

func (a *App) toggleFav(it core.Item) {
	fav := a.favorites.Toggle(it)
	a.favoritesStore.Put(append([]core.FavoriteItem(nil), a.favorites.Items...))
	if strings.HasPrefix(it.Ref.Source, "localdb:") {
		if a.localIndex != nil {
			safego.Go("ll-fav-sync", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = a.localIndex.SetFavorite(ctx, it.Ref.ID, fav)
			})
		}
	}
	if strings.HasPrefix(it.Ref.Source, "mediaserver:") {
		if cl := a.mediaServerClient(it.Ref.Source); cl != nil {
			safego.Go("ms-fav-sync", a.logger.Printf, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
				defer cancel()
				_ = cl.SetFavorite(ctx, it.Ref.ID, fav)
			})
		}
	}
}

func (a *App) goHome() {
	target := a.lastBrowsePath
	if target == "" {
		target = RouteHome
	}
	a.router.Replace(target)
}

func (a *App) platformNotice(source string) string {
	notice, ok := platformNotices[source]
	if !ok {
		return ""
	}
	if a.noticeDismissed == nil {
		a.noticeDismissed = map[string]bool{}
	}
	if a.noticeDismissed[source] {
		return ""
	}
	return notice
}

func (a *App) dismissPlatformNotice() {
	source := a.detailState.Item.Ref.Source
	if a.noticeDismissed == nil {
		a.noticeDismissed = map[string]bool{}
	}
	a.noticeDismissed[source] = true
	a.detailState.PlatformNotice = ""
}

func (a *App) openDetail(it core.Item) {
	if a.detailCancel != nil {
		a.detailCancel()
	}
	// 代数 +1：上一个剧集的迟到回调到此作废。
	a.detailGen++
	_, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.detailCancel = cancel

	a.detailState = detail.State{
		Item:           it,
		Loading:        true,
		PlatformNotice: a.platformNotice(it.Ref.Source),
	}
	a.seriesProfile.SeriesItem = it
	a.seriesProfile.SeriesDetail = nil
	a.seriesProfile.Related = nil
	a.seriesProfile.BottomTab = 0
	switch a.router.Path() {
	case RouteDetail:
		// Already on detail: replace state in-place without pushing onto history stack.
	case RoutePlayer:
		a.router.Replace(RouteDetail)
	default:
		a.router.Push(RouteDetail)
	}
	if a.hostMode == HostStandaloneFull && a.win != nil && !a.win.IsDestroyed() {
		a.win.Show()
		a.win.Focus()
	}
	if strings.HasPrefix(it.Ref.Source, "localdb:") {
		a.openLocalLibDetail(it)
		return
	}
	if strings.HasPrefix(it.Ref.Source, "mediaserver:") {
		a.openMediaServerDetail(it)
		return
	}

	if a.detailCache != nil {
		if ce, ok := a.detailCache.Get(it.Ref.Source + ":" + it.Ref.ID); ok && ce.Detail != nil {
			a.detailState.Loading = false
			a.detailState.Detail = ce.Detail
			a.detailState.Related = ce.Related
			a.seriesProfile.SeriesDetail = ce.Detail
			a.seriesProfile.Related = ce.Related
			if ep := a.resumeEpisodeIndex(a.detailState.Item); ep > 100 {
				a.detailState.RangeIdx = (ep - 1) / 100
			}
			a.loadDetailComments(it, false)
			return
		}
	}

	a.detailState.Loading = false
}

func (a *App) loadDetailComments(it core.Item, more bool) {
	_ = it
	_ = more
}

func (a *App) loadEpisodeComments(it core.Item, more bool) {
	_ = it
	_ = more
}

func (a *App) loadSeriesEpisodeComments(more bool) {
	_ = more
}

func (a *App) playDetailEpisode(idx int) {
	if a.detailState.Detail == nil || len(a.detailState.Detail.Episodes) == 0 {
		return
	}
	a.seriesProfile.SeriesItem = a.detailState.Item
	a.seriesProfile.SeriesDetail = a.detailState.Detail
	a.seriesProfile.Related = a.detailState.Related
	q := core.NewQueue(a.detailState.Detail.Episodes, idx)
	a.startQueue(q)
}

func (a *App) resumeEpisodeIndex(series core.Item) int {
	if a.detailState.Detail == nil {
		return 0
	}
	eps := a.detailState.Detail.Episodes
	epByID := make(map[string]int, len(eps))
	for i, ep := range eps {
		epByID[ep.Ref.ID] = i + 1
	}
	// History.Records is ordered most-recent-first, so the first match is the
	// latest episode the user actually watched for this series.
	for _, rec := range a.history.Records {
		if rec.Ref.Source != series.Ref.Source {
			continue
		}
		if rec.SeriesID == series.Ref.ID || rec.Ref.ID == series.Ref.ID {
			if idx, ok := epByID[rec.Ref.ID]; ok {
				return idx
			}
			if rec.Episode > 0 && rec.Episode <= len(eps) {
				return rec.Episode
			}
		}
		if idx, ok := epByID[rec.Ref.ID]; ok {
			return idx
		}
	}
	return 0
}

func (a *App) isAudioPlayback() bool {
	if a.playerState.Session == nil || a.playerState.Session.Queue == nil {
		return false
	}
	if it, ok := a.playerState.Session.Queue.Active(); ok {
		return it.Ref.Kind == core.KindAudio
	}
	return false
}

func (a *App) isOnlinePlayback() bool {
	if a.playerState.Session == nil || a.playerState.Session.Queue == nil {
		return false
	}
	if it, ok := a.playerState.Session.Queue.Active(); ok {
		return strings.HasPrefix(it.Ref.Source, "online:")
	}
	return false
}

func (a *App) openURLModal(c *ui.Context) {
	if !a.urlModalOpen {
		return
	}
	t := c.Theme()
	pal := theme.ResolvePalette(t, "")
	ui.Box(c.Key("url-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c.Key("url-card")).Width(460).Padding(20).Radius(12).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Text(c, "打开网络流 URL").FontSize(15).FontWeight(600)
			tf := ui.TextInput(c.Key("url-input"), &a.urlInput).Background(pal.WashChip).Border(1, pal.Border).
				Placeholder("http:// 或 https:// 视频地址 / m3u8").
				Bind(&a.urlField).FillWidth()
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if theme.SecondaryButton(c, "url-cancel", pal, nil, "取消") {
					a.urlModalOpen = false
				}
				if ui.PrimaryButton(c.Key("url-play"), "播放").Clicked() || tf.Submitted() {
					raw := strings.TrimSpace(a.urlInput)
					a.urlModalOpen = false
					if raw != "" {
						a.playURL(raw)
					}
				}
			})
		})
	})
}

func (a *App) openIPTVModal(c *ui.Context) {
	if !a.iptvModalOpen {
		return
	}
	t := c.Theme()
	pal := theme.ResolvePalette(t, "")
	ui.Box(c.Key("iptv-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c.Key("iptv-card")).Width(500).Padding(20).Radius(12).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Text(c, "IPTV 订阅源管理").FontSize(15).FontWeight(600)

			subs := a.iptvMgr.Subscriptions()
			if len(subs) > 0 {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					for i, sub := range subs {
						idx := i
						label := sub.Name
						if label == "" {
							label = sub.URL
						}
						ui.Row(c.Key("iptv-sub-"+sub.ID)).FillWidth().Padding(6, 10).Radius(6).
							Background(t.Text.Alpha(0.04)).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, label).FontSize(12).MaxLines(1)
							ui.Spacer(c)
							if theme.SecondaryButton(c, "iptv-sub-del-"+sub.ID, pal, nil, "删除") {
								next := make([]iptv.Subscription, 0, len(subs)-1)
								for j, s := range subs {
									if j != idx {
										next = append(next, s)
									}
								}
								a.iptvMgr.SetSubscriptions(next)
								a.sourcesStore.Put(next)
								a.refreshIPTV()
							}
						})
					}
				})
			}

			ui.TextInput(c.Key("iptv-sub-name"), &a.iptvSubName).Background(pal.WashChip).Border(1, pal.Border).
				Placeholder("订阅名称（如 家庭直播）").FillWidth()
			tf := ui.TextInput(c.Key("iptv-sub-url"), &a.iptvSubURL).Background(pal.WashChip).Border(1, pal.Border).
				Placeholder("M3U / M3U8 订阅链接或本地文件路径").FillWidth()
			ui.TextInput(c.Key("iptv-sub-epg"), &a.iptvSubEPG).Background(pal.WashChip).Border(1, pal.Border).
				Placeholder("XMLTV EPG 链接（可选，支持 .xml / .xml.gz）").FillWidth()

			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if theme.SecondaryButton(c, "iptv-cancel", pal, nil, "关闭") {
					a.iptvModalOpen = false
				}
				if ui.PrimaryButton(c.Key("iptv-save"), "添加并刷新").Clicked() || tf.Submitted() {
					rawURL := strings.TrimSpace(a.iptvSubURL)
					if rawURL != "" {
						name := strings.TrimSpace(a.iptvSubName)
						if name == "" {
							name = "IPTV 订阅"
						}
						sub := iptv.Subscription{
							ID:      fmt.Sprintf("sub-%d", time.Now().UnixNano()),
							Name:    name,
							URL:     rawURL,
							EPGURL:  strings.TrimSpace(a.iptvSubEPG),
							Enabled: true,
						}
						next := append(a.iptvMgr.Subscriptions(), sub)
						a.iptvMgr.SetSubscriptions(next)
						a.sourcesStore.Put(next)
						a.iptvSubName = ""
						a.iptvSubURL = ""
						a.iptvSubEPG = ""
						a.iptvModalOpen = false
						a.refreshIPTV()
					}
				}
			})
		})
	})
}

func (a *App) refreshIPTV() {
	if a.iptvMgr == nil {
		return
	}
	a.iptvList.Loading = true
	a.iptvList.Err = ""
	safego.Go("iptv-refresh", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := a.iptvMgr.Refresh(ctx)
		items, chErr := a.iptvMgr.Channels(ctx)
		_, groups, _ := a.iptvMgr.Snapshot()
		a.update(func() {
			a.iptvList.Loading = false
			if err != nil {
				a.iptvList.Err = err.Error()
			} else if chErr != nil {
				a.iptvList.Err = chErr.Error()
			}
			a.iptvList.Channels = items
			a.iptvList.Groups = groups
		})
	})
}

func (a *App) playIPTVChannel(it core.Item) {
	if a.iptvMgr != nil {
		if q := a.iptvMgr.BuildQueue(it.Ref.ID); q != nil {
			a.startQueue(q)
			return
		}
	}
	a.startQueue(core.NewQueue([]core.Item{it}, 0))
}

func (a *App) isIPTVPlayback() bool {
	if a.playerState.Session == nil || a.playerState.Session.Queue == nil {
		return false
	}
	if it, ok := a.playerState.Session.Queue.Active(); ok {
		return it.Ref.Source == iptv.SourceID
	}
	return false
}

func (a *App) loadFolder(dir string) {
	a.fileBrowser.Loading = true
	a.fileBrowser.Err = ""
	if dir != "" {
		a.fileBrowser.CurrentDir = dir
		a.fileBrowser.PathInput = dir
		a.settings.LastFolder = dir
		a.settingsStore.Put(a.settings)
	}
	safego.Go("load-folder", a.logger.Printf, func() {
		page, err := a.local.List(context.Background(), core.ItemRef{
			Source: local.SourceID,
			Kind:   core.KindFolder,
			ID:     dir,
		}, "")
		metaDir := dir
		if metaDir == "" {
			if homeDir, herr := os.UserHomeDir(); herr == nil {
				movies := filepath.Join(homeDir, "Movies")
				if st, serr := os.Stat(movies); serr == nil && st.IsDir() {
					metaDir = movies
				} else {
					metaDir = homeDir
				}
			}
		}
		var dirMeta *local.NFOInfo
		if err == nil && metaDir != "" {
			dirMeta = local.ReadDirNFO(metaDir)
		}
		a.update(func() {
			a.fileBrowser.Loading = false
			if err != nil {
				a.fileBrowser.Err = err.Error()
				return
			}
			a.fileBrowser.Items = page.Items
			a.fileBrowser.DirMeta = dirMeta
			if a.fileBrowser.CurrentDir == "" {
				if homeDir, err := os.UserHomeDir(); err == nil {
					movies := filepath.Join(homeDir, "Movies")
					if st, err := os.Stat(movies); err == nil && st.IsDir() {
						a.fileBrowser.CurrentDir = movies
					} else {
						a.fileBrowser.CurrentDir = homeDir
					}
					a.fileBrowser.PathInput = a.fileBrowser.CurrentDir
				}
			}
		})
	})
}

// saveBookmarks persists the pinned directories of the file browser.
func (a *App) saveBookmarks(bookmarks []string) {
	a.settings.Bookmarks = append([]string(nil), bookmarks...)
	a.settingsStore.Put(a.settings)
}

// convertFolderToLib opens the local media library dialog with the given
// directory prefilled, so the user only has to confirm the scan.
func (a *App) convertFolderToLib(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	name := filepath.Base(dir)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "本地媒体库"
	}
	a.localLibState.AddOpen = true
	a.localLibState.AddPath = dir
	a.localLibState.AddName = name
	if a.localLibState.AddType == "" {
		a.localLibState.AddType = "movies"
	}
	a.router.Push(RouteLocalLib)
}

func (a *App) openFileDialog() {
	safego.Go("open-file-dialog", a.logger.Printf, func() {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "选择媒体文件",
			Filters: []mygo.FileFilter{
				{Name: "媒体文件", Extensions: []string{
					"mp4", "mkv", "mov", "avi", "flv", "webm", "ts", "m2ts", "m3u8",
					"mp3", "flac", "aac", "m4a", "opus", "ogg", "wav",
					"jpg", "jpeg", "png", "webp", "gif", "bmp", "heic",
				}},
			},
		})
		if err == nil && len(files) > 0 {
			a.update(func() { a.playLocalPath(files[0]) })
		}
	})
}

func (a *App) exportDiagnostics() {
	a.diagNotice = "正在准备导出诊断包…"
	var logFiles []string
	if a.logger != nil {
		logFiles = a.logger.LogFiles()
	}
	mpvPath, hwdec := "", ""
	if a.mpv != nil {
		mpvPath = a.mpv.LibraryPath()
		hwdec = a.mpv.Snapshot().Hwdec
	}
	var gwStats gateway.Stats
	if a.gw != nil {
		gwStats = a.gw.Stats()
	}
	opts := diag.Options{
		AppVersion:        a.version,
		MpvPath:           mpvPath,
		Hwdec:             hwdec,
		GatewayRunning:    gwStats.Running,
		GatewayAddr:       gwStats.Addr,
		CacheTotalBytes:   a.cacheStats.Total,
		CacheCoversBytes:  a.cacheStats.Covers,
		CacheDanmakuBytes: a.cacheStats.Danmaku,
		CacheFeedsBytes:   a.cacheStats.Feeds + a.cacheStats.EPG,
		MediaServersCount: len(a.servers),
		LogFiles:          logFiles,
		DataDir:           a.dataDir,
	}
	safego.Go("export-diagnostics", a.logger.Printf, func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             "导出诊断包",
			DefaultPath:       fmt.Sprintf("velan-diagnostics-%s.zip", time.Now().Format("20060102-150405")),
			Filters:           []mygo.FileFilter{{Name: "ZIP 压缩包", Extensions: []string{"zip"}}},
			CreateDirectories: true,
		})
		if err != nil || dest == "" {
			a.update(func() { a.diagNotice = "" })
			return
		}
		if err := diag.ExportZip(dest, opts); err != nil {
			a.update(func() { a.diagNotice = "导出失败: " + err.Error() })
			return
		}
		a.update(func() { a.diagNotice = "已导出至: " + dest })
	})
}

func (a *App) openFolderDialog() {
	safego.Go("open-folder-dialog", a.logger.Printf, func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.win,
			Title:     "选择视频文件夹",
			Directory: true,
		})
		if err == nil && len(dirs) > 0 {
			a.update(func() {
				a.loadFolder(dirs[0])
				a.router.Push(RouteFolder)
			})
		}
	})
}

func (a *App) playLocalItem(it core.Item) {
	a.playLocalPath(it.Ref.ID)
}

func (a *App) playLocalPath(path string) {
	if local.IsImageFile(path) {
		a.openImagePath(path)
		return
	}
	q := a.local.BuildQueue(path)
	a.startQueue(q)
}

func (a *App) openImagePath(path string) {
	items, idx := a.local.BuildImageList(path)
	a.viewerState.Items = items
	a.viewerState.Index = idx
	a.loadViewerImageAt(idx)
	if a.router.Path() != RouteViewer {
		a.router.Push(RouteViewer)
	}
}

func (a *App) openMediaServerImages(items []core.Item, idx int) {
	a.viewerState.Items = items
	a.viewerState.Index = idx
	a.loadViewerImageAt(idx)
	if a.router.Path() != RouteViewer {
		a.router.Push(RouteViewer)
	}
}

func (a *App) stepImageViewer(delta int) {
	if len(a.viewerState.Items) == 0 {
		return
	}
	next := a.viewerState.Index + delta
	if next < 0 || next >= len(a.viewerState.Items) {
		return
	}
	a.viewerState.Index = next
	a.loadViewerImageAt(next)
}

func (a *App) loadViewerImageAt(idx int) {
	if idx < 0 || idx >= len(a.viewerState.Items) {
		return
	}
	it := a.viewerState.Items[idx]
	path := it.Ref.ID
	a.viewerGen++
	gen := a.viewerGen
	a.viewerState.Loading = true
	a.viewerState.Err = ""
	a.viewerState.Bitmap = nil
	a.viewerState.RawImage = nil
	safego.Go("load-image-viewer", a.logger.Printf, func() {
		var data []byte
		var err error
		if strings.HasPrefix(it.Ref.Source, "mediaserver:") {
			imgURL := it.Poster
			if cl := a.mediaServerClient(it.Ref.Source); cl != nil {
				imgURL = cl.ImageURL(it.Ref.ID, "Primary", it.Extra["imageTag"], 0)
			}
			req, rerr := http.NewRequestWithContext(context.Background(), http.MethodGet, imgURL, nil)
			if rerr != nil {
				err = rerr
			} else {
				resp, herr := (&http.Client{Timeout: 15 * time.Second}).Do(req)
				if herr != nil {
					err = herr
				} else {
					data, err = io.ReadAll(io.LimitReader(resp.Body, 32<<20))
					resp.Body.Close()
				}
			}
		} else {
			data, err = os.ReadFile(path)
		}
		if err != nil {
			a.update(func() {
				if a.viewerGen == gen {
					a.viewerState.Loading = false
					a.viewerState.Err = err.Error()
				}
			})
			return
		}
		img, err := imageloader.DecodeBytes(data, 0)
		a.update(func() {
			if a.viewerGen != gen {
				return
			}
			if err != nil {
				a.viewerState.Loading = false
				a.viewerState.Err = err.Error()
				return
			}
			a.viewerState.SetImage(img)
		})
	})
}

func (a *App) playURL(raw string) {
	item := core.Item{
		Ref:      core.ItemRef{Source: "url", Kind: core.KindFile, ID: raw},
		Title:    raw,
		Playable: true,
	}
	a.startQueue(core.NewQueue([]core.Item{item}, 0))
}

func (a *App) resumeWatchRecord(rec core.WatchRecord) {
	if rec.Ref.Source == local.SourceID {
		a.playLocalPath(rec.Ref.ID)
		return
	}
	if rec.Ref.Source == "url" {
		a.playURL(rec.Ref.ID)
		return
	}
	if strings.HasPrefix(rec.Ref.Source, "online:") {
		sid := rec.SeriesID
		if sid == "" {
			if rec.Ref.Kind == core.KindSeries {
				sid = rec.Ref.ID
			} else {
				a.logger.Printf("resumeWatchRecord: missing seriesId for %+v", rec)
				return
			}
		}
		a.openDetail(core.Item{
			Ref:    core.ItemRef{Source: rec.Ref.Source, Kind: core.KindSeries, ID: sid},
			Title:  rec.Title,
			Poster: rec.Poster,
		})
	}
}

func (a *App) ensurePlayerReady() error {
	if a.mpv == nil {
		eng, err := mpv.NewEngine(a.settings.Hwdec, a.settings.Volume, a.logger.Printf, func(snap mpv.Snapshot) {
			a.update(func() { a.onMPVSnapshot(snap) })
		})
		if err != nil {
			return err
		}
		a.mpv = eng
	}
	if a.surf == nil {
		hostWin := a.activePlayerWindow()
		if hostWin != nil && !hostWin.IsDestroyed() {
			s := surface.New()
			if err := s.Attach(hostWin.NativeHandle(), a.mpv); err != nil {
				return err
			}
			if bs, ok := s.(surface.BitmapSurface); ok {
				bs.SetOnFrame(func() {
					a.update(func() {})
				})
			}
			a.surf = s
		}
	}
	return nil
}

func (a *App) resetPlayerContext(clearSeriesRelated bool, resetIPTV bool) {
	if a.liveChatCancel != nil {
		a.liveChatCancel()
		a.liveChatCancel = nil
	}
	if a.mpv != nil {
		a.mpv.Command("stop")
		if resetIPTV {
			a.mpv.SetProperty("speed", "1.0")
		}
	}
	if a.playerState.DanmakuSched != nil {
		a.playerState.DanmakuSched.Clear()
	}
	if a.activeGatewayRouteID != "" && a.gw != nil {
		a.gw.UnregisterStream(a.activeGatewayRouteID)
		a.activeGatewayRouteID = ""
	}
	a.playbackWait.Reset()
	a.playbackEnd.Reset()
	a.recordedPlaySuccess = false
	a.playerState.HoldBoostActive = false
	a.playerState.Snap = mpv.Snapshot{}
	a.playerState.SnapAt = time.Time{}
	a.playerState.BufferingSince = time.Time{}
	a.playerState.Seeking = false
	a.playerState.SeekTarget = 0
	a.playerState.ActiveMenu = ""
	a.playerState.OSDMessage = ""
	a.playerState.OSDUntil = time.Time{}

	if clearSeriesRelated && a.seriesProfile != nil {
		a.seriesProfile.SeriesItem = core.Item{}
		a.seriesProfile.SeriesDetail = nil
		a.seriesProfile.Related = nil
		a.seriesProfile.BottomTab = 0
		a.seriesProfile.OverviewExpanded = false
		a.playerState.DrawerOpen = false
		a.playerState.DrawerList = ui.ListState{}
	}
	if resetIPTV && a.iptvProfile != nil {
		a.iptvProfile.PendingIdx = -1
		a.iptvProfile.PendingUntil = time.Time{}
		a.iptvProfile.DigitBuf = ""
		a.iptvProfile.DigitUntil = time.Time{}
		a.iptvProfile.NowProgram = ""
		a.iptvProfile.EPGList = nil
		a.iptvProfile.DrawerMode = "channels"
	}
}

func (a *App) startQueueAuto(q *core.Queue) {
	a.autoAdvancing = true
	a.startQueue(q)
	a.autoAdvancing = false
}

func (a *App) startQueue(q *core.Queue) {
	a.savePlaybackProgress()
	var prevSource, prevSeries string
	if a.playerState.Session != nil && a.playerState.Session.Queue != nil {
		if prev, ok := a.playerState.Session.Queue.Active(); ok {
			prevSource = prev.Ref.Source
			prevSeries = prev.Extra["seriesId"]
		}
	}
	nextItem, _ := q.Active()
	sourceChanged := prevSource != "" && prevSource != nextItem.Ref.Source
	seriesChanged := prevSeries != "" && prevSeries != nextItem.Extra["seriesId"]
	a.resetPlayerContext(sourceChanged || seriesChanged, nextItem.Ref.Source != iptv.SourceID || sourceChanged)

	if a.playerState.Session == nil {
		a.playerState.Session = core.NewPlaybackSession()
	}
	a.playerState.HasAltSources = a.hasAltSourcesAvailable()
	skipKey := core.SeriesSkipKey(nextItem)
	a.playerState.HasSkipKey = skipKey != ""
	if skipKey != "" && a.settings.SeriesSkips != nil {
		a.playerState.SkipConfig = a.settings.SeriesSkips[skipKey]
	} else {
		a.playerState.SkipConfig = core.SeriesSkipConfig{}
	}
	a.playerState.OnUpdateSkip = func(cfg core.SeriesSkipConfig) {
		if skipKey == "" {
			return
		}
		cfg = cfg.Clamp()
		a.playerState.SkipConfig = cfg
		if a.settings.SeriesSkips == nil {
			a.settings.SeriesSkips = make(map[string]core.SeriesSkipConfig)
		}
		a.settings.SeriesSkips[skipKey] = cfg
		a.settingsStore.Put(a.settings)
	}
	gen := a.playerState.Session.BeginResolve(q)
	a.playerState.DrawerList.ScrollTo(q.Current, ui.Center)
	a.playerState.Touch(time.Now())
	if a.seriesProfile != nil {
		epKey := nextItem.Extra["seriesId"] + ":" + nextItem.Ref.ID
		if a.seriesProfile.CommentsKey != epKey {
			a.seriesProfile.Comments = core.ReviewPage{}
			a.seriesProfile.CommentsLoading = false
			a.seriesProfile.CommentsErr = ""
			a.seriesProfile.CommentsKey = ""
		}
		if a.playerState.DrawerOpen && a.seriesProfile.BottomTab == 0 && strings.HasPrefix(nextItem.Ref.Source, "online:") {
			a.loadSeriesEpisodeComments(false)
		}
	}
	inPlayerTransition := a.keepMiniNext || (prevSource != "" && prevSource == nextItem.Ref.Source && prevSeries == nextItem.Extra["seriesId"])
	a.keepMiniNext = false
	a.activatePlayerHost(nextItem, inPlayerTransition)
	a.autoAdvancing = false

	if (len(a.seriesProfile.Related) == 0 || a.seriesProfile.SeriesDetail == nil) && nextItem.Extra["seriesId"] != "" {
		if a.detailState.Item.Ref.ID == nextItem.Extra["seriesId"] && (len(a.detailState.Related) > 0 || a.detailState.Detail != nil) {
			if len(a.seriesProfile.Related) == 0 {
				a.seriesProfile.Related = a.detailState.Related
			}
			if a.seriesProfile.SeriesDetail == nil && a.detailState.Detail != nil {
				a.seriesProfile.SeriesItem = a.detailState.Item
				a.seriesProfile.SeriesDetail = a.detailState.Detail
			}
		}
	}

	item, ok := q.Active()
	if !ok {
		return
	}
	if err := a.ensurePlayerReady(); err != nil {
		a.playerState.Session.Phase = core.PhaseFailed
		a.playerState.Session.LastError = err.Error()
		return
	}

	safego.Go("resolve-play", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		var src *core.PlaySource
		var err error
		switch {
		case item.Ref.Source == local.SourceID:
			src, err = a.local.Resolve(ctx, item.Ref, core.ResolveOpts{})
		case strings.HasPrefix(item.Ref.Source, "mediaserver:"):
			src, err = a.resolveMediaServerSource(ctx, item)
		case strings.HasPrefix(item.Ref.Source, "fnos:") || strings.HasPrefix(item.Ref.Source, "alist:") || strings.HasPrefix(item.Ref.Source, "webdav:"):
			src, err = a.resolveOnlineLibSource(ctx, item)
		case item.Ref.Source == iptv.SourceID:
			src, err = a.iptvMgr.Resolve(ctx, item.Ref, core.ResolveOpts{})
		default:
			src = &core.PlaySource{Ref: item.Ref, Title: item.Title, URL: item.Ref.ID, Kind: core.StreamMP4}
		}

		a.update(func() {
			if err != nil {
				if a.playerState.Session.Generation == gen {
					a.handlePlaybackFailure(err.Error())
				}
				return
			}
			prefLiveLine := 0
			if item.Ref.Source == iptv.SourceID {
				if a.iptvCurChannel != "" && a.iptvCurChannel != item.Ref.ID {
					a.iptvPrevChannel = a.iptvCurChannel
				}
				a.iptvCurChannel = item.Ref.ID
				if a.iptvProfile != nil {
					a.iptvProfile.LastChannel = a.iptvPrevChannel
					a.iptvProfile.NowProgram = ""
					a.iptvProfile.EPGList = nil
					_, _, epg := a.iptvMgr.Snapshot()
					if epg != nil {
						nowProg, _ := epg.NowAndNext(item.Extra[iptv.ExtraTVGID], item.Title, time.Now())
						if nowProg != nil {
							a.iptvProfile.NowProgram = nowProg.Title
						}
						a.iptvProfile.EPGList = epg.ForChannel(item.Extra[iptv.ExtraTVGID], item.Title)
					}
				}
			} else {
				if stTitle := item.Extra["seriesTitle"]; stTitle != "" && !strings.Contains(src.Title, stTitle) {
					if src.Title != "" {
						src.Title = stTitle + " · " + src.Title
					} else {
						src.Title = stTitle
					}
				}
				src.StartAt = a.history.ResumePosition(item.Ref)
			}
			if !a.playerState.Session.SetResolved(gen, src) {
				return
			}
			if prefLiveLine > 0 {
				a.playerState.Session.LineIndex = prefLiveLine
			}
			if item.Ref.Kind == core.KindAudio {
				a.mpv.SetProperty("vid", "no")
				if item.Ref.Source == local.SourceID {
					a.playerState.Lyrics = player.DiscoverLocalLRC(item.Ref.ID)
				} else {
					a.playerState.Lyrics = nil
				}
			} else {
				a.mpv.SetProperty("vid", "auto")
				a.playerState.Lyrics = nil
			}
			a.wrapPlaySourceWithGateway(src, item)
			if loadErr := a.mpv.Load(src); loadErr != nil {
				a.handlePlaybackFailure(loadErr.Error())
				return
			}
			a.playEpoch = a.mpv.Epoch()
			a.loadDanmakuForSource(gen, src)
		})
	})
}

func (a *App) loadDanmakuForSource(gen uint64, src *core.PlaySource) {
	if a.playerState.DanmakuSched != nil {
		a.playerState.DanmakuSched.Clear()
	}
	if src == nil {
		return
	}
	if src.Kind == core.StreamLocalFile {
		if sidecar := danmaku.DiscoverSidecar(src.URL); sidecar != "" {
			safego.Go("dm-local", a.logger.Printf, func() {
				items, err := danmaku.ParseFile(sidecar)
				if err != nil || len(items) == 0 {
					return
				}
				a.update(func() {
					if a.playerState.Session != nil && a.playerState.Session.Generation == gen {
						a.playerState.DanmakuSched.Load(items, a.settings.DanmakuKeywords)
					}
				})
			})
		}
		return
	}
}

func (a *App) switchPlayerSeason(se core.Item) {
	_ = se
}

func (a *App) playNextRecommendedSeries(source, prevSeriesID string) {
	_ = source
	_ = prevSeriesID
}

func (a *App) leavePlayerCleanup() {
	a.savePlaybackProgress()
	if a.msSession != nil {
		a.reportMediaServerProgress(true)
		a.msSession = nil
	}
	a.closePlayerWindowProgrammatic()
	if a.surf != nil {
		a.surf.Show(false)
	}
	a.hostMode = HostNone
	a.onPlayer = false
	a.playerState.IsMini = false
	mediakeys.UpdateNowPlaying("", false, false, 0, 0)
	wakelock.Release()
	a.resetPlayerContext(true, true)
	if a.playerState.Session != nil {
		a.playerState.Session.Generation++
		a.playerState.Session.Phase = core.PhaseIdle
		a.playerState.Session.Source = nil
		a.playerState.Session.LastError = ""
	}
	a.playerState.DrawerOpen = false
}

func (a *App) syncWakeLock() {
	if !a.settings.AllowPreventSleep() {
		wakelock.Release()
		return
	}
	sess := a.playerState.Session
	if !a.onPlayer || sess == nil || sess.Phase != core.PhasePlaying || a.playerState.Snap.Paused {
		wakelock.Release()
		return
	}
	if sess.Source != nil && sess.Source.Ref.Kind == core.KindAudio {
		wakelock.Set(wakelock.ModeSystem)
		return
	}
	wakelock.Set(wakelock.ModeDisplay)
}

func (a *App) savePlaybackProgress() {
	sess := a.playerState.Session
	if sess == nil || sess.Source == nil || !a.playerState.Snap.Loaded {
		return
	}
	if sess.Source.Ref.Source == iptv.SourceID {
		return
	}
	var seriesID, poster string
	var epNo int
	if sess.Queue != nil {
		if act, ok := sess.Queue.Active(); ok {
			seriesID = act.Extra["seriesId"]
			poster = act.Poster
			epNo, _ = strconv.Atoi(act.Extra["ep"])
			if epNo <= 0 {
				epNo = act.Index
			}
		}
	}
	if poster == "" && a.detailState.Item.Ref.ID == seriesID {
		poster = a.detailState.Item.Poster
	}
	a.history.Record(core.WatchRecord{
		Ref:      sess.Source.Ref,
		SeriesID: seriesID,
		Episode:  epNo,
		Title:    sess.Source.Title,
		Poster:   poster,
		Position: a.playerState.Snap.Position,
		Duration: a.playerState.Snap.Duration,
	})
	a.historyStore.Put(append([]core.WatchRecord(nil), a.history.Records...))
	if strings.HasPrefix(sess.Source.Ref.Source, "mediaserver:") {
		a.reportMediaServerProgress(false)
	}
}

func (a *App) initPlayerCallbacks() {
	st := &a.playerState
	st.AspectRatio = a.settings.AspectRatio
	st.DanmakuSched = danmaku.NewScheduler()
	st.DanmakuRend = danmaku.NewRenderer()
	if a.settings.DanmakuFontSize <= 0 {
		a.settings.DanmakuEnabled = true
		a.settings.DanmakuFontSize = 20
	}
	if a.settings.DanmakuOpacity <= 0 {
		a.settings.DanmakuOpacity = 0.90
	}
	if a.settings.DanmakuSpeed <= 0 {
		a.settings.DanmakuSpeed = 1.0
	}
	if a.settings.DanmakuArea <= 0 {
		a.settings.DanmakuArea = 0.50
	}
	st.DanmakuCfg = danmaku.Config{
		Enabled:  a.settings.DanmakuEnabled,
		FontSize: a.settings.DanmakuFontSize,
		Opacity:  a.settings.DanmakuOpacity,
		Speed:    a.settings.DanmakuSpeed,
		Area:     a.settings.DanmakuArea,
		Keywords: a.settings.DanmakuKeywords,
	}
	syncDanmakuSettings := func() {
		a.settings.DanmakuEnabled = st.DanmakuCfg.Enabled
		a.settings.DanmakuFontSize = st.DanmakuCfg.FontSize
		a.settings.DanmakuOpacity = st.DanmakuCfg.Opacity
		a.settings.DanmakuSpeed = st.DanmakuCfg.Speed
		a.settings.DanmakuArea = st.DanmakuCfg.Area
		a.settingsStore.Put(a.settings)
		// Re-rasterize active sprites immediately so adjustments take effect live.
		for i := range st.DanmakuSched.Active {
			it := &st.DanmakuSched.Active[i]
			it.Sprite = st.DanmakuRend.MakeSprite(it.Text, it.Color, st.DanmakuCfg)
		}
	}
	st.OnToggleDanmaku = func() {
		st.DanmakuCfg.Enabled = !st.DanmakuCfg.Enabled
		syncDanmakuSettings()
		if st.DanmakuCfg.Enabled {
			st.ShowOSD(time.Now(), "弹幕：开启")
		} else {
			st.ShowOSD(time.Now(), "弹幕：关闭")
		}
	}
	st.OnDanmakuChanged = syncDanmakuSettings
	st.OnLoadDanmakuFile = func() {
		safego.Go("open-danmaku-dialog", a.logger.Printf, func() {
			files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: a.win,
				Title:  "选择弹幕文件 (XML / ASS)",
				Filters: []mygo.FileFilter{
					{Name: "弹幕文件", Extensions: []string{"xml", "ass", "ssa"}},
				},
			})
			if err == nil && len(files) > 0 {
				items, parseErr := danmaku.ParseFile(files[0])
				a.update(func() {
					if parseErr != nil {
						st.ShowOSD(time.Now(), "弹幕解析失败")
						return
					}
					st.DanmakuSched.Load(items, st.DanmakuCfg.Keywords)
					st.DanmakuCfg.Enabled = true
					syncDanmakuSettings()
					st.ShowOSD(time.Now(), fmt.Sprintf("已加载 %d 条弹幕", len(items)))
				})
			}
		})
	}
	st.OnLoadSubtitleFile = func() {
		safego.Go("open-sub-dialog", a.logger.Printf, func() {
			files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: a.win,
				Title:  "选择外挂字幕文件 (SRT / ASS / VTT)",
				Filters: []mygo.FileFilter{
					{Name: "字幕文件", Extensions: []string{"srt", "ass", "ssa", "vtt", "sub"}},
				},
			})
			if err == nil && len(files) > 0 {
				path := files[0]
				a.update(func() {
					if a.mpv != nil {
						a.mpv.Command("sub-add", path, "select")
						st.ShowOSD(time.Now(), "已加载字幕: "+filepath.Base(path))
					}
				})
			}
		})
	}
	st.WindowMode = a.settings.WindowMode()
	st.OnBack = func() {
		if a.hostMode == HostStandaloneFull || a.hostMode == HostMini {
			a.leavePlayerCleanup()
			return
		}
		a.router.Back()
		if a.router.Path() == RoutePlayer {
			a.goHome()
		}
	}
	st.OnGoHome = func() {
		if a.hostMode == HostEmbedded && a.settings.WindowMode() == "single" {
			a.enterMiniFromEmbedded()
			return
		}
		a.goHome()
	}
	st.OnToggleMini = a.toggleMiniMode
	st.OnCloseMini = a.leavePlayerCleanup
	st.OnToggleWindowMode = a.togglePlayerWindowMode
	st.OnTogglePlay = func() {
		if a.mpv != nil {
			a.mpv.Command("cycle", "pause")
		}
	}
	st.OnSeek = func(sec float64) {
		if a.mpv != nil {
			a.mpv.Command("seek", fmt.Sprintf("%.2f", sec), "absolute")
		}
	}
	st.OnSeekRel = func(delta float64) {
		if a.mpv != nil {
			a.mpv.Command("seek", fmt.Sprintf("%.2f", delta), "relative")
			st.ShowOSD(time.Now(), fmt.Sprintf("%+.0f 秒", delta))
		}
	}
	st.OnVolume = func(vol float64) {
		a.settings.Volume = vol
		a.settingsStore.Put(a.settings)
		if a.mpv != nil {
			a.mpv.SetProperty("volume", fmt.Sprintf("%.0f", vol))
			st.ShowOSD(time.Now(), fmt.Sprintf("音量 %.0f%%", vol))
		}
	}
	st.OnToggleMute = func() {
		if a.mpv != nil {
			a.mpv.Command("cycle", "mute")
		}
	}
	st.OnSpeed = func(speed float64) {
		if a.mpv != nil {
			a.mpv.SetProperty("speed", fmt.Sprintf("%.2f", speed))
			st.ShowOSD(time.Now(), fmt.Sprintf("倍速 %.2gx", speed))
		}
	}
	st.OnNext = func() {
		if st.Session != nil && st.Session.Queue != nil {
			if _, ok := st.Session.Queue.Next(); ok {
				a.startQueue(st.Session.Queue)
			}
		}
	}
	st.OnPrev = func() {
		if st.Session != nil && st.Session.Queue != nil {
			if _, ok := st.Session.Queue.Prev(); ok {
				a.startQueue(st.Session.Queue)
			}
		}
	}
	st.OnCyclePlayMode = func() {
		switch st.PlayMode {
		case "":
			st.PlayMode = "loop_all"
			st.ShowOSD(time.Now(), "列表循环")
		case "loop_all":
			st.PlayMode = "loop_one"
			st.ShowOSD(time.Now(), "单曲循环")
		case "loop_one":
			st.PlayMode = "shuffle"
			st.ShowOSD(time.Now(), "随机播放")
		default:
			st.PlayMode = ""
			st.ShowOSD(time.Now(), "顺序播放")
		}
	}
	st.OnJumpQueue = func(idx int) {
		if st.Session != nil && st.Session.Queue != nil {
			if _, ok := st.Session.Queue.Jump(idx); ok {
				a.startQueue(st.Session.Queue)
			}
		}
	}
	st.OnSelectTrack = func(typ string, id int64) {
		if a.mpv == nil {
			return
		}
		prop := "sid"
		if typ == "audio" {
			prop = "aid"
		}
		if id == 0 {
			a.mpv.SetProperty(prop, "no")
		} else {
			a.mpv.SetProperty(prop, fmt.Sprintf("%d", id))
		}
	}
	st.OnCycleSub = func() {
		if a.mpv != nil {
			a.mpv.Command("cycle", "sub")
			st.ShowOSD(time.Now(), "切换字幕")
		}
	}
	st.OnCycleAudio = func() {
		if a.mpv != nil {
			a.mpv.Command("cycle", "audio")
			st.ShowOSD(time.Now(), "切换音轨")
		}
	}
	st.OnAspect = func(ratio string) {
		st.AspectRatio = ratio
		a.settings.AspectRatio = ratio
		a.settingsStore.Put(a.settings)
		if a.mpv == nil {
			return
		}
		switch ratio {
		case "fill":
			a.mpv.SetProperty("panscan", "1.0")
			a.mpv.SetProperty("video-aspect-override", "-1")
		case "16:9", "4:3":
			a.mpv.SetProperty("panscan", "0.0")
			a.mpv.SetProperty("video-aspect-override", ratio)
		default:
			a.mpv.SetProperty("panscan", "0.0")
			a.mpv.SetProperty("video-aspect-override", "-1")
		}
		st.ShowOSD(time.Now(), "画面比例: "+ratio)
	}
	st.OnScreenshot = func() {
		if a.mpv == nil {
			return
		}
		if !a.mpv.Snapshot().Loaded {
			st.ShowOSD(time.Now(), "截图失败：当前无播放画面")
			return
		}
		homeDir, err := os.UserHomeDir()
		if err != nil || homeDir == "" {
			st.ShowOSD(time.Now(), "截图失败：无法获取用户目录")
			return
		}
		dir := filepath.Join(homeDir, "Pictures", "Velan")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			st.ShowOSD(time.Now(), "截图失败：无法创建目录")
			return
		}
		out := filepath.Join(dir, fmt.Sprintf("shot-%s.png", time.Now().Format("20060102-150405")))
		if err := a.mpv.CommandErr("screenshot-to-file", out, "video"); err != nil {
			st.ShowOSD(time.Now(), "截图失败："+err.Error())
			return
		}
		st.ShowOSD(time.Now(), "已截图至 Pictures/Velan")
	}
	st.OnToggleFullscreen = func() {
		if w := a.activePlayerWindow(); w != nil {
			st.Fullscreen = !st.Fullscreen
			w.SetFullScreen(st.Fullscreen)
		}
	}
	st.OnTogglePin = func() {
		if w := a.activePlayerWindow(); w != nil {
			st.AlwaysOnTop = !st.AlwaysOnTop
			w.SetAlwaysOnTop(st.AlwaysOnTop)
			if st.AlwaysOnTop {
				st.ShowOSD(time.Now(), "已置顶")
			} else {
				st.ShowOSD(time.Now(), "取消置顶")
			}
		}
	}
	st.OnRetry = func() {
		if st.Session != nil && st.Session.Queue != nil {
			a.startQueue(st.Session.Queue)
		}
	}
	st.OnSwitchSource = func() {
		a.switchToNextAltSource()
	}
}

func (a *App) initIPTVCallbacks() {
	p := player.NewIPTVProfile()
	p.Images = a.img
	a.iptvProfile = p
	p.OnSelectLine = func(lineIdx int) {
		a.switchToSourceLine(lineIdx, true)
	}
	p.OnRefreshStream = func() {
		sess := a.playerState.Session
		if sess == nil || sess.Source == nil {
			return
		}
		a.switchToSourceLine(sess.LineIndex, false)
	}
	p.OnTuneIndex = func(idx int) {
		sess := a.playerState.Session
		if sess == nil || sess.Queue == nil {
			return
		}
		if _, ok := sess.Queue.Jump(idx); ok {
			a.startQueue(sess.Queue)
		}
	}
	p.OnRecallPrev = func() {
		if a.iptvPrevChannel == "" {
			return
		}
		sess := a.playerState.Session
		if sess != nil && sess.Queue != nil {
			for i, it := range sess.Queue.Items {
				if it.Ref.ID == a.iptvPrevChannel {
					if _, ok := sess.Queue.Jump(i); ok {
						a.startQueue(sess.Queue)
					}
					return
				}
			}
		}
	}
	p.OnOpenEPG = func() {
		sess := a.playerState.Session
		if sess == nil || sess.Source == nil || a.iptvMgr == nil {
			return
		}
		ref := sess.Source.Ref
		safego.Go("iptv-epg", a.logger.Printf, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			list, err := a.iptvMgr.EPG(ctx, ref, time.Now())
			if err != nil {
				return
			}
			a.update(func() {
				p.EPGList = list
			})
		})
	}
}

func (a *App) isLivePlayback() bool {
	return false
}

// View renders the root shell UI.
func (a *App) View(c *ui.Context) {
	a.view(c)
}

func (a *App) onMPVSnapshot(snap mpv.Snapshot) {
	if snap.Epoch != a.playEpoch {
		return
	}
	a.playerState.Snap = snap
	a.playerState.SnapAt = time.Now()
	sess := a.playerState.Session
	if sess == nil || !a.onPlayer {
		return
	}
	if snap.Error != "" {
		a.handlePlaybackFailure(snap.Error)
		return
	}
	if msg := a.playbackWait.Check(time.Now(), snap.Loaded, snap.Buffering, snap.Paused, snap.Position); msg != "" {
		a.handlePlaybackFailure(msg)
		return
	}
	if snap.Loaded && !snap.EOF {
		sess.SetPlaying()
		if !snap.Buffering || snap.Position > 0 {
			a.recordRealPlaybackSuccess()
		}
		if snap.Buffering && a.playerState.BufferingSince.IsZero() {
			a.playerState.BufferingSince = time.Now()
		} else if !snap.Buffering {
			a.playerState.BufferingSince = time.Time{}
		}
		sess.SetBuffering(snap.Buffering)
		title := ""
		if sess.Source != nil {
			title = sess.Source.Title
		}
		mediakeys.UpdateNowPlaying(title, true, !snap.Paused, snap.Position, snap.Duration)
		a.syncWakeLock()
		if sess.Source != nil && sess.Source.Ref.Source == iptv.SourceID &&
			sess.LineIndex >= 0 && sess.LineIndex < len(sess.Source.Lines) {
			a.iptvMgr.RememberWorkingLine(sess.Source.Ref.ID, sess.Source.Lines[sess.LineIndex].ID)
		}
		if a.introSkippedEpoch != snap.Epoch && !snap.Paused && snap.Duration > 10 {
			if introTarget := core.EffectiveIntroSkip(a.playerState.SkipConfig, snap.Position); introTarget > 0 && snap.Duration > introTarget+5 {
				a.introSkippedEpoch = snap.Epoch
				a.mpv.Command("seek", fmt.Sprintf("%.2f", introTarget), "absolute")
				a.playerState.ShowOSD(time.Now(), fmt.Sprintf("已跳过片头 %ds", int(introTarget)))
			}
		}
		if a.outroSkippedEpoch != snap.Epoch && !snap.Paused &&
			core.ShouldSkipOutro(a.playerState.SkipConfig, snap.Position, snap.Duration, a.settings.AutoNext, sess.Queue != nil && sess.Queue.HasNext()) {
			a.outroSkippedEpoch = snap.Epoch
			a.savePlaybackProgress()
			if _, ok := sess.Queue.Next(); ok {
				a.playerState.ShowOSD(time.Now(), "已跳过片尾")
				a.startQueueAuto(sess.Queue)
				return
			}
		}
	}
	endReached := snap.EOF || a.playbackEnd.Check(time.Now(), snap.Loaded, snap.Buffering, snap.Paused, snap.Position, snap.Duration)
	if snap.Loaded && endReached && sess.Phase == core.PhasePlaying && a.eofHandledEpoch != snap.Epoch {
		a.eofHandledEpoch = snap.Epoch
		sess.Phase = core.PhaseEnded
		a.savePlaybackProgress()
		if a.settings.AutoNext && sess.Queue != nil {
			switch a.playerState.PlayMode {
			case "loop_one":
				a.startQueueAuto(sess.Queue)
				return
			case "shuffle":
				if len(sess.Queue.Items) > 1 {
					nextIdx := rand.IntN(len(sess.Queue.Items))
					if _, ok := sess.Queue.Jump(nextIdx); ok {
						a.startQueueAuto(sess.Queue)
						return
					}
				}
			case "loop_all":
				if !sess.Queue.HasNext() && len(sess.Queue.Items) > 0 {
					if _, ok := sess.Queue.Jump(0); ok {
						a.startQueueAuto(sess.Queue)
						return
					}
				}
			}
			if sess.Queue.HasNext() {
				if _, ok := sess.Queue.Next(); ok {
					a.startQueueAuto(sess.Queue)
				}
			}
		}
	}
}

func (a *App) nextPlayableSeason(seriesID string) (core.Item, bool) {
	if a.seriesProfile == nil || a.seriesProfile.SeriesDetail == nil || seriesID == "" {
		return core.Item{}, false
	}
	seasons := a.seriesProfile.SeriesDetail.Seasons
	for i, se := range seasons {
		if se.Ref.ID == seriesID {
			for j := i + 1; j < len(seasons); j++ {
				if seasons[j].Playable {
					return seasons[j], true
				}
			}
			break
		}
	}
	return core.Item{}, false
}
