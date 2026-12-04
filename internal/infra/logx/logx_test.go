package logx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerRotation(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "velan.log")

	// Rotate after ~100 bytes, keeping at most 2 backups.
	lg := OpenWithRotation(logPath, 100, 2)
	defer lg.Close()

	for i := 0; i < 12; i++ {
		lg.Printf("entry-%02d %s", i, strings.Repeat("x", 40))
	}

	files := lg.LogFiles()
	if len(files) < 2 {
		t.Fatalf("expected rotated backup files, got %v", files)
	}
	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("expected active log file %s: %v", logPath, err)
	}
	if _, err := os.Stat(logPath + ".1"); err != nil {
		t.Fatalf("expected .1 backup: %v", err)
	}
	if _, err := os.Stat(logPath + ".3"); err == nil {
		t.Fatalf("expected .3 backup to be pruned when maxBackups=2")
	}
}
