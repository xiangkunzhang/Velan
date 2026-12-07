package iptv

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

// ChannelOverride stores non-destructive user edits for a channel ID.
type ChannelOverride struct {
	Name   string `json:"name,omitempty"`
	Group  string `json:"group,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
	Order  int    `json:"order,omitempty"`
}

// CustomChannel represents a user-added channel entry.
type CustomChannel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
	URL   string `json:"url"`
	Logo  string `json:"logo,omitempty"`
}

// Overrides persists user edits for IPTV groups and channels across upstream refreshes.
type Overrides struct {
	GroupOrder     []string                   `json:"groupOrder,omitempty"`
	HiddenGroups   map[string]bool            `json:"hiddenGroups,omitempty"`
	GroupRenames   map[string]string          `json:"groupRenames,omitempty"`
	ChannelEdits   map[string]ChannelOverride `json:"channelEdits,omitempty"`
	CustomChannels []CustomChannel            `json:"customChannels,omitempty"`
}

// ProbeResult captures the latest stream health check for one channel.
type ProbeResult struct {
	Alive      bool      `json:"alive"`
	LatencyMS  int64     `json:"latencyMs,omitempty"`
	StatusCode int       `json:"statusCode,omitempty"`
	Err        string    `json:"err,omitempty"`
	CheckedAt  time.Time `json:"checkedAt"`
}

func (m *Manager) Overrides() Overrides {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneOverrides(m.overrides)
}

func (m *Manager) SetOverrides(ov Overrides) {
	m.mu.Lock()
	m.overrides = cloneOverrides(ov)
	m.applyOverridesLocked()
	m.mu.Unlock()
}

func (m *Manager) ProbeResults() map[string]ProbeResult {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]ProbeResult, len(m.probeResults))
	for k, v := range m.probeResults {
		out[k] = v
	}
	return out
}

func (m *Manager) UpdateSubscription(sub Subscription) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, s := range m.subs {
		if s.ID == sub.ID {
			m.subs[i] = sub
			return
		}
	}
	m.subs = append(m.subs, sub)
}

func (m *Manager) DeleteSubscription(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.subs[:0]
	for _, s := range m.subs {
		if s.ID != id {
			kept = append(kept, s)
		}
	}
	m.subs = kept
}

func (m *Manager) MoveSubscription(id string, delta int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, s := range m.subs {
		if s.ID != id {
			continue
		}
		j := i + delta
		if j >= 0 && j < len(m.subs) {
			m.subs[i], m.subs[j] = m.subs[j], m.subs[i]
		}
		return
	}
}

func (m *Manager) RenameGroup(oldName, newName string) {
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" || oldName == newName {
		return
	}
	m.mu.Lock()
	if m.overrides.GroupRenames == nil {
		m.overrides.GroupRenames = make(map[string]string)
	}
	m.overrides.GroupRenames[oldName] = newName
	m.applyOverridesLocked()
	m.mu.Unlock()
}

func (m *Manager) ToggleGroupHidden(group string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.overrides.HiddenGroups == nil {
		m.overrides.HiddenGroups = make(map[string]bool)
	}
	next := !m.overrides.HiddenGroups[group]
	if next {
		m.overrides.HiddenGroups[group] = true
	} else {
		delete(m.overrides.HiddenGroups, group)
	}
	m.applyOverridesLocked()
	return next
}

func (m *Manager) MoveGroup(group string, delta int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	target := group
	if rn := m.overrides.GroupRenames[group]; rn != "" {
		target = rn
	}
	order := append([]string(nil), m.groups...)
	for i, g := range order {
		if g == target {
			j := i + delta
			if j >= 0 && j < len(order) {
				order[i], order[j] = order[j], order[i]
				m.overrides.GroupOrder = order
				m.applyOverridesLocked()
			}
			return
		}
	}
}

func (m *Manager) EditChannel(id string, ed ChannelOverride) {
	m.mu.Lock()
	if m.overrides.ChannelEdits == nil {
		m.overrides.ChannelEdits = make(map[string]ChannelOverride)
	}
	m.overrides.ChannelEdits[id] = ed
	m.applyOverridesLocked()
	m.mu.Unlock()
}

func (m *Manager) AddCustomChannel(ch CustomChannel) {
	if strings.TrimSpace(ch.Name) == "" || strings.TrimSpace(ch.URL) == "" {
		return
	}
	if ch.ID == "" {
		ch.ID = fmt.Sprintf("custom_%d", time.Now().UnixNano())
	}
	if strings.TrimSpace(ch.Group) == "" {
		ch.Group = "自定义"
	}
	m.mu.Lock()
	m.overrides.CustomChannels = append(m.overrides.CustomChannels, ch)
	m.applyOverridesLocked()
	m.mu.Unlock()
}

func (m *Manager) DeleteCustomChannel(id string) {
	m.mu.Lock()
	kept := m.overrides.CustomChannels[:0]
	for _, c := range m.overrides.CustomChannels {
		if c.ID != id {
			kept = append(kept, c)
		}
	}
	m.overrides.CustomChannels = kept
	m.applyOverridesLocked()
	m.mu.Unlock()
}

// HideDeadChannels hides all channels in group (or all groups if group == "") whose latest probe failed.
func (m *Manager) HideDeadChannels(group string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.overrides.ChannelEdits == nil {
		m.overrides.ChannelEdits = make(map[string]ChannelOverride)
	}
	hidden := 0
	for _, ch := range m.channels {
		if group != "" && ch.Group != group {
			continue
		}
		pr, ok := m.probeResults[ch.ID]
		if ok && !pr.Alive {
			ed := m.overrides.ChannelEdits[ch.ID]
			ed.Hidden = true
			m.overrides.ChannelEdits[ch.ID] = ed
			hidden++
		}
	}
	if hidden > 0 {
		m.applyOverridesLocked()
	}
	return hidden
}

// AllGroupsRaw returns all known groups (including hidden ones) for management UI.
func (m *Manager) AllGroupsRaw() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	seen := map[string]bool{}
	var out []string
	for _, g := range m.rawGroups {
		if g != "" && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	for _, c := range m.overrides.CustomChannels {
		if c.Group != "" && !seen[c.Group] {
			seen[c.Group] = true
			out = append(out, c.Group)
		}
	}
	return out
}

func (m *Manager) applyOverridesLocked() {
	merged := make([]Channel, 0, len(m.rawChannels)+len(m.overrides.CustomChannels))
	for _, ch := range m.rawChannels {
		merged = append(merged, ch)
	}
	for _, cc := range m.overrides.CustomChannels {
		merged = append(merged, Channel{
			ID:    cc.ID,
			Name:  cc.Name,
			Group: cc.Group,
			Logo:  cc.Logo,
			Lines: []core.Line{{ID: "custom", Label: "自定义", URL: cc.URL, Kind: core.StreamHLS}},
		})
	}

	var out []Channel
	groupSeen := map[string]bool{}
	var naturalGroups []string

	for _, ch := range merged {
		if ed, ok := m.overrides.ChannelEdits[ch.ID]; ok {
			if ed.Hidden {
				continue
			}
			if ed.Name != "" {
				ch.Name = ed.Name
			}
			if ed.Group != "" {
				ch.Group = ed.Group
			}
		}
		origGroup := ch.Group
		if rn, ok := m.overrides.GroupRenames[ch.Group]; ok && rn != "" {
			ch.Group = rn
		}
		if m.overrides.HiddenGroups[origGroup] || m.overrides.HiddenGroups[ch.Group] {
			continue
		}
		ch.Number = len(out) + 1
		out = append(out, ch)
		if ch.Group != "" && !groupSeen[ch.Group] {
			groupSeen[ch.Group] = true
			naturalGroups = append(naturalGroups, ch.Group)
		}
	}

	// Apply custom group ordering if configured.
	var orderedGroups []string
	used := map[string]bool{}
	for _, g := range m.overrides.GroupOrder {
		if groupSeen[g] && !used[g] {
			used[g] = true
			orderedGroups = append(orderedGroups, g)
		}
	}
	for _, g := range naturalGroups {
		if !used[g] {
			used[g] = true
			orderedGroups = append(orderedGroups, g)
		}
	}

	m.channels = out
	m.groups = orderedGroups
}

// ProbeGroup concurrently checks stream availability for channels in group (or all if group == "").
func (m *Manager) ProbeGroup(ctx context.Context, group string, workers int, onProgress func(done, total int)) map[string]ProbeResult {
	if workers <= 0 {
		workers = 8
	}
	m.mu.RLock()
	var targets []Channel
	for _, ch := range m.channels {
		if group == "" || ch.Group == group {
			targets = append(targets, ch)
		}
	}
	m.mu.RUnlock()

	total := len(targets)
	if total == 0 {
		return nil
	}

	jobs := make(chan Channel, total)
	for _, ch := range targets {
		jobs <- ch
	}
	close(jobs)

	var done atomic.Int32
	var mu sync.Mutex
	results := make(map[string]ProbeResult, total)
	probeClient := &http.Client{Timeout: 5 * time.Second}

	var wg sync.WaitGroup
	nWorkers := min(workers, total)
	for w := 0; w < nWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range jobs {
				if ctx.Err() != nil {
					return
				}
				res, perLine := probeChannel(ctx, probeClient, ch)
				mu.Lock()
				results[ch.ID] = res
				mu.Unlock()

				// Publish each channel's probe result immediately so the UI
				// can display availability as channels complete rather than
				// waiting for the entire group to finish.
				m.mu.Lock()
				if m.probeResults == nil {
					m.probeResults = make(map[string]ProbeResult)
				}
				if m.lineProbes == nil {
					m.lineProbes = make(map[string]ProbeResult)
				}
				m.probeResults[ch.ID] = res
				for lk, lr := range perLine {
					m.lineProbes[ch.ID+"\x00"+lk] = lr
				}
				m.mu.Unlock()

				d := int(done.Add(1))
				if onProgress != nil {
					onProgress(d, total)
				}
			}
		}()
	}
	wg.Wait()
	return results
}

func probeChannel(ctx context.Context, cl *http.Client, ch Channel) (ProbeResult, map[string]ProbeResult) {
	perLine := make(map[string]ProbeResult, len(ch.Lines))
	if len(ch.Lines) == 0 {
		return ProbeResult{Alive: false, Err: "无可用线路", CheckedAt: time.Now()}, perLine
	}
	var bestAlive ProbeResult
	var hasAlive bool
	var lastFail ProbeResult
	for _, ln := range ch.Lines {
		res := probeOneLine(ctx, cl, ln.URL)
		perLine[ln.ID] = res
		if res.Alive {
			if !hasAlive || res.LatencyMS < bestAlive.LatencyMS {
				bestAlive = res
				hasAlive = true
			}
		} else {
			lastFail = res
		}
	}
	if hasAlive {
		return bestAlive, perLine
	}
	return lastFail, perLine
}

func probeOneLine(ctx context.Context, cl *http.Client, rawURL string) ProbeResult {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return ProbeResult{Alive: false, Err: err.Error(), CheckedAt: time.Now()}
	}
	req.Header.Set("Range", "bytes=0-1024")
	req.Header.Set("User-Agent", "Velan/0.3")
	resp, err := cl.Do(req)
	if err != nil {
		return ProbeResult{Alive: false, Err: "连接超时/失败", CheckedAt: time.Now()}
	}
	defer resp.Body.Close()
	lat := time.Since(start).Milliseconds()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return ProbeResult{
			Alive:      false,
			LatencyMS:  lat,
			StatusCode: resp.StatusCode,
			Err:        fmt.Sprintf("HTTP %d", resp.StatusCode),
			CheckedAt:  time.Now(),
		}
	}
	if strings.Contains(strings.ToLower(rawURL), ".m3u8") {
		buf, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if len(buf) > 0 && !strings.Contains(string(buf), "#EXTM3U") {
			return ProbeResult{
				Alive:      false,
				LatencyMS:  lat,
				StatusCode: resp.StatusCode,
				Err:        "无效 M3U8",
				CheckedAt:  time.Now(),
			}
		}
	}
	return ProbeResult{
		Alive:      true,
		LatencyMS:  lat,
		StatusCode: resp.StatusCode,
		CheckedAt:  time.Now(),
	}
}

func cloneOverrides(ov Overrides) Overrides {
	out := Overrides{
		GroupOrder:     append([]string(nil), ov.GroupOrder...),
		CustomChannels: append([]CustomChannel(nil), ov.CustomChannels...),
	}
	if ov.HiddenGroups != nil {
		out.HiddenGroups = make(map[string]bool, len(ov.HiddenGroups))
		for k, v := range ov.HiddenGroups {
			out.HiddenGroups[k] = v
		}
	}
	if ov.GroupRenames != nil {
		out.GroupRenames = make(map[string]string, len(ov.GroupRenames))
		for k, v := range ov.GroupRenames {
			out.GroupRenames[k] = v
		}
	}
	if ov.ChannelEdits != nil {
		out.ChannelEdits = make(map[string]ChannelOverride, len(ov.ChannelEdits))
		for k, v := range ov.ChannelEdits {
			out.ChannelEdits[k] = v
		}
	}
	sort.Strings(nil)
	return out
}
