package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

// TestGatewaySoakStability exercises continuous Range 206 streaming, mid-stream
// cancellations, and route churn. Set VELAN_SOAK_DURATION=4h (or use
// scripts/soak-4h.sh) for the full 4-hour stability soak.
func TestGatewaySoakStability(t *testing.T) {
	dur := 1500 * time.Millisecond
	if raw := os.Getenv("VELAN_SOAK_DURATION"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			t.Fatalf("invalid VELAN_SOAK_DURATION %q: %v", raw, err)
		}
		dur = parsed
	}

	payload := make([]byte, 256*1024)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	modTime := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "soak.mp4", modTime, bytes.NewReader(payload))
	}))
	defer upstream.Close()

	gw := startTestGateway(t)
	client := &http.Client{Timeout: 5 * time.Second}

	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()
	var baseMem runtime.MemStats
	runtime.ReadMemStats(&baseMem)

	ctx, cancel := context.WithTimeout(context.Background(), dur)
	defer cancel()

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			iter := 0
			for ctx.Err() == nil {
				iter++
				proxyURL, routeID, err := gw.RegisterStream(StreamSpec{
					URL:     upstream.URL + "/soak.mp4",
					Headers: map[string]string{"X-Soak-Worker": fmt.Sprintf("%d", workerID)},
				})
				if err != nil {
					t.Errorf("RegisterStream: %v", err)
					return
				}

				reqCtx, reqCancel := context.WithCancel(ctx)
				req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, proxyURL, nil)
				start := (iter * 4096) % (len(payload) - 8192)
				req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+8191))

				resp, err := client.Do(req)
				if err == nil {
					if iter%5 == 0 {
						// Periodically simulate seek/abort mid-stream.
						reqCancel()
					} else {
						_, _ = io.Copy(io.Discard, resp.Body)
					}
					resp.Body.Close()
				}
				reqCancel()
				gw.UnregisterStream(routeID)
			}
		}(w)
	}
	wg.Wait()

	// Allow idle transport goroutines to settle and verify no leaks.
	gw.ResetCache()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if gw.Stats().ActiveStreams == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := gw.Stats().ActiveStreams; got != 0 {
		t.Fatalf("ActiveStreams = %d after soak, want 0", got)
	}

	runtime.GC()
	endGoroutines := runtime.NumGoroutine()
	if delta := endGoroutines - baseGoroutines; delta > 16 {
		t.Fatalf("goroutine leak suspected: baseline=%d end=%d (delta=%d)", baseGoroutines, endGoroutines, delta)
	}

	var endMem runtime.MemStats
	runtime.ReadMemStats(&endMem)
	t.Logf("soak complete (%s): requests=%d bytes=%d goroutines=%d->%d heapAlloc=%d->%d",
		dur, gw.Stats().TotalRequests, gw.Stats().BytesProxied,
		baseGoroutines, endGoroutines, baseMem.HeapAlloc, endMem.HeapAlloc)
}
