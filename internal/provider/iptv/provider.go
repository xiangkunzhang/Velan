package iptv

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

const SourceID = "iptv"

// Extra keys of a channel item.
//
// The player reads the tvg-id from the item extras to look up the EPG. Both
// sides must use the same key: a mismatch silently degrades the lookup to the
// channel name, which usually matches nothing.
const (
	// ExtraTVGID carries the XMLTV channel id of the channel.
	ExtraTVGID = "tvg_id"
	// ExtraGroup carries the channel group (the sidebar section).
	ExtraGroup = "group"
)

// Subscription represents a user-configured M3U/M3U8 source.
type Subscription struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URL          string    `json:"url"` // http(s) URL or local file path
	EPGURL       string    `json:"epgUrl,omitempty"`
	Enabled      bool      `json:"enabled"`
	LastUpdated  time.Time `json:"lastUpdated,omitempty"`
	ChannelCount int       `json:"channelCount,omitempty"`
	LastError    string    `json:"lastError,omitempty"`
}

// Manager implements core.Provider and manages IPTV channels, EPG, and stream resolution.
type Manager struct {
	cacheDir string
	client   *http.Client

	mu           sync.RWMutex
	subs         []Subscription
	rawChannels  []Channel
	rawGroups    []string
	channels     []Channel
	groups       []string
	overrides    Overrides
	probeResults map[string]ProbeResult
	lineProbes   map[string]ProbeResult // channelID + "\x00" + lineID -> ProbeResult
	epg          *EPGStore
	lastLineIDs  map[string]string // channelID -> last successful line ID
}

func NewManager(cacheDir string, subs []Subscription) *Manager {
	_ = os.MkdirAll(cacheDir, 0o755)
	return &Manager{
		cacheDir:     cacheDir,
		client:       &http.Client{Timeout: 20 * time.Second},
		subs:         append([]Subscription(nil), subs...),
		probeResults: make(map[string]ProbeResult),
		lineProbes:   make(map[string]ProbeResult),
		epg:          NewEPGStore(),
		lastLineIDs:  make(map[string]string),
	}
}

func (m *Manager) Info() core.ProviderInfo {
	return core.ProviderInfo{
		ID:        SourceID,
		Name:      "IPTV 电视",
		Type:      core.ProviderIPTV,
		ListStyle: core.ListChannelList,
		Capabilities: core.Capabilities{
			MediaVideo: true,
			HasEPG:     true,
		},
	}
}

func (m *Manager) Subscriptions() []Subscription {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Subscription(nil), m.subs...)
}

func (m *Manager) SetSubscriptions(subs []Subscription) {
	m.mu.Lock()
	m.subs = append([]Subscription(nil), subs...)
	m.mu.Unlock()
}

// Refresh fetches all enabled M3U subscriptions and their XMLTV EPGs.
func (m *Manager) Refresh(ctx context.Context) error {
	subs := m.Subscriptions()
	var allChannels []Channel
	var allGroups []string
	groupSeen := map[string]bool{}
	var epgURLs []string
	var firstErr error

	for i := range subs {
		sub := &subs[i]
		if !sub.Enabled {
			continue
		}
		raw, err := m.fetchResource(ctx, sub.URL, "m3u_"+sub.ID+".m3u", 6*time.Hour)
		if err != nil {
			sub.LastError = err.Error()
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		pl, err := ParseM3U(bytes.NewReader(raw))
		if err != nil {
			sub.LastError = err.Error()
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		sub.LastError = ""
		sub.LastUpdated = time.Now()
		sub.ChannelCount = len(pl.Channels)
		for _, g := range pl.Groups {
			if !groupSeen[g] {
				groupSeen[g] = true
				allGroups = append(allGroups, g)
			}
		}
		for _, ch := range pl.Channels {
			ch.Number = len(allChannels) + 1
			allChannels = append(allChannels, ch)
		}
		if sub.EPGURL != "" {
			epgURLs = append(epgURLs, sub.EPGURL)
		} else if pl.EPGURL != "" {
			epgURLs = append(epgURLs, pl.EPGURL)
		}
	}

	m.mu.Lock()
	m.subs = subs
	m.rawChannels = allChannels
	m.rawGroups = allGroups
	m.applyOverridesLocked()
	hasChannels := len(m.channels) > 0
	m.mu.Unlock()

	if !hasChannels && firstErr != nil {
		return firstErr
	}

	epgStore := NewEPGStore()
	for _, eu := range epgURLs {
		raw, err := m.fetchResource(ctx, eu, "epg_"+hashStr(eu)+".xml", 12*time.Hour)
		if err != nil {
			continue
		}
		if parsed, err := ParseXMLTV(raw, time.Now()); err == nil {
			epgStore = parsed
			break
		}
	}

	m.mu.Lock()
	m.epg = epgStore
	m.mu.Unlock()
	return nil
}

func (m *Manager) Snapshot() ([]Channel, []string, *EPGStore) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Channel(nil), m.channels...), append([]string(nil), m.groups...), m.epg
}

func (m *Manager) Channels(_ context.Context) ([]core.Item, error) {
	chs, _, epg := m.Snapshot()
	probes := m.ProbeResults()
	now := time.Now()
	out := make([]core.Item, 0, len(chs))
	for _, ch := range chs {
		sub := ch.Group
		if cur, _ := epg.NowAndNext(ch.TVGID, ch.Name, now); cur != nil {
			sub = fmt.Sprintf("%s · 正在播出: %s", ch.Group, cur.Title)
		}
		extra := map[string]string{ExtraGroup: ch.Group, ExtraTVGID: ch.TVGID}
		if pr, ok := probes[ch.ID]; ok {
			if pr.Alive {
				extra["probe"] = fmt.Sprintf("ok:%dms", pr.LatencyMS)
			} else {
				extra["probe"] = "fail:" + pr.Err
			}
		}
		out = append(out, core.Item{
			Ref:      core.ItemRef{Source: SourceID, Kind: core.KindChannel, ID: ch.ID},
			Title:    ch.Name,
			Subtitle: sub,
			Poster:   ch.Logo,
			Index:    ch.Number,
			Playable: true,
			Children: len(ch.Lines),
			Extra:    extra,
		})
	}
	return out, nil
}

func (m *Manager) EPG(_ context.Context, chRef core.ItemRef, day time.Time) ([]core.Programme, error) {
	m.mu.RLock()
	epg := m.epg
	var chName, tvgID string
	for _, c := range m.channels {
		if c.ID == chRef.ID {
			chName, tvgID = c.Name, c.TVGID
			break
		}
	}
	m.mu.RUnlock()

	all := epg.ForChannel(tvgID, chName)
	if day.IsZero() {
		return all, nil
	}
	y, mo, d := day.Date()
	var filtered []core.Programme
	for _, p := range all {
		py, pmo, pd := p.Start.Date()
		if py == y && pmo == mo && pd == d {
			filtered = append(filtered, p)
		}
	}
	return filtered, nil
}

func (m *Manager) Resolve(_ context.Context, ref core.ItemRef, opts core.ResolveOpts) (*core.PlaySource, error) {
	m.mu.RLock()
	var found *Channel
	for i := range m.channels {
		if m.channels[i].ID == ref.ID {
			c := m.channels[i]
			found = &c
			break
		}
	}
	preferredLine := opts.LineID
	if preferredLine == "" {
		preferredLine = m.lastLineIDs[ref.ID]
	}

	if found == nil || len(found.Lines) == 0 {
		m.mu.RUnlock()
		return nil, errors.New("未找到该电视频道或无可用线路")
	}

	// Attach per-line probe statuses and pick the best line.
	lines := make([]core.Line, len(found.Lines))
	type lineScore struct {
		idx     int
		alive   bool
		tested  bool
		latency int64
	}
	scores := make([]lineScore, len(found.Lines))
	for i, ln := range found.Lines {
		lines[i] = ln
		sc := lineScore{idx: i, latency: 1 << 60}
		if m.lineProbes != nil {
			if pr, ok := m.lineProbes[ref.ID+"\x00"+ln.ID]; ok {
				sc.tested = true
				sc.alive = pr.Alive
				sc.latency = pr.LatencyMS
				if pr.Alive {
					lines[i].Probe = fmt.Sprintf("ok:%dms", pr.LatencyMS)
				} else {
					lines[i].Probe = "fail:" + pr.Err
				}
			}
		}
		scores[i] = sc
	}
	m.mu.RUnlock()

	// If remembered line explicitly failed in the latest probe, ignore it so a live line wins.
	if opts.LineID == "" && preferredLine != "" {
		for i, ln := range lines {
			if ln.ID == preferredLine && scores[i].tested && !scores[i].alive {
				preferredLine = ""
				break
			}
		}
	}

	// Reorder: preferredLine first if set, otherwise alive lines (lowest latency first),
	// then untested lines, then explicitly failed lines.
	bestIdx := 0
	if preferredLine != "" {
		for i, ln := range lines {
			if ln.ID == preferredLine {
				bestIdx = i
				break
			}
		}
		if bestIdx > 0 {
			lines[0], lines[bestIdx] = lines[bestIdx], lines[0]
		}
	} else {
		for i := 0; i < len(lines); i++ {
			for j := i + 1; j < len(lines); j++ {
				if lineRankBetter(scores[j].alive, scores[j].tested, scores[j].latency,
					scores[i].alive, scores[i].tested, scores[i].latency) {
					lines[i], lines[j] = lines[j], lines[i]
					scores[i], scores[j] = scores[j], scores[i]
				}
			}
		}
	}

	return &core.PlaySource{
		Ref:     ref,
		Title:   fmt.Sprintf("[%03d] %s", found.Number, found.Name),
		URL:     lines[0].URL,
		Kind:    lines[0].Kind,
		Headers: lines[0].Headers,
		Lines:   lines,
		Live:    true,
	}, nil
}

// RememberWorkingLine records the line ID that succeeded for channelID.
func (m *Manager) RememberWorkingLine(channelID, lineID string) {
	if channelID == "" || lineID == "" {
		return
	}
	m.mu.Lock()
	m.lastLineIDs[channelID] = lineID
	m.mu.Unlock()
}

// BuildQueue builds a channel queue across all channels (or filtered) centered on channelID.
func (m *Manager) BuildQueue(channelID string) *core.Queue {
	items, _ := m.Channels(context.Background())
	idx := 0
	for i, it := range items {
		if it.Ref.ID == channelID {
			idx = i
			break
		}
	}
	return core.NewQueue(items, idx)
}

func (m *Manager) fetchResource(ctx context.Context, rawURL, cacheName string, ttl time.Duration) ([]byte, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("empty url")
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return os.ReadFile(rawURL)
	}
	var cachePath string
	if m.cacheDir != "" && cacheName != "" {
		cachePath = filepath.Join(m.cacheDir, cacheName)
		if ttl > 0 {
			if info, err := os.Stat(cachePath); err == nil && time.Since(info.ModTime()) < ttl {
				if cached, rerr := os.ReadFile(cachePath); rerr == nil {
					return cached, nil
				}
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Velan/1.0")
	resp, err := m.client.Do(req)
	if err != nil {
		if cachePath != "" {
			if cached, rerr := os.ReadFile(cachePath); rerr == nil {
				return cached, nil
			}
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if cachePath != "" {
			if cached, rerr := os.ReadFile(cachePath); rerr == nil {
				return cached, nil
			}
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if cachePath != "" {
		_ = os.WriteFile(cachePath, data, 0o644)
	}
	return data, nil
}

func hashStr(s string) string {
	sum := sha1.Sum([]byte(s + strconv.Itoa(time.Now().YearDay())))
	return hex.EncodeToString(sum[:8])
}

func lineRankBetter(aAlive, aTested bool, aLat int64, bAlive, bTested bool, bLat int64) bool {
	if aAlive != bAlive {
		return aAlive
	}
	if aAlive && bAlive {
		return aLat < bLat
	}
	// Neither is alive: prefer untested over explicitly failed.
	aFailed := aTested && !aAlive
	bFailed := bTested && !bAlive
	if aFailed != bFailed {
		return !aFailed
	}
	return false
}
