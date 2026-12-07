package core

import (
	"context"
	"strings"
	"sync"
	"unicode"
)

// SourceHit represents a single matching item from one media source.
type SourceHit struct {
	SourceID   string `json:"sourceId"`
	SourceName string `json:"sourceName"`
	Badge      string `json:"badge"`
	Item       Item   `json:"item"`
}

// AggregatedWork groups hits for the same title across multiple sources.
type AggregatedWork struct {
	Key      string      `json:"key"`
	Title    string      `json:"title"`
	Poster   string      `json:"poster,omitempty"`
	Overview string      `json:"overview,omitempty"`
	Kind     Kind        `json:"kind"`
	Hits     []SourceHit `json:"hits"`
}

// SearchAdapter executes a keyword search against a single media source.
type SearchAdapter struct {
	SourceID   string
	SourceName string
	Badge      string
	Search     func(ctx context.Context, keyword string) ([]Item, error)
}

// NormalizeWorkTitle normalizes a media title for cross-source deduplication.
func NormalizeWorkTitle(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// AggregateSearch concurrently queries all adapters (bounded by SearchInteractiveLimit)
// and merges same-title works.
func AggregateSearch(ctx context.Context, keyword string, adapters []SearchAdapter) []AggregatedWork {
	return AggregateSearchWithCache(ctx, keyword, adapters, nil)
}

// AggregateSearchWithCache runs bounded concurrent searches while skipping sources
// on cooldown and recording per-source outcomes in cache when non-nil.
func AggregateSearchWithCache(ctx context.Context, keyword string, adapters []SearchAdapter, cache *SearchCache) []AggregatedWork {
	kw := strings.TrimSpace(keyword)
	if kw == "" || len(adapters) == 0 {
		return nil
	}
	if cache != nil {
		if hit, ok := cache.Get(kw); ok {
			return hit
		}
	}

	scopedCtx, cancel := WithCancelScope(ctx)
	defer cancel()

	type adapterRes struct {
		adapter SearchAdapter
		items   []Item
	}
	results := make([]adapterRes, len(adapters))
	var wg sync.WaitGroup
	for i, ad := range adapters {
		if ad.Search == nil {
			continue
		}
		if cache != nil && cache.IsSourceOnCooldown(ad.SourceID) {
			continue
		}
		wg.Add(1)
		go func(idx int, a SearchAdapter) {
			defer wg.Done()
			release, err := acquireSearchSlot(scopedCtx, interactiveSearchSlots)
			if err != nil {
				return
			}
			defer release()

			items, err := a.Search(scopedCtx, kw)
			if err != nil {
				if cache != nil && scopedCtx.Err() == nil {
					cache.MarkSourceFailed(a.SourceID)
				}
				return
			}
			if cache != nil {
				cache.ClearSourceFailure(a.SourceID)
			}
			results[idx] = adapterRes{adapter: a, items: items}
		}(i, ad)
	}
	wg.Wait()

	var order []string
	byKey := make(map[string]*AggregatedWork)

	for _, res := range results {
		for _, it := range res.items {
			key := NormalizeWorkTitle(it.Title)
			if key == "" {
				key = it.Ref.Source + ":" + it.Ref.ID
			}
			hit := SourceHit{
				SourceID:   res.adapter.SourceID,
				SourceName: res.adapter.SourceName,
				Badge:      res.adapter.Badge,
				Item:       it,
			}
			if w, ok := byKey[key]; ok {
				w.Hits = append(w.Hits, hit)
				if w.Poster == "" && it.Poster != "" {
					w.Poster = it.Poster
				}
				if w.Overview == "" && it.Overview != "" {
					w.Overview = it.Overview
				}
				continue
			}
			order = append(order, key)
			byKey[key] = &AggregatedWork{
				Key:      key,
				Title:    it.Title,
				Poster:   it.Poster,
				Overview: it.Overview,
				Kind:     it.Ref.Kind,
				Hits:     []SourceHit{hit},
			}
		}
	}

	out := make([]AggregatedWork, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	if cache != nil && scopedCtx.Err() == nil && len(out) > 0 {
		cache.Set(kw, out)
	}
	return out
}
