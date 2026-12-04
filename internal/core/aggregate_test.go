package core

import (
	"context"
	"errors"
	"testing"
)

func TestAggregateSearchMergesSameTitle(t *testing.T) {
	adapters := []SearchAdapter{
		{
			SourceID:   "emby:1",
			SourceName: "主力Emby",
			Badge:      "Emby · 4K",
			Search: func(_ context.Context, kw string) ([]Item, error) {
				return []Item{
					{Ref: ItemRef{Source: "emby:1", Kind: KindMovie, ID: "e1"}, Title: "沙丘 (Dune)", Poster: "p1.jpg", Playable: true},
				}, nil
			},
		},
		{
			SourceID:   "fnos:1",
			SourceName: "飞牛NAS",
			Badge:      "飞牛NAS · 1080P",
			Search: func(_ context.Context, kw string) ([]Item, error) {
				return []Item{
					{Ref: ItemRef{Source: "fnos:1", Kind: KindMovie, ID: "f1"}, Title: "沙丘 Dune", Playable: true},
					{Ref: ItemRef{Source: "fnos:1", Kind: KindSeries, ID: "f2"}, Title: "三体", Playable: true},
				}, nil
			},
		},
		{
			SourceID:   "broken",
			SourceName: "Offline",
			Badge:      "Offline",
			Search: func(_ context.Context, _ string) ([]Item, error) {
				return nil, errors.New("timeout")
			},
		},
	}

	works := AggregateSearch(context.Background(), "沙丘", adapters)
	if len(works) != 2 {
		t.Fatalf("expected 2 merged works, got %d: %+v", len(works), works)
	}
	if len(works[0].Hits) != 2 {
		t.Fatalf("expected 2 hits for 沙丘, got %d: %+v", len(works[0].Hits), works[0].Hits)
	}
	if works[0].Hits[0].Badge != "Emby · 4K" || works[0].Hits[1].Badge != "飞牛NAS · 1080P" {
		t.Fatalf("unexpected hit badges: %+v", works[0].Hits)
	}
}
