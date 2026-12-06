package mediaserver

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
)

func TestMediaServerPageTabsAndOpen(t *testing.T) {
	st := &State{
		Server: jfemby.ServerConfig{ID: "s1", Name: "NAS Jellyfin", Type: jfemby.ServerJellyfin},
		Views: []jfemby.BaseItemDto{
			{ID: "v1", Name: "电影", CollectionType: "movies"},
		},
		ActiveTab: "resume",
		Items: []core.Item{
			{Ref: core.ItemRef{Source: "mediaserver:s1", Kind: core.KindMovie, ID: "m1"}, Title: "沙丘2", Playable: true},
		},
	}
	var selectedTab, openedID string
	tt := ui.NewTester(func(c *ui.Context) {
		Page(c, st, nil, Actions{
			OnSelectTab: func(tabID string) { selectedTab = tabID },
			OnOpenItem:  func(it core.Item) { openedID = it.Ref.ID },
		})
	}, 960, 640)
	tt.Advance(1e9)

	if err := tt.Click("电影"); err != nil {
		t.Fatal(err)
	}
	if selectedTab != "v1" {
		t.Fatalf("selectedTab = %q, want v1", selectedTab)
	}
	if err := tt.Click("沙丘2"); err != nil {
		t.Fatal(err)
	}
	if openedID != "m1" {
		t.Fatalf("openedID = %q, want m1", openedID)
	}
}

func TestMediaServerPopLastFolderDoesNotPanic(t *testing.T) {
	st := &State{
		Server:      jfemby.ServerConfig{ID: "s1", Name: "Emby", Type: jfemby.ServerEmby},
		FolderStack: []core.Item{{Ref: core.ItemRef{ID: "f1"}, Title: "音乐专辑"}},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		Page(c, st, nil, Actions{
			OnPopFolder: func() { st.FolderStack = nil },
		})
	}, 960, 640)
	tt.Advance(1e9)

	if err := tt.Click("返回上级"); err != nil {
		t.Fatal(err)
	}
	if len(st.FolderStack) != 0 {
		t.Fatalf("FolderStack = %+v, want empty", st.FolderStack)
	}
}
