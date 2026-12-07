package shell

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/detail"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/engine/mpv"
	"github.com/xiangkunzhang/Velan/internal/infra/logx"
	"github.com/xiangkunzhang/Velan/internal/provider/iptv"
)

func TestShellNavigationHeadless(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	mediaDir := filepath.Join(dir, "movies")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mediaDir, "demo.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := NewApp("0.1.0-test", dir, cacheDir, logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	a.history.Record(core.WatchRecord{
		Ref:      core.ItemRef{Source: "local", Kind: core.KindFile, ID: filepath.Join(mediaDir, "demo.mp4")},
		Title:    "demo.mp4",
		Position: 45,
		Duration: 300,
	})
	a.fileBrowser.CurrentDir = mediaDir
	a.fileBrowser.Items = []core.Item{{
		Ref:      core.ItemRef{Source: "local", Kind: core.KindFile, ID: filepath.Join(mediaDir, "demo.mp4")},
		Title:    "demo.mp4",
		Playable: true,
	}}

	tt := ui.NewTester(a.view, 1180, 1280)
	if !tt.HasText("首页") {
		t.Fatalf("home missing expected texts: %v", tt.Texts())
	}

	if err := tt.Click("本地目录"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if a.router.Path() != RouteFolder || !tt.HasText("demo.mp4") {
		t.Fatalf("local browser path=%q texts=%v", a.router.Path(), tt.Texts())
	}

	if err := tt.Click("最近播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if a.router.Path() != RouteHistory {
		t.Fatalf("history path=%q, want /history", a.router.Path())
	}

	a.iptvList.Channels = []core.Item{{
		Ref:      core.ItemRef{Source: "iptv", Kind: core.KindChannel, ID: "cctv1"},
		Title:    "CCTV-1 综合",
		Subtitle: "央视",
		Playable: true,
	}}
	a.iptvList.Groups = []string{"央视"}
	if err := tt.Click("IPTV"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if a.router.Path() != RouteIPTV || !tt.HasText("CCTV-1 综合") {
		t.Fatalf("iptv path=%q texts=%v", a.router.Path(), tt.Texts())
	}

	if err := tt.Click("扩展"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if a.router.Path() != RouteExtension || !tt.HasText("扩展中心") {
		t.Fatalf("extensions path=%q texts=%v", a.router.Path(), tt.Texts())
	}

	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if a.router.Path() != RouteSettings || !tt.HasText("进程内流代理与引擎诊断") {
		t.Fatalf("settings path=%q texts=%v", a.router.Path(), tt.Texts())
	}
}

// TestShellDetailCommentsHeadless checks the comment chain inside the
// application shell: the detail page renders the reviews of the series.
func TestShellDetailCommentsHeadless(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")

	a := NewApp("0.1.0-test", dir, cacheDir, logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	a.detailState = detail.State{
		Item: core.Item{
			Ref:   core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "s1"},
			Title: "测试短剧",
		},
		Detail: &core.Detail{
			Item: core.Item{Title: "测试短剧", Subtitle: "共 1 集"},
			Episodes: []core.Item{{
				Ref:      core.ItemRef{Source: "online:hongguo", Kind: core.KindEpisode, ID: "v1"},
				Title:    "第 1 集",
				Index:    1,
				Playable: true,
			}},
		},
		Comments: core.ReviewPage{
			Items: []core.Review{
				{ID: "c1", Author: "小明", Content: "这部剧真好看", Likes: 12, TimeText: "2026-11-30"},
			},
			Total:  1,
			Source: "app",
		},
	}

	tt := ui.NewTester(a.view, 1180, 1280)
	a.router.Push(RouteDetail)
	tt.Advance(1e9)

	if !tt.HasText("剧集评论") {
		t.Fatalf("comments section missing: %v", tt.Texts())
	}
	if !tt.HasText("首页") {
		t.Fatalf("left sidebar must stay visible on /detail: %v", tt.Texts())
	}
	if !tt.HasText("这部剧真好看") {
		t.Fatalf("comment content missing: %v", tt.Texts())
	}
	if !tt.HasText("小明") {
		t.Fatalf("comment author missing: %v", tt.Texts())
	}
}


func TestOpenDetailReplacesInPlaceAndGoHomeReturnsToBrowse(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	tt := ui.NewTester(a.view, 1180, 1280)
	a.router.Push("/mediaserver")
	tt.Advance(1e9)
	if a.lastBrowsePath != "/mediaserver" {
		t.Fatalf("lastBrowsePath = %q, want /mediaserver", a.lastBrowsePath)
	}

	a.openDetail(core.Item{Ref: core.ItemRef{Source: "emby:s1", Kind: core.KindSeries, ID: "s1"}, Title: "第一部"})
	tt.Advance(1e9)
	if a.router.Path() != RouteDetail {
		t.Fatalf("path = %q, want /detail", a.router.Path())
	}

	// Opening related series from /detail replaces in place rather than stacking /detail entries.
	a.openDetail(core.Item{Ref: core.ItemRef{Source: "emby:s1", Kind: core.KindSeries, ID: "s2"}, Title: "第二部"})
	tt.Advance(1e9)
	if a.detailState.Item.Title != "第二部" {
		t.Fatalf("detail title = %q, want 第二部", a.detailState.Item.Title)
	}
	a.router.Back()
	tt.Advance(1e9)
	if a.router.Path() != "/mediaserver" {
		t.Fatalf("single Back from /detail should return directly to /mediaserver, got %q", a.router.Path())
	}

	a.openDetail(core.Item{Ref: core.ItemRef{Source: "emby:s1", Kind: core.KindSeries, ID: "s3"}, Title: "第三部"})
	tt.Advance(1e9)
	a.goHome()
	tt.Advance(1e9)
	if a.router.Path() != "/mediaserver" {
		t.Fatalf("goHome() path = %q, want /mediaserver", a.router.Path())
	}
}

func TestPlayerHostStateMachineAndWindowMode(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	if a.settings.WindowMode() != "single" {
		t.Fatalf("default WindowMode = %q, want single", a.settings.WindowMode())
	}

	// Single mode: embedded -> mini (returns main window to browse) -> restore embedded
	a.lastBrowsePath = "/mediaserver"
	a.hostMode = HostEmbedded
	a.router.Push(RoutePlayer)
	a.enterMiniFromEmbedded()
	if a.hostMode != HostMini || !a.playerState.IsMini || !a.onPlayer {
		t.Fatalf("after enterMiniFromEmbedded: hostMode=%v isMini=%v onPlayer=%v", a.hostMode, a.playerState.IsMini, a.onPlayer)
	}
	if a.router.Path() != "/mediaserver" {
		t.Fatalf("main window path = %q, want /mediaserver", a.router.Path())
	}

	a.toggleMiniMode()
	if a.hostMode != HostEmbedded || a.playerState.IsMini || a.router.Path() != RoutePlayer {
		t.Fatalf("after restore from mini: hostMode=%v isMini=%v path=%q", a.hostMode, a.playerState.IsMini, a.router.Path())
	}

	// Multi mode: standalone full <-> mini in-place
	a.togglePlayerWindowMode()
	if a.settings.WindowMode() != "multi" || a.hostMode != HostStandaloneFull {
		t.Fatalf("after toggle to multi: mode=%q hostMode=%v", a.settings.WindowMode(), a.hostMode)
	}
	a.toggleMiniMode()
	if a.hostMode != HostMini || !a.playerState.IsMini {
		t.Fatalf("after multi standalone -> mini: hostMode=%v isMini=%v", a.hostMode, a.playerState.IsMini)
	}
	// Advancing episode while in mini mode must keep HostMini in both modes.
	a.activatePlayerHost(core.Item{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindEpisode, ID: "v2"}}, true)
	if a.hostMode != HostMini || !a.playerState.IsMini {
		t.Fatalf("next episode in mini must keep HostMini, got hostMode=%v isMini=%v", a.hostMode, a.playerState.IsMini)
	}
	a.toggleMiniMode()
	if a.hostMode != HostStandaloneFull || a.playerState.IsMini {
		t.Fatalf("after multi mini -> standalone: hostMode=%v isMini=%v", a.hostMode, a.playerState.IsMini)
	}
}

func TestStaleEOFSnapshotDoesNotDoubleAdvance(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir(), nil)
	defer a.shutdown()

	items := []core.Item{
		{Ref: core.ItemRef{Source: "local", Kind: core.KindEpisode, ID: "ep20"}, Title: "Ep 20", Playable: true},
		{Ref: core.ItemRef{Source: "local", Kind: core.KindEpisode, ID: "ep21"}, Title: "Ep 21", Playable: true},
		{Ref: core.ItemRef{Source: "local", Kind: core.KindEpisode, ID: "ep22"}, Title: "Ep 22", Playable: true},
	}
	q := core.NewQueue(items, 0)
	sess := core.NewPlaybackSession()
	gen := sess.BeginResolve(q)
	sess.SetResolved(gen, &core.PlaySource{Ref: items[0].Ref, Title: "Ep 20", URL: "/tmp/ep20.mp4", Kind: core.StreamLocalFile})
	sess.SetPlaying()

	a.onPlayer = true
	a.settings.AutoNext = true
	a.playerState.Session = sess
	a.playEpoch = 2

	// Stale EOF snapshot from epoch 1 must be ignored completely.
	a.onMPVSnapshot(mpv.Snapshot{Epoch: 1, Loaded: true, EOF: true})
	if q.Current != 0 {
		t.Fatalf("stale epoch snapshot advanced queue to %d, want 0", q.Current)
	}

	// Current epoch EOF snapshot triggers PhaseEnded and advances once (0 -> 1).
	// (Note: startQueueAuto will fail ensurePlayerReady in headless test env, which is fine —
	// we verify Queue.Current moved exactly once from 0 to 1.)
	a.onMPVSnapshot(mpv.Snapshot{Epoch: 2, Loaded: true, EOF: true})
	if q.Current != 1 {
		t.Fatalf("expected queue to advance once to 1, got %d", q.Current)
	}
	// A duplicate EOF snapshot on epoch 2 must not advance again (1 -> 2).
	a.onMPVSnapshot(mpv.Snapshot{Epoch: 2, Loaded: true, EOF: true})
	if q.Current != 1 {
		t.Fatalf("duplicate EOF snapshot advanced queue to %d, want 1", q.Current)
	}
}

func TestOnlineLibAndCmdBarSearchHeadless(t *testing.T) {	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	a.fileBrowser.Items = []core.Item{{
		Ref:      core.ItemRef{Source: "local", Kind: core.KindFile, ID: filepath.Join(dir, "Dune.2021.mkv")},
		Title:    "Dune.2021.mkv",
		Playable: true,
	}}
	a.iptvList.Channels = []core.Item{{
		Ref:      core.ItemRef{Source: "iptv", Kind: core.KindChannel, ID: "cctv6"},
		Title:    "CCTV-6 电影频道",
		Subtitle: "央视",
		Playable: true,
	}}

	tt := ui.NewTester(a.view, 1180, 1280)
	if !tt.HasText("在线媒体库") {
		t.Fatalf("home/sidebar missing 在线媒体库: %v", tt.Texts())
	}

	if err := tt.Click("在线媒体库"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if a.router.Path() != RouteOnlineLib || !tt.HasText("在线媒体库管理") {
		t.Fatalf("online-lib path=%q texts=%v", a.router.Path(), tt.Texts())
	}

	// Open Cmd+K bar and execute aggregate search
	a.openCmdBar()
	tt.Advance(1e9)
	if !a.cmdBarOpen {
		t.Fatal("expected cmdBarOpen to be true")
	}
	a.cmdBarQuery = "Dune"
	a.executeCmdBarQuery()
	tt.Advance(1e9)
	if a.router.Path() != RouteSearch {
		t.Fatalf("expected /search route after executeCmdBarQuery, got %q", a.router.Path())
	}
	if !tt.HasText("聚合搜索：Dune") {
		t.Fatalf("search page missing query header: %v", tt.Texts())
	}
}

// TestSaveBookmarksPersistsSettings checks that the file browser's pinned
// directories land in the persisted settings.
func TestSaveBookmarksPersistsSettings(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	a.saveBookmarks([]string{"/movies", "/shows"})
	if len(a.settings.Bookmarks) != 2 {
		t.Fatalf("settings.Bookmarks = %v, want 2 entries", a.settings.Bookmarks)
	}
	if a.settings.Bookmarks[0] != "/movies" || a.settings.Bookmarks[1] != "/shows" {
		t.Fatalf("settings.Bookmarks = %v, want [/movies /shows]", a.settings.Bookmarks)
	}
}

// TestConvertFolderToLibPrefillsLibraryDialog checks that "转为本地媒体库"
// hands the current directory to the local library dialog.
func TestConvertFolderToLibPrefillsLibraryDialog(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	a.convertFolderToLib("/media/films")
	if !a.localLibState.AddOpen {
		t.Fatal("the local library dialog must open")
	}
	if a.localLibState.AddPath != "/media/films" {
		t.Fatalf("AddPath = %q, want /media/films", a.localLibState.AddPath)
	}
	if a.localLibState.AddName != "films" {
		t.Fatalf("AddName = %q, want films", a.localLibState.AddName)
	}
	if a.router.Path() != RouteLocalLib {
		t.Fatalf("path = %q, want %q", a.router.Path(), RouteLocalLib)
	}
}

// TestGatewayWrappingAndCrossSourceFailover verifies that remote PlaySources are routed
// through the in-process gateway and failures advance cross-source routeWalk while preserving resume position.
func TestGatewayWrappingAndCrossSourceFailover(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })
	a.startGateway()

	item1 := core.Item{Ref: core.ItemRef{Source: "fnos:s1", Kind: core.KindMovie, ID: "v1"}, Title: "沙丘", Playable: true}
	item2 := core.Item{Ref: core.ItemRef{Source: "alist:s2", Kind: core.KindMovie, ID: "/movies/dune.mp4"}, Title: "沙丘", Playable: true}

	// 1. Gateway wrapping replaces external URL with loopback proxy URL and strips raw Headers.
	src := &core.PlaySource{
		Ref:     item1.Ref,
		Title:   "沙丘",
		URL:     "https://nas.example.com/dune.mp4",
		Kind:    core.StreamMP4,
		Headers: map[string]string{"Authorization": "Bearer abc"},
	}
	a.wrapPlaySourceWithGateway(src, item1)
	if a.activeGatewayRouteID == "" || src.URL == "https://nas.example.com/dune.mp4" {
		t.Fatalf("expected gateway proxy URL, got url=%q route=%q", src.URL, a.activeGatewayRouteID)
	}
	if len(src.Headers) != 0 {
		t.Fatalf("expected raw headers cleared after gateway registration, got %v", src.Headers)
	}

	// 2. Cross-source routeWalk switches to alt source on failure and carries forward resume progress.
	a.altSources = []core.SourceHit{
		{SourceID: "fnos:s1", SourceName: "飞牛", Item: item1},
		{SourceID: "alist:s2", SourceName: "Alist", Item: item2},
	}
	a.beginRouteWalk(false)
	q := core.NewQueue([]core.Item{item1}, 0)
	sess := core.NewPlaybackSession()
	gen := sess.BeginResolve(q)
	sess.SetResolved(gen, &core.PlaySource{Ref: item1.Ref, Title: "沙丘", URL: "https://bad.example.com/1.mp4", Kind: core.StreamMP4})
	a.playerState.Session = sess
	a.playerState.Snap.Position = 95

	a.handlePlaybackFailure("connection reset")

	if a.routeWalk.hops != 1 {
		t.Fatalf("expected routeWalk hops=1, got %d", a.routeWalk.hops)
	}
	if got := a.history.ResumePosition(item2.Ref); got <= 0 {
		t.Fatalf("expected resume position forwarded to alt source, got %v", got)
	}
	if _, _, ok := a.sourceMemory.Preferred(core.WorkMemoryKey(item1)); ok {
		t.Fatal("failed playback must not promote preferred source")
	}
}

func TestIPTVEditFlowHeadless(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("#EXTM3U\n#EXTINF:-1 tvg-id=\"c1\" group-title=\"央视\",CCTV-1\nhttp://example.com/1.m3u8\n#EXTINF:-1 tvg-id=\"c2\" group-title=\"卫视\",湖南卫视\nhttp://example.com/2.m3u8\n"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	a.iptvMgr.SetSubscriptions([]iptv.Subscription{{
		ID:      "sub1",
		Name:    "测试订阅",
		URL:     srv.URL,
		Enabled: true,
	}})
	if err := a.iptvMgr.Refresh(context.Background()); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	a.syncIPTVListFromManager()
	if len(a.iptvList.Channels) != 2 {
		t.Fatalf("expected 2 channels, got %d", len(a.iptvList.Channels))
	}
	chID := a.iptvList.Channels[0].Ref.ID

	tt := ui.NewTester(a.view, 1180, 1280)
	if err := tt.Click("IPTV"); err != nil {
		t.Fatalf("click IPTV: %v", err)
	}
	tt.Advance(1e9)

	// 1. Toggle edit mode
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("click edit mode: %v", err)
	}
	tt.Advance(1e9)
	if !a.iptvList.ManageMode {
		t.Fatal("expected ManageMode=true after clicking iptv-edit-mode")
	}

	// 2. Click per-channel edit button (first card's "编辑" button)
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("click ch-edit: %v", err)
	}
	tt.Advance(1e9)
	if !a.iptvManage.ChannelModalOpen {
		t.Fatal("expected ChannelModalOpen=true after clicking ch-edit")
	}
	if a.iptvManage.ChannelID != chID {
		t.Fatalf("ChannelID = %q, want %q", a.iptvManage.ChannelID, chID)
	}

	// 3. Edit name & group and click save
	a.iptvManage.ChannelName = "央视一套-改"
	a.iptvManage.ChannelGroup = "精选"
	tt.Advance(1e9)
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click iptv-ch-save: %v", err)
	}
	tt.Advance(1e9)
	if a.iptvManage.ChannelModalOpen {
		t.Fatal("expected ChannelModalOpen=false after save")
	}
	if !tt.HasText("央视一套-改") {
		t.Fatalf("expected updated channel name in UI, texts=%v", tt.Texts())
	}

	// 4. Open group manager modal and verify it renders
	if err := tt.Click("分组"); err != nil {
		t.Fatalf("click 分组: %v", err)
	}
	tt.Advance(1e9)
	if !a.iptvManage.GroupsOpen || !tt.HasText("IPTV 分组管理") {
		t.Fatalf("expected IPTV 分组管理 modal open, texts=%v", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click 关闭: %v", err)
	}
	tt.Advance(1e9)
	if a.iptvManage.GroupsOpen {
		t.Fatal("expected GroupsOpen=false after close")
	}

	// 5. Open subscription manager modal and verify it renders
	if err := tt.Click("管理订阅"); err != nil {
		t.Fatalf("click 管理订阅: %v", err)
	}
	tt.Advance(1e9)
	if !a.iptvManage.SubsOpen || !tt.HasText("IPTV 上游订阅管理") {
		t.Fatalf("expected IPTV 上游订阅管理 modal open, texts=%v", tt.Texts())
	}
}

func TestOnlineLibModalAddAndEditHeadless(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	tt := ui.NewTester(a.view, 1180, 1280)
	if err := tt.Click("在线媒体库"); err != nil {
		t.Fatalf("click 在线媒体库: %v", err)
	}
	tt.Advance(1e9)

	// 1. Open add modal
	if err := tt.Click("接入媒体服务器"); err != nil {
		t.Fatalf("click 接入媒体服务器: %v", err)
	}
	tt.Advance(1e9)
	if !a.onlineLibState.ShowAdd || !tt.HasText("接入在线媒体服务器") {
		t.Fatalf("expected add modal open, texts=%v", tt.Texts())
	}

	// 2. Add WebDAV server via modal
	a.onlineLibState.NewKind = "webdav"
	a.onlineLibState.NewName = "家里NAS"
	a.onlineLibState.NewURL = "http://127.0.0.1:5244/dav"
	a.onlineLibState.NewUser = "admin"
	tt.Advance(1e9)
	if err := tt.Click("保存接入"); err != nil {
		t.Fatalf("click 保存接入: %v", err)
	}
	tt.Advance(1e9)
	if a.onlineLibState.ShowAdd || len(a.onlineLibs) != 1 || !tt.HasText("家里NAS") {
		t.Fatalf("expected server added, libs=%+v texts=%v", a.onlineLibs, tt.Texts())
	}

	// 3. Click edit on the server row
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("click 编辑: %v", err)
	}
	tt.Advance(1e9)
	if !a.onlineLibState.ShowAdd || a.onlineLibState.EditingID == "" || !tt.HasText("编辑在线媒体服务器") {
		t.Fatalf("expected edit modal open, state=%+v texts=%v", a.onlineLibState, tt.Texts())
	}

	// 4. Update name & URL and save
	a.onlineLibState.NewName = "客厅WebDAV"
	a.onlineLibState.NewURL = "http://127.0.0.1:5245/dav"
	tt.Advance(1e9)
	if err := tt.Click("保存修改"); err != nil {
		t.Fatalf("click 保存修改: %v", err)
	}
	tt.Advance(1e9)
	if a.onlineLibState.ShowAdd || a.onlineLibs[0].Name != "客厅WebDAV" || a.onlineLibs[0].BaseURL != "http://127.0.0.1:5245/dav" {
		t.Fatalf("expected updated server, libs=%+v", a.onlineLibs)
	}
	if !tt.HasText("客厅WebDAV") {
		t.Fatalf("expected updated name in UI, texts=%v", tt.Texts())
	}
}

func TestSettingsShortcutsMovedAndModalHeadless(t *testing.T) {
	dir := t.TempDir()
	a := NewApp("0.1.0-test", dir, filepath.Join(dir, "cache"), logx.Open("-"))
	t.Cleanup(func() { a.shutdown() })

	tt := ui.NewTester(a.view, 1180, 1280)
	if tt.HasText("快捷操作与键盘导航") {
		t.Fatal("expected home page not to show 快捷操作与键盘导航")
	}

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click 设置: %v", err)
	}
	tt.Advance(1e9)
	if !tt.HasText("快捷操作与键盘导航") || !tt.HasText("编辑快捷键") {
		t.Fatalf("expected shortcuts guide and 编辑快捷键 button in settings, texts=%v", tt.Texts())
	}
	if tt.HasText("播放快捷键设置") {
		t.Fatal("expected shortcuts editor modal to be closed initially")
	}

	if err := tt.Click("编辑快捷键"); err != nil {
		t.Fatalf("click 编辑快捷键: %v", err)
	}
	tt.Advance(1e9)
	if !a.shortcutsModalOpen || !tt.HasText("播放快捷键设置") || !tt.HasText("恢复默认") {
		t.Fatalf("expected shortcuts modal open, open=%v texts=%v", a.shortcutsModalOpen, tt.Texts())
	}
}
