package local

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestBuildSQLiteDSNWindowsDrive(t *testing.T) {
	dsn := buildSQLiteDSN("C:/Users/runner/index.db", false)
	if !strings.HasPrefix(dsn, "file:///C:/Users/runner/index.db?") {
		t.Fatalf("unexpected Windows DSN: %q", dsn)
	}
}

func TestIndexDBIncrementalScanAndConcurrentReads(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "index.db")
	db, err := OpenIndex(dbPath)
	if err != nil {
		t.Fatalf("OpenIndex: %v", err)
	}
	defer db.Close()

	// Verify WAL mode is active.
	var mode string
	if err := db.writerDB.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}

	mediaRoot := filepath.Join(dir, "shows")
	s1 := filepath.Join(mediaRoot, "TestShow", "Season 1")
	if err := os.MkdirAll(s1, 0o755); err != nil {
		t.Fatal(err)
	}
	nfo := `<tvshow><title>测试剧集</title><year>2025</year><genre>科幻</genre><plot>离线剧情</plot></tvshow>`
	_ = os.WriteFile(filepath.Join(mediaRoot, "TestShow", "tvshow.nfo"), []byte(nfo), 0o644)
	_ = os.WriteFile(filepath.Join(s1, "TestShow.S01E01.mp4"), []byte("v1"), 0o644)
	_ = os.WriteFile(filepath.Join(s1, "TestShow.S01E02.mp4"), []byte("v2"), 0o644)

	ctx := context.Background()
	lib, err := db.AddLibrary(ctx, "我的剧集", mediaRoot, "tvshows")
	if err != nil {
		t.Fatalf("AddLibrary: %v", err)
	}
	stats, err := db.ScanLibrary(ctx, lib.ID)
	if err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}
	if stats.ScannedFiles != 2 {
		t.Fatalf("ScannedFiles = %d, want 2", stats.ScannedFiles)
	}

	// Concurrent reads while updating state should not hit SQLITE_BUSY.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, qerr := db.QueryItems(ctx, QueryOpts{LibraryID: lib.ID, Genre: "科幻", Year: 2025})
			if qerr != nil {
				t.Errorf("QueryItems: %v", qerr)
				return
			}
			if res.Total != 1 || res.Items[0].Title != "测试剧集" {
				t.Errorf("unexpected QueryItems result: %+v", res)
			}
		}()
	}
	wg.Wait()

	res, err := db.QueryItems(ctx, QueryOpts{LibraryID: lib.ID})
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("QueryItems: %v, len=%d", err, len(res.Items))
	}
	eps, err := db.GetSeriesEpisodes(ctx, res.Items[0].ID)
	if err != nil || len(eps) != 2 {
		t.Fatalf("GetSeriesEpisodes: %v, len=%d", err, len(eps))
	}
	if eps[0].SeasonNo != 1 || eps[0].EpisodeNo != 1 || eps[1].EpisodeNo != 2 {
		t.Fatalf("unexpected episodes order: %+v", eps)
	}

	// Incremental scan after removing E02 should prune E02.
	_ = os.Remove(filepath.Join(s1, "TestShow.S01E02.mp4"))
	stats2, err := db.ScanLibrary(ctx, lib.ID)
	if err != nil {
		t.Fatalf("ScanLibrary 2: %v", err)
	}
	if stats2.Removed != 1 {
		t.Fatalf("Removed = %d, want 1", stats2.Removed)
	}
}
