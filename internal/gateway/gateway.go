// Package gateway implements Velan's in-process HTTP streaming proxy
// listening on 127.0.0.1:0. It provides in-memory route registration, custom
// HTTP header injection, full HTTP Range 206 support, HLS manifest rewriting,
// sync.Pool buffer reuse, and context-cascading upstream cancellation.
package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const defaultBufSize = 64 * 1024

// Options configures the in-process Gateway.
type Options struct {
	// Addr overrides the listen address (defaults to "127.0.0.1:0").
	Addr string
	// HTTPClient overrides the upstream HTTP client used for proxying.
	HTTPClient *http.Client
}

// RefreshFunc re-resolves an expiring upstream media URL and its headers.
type RefreshFunc func(ctx context.Context) (url string, headers map[string]string, err error)

// StreamSpec describes an upstream media stream to proxy through the gateway.
type StreamSpec struct {
	URL         string
	Headers     map[string]string
	ContentType string
	RewriteHLS  bool
	TTL         time.Duration
	Refresh     RefreshFunc
}

// Stats reports live gateway metrics for diagnostics and status indicators.
type Stats struct {
	Running       bool      `json:"running"`
	Addr          string    `json:"addr"`
	StartedAt     time.Time `json:"startedAt,omitempty"`
	ActiveStreams int64     `json:"activeStreams"`
	TotalRequests int64     `json:"totalRequests"`
	BytesProxied  int64     `json:"bytesProxied"`
	RouteCount    int       `json:"routeCount"`
}

type registeredStream struct {
	id        string
	origin    string
	spec      StreamSpec
	createdAt time.Time
}

// Gateway is an in-process HTTP streaming proxy server.
type Gateway struct {
	addrOpt string
	client  *http.Client
	token   string
	bufPool sync.Pool

	mu      sync.RWMutex
	running bool
	addr    string
	ln      net.Listener
	srv     *http.Server
	started time.Time
	cancel  context.CancelFunc

	routesMu sync.RWMutex
	routes   map[string]registeredStream
	handlers map[string]http.Handler

	seq           atomic.Uint64
	activeStreams atomic.Int64
	totalRequests atomic.Int64
	bytesProxied  atomic.Int64
}

// New creates a new unstarted in-process Gateway.
func New(opts Options) *Gateway {
	addr := opts.Addr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	client := opts.HTTPClient
	if client == nil {
		transport := &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			MaxIdleConns:          128,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
			ForceAttemptHTTP2:     true,
		}
		client = &http.Client{
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("gateway: stopped after 10 redirects")
				}
				if len(via) > 0 && originOf(req.URL) != originOf(via[0].URL) {
					stripCredentialHeaders(req.Header)
				}
				return nil
			},
		}
	}

	b := make([]byte, 16)
	_, _ = rand.Read(b)

	return &Gateway{
		addrOpt:  addr,
		client:   client,
		token:    hex.EncodeToString(b),
		routes:   make(map[string]registeredStream),
		handlers: make(map[string]http.Handler),
		bufPool: sync.Pool{
			New: func() any {
				buf := make([]byte, defaultBufSize)
				return &buf
			},
		},
	}
}

// Start binds the local listener and starts serving in a background goroutine.
// It returns as soon as the listener is bound; shutting down ctx stops the server.
func (g *Gateway) Start(ctx context.Context) error {
	g.mu.Lock()
	if g.running {
		g.mu.Unlock()
		return errors.New("gateway: already running")
	}

	ln, err := net.Listen("tcp", g.addrOpt)
	if err != nil {
		g.mu.Unlock()
		return fmt.Errorf("gateway listen %s: %w", g.addrOpt, err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	srv := &http.Server{
		Handler:           http.HandlerFunc(g.serveHTTP),
		ReadHeaderTimeout: 5 * time.Second,
	}

	g.ln = ln
	g.srv = srv
	g.addr = ln.Addr().String()
	g.started = time.Now()
	g.cancel = cancel
	g.running = true
	g.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			g.mu.Lock()
			g.running = false
			g.mu.Unlock()
		}
	}()

	go func() {
		<-runCtx.Done()
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		_ = g.Shutdown(shutCtx)
	}()

	return nil
}

// Shutdown gracefully stops the gateway HTTP server.
func (g *Gateway) Shutdown(ctx context.Context) error {
	g.mu.Lock()
	if !g.running {
		g.mu.Unlock()
		return nil
	}
	srv := g.srv
	cancel := g.cancel
	g.running = false
	g.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if srv != nil {
		return srv.Shutdown(ctx)
	}
	return nil
}

// Running reports whether the gateway listener is active.
func (g *Gateway) Running() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.running
}

// Addr returns the bound host:port (e.g. "127.0.0.1:54321").
func (g *Gateway) Addr() string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.addr
}

// BaseURL returns the HTTP base URL (e.g. "http://127.0.0.1:54321").
func (g *Gateway) BaseURL() string {
	addr := g.Addr()
	if addr == "" {
		return ""
	}
	return "http://" + addr
}

// Stats returns a snapshot of current gateway metrics.
func (g *Gateway) Stats() Stats {
	g.mu.RLock()
	running := g.running
	addr := g.addr
	started := g.started
	g.mu.RUnlock()

	g.routesMu.RLock()
	routeCount := len(g.routes)
	g.routesMu.RUnlock()

	return Stats{
		Running:       running,
		Addr:          addr,
		StartedAt:     started,
		ActiveStreams: g.activeStreams.Load(),
		TotalRequests: g.totalRequests.Load(),
		BytesProxied:  g.bytesProxied.Load(),
		RouteCount:    routeCount,
	}
}

// RegisterStream registers an upstream media URL with optional custom headers
// and returns the local proxy URL and route ID.
func (g *Gateway) RegisterStream(spec StreamSpec) (proxyURL string, routeID string, err error) {
	if strings.TrimSpace(spec.URL) == "" {
		return "", "", errors.New("gateway: empty stream URL")
	}
	u, err := url.Parse(spec.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", fmt.Errorf("gateway: unsupported stream URL scheme: %q", spec.URL)
	}

	// Copy headers map so caller mutations do not race with proxy reads.
	var hdrCopy map[string]string
	if len(spec.Headers) > 0 {
		hdrCopy = make(map[string]string, len(spec.Headers))
		for k, v := range spec.Headers {
			hdrCopy[k] = v
		}
	}
	spec.Headers = hdrCopy

	id := fmt.Sprintf("r%d", g.seq.Add(1))
	g.routesMu.Lock()
	g.routes[id] = registeredStream{
		id:        id,
		origin:    originOf(u),
		spec:      spec,
		createdAt: time.Now(),
	}
	g.routesMu.Unlock()

	base := g.BaseURL()
	if base == "" {
		return "", id, errors.New("gateway: server not started")
	}
	return fmt.Sprintf("%s/s/%s/stream/%s", base, g.token, id), id, nil
}

// UnregisterStream removes a previously registered stream route.
func (g *Gateway) UnregisterStream(routeID string) {
	if routeID == "" {
		return
	}
	g.routesMu.Lock()
	delete(g.routes, routeID)
	g.routesMu.Unlock()
}

// RegisterHandler mounts a custom handler under /s/<token>/ext/<name>.
func (g *Gateway) RegisterHandler(name string, h http.Handler) string {
	name = strings.TrimPrefix(name, "/")
	g.routesMu.Lock()
	g.handlers[name] = h
	g.routesMu.Unlock()
	if base := g.BaseURL(); base != "" {
		return fmt.Sprintf("%s/s/%s/ext/%s", base, g.token, name)
	}
	return ""
}

// UnregisterHandler removes a custom handler mounted at name.
func (g *Gateway) UnregisterHandler(name string) {
	name = strings.TrimPrefix(name, "/")
	g.routesMu.Lock()
	delete(g.handlers, name)
	g.routesMu.Unlock()
}

// ResetCache clears all dynamically registered stream routes and idle upstream connections.
func (g *Gateway) ResetCache() {
	g.routesMu.Lock()
	clear(g.routes)
	g.routesMu.Unlock()
	if tr, ok := g.client.Transport.(*http.Transport); ok {
		tr.CloseIdleConnections()
	}
}

func (g *Gateway) lookupRoute(id string) (registeredStream, bool) {
	g.routesMu.RLock()
	rt, ok := g.routes[id]
	g.routesMu.RUnlock()
	if !ok {
		return registeredStream{}, false
	}
	if rt.spec.TTL > 0 && time.Since(rt.createdAt) > rt.spec.TTL {
		g.UnregisterStream(id)
		return registeredStream{}, false
	}
	return rt, true
}

func (g *Gateway) updateRouteSpec(id, newURL string, newHeaders map[string]string) {
	u, err := url.Parse(newURL)
	if err != nil {
		return
	}
	var hdrCopy map[string]string
	if len(newHeaders) > 0 {
		hdrCopy = make(map[string]string, len(newHeaders))
		for k, v := range newHeaders {
			hdrCopy[k] = v
		}
	}
	g.routesMu.Lock()
	if rt, ok := g.routes[id]; ok {
		rt.spec.URL = newURL
		rt.spec.Headers = hdrCopy
		rt.origin = originOf(u)
		rt.createdAt = time.Now()
		g.routes[id] = rt
	}
	g.routesMu.Unlock()
}

func (g *Gateway) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `{"ok":true,"addr":%q}`, g.Addr())
		return
	}

	prefix := "/s/" + g.token + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)

	switch {
	case strings.HasPrefix(rest, "stream/"):
		routeID := strings.TrimPrefix(rest, "stream/")
		g.handleStream(w, r, routeID)
	case rest == "hls":
		g.handleHLSSegment(w, r)
	case strings.HasPrefix(rest, "ext/"):
		name := strings.TrimPrefix(rest, "ext/")
		g.routesMu.RLock()
		h := g.handlers[name]
		g.routesMu.RUnlock()
		if h == nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		h.ServeHTTP(w, r)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}
