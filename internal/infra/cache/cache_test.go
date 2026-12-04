package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMemLRUEvictionAndTTL(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
	c := NewMemLRU[string, int](2, 5*time.Minute)
	c.now = func() time.Time { return now }

	c.Set("a", 1)
	c.Set("b", 2)
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Fatalf("Get(a) = (%d, %v), want (1, true)", v, ok)
	}
	// Adding "c" evicts "b" (least recently used since "a" was just touched).
	c.Set("c", 3)
	if _, ok := c.Get("b"); ok {
		t.Fatal("expected b to be evicted")
	}
	if _, ok := c.Get("a"); !ok {
		t.Fatal("expected a to remain")
	}

	// Advance past TTL -> "a" expires.
	now = now.Add(6 * time.Minute)
	if _, ok := c.Get("a"); ok {
		t.Fatal("expected a to expire after TTL")
	}
}

func TestDiskManagerPruneAndClear(t *testing.T) {
	dir := t.TempDir()
	dm := NewDiskManager(dir)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
	dm.now = func() time.Time { return now }
	dm.budgets["covers"] = BucketBudget{MaxBytes: 100, MaxAge: 24 * time.Hour}

	covDir := dm.Dir("covers")
	expired := filepath.Join(covDir, "old.jpg")
	older := filepath.Join(covDir, "older.jpg")
	newer := filepath.Join(covDir, "newer.jpg")

	_ = os.WriteFile(expired, make([]byte, 40), 0o644)
	_ = os.Chtimes(expired, now.Add(-48*time.Hour), now.Add(-48*time.Hour))

	_ = os.WriteFile(older, make([]byte, 60), 0o644)
	_ = os.Chtimes(older, now.Add(-2*time.Hour), now.Add(-2*time.Hour))

	_ = os.WriteFile(newer, make([]byte, 60), 0o644)
	_ = os.Chtimes(newer, now.Add(-1*time.Hour), now.Add(-1*time.Hour))

	dm.Prune()

	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatal("expected expired file to be pruned")
	}
	if _, err := os.Stat(older); !os.IsNotExist(err) {
		t.Fatal("expected older file to be LRU-pruned to stay under 80% budget")
	}
	if _, err := os.Stat(newer); err != nil {
		t.Fatalf("expected newer file to remain: %v", err)
	}

	if st := dm.Stats(); st.Covers != 60 || st.Total != 60 {
		t.Fatalf("Stats() = %+v, want Covers=60 Total=60", st)
	}
	if err := dm.ClearAll(); err != nil {
		t.Fatal(err)
	}
	if st := dm.Stats(); st.Total != 0 {
		t.Fatalf("after ClearAll Total = %d, want 0", st.Total)
	}
}

func TestJSONGzipRoundTripAndMaxAge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "danmaku", "ep1.json.gz")
	want := []string{"弹幕1", "弹幕2"}
	if err := WriteJSONGzip(p, want); err != nil {
		t.Fatal(err)
	}
	var got []string
	if !ReadJSONGzip(p, time.Hour, &got) || len(got) != 2 || got[1] != "弹幕2" {
		t.Fatalf("ReadJSONGzip = %+v", got)
	}
	old := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(p, old, old)
	if ReadJSONGzip(p, time.Hour, &got) {
		t.Fatal("expected expired ReadJSONGzip to return false")
	}
}
