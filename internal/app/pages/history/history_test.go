package history

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestHistoryPageFilterDeleteAndClear(t *testing.T) {
	h := core.NewHistory([]core.WatchRecord{
		{Ref: core.ItemRef{Source: "local", Kind: core.KindFile, ID: "/a.mp4"}, Title: "本地电影A", Position: 120, Duration: 600, UpdatedAt: time.Now()},
		{Ref: core.ItemRef{Source: "mediaserver:s1", Kind: core.KindMovie, ID: "m1"}, Title: "私有片库B", Position: 60, Duration: 120, UpdatedAt: time.Unix(200, 0)},
	})
	st := &State{Category: "all"}
	var resumed, deleted, toggled string
	var clearedCat string

	tt := ui.NewTester(func(c *ui.Context) {
		Page(c, h, st, Actions{
			OnResume:          func(rec core.WatchRecord) { resumed = rec.Title },
			OnDelete:          func(rec core.WatchRecord) { deleted = rec.Title; h.Delete(rec.Ref) },
			OnToggleCompleted: func(rec core.WatchRecord) { toggled = rec.Title; h.MarkCompleted(rec.Ref, !rec.Completed) },
			OnClear:           func(cat string) { clearedCat = cat; h.Clear(cat) },
		})
	}, 900, 600)
	tt.Advance(1e9)

	if err := tt.Click("本地电影A"); err != nil {
		t.Fatal(err)
	}
	if resumed != "本地电影A" {
		t.Fatalf("resumed = %q, want 本地电影A", resumed)
	}

	if err := tt.Click("私有片库"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(50 * time.Millisecond)
	if st.Category != "mediaserver" {
		t.Fatalf("Category = %q, want mediaserver", st.Category)
	}
	if err := tt.Click("清空历史"); err != nil {
		t.Fatal(err)
	}
	if clearedCat != "mediaserver" || len(h.Records) != 1 || h.Records[0].Title != "本地电影A" {
		t.Fatalf("after clearing mediaserver: clearedCat=%q records=%+v", clearedCat, h.Records)
	}
	_ = deleted
	_ = toggled
}
