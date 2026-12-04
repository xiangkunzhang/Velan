package core

import (
	"context"
	"sync"
	"time"
)

// HealthStatus represents the live reachability state of a configured media source.
type HealthStatus uint8

const (
	HealthUnknown HealthStatus = iota
	HealthProbing
	HealthOnline
	HealthWarn
	HealthOffline
)

// SourceCategory identifies the kind of media source shown in the Home Source Matrix.
type SourceCategory string

const (
	SourceLocalLib SourceCategory = "local_lib"
	SourceEmby     SourceCategory = "emby"
	SourceJellyfin SourceCategory = "jellyfin"
	SourceFnOS     SourceCategory = "fnos"
	SourceAlist    SourceCategory = "alist"
	SourceWebDAV   SourceCategory = "webdav"
	SourceIPTV     SourceCategory = "iptv"
)

// SourceCard represents a user-configured media source and its latest health probe.
type SourceCard struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Category  SourceCategory `json:"category"`
	Endpoint  string         `json:"endpoint"`
	Status    HealthStatus   `json:"status"`
	LatencyMs int64          `json:"latencyMs,omitempty"`
	Error     string         `json:"error,omitempty"`
	CheckedAt time.Time      `json:"checkedAt,omitempty"`
}

// ProbeFunc checks a single SourceCard and returns its round-trip latency.
type ProbeFunc func(ctx context.Context, card SourceCard) (time.Duration, error)

// SourceRegistry manages registered media sources and concurrent health probing.
type SourceRegistry struct {
	mu      sync.RWMutex
	sources []SourceCard
}

// NewSourceRegistry creates an empty SourceRegistry.
func NewSourceRegistry() *SourceRegistry {
	return &SourceRegistry{}
}

// SetSources replaces the list of registered source cards.
func (r *SourceRegistry) SetSources(cards []SourceCard) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sources = make([]SourceCard, len(cards))
	copy(r.sources, cards)
}

// List returns a snapshot of all registered source cards.
func (r *SourceRegistry) List() []SourceCard {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]SourceCard, len(r.sources))
	copy(out, r.sources)
	return out
}

// ProbeAll concurrently probes all registered sources with per-source timeout
// (default 2s) and updates their health status and latency in-place.
func (r *SourceRegistry) ProbeAll(ctx context.Context, timeout time.Duration, probe ProbeFunc) []SourceCard {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	r.mu.Lock()
	cards := make([]SourceCard, len(r.sources))
	for i := range r.sources {
		r.sources[i].Status = HealthProbing
		cards[i] = r.sources[i]
	}
	r.mu.Unlock()

	if len(cards) == 0 || probe == nil {
		return cards
	}

	results := make([]SourceCard, len(cards))
	var wg sync.WaitGroup
	for i, card := range cards {
		wg.Add(1)
		go func(idx int, c SourceCard) {
			defer wg.Done()
			pCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			lat, err := probe(pCtx, c)
			c.CheckedAt = time.Now().UTC()
			if err != nil {
				c.Status = HealthOffline
				c.Error = err.Error()
				c.LatencyMs = 0
			} else {
				c.Error = ""
				c.LatencyMs = lat.Milliseconds()
				if lat > 800*time.Millisecond {
					c.Status = HealthWarn
				} else {
					c.Status = HealthOnline
				}
			}
			results[idx] = c
		}(i, card)
	}
	wg.Wait()

	r.mu.Lock()
	// Merge back by ID in case SetSources was called concurrently.
	byID := make(map[string]SourceCard, len(results))
	for _, res := range results {
		byID[res.ID] = res
	}
	for i := range r.sources {
		if updated, ok := byID[r.sources[i].ID]; ok {
			r.sources[i] = updated
		}
	}
	out := make([]SourceCard, len(r.sources))
	copy(out, r.sources)
	r.mu.Unlock()

	return out
}
