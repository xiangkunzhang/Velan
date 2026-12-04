package diag

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeJSONAndExportZip(t *testing.T) {
	raw := []byte(`{
		"AccessToken": "secret-token-123",
		"Password": "mypassword",
		"BaseURL": "https://emby.example.com?api_key=abc123&user=demo"
	}`)
	sanitized, err := SanitizeJSON(raw)
	if err != nil {
		t.Fatalf("SanitizeJSON failed: %v", err)
	}
	s := string(sanitized)
	if strings.Contains(s, "secret-token-123") || strings.Contains(s, "mypassword") || strings.Contains(s, "abc123") {
		t.Fatalf("expected secrets to be redacted, got: %s", s)
	}
	if !strings.Contains(s, "user=demo") {
		t.Fatalf("expected non-sensitive query param preserved, got: %s", s)
	}

	dir := t.TempDir()
	logFile := filepath.Join(dir, "velan.log")
	_ = os.WriteFile(logFile, []byte("line 1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "servers.json"), raw, 0o644)

	zipPath := filepath.Join(dir, "out", "diag.zip")
	err = ExportZip(zipPath, Options{
		AppVersion: "0.4.0-dev",
		LogFiles:   []string{logFile},
		DataDir:    dir,
	})
	if err != nil {
		t.Fatalf("ExportZip failed: %v", err)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	defer zr.Close()

	found := map[string]bool{}
	for _, f := range zr.File {
		found[f.Name] = true
		if f.Name == "config/servers.json" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			if strings.Contains(string(b), "secret-token-123") {
				t.Fatalf("zip config/servers.json leaked AccessToken")
			}
		}
	}
	for _, want := range []string{"diagnostics.json", "logs/velan.log", "config/servers.json"} {
		if !found[want] {
			t.Fatalf("missing %s in diagnostic zip; got %v", want, found)
		}
	}
}
