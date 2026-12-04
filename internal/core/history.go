package core

import (
	"strings"
	"time"
)

// WatchRecord tracks playback progress for a media item (max 500 entries, most recent first).
type WatchRecord struct {
	Ref       ItemRef   `json:"ref"`
	SeriesID  string    `json:"seriesId,omitempty"`
	Episode   int       `json:"episode,omitempty"`
	Title     string    `json:"title"`
	Poster    string    `json:"poster,omitempty"`
	Position  float64   `json:"position"` // seconds
	Duration  float64   `json:"duration"` // seconds
	Completed bool      `json:"completed,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const maxHistoryEntries = 500

// History manages recently watched items in memory (main-thread owned).
type History struct {
	Records []WatchRecord
}

func NewHistory(initial []WatchRecord) *History {
	out := make([]WatchRecord, 0, min(len(initial), maxHistoryEntries))
	for _, r := range initial {
		if r.Ref.ID == "" {
			continue
		}
		dup := false
		for _, kept := range out {
			if sameSeriesOrItem(kept, r) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, r)
			if len(out) >= maxHistoryEntries {
				break
			}
		}
	}
	return &History{Records: out}
}

func sameSeriesOrItem(a, b WatchRecord) bool {
	if a.Ref == b.Ref {
		return true
	}
	return a.SeriesID != "" && a.SeriesID == b.SeriesID && a.Ref.Source == b.Ref.Source
}

// Record inserts or updates a watch record, moving it to the front.
// For series episodes (SeriesID != ""), older records of the same series are
// replaced so "最近观看" keeps one entry per series.
func (h *History) Record(rec WatchRecord) {
	if rec.Ref.ID == "" {
		return
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = time.Now()
	}
	if rec.Duration > 0 && rec.Position/rec.Duration >= 0.95 {
		rec.Completed = true
	}
	out := make([]WatchRecord, 0, min(len(h.Records)+1, maxHistoryEntries))
	out = append(out, rec)
	for _, existing := range h.Records {
		if sameSeriesOrItem(existing, rec) {
			continue
		}
		out = append(out, existing)
		if len(out) >= maxHistoryEntries {
			break
		}
	}
	h.Records = out
}

func (h *History) Get(ref ItemRef) (WatchRecord, bool) {
	for _, r := range h.Records {
		if r.Ref == ref {
			return r, true
		}
	}
	return WatchRecord{}, false
}

// ResumePosition returns the recommended start offset (3s before last position, 0 if completed).
func (h *History) ResumePosition(ref ItemRef) time.Duration {
	r, ok := h.Get(ref)
	if !ok || r.Completed || r.Position <= 3 {
		return 0
	}
	return time.Duration((r.Position - 3) * float64(time.Second))
}

// Delete removes the record matching ref. Returns true if an entry was removed.
func (h *History) Delete(ref ItemRef) bool {
	for i, r := range h.Records {
		if r.Ref == ref {
			h.Records = append(h.Records[:i], h.Records[i+1:]...)
			return true
		}
	}
	return false
}

// MarkCompleted updates the Completed flag of the record matching ref.
func (h *History) MarkCompleted(ref ItemRef, completed bool) bool {
	for i, r := range h.Records {
		if r.Ref == ref {
			h.Records[i].Completed = completed
			return true
		}
	}
	return false
}

// Clear removes all records, or only those matching category ("local" | "mediaserver" | "online" | "iptv" | "live").
func (h *History) Clear(category string) int {
	if category == "" || category == "all" {
		n := len(h.Records)
		h.Records = nil
		return n
	}
	kept := h.Records[:0]
	removed := 0
	for _, r := range h.Records {
		if MatchSourceCategory(r.Ref.Source, category) {
			removed++
			continue
		}
		kept = append(kept, r)
	}
	h.Records = kept
	return removed
}

// Filter returns records matching category and case-insensitive query.
func (h *History) Filter(category, query string) []WatchRecord {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]WatchRecord, 0, len(h.Records))
	for _, r := range h.Records {
		if category != "" && category != "all" && !MatchSourceCategory(r.Ref.Source, category) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(r.Title), q) && !strings.Contains(strings.ToLower(r.Ref.ID), q) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// MatchSourceCategory classifies a source ID into "local", "mediaserver", "online", "iptv", or "live".
func MatchSourceCategory(source, category string) bool {
	switch category {
	case "local":
		return source == "local"
	case "mediaserver":
		return strings.HasPrefix(source, "mediaserver:")
	case "online":
		return strings.HasPrefix(source, "online:")
	case "iptv":
		return source == "iptv"
	case "live":
		return strings.HasPrefix(source, "live:")
	default:
		return true
	}
}
