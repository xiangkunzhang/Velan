// Package fnos implements a client for 飞牛 fnOS Media (Trim Media) HTTP APIs.
package fnos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

// Client connects to a 飞牛 fnOS Media server.
type Client struct {
	sourceID string
	baseURL  string
	username string
	password string
	http     *http.Client

	mu    sync.RWMutex
	token string
}

// Config configures a fnOS Client.
type Config struct {
	SourceID string
	BaseURL  string
	Username string
	Password string
	Token    string
	HTTP     *http.Client
}

// New creates a fnOS Client.
func New(cfg Config) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, fmt.Errorf("fnos: invalid base URL %q", cfg.BaseURL)
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	src := cfg.SourceID
	if src == "" {
		src = "fnos:" + base
	}
	return &Client{
		sourceID: src,
		baseURL:  base,
		username: cfg.Username,
		password: cfg.Password,
		token:    cfg.Token,
		http:     hc,
	}, nil
}

// Ping checks fnOS Media server health.
func (c *Client) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v/api/v1/sys/info", nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("fnos ping status %d", resp.StatusCode)
	}
	return time.Since(start), nil
}

// Login authenticates against fnOS Media and stores the session token.
func (c *Client) Login(ctx context.Context) error {
	raw, _ := json.Marshal(map[string]string{
		"username": c.username,
		"password": c.password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v/api/v1/login", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("fnos login status %d", resp.StatusCode)
	}
	var out struct {
		Code int `json:"code"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return err
	}
	if out.Data.Token == "" {
		return fmt.Errorf("fnos login returned empty token (code=%d)", out.Code)
	}
	c.mu.Lock()
	c.token = out.Data.Token
	c.mu.Unlock()
	return nil
}

// ListItems lists media items from fnOS.
func (c *Client) ListItems(ctx context.Context, page, pageSize int) ([]core.Item, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 60
	}
	u := fmt.Sprintf("%s/v/api/v1/item/list?page=%d&page_size=%d", c.baseURL, page, pageSize)
	return c.fetchItemList(ctx, u)
}

// Search queries fnOS Media by keyword.
func (c *Client) Search(ctx context.Context, keyword string) ([]core.Item, error) {
	u := fmt.Sprintf("%s/v/api/v1/search?q=%s", c.baseURL, url.QueryEscape(keyword))
	return c.fetchItemList(ctx, u)
}

// ResolvePlay resolves the stream URL and auth headers for a fnOS media guid.
func (c *Client) ResolvePlay(ctx context.Context, guid, title string) (*core.PlaySource, error) {
	u := fmt.Sprintf("%s/v/api/v1/play/info?guid=%s", c.baseURL, url.QueryEscape(guid))
	req, err := c.newAuthReq(ctx, http.MethodGet, u)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fnos play info status %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Data.URL == "" {
		return nil, fmt.Errorf("fnos play info returned empty url")
	}
	streamURL := out.Data.URL
	if strings.HasPrefix(streamURL, "/") {
		streamURL = c.baseURL + streamURL
	}
	c.mu.RLock()
	tok := c.token
	c.mu.RUnlock()
	var hdrs map[string]string
	if tok != "" {
		hdrs = map[string]string{"Authorization": "Bearer " + tok}
	}
	return &core.PlaySource{
		Ref:     core.ItemRef{Source: c.sourceID, Kind: core.KindMovie, ID: guid},
		Title:   title,
		URL:     streamURL,
		Kind:    core.StreamMP4,
		Headers: hdrs,
	}, nil
}

func (c *Client) fetchItemList(ctx context.Context, targetURL string) ([]core.Item, error) {
	req, err := c.newAuthReq(ctx, http.MethodGet, targetURL)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fnos list status %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			List []struct {
				GUID   string `json:"guid"`
				Title  string `json:"title"`
				Type   string `json:"type"`
				Poster string `json:"poster"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	items := make([]core.Item, 0, len(out.Data.List))
	for _, it := range out.Data.List {
		kind := core.KindMovie
		if strings.EqualFold(it.Type, "tv") || strings.EqualFold(it.Type, "series") {
			kind = core.KindSeries
		}
		poster := it.Poster
		if strings.HasPrefix(poster, "/") {
			poster = c.baseURL + poster
		}
		items = append(items, core.Item{
			Ref:      core.ItemRef{Source: c.sourceID, Kind: kind, ID: it.GUID},
			Title:    it.Title,
			Poster:   poster,
			Playable: kind == core.KindMovie,
		})
	}
	return items, nil
}

func (c *Client) newAuthReq(ctx context.Context, method, targetURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, nil)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	tok := c.token
	c.mu.RUnlock()
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	return req, nil
}
