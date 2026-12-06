package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/detail"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/engine/mpv"
	"github.com/xiangkunzhang/Velan/internal/infra/logx"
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

	tt := ui.NewTester(a.view, 1180, 740)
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

	tt := ui.NewTester(a.view, 1180, 740)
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

	tt := ui.NewTester(a.view, 1180, 740)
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

	tt := ui.NewTester(a.view, 1180, 740)
	if !tt.HasText("在线媒体库") {
		t.Fatalf("home/sidebar missing 在线媒体库: %v", tt.Texts())
	}

	if err := tt.Click("在线媒体库"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if a.router.Path() != RouteOnlineLib || !tt.HasText("fnOS · Alist · WebDAV") {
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
