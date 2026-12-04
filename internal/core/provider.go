package core

import (
	"sort"
	"sync"
	"time"
)

// ListStyle determines which list page template renders a provider's browse view.
type ListStyle string

const (
	ListPosterGrid  ListStyle = "poster_grid"
	ListFileBrowser ListStyle = "file_browser"
	ListChannelList ListStyle = "channel_list"
	ListLiveGrid    ListStyle = "live_grid"
)

// ProviderType groups providers in the sidebar navigation.
type ProviderType string

const (
	ProviderLocal  ProviderType = "local"
	ProviderOnline ProviderType = "online"
	ProviderIPTV   ProviderType = "iptv"
	ProviderMedia  ProviderType = "mediaserver"
)

// Capabilities declares which media types, browse views, and interactions a provider supports.
type Capabilities struct {
	MediaVideo         bool `json:"mediaVideo,omitempty"`
	MediaAudio         bool `json:"mediaAudio,omitempty"`
	MediaImage         bool `json:"mediaImage,omitempty"`
	HasSearch          bool `json:"hasSearch,omitempty"`
	HasRank            bool `json:"hasRank,omitempty"`
	HasReleaseCalendar bool `json:"hasReleaseCalendar,omitempty"`
	HasCategories      bool `json:"hasCategories,omitempty"`
	HasDanmaku         bool `json:"hasDanmaku,omitempty"`
	HasComments        bool `json:"hasComments,omitempty"`
	HasEPG             bool `json:"hasEPG,omitempty"`
	HasLibraryViews    bool `json:"hasLibraryViews,omitempty"`
	HasPhotoWall       bool `json:"hasPhotoWall,omitempty"`
	HasRemoteRefresh   bool `json:"hasRemoteRefresh,omitempty"`
	HasRemoteScrape    bool `json:"hasRemoteScrape,omitempty"`
}

// ProviderInfo describes static metadata and UI routing hints for a provider.
type ProviderInfo struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Type         ProviderType `json:"type"`
	ListStyle    ListStyle    `json:"listStyle"`
	Capabilities Capabilities `json:"capabilities,omitempty"`
}

// Provider is the mandatory base interface for all media sources.
type Provider interface {
	Info() ProviderInfo
}

type ResolveOpts struct {
	Quality string
	LineID  string
}

type Programme struct {
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type Comment struct {
	TimeSec float64 `json:"timeSec"`
	Text    string  `json:"text"`
	Color   uint32  `json:"color,omitempty"`
	Mode    uint8   `json:"mode,omitempty"` // 0 = scroll, 1 = top fixed, 2 = bottom fixed
}

// Registry holds registered provider instances by ID.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func NewRegistry() *Registry {
	return &Registry{providers: make(map[string]Provider)}
}

func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.Info().ID] = p
}

func (r *Registry) Get(id string) Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.providers[id]
}

func (r *Registry) All() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Provider, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Info().ID < out[j].Info().ID
	})
	return out
}
