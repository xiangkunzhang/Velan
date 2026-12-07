package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func startTestGateway(t *testing.T) *Gateway {
	t.Helper()
	gw := New(Options{})
	ctx, cancel := context.WithCancel(context.Background())
	if err := gw.Start(ctx); err != nil {
		cancel()
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		_ = gw.Shutdown(shutCtx)
	})
	return gw
}

func TestGatewayLifecycleAndHealth(t *testing.T) {
	gw := startTestGateway(t)
	if !gw.Running() {
		t.Fatal("expected gateway to be running")
	}
	if !strings.HasPrefix(gw.Addr(), "127.0.0.1:") {
		t.Fatalf("unexpected addr: %s", gw.Addr())
	}

	resp, err := http.Get(gw.BaseURL() + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", resp.StatusCode)
	}

	st := gw.Stats()
	if !st.Running || st.Addr != gw.Addr() {
		t.Fatalf("unexpected stats: %+v", st)
	}
}

func TestGatewayHeaderInjectionAndRange206(t *testing.T) {
	payload := make([]byte, 512*1024)
	for i := range payload {
		payload[i] = byte((i*31 + 7) % 251)
	}
	modTime := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "https://media.example.com/" {
			http.Error(w, "missing referer", http.StatusForbidden)
			return
		}
		if r.Header.Get("User-Agent") != "VelanTest/1.0" {
			http.Error(w, "bad ua", http.StatusForbidden)
			return
		}
		if r.Header.Get("X-Custom-Token") != "secret-123" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		http.ServeContent(w, r, "sample.mp4", modTime, bytes.NewReader(payload))
	}))
	defer upstream.Close()

	gw := startTestGateway(t)
	proxyURL, routeID, err := gw.RegisterStream(StreamSpec{
		URL: upstream.URL + "/sample.mp4",
		Headers: map[string]string{
			"Referer":        "https://media.example.com/",
			"User-Agent":     "VelanTest/1.0",
			"X-Custom-Token": "secret-123",
		},
	})
	if err != nil {
		t.Fatalf("RegisterStream: %v", err)
	}

	// Sequential Range 206 seek checks.
	ranges := [][2]int{
		{0, 1023},
		{102400, 204799},
		{len(payload) - 4096, len(payload) - 1},
	}
	for _, rg := range ranges {
		req, _ := http.NewRequest(http.MethodGet, proxyURL, nil)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", rg[0], rg[1]))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("range %v request: %v", rg, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode != http.StatusPartialContent {
			t.Fatalf("range %v status = %d, want 206", rg, resp.StatusCode)
		}
		wantCR := fmt.Sprintf("bytes %d-%d/%d", rg[0], rg[1], len(payload))
		if gotCR := resp.Header.Get("Content-Range"); gotCR != wantCR {
			t.Fatalf("Content-Range = %q, want %q", gotCR, wantCR)
		}
		if !bytes.Equal(body, payload[rg[0]:rg[1]+1]) {
			t.Fatalf("range %v payload mismatch (got %d bytes)", rg, len(body))
		}
	}

	// Concurrent full & range reads under -race.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			start := (idx * 16384) % (len(payload) - 8192)
			end := start + 8191
			req, _ := http.NewRequest(http.MethodGet, proxyURL, nil)
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("worker %d: %v", idx, err)
				return
			}
			got, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusPartialContent {
				t.Errorf("worker %d status = %d", idx, resp.StatusCode)
				return
			}
			if sha256.Sum256(got) != sha256.Sum256(payload[start:end+1]) {
				t.Errorf("worker %d hash mismatch", idx)
			}
		}(i)
	}
	wg.Wait()

	gw.UnregisterStream(routeID)
	resp, err := http.Get(proxyURL)
	if err != nil {
		t.Fatalf("GET after unregister: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status after unregister = %d, want 404", resp.StatusCode)
	}
}

func TestGatewayContextCascadingCancellation(t *testing.T) {
	upstreamCancelled := make(chan struct{}, 1)
	upstreamStarted := make(chan struct{}, 1)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			_, _ = w.Write([]byte("chunk0"))
			f.Flush()
		}
		select {
		case upstreamStarted <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		select {
		case upstreamCancelled <- struct{}{}:
		default:
		}
	}))
	defer upstream.Close()

	gw := startTestGateway(t)
	proxyURL, _, err := gw.RegisterStream(StreamSpec{URL: upstream.URL + "/live.ts"})
	if err != nil {
		t.Fatalf("RegisterStream: %v", err)
	}

	reqCtx, reqCancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, proxyURL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	select {
	case <-upstreamStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream did not start in time")
	}

	// Cancel client request and close body -> upstream context must cancel promptly.
	reqCancel()
	_ = resp.Body.Close()

	select {
	case <-upstreamCancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream context was not cancelled when client disconnected")
	}

	// Wait briefly for defer activeStreams.Add(-1) to settle.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if gw.Stats().ActiveStreams == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected ActiveStreams == 0, got %d", gw.Stats().ActiveStreams)
}

func TestGatewayHLSRewriteAndSegmentHeaders(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "https://hls.example.com/" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/live/index.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n#EXTINF:4.0,\nseg0.ts\n")
		case "/live/key.bin":
			_, _ = w.Write([]byte("0123456789abcdef"))
		case "/live/seg0.ts":
			_, _ = w.Write([]byte("TS-SEGMENT-DATA"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	gw := startTestGateway(t)
	proxyURL, _, err := gw.RegisterStream(StreamSpec{
		URL: upstream.URL + "/live/index.m3u8",
		Headers: map[string]string{
			"Referer": "https://hls.example.com/",
		},
		RewriteHLS: true,
	})
	if err != nil {
		t.Fatalf("RegisterStream: %v", err)
	}

	resp, err := http.Get(proxyURL)
	if err != nil {
		t.Fatalf("GET playlist: %v", err)
	}
	manifestBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	manifest := string(manifestBytes)

	if !strings.Contains(manifest, gw.BaseURL()+"/s/") {
		t.Fatalf("expected rewritten gateway URLs in manifest:\n%s", manifest)
	}

	// Extract rewritten key URL and segment URL and verify both fetch cleanly with injected Referer.
	var urls []string
	for _, line := range strings.Split(manifest, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "http://") {
			urls = append(urls, line)
		} else if idx := strings.Index(line, `URI="http://`); idx >= 0 {
			s := line[idx+5:]
			if end := strings.IndexByte(s, '"'); end >= 0 {
				urls = append(urls, s[:end])
			}
		}
	}
	if len(urls) != 2 {
		t.Fatalf("expected 2 rewritten URLs, got %d: %v\nmanifest:\n%s", len(urls), urls, manifest)
	}

	for _, u := range urls {
		r, err := http.Get(u)
		if err != nil {
			t.Fatalf("GET rewritten %s: %v", u, err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusOK || len(b) == 0 {
			t.Fatalf("GET rewritten %s status=%d len=%d", u, r.StatusCode, len(b))
		}
	}

	gw.ResetCache()
	if gw.Stats().RouteCount != 0 {
		t.Fatalf("expected RouteCount == 0 after ResetCache, got %d", gw.Stats().RouteCount)
	}
}

func TestGatewayBoundHeadersAndRefresh(t *testing.T) {
	var cdnGotAuth, cdnGotReferer string
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnGotAuth = r.Header.Get("Authorization")
		cdnGotReferer = r.Header.Get("Referer")
		_, _ = w.Write([]byte("cdn-ok"))
	}))
	defer cdn.Close()

	var authCalls int
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			if r.Header.Get("Authorization") != "Bearer secret" {
				http.Error(w, "missing origin auth", http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, cdn.URL+"/file.mp4", http.StatusFound)
		case "/expiring":
			authCalls++
			if r.Header.Get("Authorization") == "Bearer expired" {
				http.Error(w, "expired", http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Authorization") == "Bearer fresh" {
				_, _ = w.Write([]byte("refreshed-ok"))
				return
			}
			http.Error(w, "bad token", http.StatusForbidden)
		}
	}))
	defer origin.Close()

	gw := startTestGateway(t)

	// 1. Cross-origin redirect must strip Authorization while keeping Referer.
	proxyRedirect, _, err := gw.RegisterStream(StreamSpec{
		URL: origin.URL + "/redirect",
		Headers: map[string]string{
			"Authorization": "Bearer secret",
			"Referer":       "https://origin.example.com/",
		},
	})
	if err != nil {
		t.Fatalf("RegisterStream redirect: %v", err)
	}
	resp, err := http.Get(proxyRedirect)
	if err != nil {
		t.Fatalf("GET redirect: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "cdn-ok" {
		t.Fatalf("redirect body = %q, want cdn-ok", string(body))
	}
	if cdnGotAuth != "" {
		t.Fatalf("cross-origin redirect leaked Authorization=%q", cdnGotAuth)
	}
	if cdnGotReferer != "https://origin.example.com/" {
		t.Fatalf("expected Referer preserved, got %q", cdnGotReferer)
	}

	// 2. Refresh callback triggers once on 401 and succeeds on retry.
	proxyExp, _, err := gw.RegisterStream(StreamSpec{
		URL: origin.URL + "/expiring",
		Headers: map[string]string{
			"Authorization": "Bearer expired",
		},
		Refresh: func(ctx context.Context) (string, map[string]string, error) {
			return origin.URL + "/expiring", map[string]string{"Authorization": "Bearer fresh"}, nil
		},
	})
	if err != nil {
		t.Fatalf("RegisterStream expiring: %v", err)
	}
	resp2, err := http.Get(proxyExp)
	if err != nil {
		t.Fatalf("GET expiring: %v", err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || string(body2) != "refreshed-ok" {
		t.Fatalf("refresh status=%d body=%q, want 200 refreshed-ok", resp2.StatusCode, string(body2))
	}
	if authCalls != 2 {
		t.Fatalf("authCalls = %d, want 2", authCalls)
	}
}
