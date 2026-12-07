package core

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// SearchInteractiveLimit bounds foreground search fan-out concurrency.
	SearchInteractiveLimit = 8
	// SearchBackgroundLimit bounds background scan concurrency.
	SearchBackgroundLimit = 4

	searchCacheTTL      = 10 * time.Minute
	searchSourceCooldown = 30 * time.Second
	searchCacheMaxItems = 256
)

var (
	interactiveSearchSlots = make(chan struct{}, SearchInteractiveLimit)
	backgroundSearchSlots  = make(chan struct{}, SearchBackgroundLimit)
)

type cancelScopeKey struct{}

type cancelScope struct {
	parent   *cancelScope
	canceled atomic.Bool
}

func (s *cancelScope) isCanceled() bool {
	for cur := s; cur != nil; cur = cur.parent {
		if cur.canceled.Load() {
			return true
		}
	}
	return false
}

// WithCancelScope returns a cancellable context that marks the scope canceled
// atomically before propagating cancellation so slots released by canceled
// workers are never acquired by sibling workers in the same scope.
func WithCancelScope(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	prev, _ := parent.Value(cancelScopeKey{}).(*cancelScope)
	scope := &cancelScope{parent: prev}
	ctx, cancel := context.WithCancel(context.WithValue(parent, cancelScopeKey{}, scope))
	return ctx, func() {
		scope.canceled.Store(true)
		cancel()
	}
}

func scopeErr(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if scope, _ := ctx.Value(cancelScopeKey{}).(*cancelScope); scope != nil && scope.isCanceled() {
		return context.Canceled
	}
	return nil
}

func acquireSearchSlot(ctx context.Context, slots chan struct{}) (func(), error) {
	if err := scopeErr(ctx); err != nil {
		return nil, err
	}
	select {
	case slots <- struct{}{}:
		if err := scopeErr(ctx); err != nil {
			<-slots
			return nil, err
		}
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, scopeErr(ctx)
	}
}

type cachedSearchEntry struct {
	works   []AggregatedWork
	expires time.Time
	touched time.Time
}

// SearchCache provides bounded in-memory search result caching and per-source
// failure cooldowns. Replace or Reset on manual refresh to prevent stale fills.
type SearchCache struct {
	mu       sync.Mutex
	entries  map[string]cachedSearchEntry
	cooldown map[string]time.Time
	clock    func() time.Time
}

// NewSearchCache creates a SearchCache ready for concurrent use.
func NewSearchCache() *SearchCache {
	return &SearchCache{
		entries:  make(map[string]cachedSearchEntry),
		cooldown: make(map[string]time.Time),
	}
}

func (c *SearchCache) now() time.Time {
	if c != nil && c.clock != nil {
		return c.clock()
	}
	return time.Now()
}

func normalizeCacheKeyword(kw string) string {
	return strings.ToLower(strings.TrimSpace(kw))
}

// Get returns cached aggregated works for kw if present and unexpired.
func (c *SearchCache) Get(kw string) ([]AggregatedWork, bool) {
	if c == nil {
		return nil, false
	}
	key := normalizeCacheKeyword(kw)
	if key == "" {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	ent, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if !now.Before(ent.expires) {
		delete(c.entries, key)
		return nil, false
	}
	ent.touched = now
	c.entries[key] = ent
	return append([]AggregatedWork(nil), ent.works...), true
}

// Set caches aggregated works for kw up to searchCacheTTL.
func (c *SearchCache) Set(kw string, works []AggregatedWork) {
	if c == nil {
		return
	}
	key := normalizeCacheKeyword(kw)
	if key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if c.entries == nil {
		c.entries = make(map[string]cachedSearchEntry)
	}
	if len(c.entries) >= searchCacheMaxItems {
		var oldestKey string
		var oldestAt time.Time
		for k, v := range c.entries {
			if oldestKey == "" || v.touched.Before(oldestAt) {
				oldestKey = k
				oldestAt = v.touched
			}
		}
		if oldestKey != "" {
			delete(c.entries, oldestKey)
		}
	}
	c.entries[key] = cachedSearchEntry{
		works:   append([]AggregatedWork(nil), works...),
		expires: now.Add(searchCacheTTL),
		touched: now,
	}
}

// IsSourceOnCooldown reports whether sourceID failed within the last 30s.
func (c *SearchCache) IsSourceOnCooldown(sourceID string) bool {
	if c == nil || sourceID == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	until, ok := c.cooldown[sourceID]
	if !ok {
		return false
	}
	if !c.now().Before(until) {
		delete(c.cooldown, sourceID)
		return false
	}
	return true
}

// MarkSourceFailed puts sourceID into a 30s cooldown window.
func (c *SearchCache) MarkSourceFailed(sourceID string) {
	if c == nil || sourceID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cooldown == nil {
		c.cooldown = make(map[string]time.Time)
	}
	c.cooldown[sourceID] = c.now().Add(searchSourceCooldown)
}

// ClearSourceFailure clears any active cooldown for sourceID.
func (c *SearchCache) ClearSourceFailure(sourceID string) {
	if c == nil || sourceID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.cooldown, sourceID)
}
