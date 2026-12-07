package core

import (
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// SourceMemoryLimit bounds persisted per-work source health entries.
	SourceMemoryLimit = 200
	// sourceUnhealthyCooldown suppresses a consecutively failing source/line temporarily.
	sourceUnhealthyCooldown = 10 * time.Minute
)

// SourceHealthRecord tracks real playback outcomes (never expiring URLs).
type SourceHealthRecord struct {
	Successes           int       `json:"successes,omitempty"`
	Failures            int       `json:"failures,omitempty"`
	ConsecutiveFailures int       `json:"consecutiveFailures,omitempty"`
	LastStartMS         int64     `json:"lastStartMs,omitempty"`
	LastSuccess         time.Time `json:"lastSuccess,omitempty"`
	LastFailure         time.Time `json:"lastFailure,omitempty"`
}

// SourceMemoryEntry stores preferred source/line and per-source health stats for one work.
type SourceMemoryEntry struct {
	PreferredSourceID string                        `json:"preferredSourceId,omitempty"`
	PreferredLine     string                        `json:"preferredLine,omitempty"`
	Records           map[string]SourceHealthRecord `json:"records,omitempty"`
	UpdatedAt         time.Time                     `json:"updatedAt"`
}

// SourceMemory separates "resolve succeeded" from "actual video playback succeeded"
// so dead links never overwrite a known-working source.
type SourceMemory struct {
	mu      sync.RWMutex
	entries map[string]SourceMemoryEntry
}

// NewSourceMemory creates a SourceMemory preloaded from persisted entries.
func NewSourceMemory(initial map[string]SourceMemoryEntry) *SourceMemory {
	m := &SourceMemory{
		entries: make(map[string]SourceMemoryEntry, len(initial)),
	}
	for k, v := range initial {
		if k != "" {
			m.entries[k] = v
		}
	}
	return m
}

func sourceRecordKey(sourceID, lineLabel string) string {
	return sourceID + "\x00" + lineLabel
}

// WorkMemoryKey normalizes a work key from an Item (series title or source+id).
func WorkMemoryKey(it Item) string {
	if t := NormalizeWorkTitle(it.Extra["seriesTitle"]); t != "" {
		return "title:" + t
	}
	if t := NormalizeWorkTitle(it.Title); t != "" && it.Ref.Kind != KindEpisode {
		return "title:" + t
	}
	if it.Ref.Source != "" && it.Ref.ID != "" {
		return "ref:" + it.Ref.Source + ":" + it.Ref.ID
	}
	return strings.TrimSpace(it.Title)
}

// RecordSuccess marks a source/line as actually producing playback frames.
func (m *SourceMemory) RecordSuccess(workKey, sourceID, lineLabel string, startElapsed time.Duration, now time.Time) {
	if workKey == "" || sourceID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	entry := m.entries[workKey]
	if entry.Records == nil {
		entry.Records = make(map[string]SourceHealthRecord)
	}
	rk := sourceRecordKey(sourceID, lineLabel)
	rec := entry.Records[rk]
	rec.Successes++
	rec.ConsecutiveFailures = 0
	rec.LastSuccess = now
	if startElapsed > 0 {
		rec.LastStartMS = startElapsed.Milliseconds()
	}
	entry.Records[rk] = rec
	entry.PreferredSourceID = sourceID
	entry.PreferredLine = lineLabel
	entry.UpdatedAt = now
	m.entries[workKey] = entry
	m.trimLocked()
}

// RecordFailure records a playback or stall failure without promoting the source.
func (m *SourceMemory) RecordFailure(workKey, sourceID, lineLabel string, now time.Time) {
	if workKey == "" || sourceID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	entry := m.entries[workKey]
	if entry.Records == nil {
		entry.Records = make(map[string]SourceHealthRecord)
	}
	rk := sourceRecordKey(sourceID, lineLabel)
	rec := entry.Records[rk]
	rec.Failures++
	rec.ConsecutiveFailures++
	rec.LastFailure = now
	entry.Records[rk] = rec
	entry.UpdatedAt = now
	m.entries[workKey] = entry
	m.trimLocked()
}

// Preferred returns the last source/line that actually produced playback for workKey.
func (m *SourceMemory) Preferred(workKey string) (sourceID, lineLabel string, ok bool) {
	if workKey == "" {
		return "", "", false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	entry, exists := m.entries[workKey]
	if !exists || entry.PreferredSourceID == "" {
		return "", "", false
	}
	return entry.PreferredSourceID, entry.PreferredLine, true
}

// IsHealthy reports false when sourceID+lineLabel has >=3 consecutive failures recently.
func (m *SourceMemory) IsHealthy(workKey, sourceID, lineLabel string, now time.Time) bool {
	if workKey == "" || sourceID == "" {
		return true
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	entry, ok := m.entries[workKey]
	if !ok {
		return true
	}
	rec, ok := entry.Records[sourceRecordKey(sourceID, lineLabel)]
	if !ok || rec.ConsecutiveFailures < 3 {
		return true
	}
	return now.Sub(rec.LastFailure) > sourceUnhealthyCooldown
}

// Snapshot returns a copy of entries suitable for JSON persistence.
func (m *SourceMemory) Snapshot() map[string]SourceMemoryEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]SourceMemoryEntry, len(m.entries))
	for k, v := range m.entries {
		recs := make(map[string]SourceHealthRecord, len(v.Records))
		for rk, rv := range v.Records {
			recs[rk] = rv
		}
		v.Records = recs
		out[k] = v
	}
	return out
}

func (m *SourceMemory) trimLocked() {
	if len(m.entries) <= SourceMemoryLimit {
		return
	}
	type kv struct {
		key string
		at  time.Time
	}
	items := make([]kv, 0, len(m.entries))
	for k, v := range m.entries {
		items = append(items, kv{key: k, at: v.UpdatedAt})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].at.After(items[j].at)
	})
	for _, it := range items[SourceMemoryLimit:] {
		delete(m.entries, it.key)
	}
}
