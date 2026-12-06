package list

import (
	"testing"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestPosterGridAppendPageResetsStaleSubFilter(t *testing.T) {
	pg := &PosterGridState{
		SourceID:  "online:hongguo",
		Mode:      "rank",
		Category:  "comic_series_rank",
		SubFilter: "ranklist_hot_sc", // stale board ID from "all"
	}
	pg.AppendPage(core.Page{
		Items: []core.Item{{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "1"}, Title: "漫剧A"}},
		SubFilters: []core.Section{
			{ID: "comic_series_hot_rank", Label: "推荐榜"},
			{ID: "comic_series_hot_play", Label: "热播榜"},
		},
	})
	if pg.SubFilter != "comic_series_hot_rank" {
		t.Fatalf("SubFilter = %q, want comic_series_hot_rank", pg.SubFilter)
	}
}

func TestFormatReleaseDateLabelAndDefaultToday(t *testing.T) {
	now := time.Date(2026, 12, 1, 16, 30, 0, 0, shanghaiZone)
	cases := map[string]string{
		"20261129": "11月29日",
		"20261130": "昨天",
		"20261201": "今天",
		"20261202": "明天",
		"20261203": "12月3日",
	}
	for in, want := range cases {
		if got := formatReleaseDateLabel(in, now); got != want {
			t.Fatalf("formatReleaseDateLabel(%q) = %q, want %q", in, got, want)
		}
	}

	pg := &PosterGridState{SourceID: "online:hongguo", Mode: "new"}
	today := shanghaiNow(time.Now()).Format("20060102")
	yesterday := shanghaiNow(time.Now()).AddDate(0, 0, -1).Format("20060102")
	pg.AppendPage(core.Page{
		Items: []core.Item{{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "1"}, Title: "新剧"}},
		Dates: []string{yesterday, today},
	})
	if pg.SelectedDate != today {
		t.Fatalf("SelectedDate = %q, want today %q", pg.SelectedDate, today)
	}
}

func TestPosterGridStaleSWRReplacement(t *testing.T) {
	pg := &PosterGridState{
		SourceID: "online:hongguo",
		Mode:     "recommend",
		Items:    []core.Item{{Ref: core.ItemRef{Source: "online:hongguo", ID: "stale-1"}, Title: "旧缓存"}},
		Stale:    true,
	}
	pg.AppendPage(core.Page{
		Items: []core.Item{{Ref: core.ItemRef{Source: "online:hongguo", ID: "fresh-1"}, Title: "新数据"}},
	})
	if pg.Stale {
		t.Fatalf("expected Stale=false after AppendPage")
	}
	if len(pg.Items) != 1 || pg.Items[0].Ref.ID != "fresh-1" {
		t.Fatalf("Items = %+v, want only fresh-1", pg.Items)
	}
}
