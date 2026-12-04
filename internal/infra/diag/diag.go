// Package diag exports a sanitized diagnostic .zip bundle containing rotated
// logs, runtime environment summary, and redacted configuration files.
package diag

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Options supplies runtime diagnostics and file locations for ExportZip.
type Options struct {
	AppVersion        string
	MpvPath           string
	Hwdec             string
	GatewayRunning    bool
	GatewayPID        int
	GatewayAddr       string
	GatewayRestarts   int
	CacheTotalBytes   int64
	CacheCoversBytes  int64
	CacheDanmakuBytes int64
	CacheFeedsBytes   int64
	MediaServersCount int
	LogFiles          []string
	DataDir           string
}

type summaryReport struct {
	ExportedAt string `json:"exportedAt"`
	AppVersion string `json:"appVersion"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	GoVersion  string `json:"goVersion"`
	NumCPU     int    `json:"numCPU"`
	MpvPath    string `json:"mpvPath,omitempty"`
	Hwdec      string `json:"hwdec,omitempty"`
	Gateway    struct {
		Running  bool   `json:"running"`
		PID      int    `json:"pid,omitempty"`
		Addr     string `json:"addr,omitempty"`
		Restarts int    `json:"restarts"`
	} `json:"gateway"`
	Cache struct {
		TotalBytes   int64 `json:"totalBytes"`
		CoversBytes  int64 `json:"coversBytes"`
		DanmakuBytes int64 `json:"danmakuBytes"`
		FeedsBytes   int64 `json:"feedsBytes"`
	} `json:"cache"`
	MediaServersCount int `json:"mediaServersCount"`
}

// ExportZip creates a sanitized diagnostic zip archive at destPath.
func ExportZip(destPath string, opts Options) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmpPath := destPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)

	rep := summaryReport{
		ExportedAt:        time.Now().UTC().Format(time.RFC3339),
		AppVersion:        opts.AppVersion,
		OS:                runtime.GOOS,
		Arch:              runtime.GOARCH,
		GoVersion:         runtime.Version(),
		NumCPU:            runtime.NumCPU(),
		MpvPath:           opts.MpvPath,
		Hwdec:             opts.Hwdec,
		MediaServersCount: opts.MediaServersCount,
	}
	rep.Gateway.Running = opts.GatewayRunning
	rep.Gateway.PID = opts.GatewayPID
	rep.Gateway.Addr = opts.GatewayAddr
	rep.Gateway.Restarts = opts.GatewayRestarts
	rep.Cache.TotalBytes = opts.CacheTotalBytes
	rep.Cache.CoversBytes = opts.CacheCoversBytes
	rep.Cache.DanmakuBytes = opts.CacheDanmakuBytes
	rep.Cache.FeedsBytes = opts.CacheFeedsBytes

	if repBytes, err := json.MarshalIndent(rep, "", "  "); err == nil {
		if w, err := zw.Create("diagnostics.json"); err == nil {
			_, _ = w.Write(repBytes)
		}
	}

	seenLogs := map[string]bool{}
	for _, lp := range opts.LogFiles {
		addLogFile(zw, lp, seenLogs)
	}
	if len(opts.LogFiles) > 0 {
		logDir := filepath.Dir(opts.LogFiles[0])
		if entries, err := os.ReadDir(logDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.Contains(strings.ToLower(e.Name()), "gateway") && strings.HasSuffix(e.Name(), ".log") {
					addLogFile(zw, filepath.Join(logDir, e.Name()), seenLogs)
				}
			}
		}
	}

	if opts.DataDir != "" {
		cfgNames := []string{
			"settings.json",
			"servers.json",
			"sources.json",
			"iptv_overrides.json",
		}
		for _, name := range cfgNames {
			p := filepath.Join(opts.DataDir, name)
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			sanitized, err := SanitizeJSON(raw)
			if err != nil {
				sanitized = []byte(fmt.Sprintf(`{"error": "redacted non-json config (%d bytes)"}`, len(raw)))
			}
			if w, err := zw.Create("config/" + name); err == nil {
				_, _ = w.Write(sanitized)
			}
		}
	}

	if err := zw.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, destPath)
}

func addLogFile(zw *zip.Writer, path string, seen map[string]bool) {
	if path == "" || seen[path] {
		return
	}
	seen[path] = true
	src, err := os.Open(path)
	if err != nil {
		return
	}
	defer src.Close()
	w, err := zw.Create("logs/" + filepath.Base(path))
	if err != nil {
		return
	}
	_, _ = io.Copy(w, io.LimitReader(src, 16<<20))
}

// SanitizeJSON redacts sensitive keys (tokens, passwords, secrets, API keys)
// and sensitive URL query parameters from arbitrary JSON config bytes.
func SanitizeJSON(raw []byte) ([]byte, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	redacted := sanitizeValue(v)
	return json.MarshalIndent(redacted, "", "  ")
}

func sanitizeValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if isSensitiveKey(k) {
				if s, ok := val.(string); ok && s == "" {
					out[k] = ""
				} else {
					out[k] = "***REDACTED***"
				}
				continue
			}
			out[k] = sanitizeValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = sanitizeValue(item)
		}
		return out
	case string:
		return sanitizeStringURL(x)
	default:
		return v
	}
}

func isSensitiveKey(k string) bool {
	lk := strings.ToLower(k)
	for _, needle := range []string{"token", "password", "passwd", "secret", "apikey", "api_key", "authorization", "cookie"} {
		if strings.Contains(lk, needle) {
			return true
		}
	}
	return false
}

func sanitizeStringURL(s string) string {
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil || u.RawQuery == "" {
		return s
	}
	q := u.Query()
	changed := false
	for k := range q {
		if isSensitiveKey(k) {
			q.Set(k, "REDACTED")
			changed = true
		}
	}
	if !changed {
		return s
	}
	u.RawQuery = q.Encode()
	return u.String()
}
