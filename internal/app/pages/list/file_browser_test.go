package list

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestFileBrowserBookmarkPinAndUnpin(t *testing.T) {
	st := &FileBrowserState{}
	if st.HasBookmark("/movies") {
		t.Fatal("empty state must not have a bookmark")
	}
	if !st.PinBookmark("/movies") {
		t.Fatal("PinBookmark(/movies) = false, want true")
	}
	if st.PinBookmark("/movies") {
		t.Fatal("pinning the same directory twice must be a no-op")
	}
	if !st.HasBookmark("/movies") {
		t.Fatal("HasBookmark(/movies) = false after pinning")
	}
	st.PinBookmark("/shows")
	if len(st.Bookmarks) != 2 {
		t.Fatalf("Bookmarks = %v, want 2 entries", st.Bookmarks)
	}
	if !st.UnpinBookmark("/movies") {
		t.Fatal("UnpinBookmark(/movies) = false, want true")
	}
	if st.UnpinBookmark("/movies") {
		t.Fatal("unpinning a missing bookmark must report false")
	}
	if len(st.Bookmarks) != 1 || st.Bookmarks[0] != "/shows" {
		t.Fatalf("Bookmarks = %v, want [/shows]", st.Bookmarks)
	}
	if st.PinBookmark("") {
		t.Fatal("an empty directory must not be pinnable")
	}
}

func TestFileBrowserQueueAddAndRemove(t *testing.T) {
	st := &FileBrowserState{}
	movie := core.Item{
		Ref:   core.ItemRef{Source: "local", Kind: core.KindFile, ID: "/movies/a.mkv"},
		Title: "a.mkv",
	}
	show := core.Item{
		Ref:   core.ItemRef{Source: "local", Kind: core.KindEpisode, ID: "/tv/b.mp4"},
		Title: "b.mp4",
	}
	if !st.AddToQueue(movie) {
		t.Fatal("AddToQueue(movie) = false, want true")
	}
	if st.AddToQueue(movie) {
		t.Fatal("the same file must not enter the queue twice")
	}
	if !st.AddToQueue(show) {
		t.Fatal("AddToQueue(show) = false, want true")
	}
	if len(st.Queue) != 2 {
		t.Fatalf("Queue has %d entries, want 2", len(st.Queue))
	}
	// The queue rows are keyed by the item identity, so two entries sharing a
	// key would abort MyGo's tester.
	if queueKey(st.Queue[0]) == queueKey(st.Queue[1]) {
		t.Fatal("queue entries must have distinct keys")
	}
	if !st.RemoveFromQueue(movie.Ref) {
		t.Fatal("RemoveFromQueue(movie) = false, want true")
	}
	if st.RemoveFromQueue(movie.Ref) {
		t.Fatal("removing a missing entry must report false")
	}
	if len(st.Queue) != 1 || st.Queue[0].Ref.ID != show.Ref.ID {
		t.Fatalf("Queue = %+v, want only the show entry", st.Queue)
	}
}

func TestFileBrowserPageBookmarksAndQueue(t *testing.T) {
	st := &FileBrowserState{
		CurrentDir: "/movies",
		PathInput:  "/movies",
		Items: []core.Item{{
			Ref:      core.ItemRef{Source: "local", Kind: core.KindFile, ID: "/movies/a.mkv"},
			Title:    "a.mkv",
			Playable: true,
		}},
		ShowQueue: true,
	}
	var saved []string
	var converted string
	act := FileBrowserActions{
		OnNavigateDir:   func(dir string) {},
		OnSaveBookmarks: func(b []string) { saved = append([]string(nil), b...) },
		OnConvertToLib:  func(dir string) { converted = dir },
		OnPlayFile:      func(core.Item) {},
	}

	tt := ui.NewTester(func(c *ui.Context) {
		FileBrowserPage(c, st, act)
	}, 1180, 740)

	if !tt.HasText("快捷书签") {
		t.Fatalf("bookmark pane missing: %v", tt.Texts())
	}
	if !tt.HasText("临时播放队列") {
		t.Fatalf("queue pane missing: %v", tt.Texts())
	}
	if !tt.HasText("转为本地媒体库") {
		t.Fatalf("convert-to-library button missing: %v", tt.Texts())
	}
	if !tt.HasText("a.mkv") {
		t.Fatalf("file row missing: %v", tt.Texts())
	}

	// Pinning the current directory persists the bookmarks.
	if err := tt.Click("+ 固定当前目录"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if len(st.Bookmarks) != 1 || st.Bookmarks[0] != "/movies" {
		t.Fatalf("Bookmarks = %v, want [/movies]", st.Bookmarks)
	}
	if len(saved) != 1 || saved[0] != "/movies" {
		t.Fatalf("saved bookmarks = %v, want [/movies]", saved)
	}
	if !tt.HasText("movies") {
		t.Fatalf("pinned bookmark row missing: %v", tt.Texts())
	}

	// Converting to a library hands the current directory to the shell.
	if err := tt.Click("转为本地媒体库"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if converted != "/movies" {
		t.Fatalf("converted dir = %q, want /movies", converted)
	}

	// The queue button adds the file to the temporary queue.
	if err := tt.Click("+ 队列"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if len(st.Queue) != 1 {
		t.Fatalf("Queue has %d entries, want 1", len(st.Queue))
	}
}

func TestFileBrowserPageBookmarkClickNavigates(t *testing.T) {
	st := &FileBrowserState{
		CurrentDir: "/movies",
		PathInput:  "/movies",
		Bookmarks:  []string{"/shows"},
	}
	var navigated string
	act := FileBrowserActions{
		OnNavigateDir: func(dir string) { navigated = dir },
	}
	tt := ui.NewTester(func(c *ui.Context) {
		FileBrowserPage(c, st, act)
	}, 1180, 740)
	if !tt.HasText("shows") {
		t.Fatalf("bookmark row missing: %v", tt.Texts())
	}
	if err := tt.Click("shows"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if navigated != "/shows" {
		t.Fatalf("navigated = %q, want /shows", navigated)
	}
}

func TestPosterGridCategoryFilter(t *testing.T) {
	items := []core.Item{
		{Ref: core.ItemRef{Source: "s", Kind: core.KindSeries, ID: "1"}, Title: "剧集"},
		{Ref: core.ItemRef{Source: "s", Kind: core.KindMovie, ID: "2"}, Title: "电影"},
		{Ref: core.ItemRef{Source: "s", Kind: core.KindChannel, ID: "3"}, Title: "频道"},
		{Ref: core.ItemRef{Source: "s", Kind: core.KindLiveRoom, ID: "4"}, Title: "直播间"},
		{Ref: core.ItemRef{Source: "s", Kind: core.KindFolder, ID: "5"}, Title: "目录"},
	}
	cases := map[string]int{
		"":       5,
		"vod":    2,
		"live":   2,
		"folder": 1,
	}
	for category, want := range cases {
		got := FilterByCategory(items, category)
		if len(got) != want {
			t.Fatalf("FilterByCategory(%q) kept %d items, want %d", category, len(got), want)
		}
		for _, it := range got {
			if !MatchesCategory(it, category) {
				t.Fatalf("FilterByCategory(%q) kept %q, which is not in the category", category, it.Title)
			}
		}
	}
}

func TestPosterGridCategoryChipsRender(t *testing.T) {
	pg := &PosterGridState{
		SourceID:           "favorites",
		Title:              "我的收藏",
		Started:            true,
		ShowCategoryFilter: true,
		Items: []core.Item{
			{Ref: core.ItemRef{Source: "s", Kind: core.KindSeries, ID: "1"}, Title: "剧集A"},
			{Ref: core.ItemRef{Source: "s", Kind: core.KindChannel, ID: "2"}, Title: "频道B"},
		},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		PosterGridPage(c, pg, nil, PosterGridActions{})
	}, 1180, 740)
	for _, tab := range PosterFilterTabs {
		if !tt.HasText(tab.Label) {
			t.Fatalf("category chip %q missing: %v", tab.Label, tt.Texts())
		}
	}
}
