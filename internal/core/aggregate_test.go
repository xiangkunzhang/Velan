package core

import (
	"context"
	"errors"
	"testing"
	"time"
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

func TestSearchCacheCooldownAndTTL(t *testing.T) {
	now := time.Unix(5000, 0)
	sc := NewSearchCache()
	sc.clock = func() time.Time { return now }

	badCalls, goodCalls := 0, 0
	adapters := []SearchAdapter{
		{
			SourceID: "bad",
			Search: func(_ context.Context, _ string) ([]Item, error) {
				badCalls++
				return nil, errors.New("down")
			},
		},
		{
			SourceID: "good",
			Search: func(_ context.Context, _ string) ([]Item, error) {
				goodCalls++
				return []Item{{Ref: ItemRef{Source: "good", ID: "1"}, Title: "测试片"}}, nil
			},
		},
	}

	w1 := AggregateSearchWithCache(context.Background(), "测试", adapters, sc)
	if len(w1) != 1 || badCalls != 1 || goodCalls != 1 {
		t.Fatalf("first run: works=%d bad=%d good=%d", len(w1), badCalls, goodCalls)
	}

	// Second call with same keyword hits cache (0 extra adapter calls).
	w2 := AggregateSearchWithCache(context.Background(), "测试", adapters, sc)
	if len(w2) != 1 || badCalls != 1 || goodCalls != 1 {
		t.Fatalf("cache hit expected 0 extra calls: bad=%d good=%d", badCalls, goodCalls)
	}

	// Different keyword within 30s skips cooled-down "bad" source.
	now = now.Add(10 * time.Second)
	_ = AggregateSearchWithCache(context.Background(), "另一个", adapters, sc)
	if badCalls != 1 || goodCalls != 2 {
		t.Fatalf("expected bad source skipped on cooldown: bad=%d good=%d", badCalls, goodCalls)
	}

	// After 31s cooldown expires, "bad" is probed again.
	now = now.Add(21 * time.Second)
	_ = AggregateSearchWithCache(context.Background(), "第三个", adapters, sc)
	if badCalls != 2 || goodCalls != 3 {
		t.Fatalf("expected bad source retried after cooldown: bad=%d good=%d", badCalls, goodCalls)
	}
}
