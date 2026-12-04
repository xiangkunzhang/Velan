// Package cache provides bounded in-memory LRU+TTL caches and disk cache
// lifecycle management (covers, feeds, danmaku, epg) under Velan's cacheDir.
package cache

import (
	"compress/gzip"
	"container/list"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// MemLRU is a thread-safe bounded LRU cache with per-entry TTL.
type MemLRU[K comparable, V any] struct {
	mu      sync.Mutex
	cap     int
	ttl     time.Duration
	now     func() time.Time
	ll      *list.List
	entries map[K]*list.Element
}

type lruItem[K comparable, V any] struct {
	key       K
	val       V
	expiresAt time.Time
}

// NewMemLRU creates a bounded LRU cache. If capacity <= 0 it defaults to 64.
func NewMemLRU[K comparable, V any](capacity int, ttl time.Duration) *MemLRU[K, V] {
	if capacity <= 0 {
		capacity = 64
	}
	return &MemLRU[K, V]{
		cap:     capacity,
		ttl:     ttl,
		now:     time.Now,
		ll:      list.New(),
		entries: make(map[K]*list.Element, capacity),
	}
}

func (c *MemLRU[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero V
	el, ok := c.entries[key]
	if !ok {
		return zero, false
	}
	it := el.Value.(*lruItem[K, V])
	if !it.expiresAt.IsZero() && c.now().After(it.expiresAt) {
		c.ll.Remove(el)
		delete(c.entries, key)
		return zero, false
	}
	c.ll.MoveToFront(el)
	return it.val, true
}

func (c *MemLRU[K, V]) Set(key K, val V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var exp time.Time
	if c.ttl > 0 {
		exp = c.now().Add(c.ttl)
	}
	if el, ok := c.entries[key]; ok {
		it := el.Value.(*lruItem[K, V])
		it.val = val
		it.expiresAt = exp
		c.ll.MoveToFront(el)
		return
	}
	el := c.ll.PushFront(&lruItem[K, V]{key: key, val: val, expiresAt: exp})
	c.entries[key] = el
	for c.ll.Len() > c.cap {
		back := c.ll.Back()
		if back == nil {
			break
		}
		c.ll.Remove(back)
		delete(c.entries, back.Value.(*lruItem[K, V]).key)
	}
}

func (c *MemLRU[K, V]) Delete(key K) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[key]; ok {
		c.ll.Remove(el)
		delete(c.entries, key)
	}
}

func (c *MemLRU[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ll.Init()
	clear(c.entries)
}

func (c *MemLRU[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

// BucketBudget defines retention rules for one cache subdirectory.
type BucketBudget struct {
	MaxBytes int64
	MaxAge   time.Duration
}

// DefaultBudgets defines the disk cache limits for Velan's cache subdirectories.
var DefaultBudgets = map[string]BucketBudget{
	"covers":  {MaxBytes: 300 << 20, MaxAge: 30 * 24 * time.Hour},
	"danmaku": {MaxBytes: 30 << 20, MaxAge: 24 * time.Hour},
	"feeds":   {MaxBytes: 10 << 20, MaxAge: 7 * 24 * time.Hour},
	"epg":     {MaxBytes: 20 << 20, MaxAge: 7 * 24 * time.Hour},
}

// Stats reports current disk usage in bytes per cache bucket.
type Stats struct {
	Covers  int64
	Danmaku int64
	Feeds   int64
	EPG     int64
	Total   int64
}

// DiskManager manages Velan's cacheDir subdirectories without touching user dataDir.
type DiskManager struct {
	root    string
	budgets map[string]BucketBudget
	now     func() time.Time
}

func NewDiskManager(cacheDir string) *DiskManager {
	budgets := make(map[string]BucketBudget, len(DefaultBudgets))
	for k, v := range DefaultBudgets {
		budgets[k] = v
	}
	return &DiskManager{
		root:    cacheDir,
		budgets: budgets,
		now:     time.Now,
	}
}

func (m *DiskManager) Dir(sub string) string {
	p := filepath.Join(m.root, sub)
	_ = os.MkdirAll(p, 0o755)
	return p
}

func (m *DiskManager) Stats() Stats {
	var st Stats
	st.Covers = dirBytes(filepath.Join(m.root, "covers"))
	st.Danmaku = dirBytes(filepath.Join(m.root, "danmaku"))
	st.Feeds = dirBytes(filepath.Join(m.root, "feeds"))
	st.EPG = dirBytes(filepath.Join(m.root, "epg"))
	st.Total = st.Covers + st.Danmaku + st.Feeds + st.EPG
	return st
}

// Prune removes expired files and trims each bucket to 80% of MaxBytes (oldest mtime first).
func (m *DiskManager) Prune() {
	now := m.now()
	for sub, b := range m.budgets {
		pruneDir(filepath.Join(m.root, sub), b, now)
	}
}

// ClearAll deletes all cached files across managed cache subdirectories.
func (m *DiskManager) ClearAll() error {
	var firstErr error
	for sub := range m.budgets {
		d := filepath.Join(m.root, sub)
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if rerr := os.Remove(filepath.Join(d, e.Name())); rerr != nil && firstErr == nil {
				firstErr = rerr
			}
		}
	}
	return firstErr
}

type fileEntry struct {
	path    string
	size    int64
	modTime time.Time
}

func dirBytes(dir string) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

func pruneDir(dir string, b BucketBudget, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var kept []fileEntry
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if b.MaxAge > 0 && now.Sub(info.ModTime()) > b.MaxAge {
			_ = os.Remove(p)
			continue
		}
		sz := info.Size()
		total += sz
		kept = append(kept, fileEntry{path: p, size: sz, modTime: info.ModTime()})
	}
	if b.MaxBytes <= 0 || total <= b.MaxBytes {
		return
	}
	target := b.MaxBytes * 80 / 100
	sort.Slice(kept, func(i, j int) bool {
		return kept[i].modTime.Before(kept[j].modTime)
	})
	for _, f := range kept {
		if total <= target {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}

// TouchMtime updates a file's mtime if it is older than minAge (throttled LRU touch).
func TouchMtime(path string, minAge time.Duration) {
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	now := time.Now()
	if now.Sub(info.ModTime()) < minAge {
		return
	}
	_ = os.Chtimes(path, now, now)
}

// WriteJSONGzip atomically writes v as gzip-compressed JSON to path.
func WriteJSONGzip(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	encErr := json.NewEncoder(gz).Encode(v)
	closeGzErr := gz.Close()
	closeFileErr := f.Close()
	if encErr != nil || closeGzErr != nil || closeFileErr != nil {
		_ = os.Remove(tmp)
		if encErr != nil {
			return encErr
		}
		if closeGzErr != nil {
			return closeGzErr
		}
		return closeFileErr
	}
	return os.Rename(tmp, path)
}

// ReadJSONGzip reads gzip-compressed JSON from path if its age <= maxAge.
func ReadJSONGzip(path string, maxAge time.Duration, dst any) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if maxAge > 0 && time.Since(info.ModTime()) > maxAge {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	defer gz.Close()
	return json.NewDecoder(io.LimitReader(gz, 16<<20)).Decode(dst) == nil
}

// WriteJSONAtomic atomically writes v as plain JSON to path.
func WriteJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ReadJSON reads plain JSON from path if its age <= maxAge.
func ReadJSON(path string, maxAge time.Duration, dst any) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if maxAge > 0 && time.Since(info.ModTime()) > maxAge {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, dst) == nil
}
