package core

import (
	"context"
	"errors"
	"time"
)

// Capability names probed from a MediaSource before rendering UI or fanning out searches.
const (
	CapPing    = "ping"
	CapBrowse  = "browse"
	CapList    = "list"
	CapSearch  = "search"
	CapResolve = "resolve"
)

// ErrUnsupported indicates a MediaSource does not implement the requested capability.
var ErrUnsupported = errors.New("media source: unsupported capability")

// MediaSource is the unified capability-probed interface for media servers and
// network libraries (Emby, Jellyfin, fnOS, Alist, WebDAV, etc.).
type MediaSource interface {
	Provider
	Can(cap string) bool
	Ping(ctx context.Context) (time.Duration, error)
	Browse(ctx context.Context, path string) ([]Item, error)
	Search(ctx context.Context, keyword string) ([]Item, error)
	ResolvePlay(ctx context.Context, item Item) (*PlaySource, error)
}

var knownCapabilities = []string{
	CapPing,
	CapBrowse,
	CapList,
	CapSearch,
	CapResolve,
}

// ProbeCaps synchronously inspects all known capabilities of src.
func ProbeCaps(src MediaSource) map[string]bool {
	caps := make(map[string]bool, len(knownCapabilities))
	if src == nil {
		return caps
	}
	for _, capName := range knownCapabilities {
		if src.Can(capName) {
			caps[capName] = true
		}
	}
	return caps
}

// ToSearchAdapter wraps src as a SearchAdapter if it declares CapSearch.
func ToSearchAdapter(src MediaSource, badge string) (SearchAdapter, bool) {
	if src == nil || !src.Can(CapSearch) {
		return SearchAdapter{}, false
	}
	info := src.Info()
	if badge == "" {
		badge = info.Name
	}
	return SearchAdapter{
		SourceID:   info.ID,
		SourceName: info.Name,
		Badge:      badge,
		Search: func(ctx context.Context, keyword string) ([]Item, error) {
			return src.Search(ctx, keyword)
		},
	}, true
}
