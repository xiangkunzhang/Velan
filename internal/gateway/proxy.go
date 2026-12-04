package gateway

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (g *Gateway) handleStream(w http.ResponseWriter, r *http.Request, routeID string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	spec, ok := g.lookupRoute(routeID)
	if !ok {
		http.Error(w, "stream route not found", http.StatusNotFound)
		return
	}
	g.proxyUpstream(w, r, spec, routeID)
}

func (g *Gateway) handleHLSSegment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	routeID := q.Get("route")
	rawURL := q.Get("u")
	if routeID == "" || rawURL == "" {
		http.Error(w, "missing route or u", http.StatusBadRequest)
		return
	}
	parentSpec, ok := g.lookupRoute(routeID)
	if !ok {
		http.Error(w, "parent stream route not found", http.StatusNotFound)
		return
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		http.Error(w, "invalid target url", http.StatusBadRequest)
		return
	}
	segSpec := StreamSpec{
		URL:        rawURL,
		Headers:    parentSpec.Headers,
		RewriteHLS: isHLSURL(rawURL),
	}
	g.proxyUpstream(w, r, segSpec, routeID)
}

func (g *Gateway) proxyUpstream(w http.ResponseWriter, r *http.Request, spec StreamSpec, routeID string) {
	g.totalRequests.Add(1)
	g.activeStreams.Add(1)
	defer g.activeStreams.Add(-1)

	// Bind upstream request to r.Context() so client disconnect or seek
	// immediately cancels the upstream HTTP request.
	upReq, err := http.NewRequestWithContext(r.Context(), r.Method, spec.URL, nil)
	if err != nil {
		http.Error(w, "bad upstream url", http.StatusBadGateway)
		return
	}

	// Forward range & conditional headers from the player.
	for _, h := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"} {
		if v := r.Header.Get(h); v != "" {
			upReq.Header.Set(h, v)
		}
	}

	// Inject custom route headers (Referer, User-Agent, Cookie, Authorization, etc.).
	for k, v := range spec.Headers {
		upReq.Header.Set(k, v)
	}

	resp, err := g.client.Do(upReq)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		http.Error(w, "upstream request failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if spec.ContentType != "" {
		ct = spec.ContentType
	}

	// Rewrite HLS playlists so child playlists, segments, and keys also flow through the gateway.
	if r.Method == http.MethodGet && resp.StatusCode >= 200 && resp.StatusCode < 300 &&
		(spec.RewriteHLS || isHLSContentType(ct) || isHLSURL(spec.URL)) {
		g.writeRewrittenHLS(w, resp, spec.URL, routeID)
		return
	}

	// Copy response headers relevant to Range 206 / media playback.
	for _, h := range []string{
		"Accept-Ranges",
		"Content-Range",
		"Content-Length",
		"ETag",
		"Last-Modified",
		"Cache-Control",
	} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if w.Header().Get("Accept-Ranges") == "" && resp.StatusCode == http.StatusPartialContent {
		w.Header().Set("Accept-Ranges", "bytes")
	}

	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}

	bufPtr := g.bufPool.Get().(*[]byte)
	defer g.bufPool.Put(bufPtr)

	n, _ := copyWithFlush(w, resp.Body, *bufPtr)
	if n > 0 {
		g.bytesProxied.Add(n)
	}
}

func (g *Gateway) writeRewrittenHLS(w http.ResponseWriter, resp *http.Response, manifestURL, routeID string) {
	const maxManifestBytes = 8 << 20 // 8 MiB safety cap for playlists
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes))
	if err != nil {
		http.Error(w, "read playlist failed", http.StatusBadGateway)
		return
	}

	baseURL, err := url.Parse(manifestURL)
	if err != nil {
		http.Error(w, "invalid manifest url", http.StatusBadGateway)
		return
	}

	rewritten := rewriteM3U8(string(body), baseURL, func(resolved string) string {
		return g.BaseURL() + "/s/" + g.token + "/hls?route=" + url.QueryEscape(routeID) + "&u=" + url.QueryEscape(resolved)
	})

	out := []byte(rewritten)
	g.bytesProxied.Add(int64(len(out)))
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Del("Content-Range")
	w.Header().Set("Content-Length", strconvItoa(len(out)))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, bytes.NewReader(out))
}

func copyWithFlush(w io.Writer, r io.Reader, buf []byte) (int64, error) {
	flusher, canFlush := w.(http.Flusher)
	var total int64
	for {
		nr, er := r.Read(buf)
		if nr > 0 {
			nw, ew := w.Write(buf[:nr])
			if nw > 0 {
				total += int64(nw)
			}
			if ew != nil {
				return total, ew
			}
			if nr != nw {
				return total, io.ErrShortWrite
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if er != nil {
			if er == io.EOF {
				return total, nil
			}
			return total, er
		}
	}
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func isHLSContentType(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.Contains(ct, "application/vnd.apple.mpegurl") ||
		strings.Contains(ct, "application/x-mpegurl")
}

func isHLSURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return strings.HasSuffix(strings.ToLower(raw), ".m3u8")
	}
	return strings.HasSuffix(strings.ToLower(u.Path), ".m3u8")
}
