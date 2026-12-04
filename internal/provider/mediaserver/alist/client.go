// Package alist implements an Alist v3 API client for browsing, searching,
// and resolving media playback URLs.
package alist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

// Client communicates with an Alist v3 server.
type Client struct {
	sourceID string
	baseURL  string
	username string
	password string
	http     *http.Client

	mu    sync.RWMutex
	token string
}

// Config configures an Alist Client.
type Config struct {
	SourceID string
	BaseURL  string
	Username string
	Password string
	Token    string
	HTTP     *http.Client
}

// New creates an Alist Client.
func New(cfg Config) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, fmt.Errorf("alist: invalid base URL %q", cfg.BaseURL)
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	src := cfg.SourceID
	if src == "" {
		src = "alist:" + base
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

// Ping checks server availability via /api/public/settings.
func (c *Client) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/public/settings", nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("alist ping status %d", resp.StatusCode)
	}
	return time.Since(start), nil
}

// Login authenticates with username/password and caches the returned JWT token.
func (c *Client) Login(ctx context.Context) error {
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	err := c.postJSON(ctx, "/api/auth/login", map[string]any{
		"username": c.username,
		"password": c.password,
	}, false, &out)
	if err != nil {
		return err
	}
	if out.Code != 200 {
		return fmt.Errorf("alist login failed (%d): %s", out.Code, out.Message)
	}
	c.mu.Lock()
	c.token = out.Data.Token
	c.mu.Unlock()
	return nil
}

// Browse lists files and directories at remotePath.
func (c *Client) Browse(ctx context.Context, remotePath string) ([]core.Item, error) {
	if remotePath == "" {
		remotePath = "/"
	}
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Content []struct {
				Name  string `json:"name"`
				Size  int64  `json:"size"`
				IsDir bool   `json:"is_dir"`
				Thumb string `json:"thumb"`
			} `json:"content"`
		} `json:"data"`
	}
	err := c.postJSON(ctx, "/api/fs/list", map[string]any{
		"path":     remotePath,
		"page":     1,
		"per_page": 200,
	}, true, &out)
	if err != nil {
		return nil, err
	}
	if out.Code != 200 {
		return nil, fmt.Errorf("alist list failed (%d): %s", out.Code, out.Message)
	}

	items := make([]core.Item, 0, len(out.Data.Content))
	for _, entry := range out.Data.Content {
		fullPath := path.Join(remotePath, entry.Name)
		kind := core.KindFile
		if entry.IsDir {
			kind = core.KindFolder
		}
		items = append(items, core.Item{
			Ref:      core.ItemRef{Source: c.sourceID, Kind: kind, ID: fullPath},
			Title:    entry.Name,
			Poster:   entry.Thumb,
			Playable: !entry.IsDir,
		})
	}
	return items, nil
}

// ResolvePlay resolves the direct raw URL for an Alist file path.
func (c *Client) ResolvePlay(ctx context.Context, remotePath string) (*core.PlaySource, error) {
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Name   string `json:"name"`
			RawURL string `json:"raw_url"`
		} `json:"data"`
	}
	err := c.postJSON(ctx, "/api/fs/get", map[string]any{"path": remotePath}, true, &out)
	if err != nil {
		return nil, err
	}
	if out.Code != 200 || out.Data.RawURL == "" {
		return nil, fmt.Errorf("alist get failed (%d): %s", out.Code, out.Message)
	}
	return &core.PlaySource{
		Ref:   core.ItemRef{Source: c.sourceID, Kind: core.KindFile, ID: remotePath},
		Title: out.Data.Name,
		URL:   out.Data.RawURL,
		Kind:  core.StreamMP4,
	}, nil
}

// Search queries Alist's full-text file index.
func (c *Client) Search(ctx context.Context, keyword string) ([]core.Item, error) {
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Content []struct {
				Parent string `json:"parent"`
				Name   string `json:"name"`
				IsDir  bool   `json:"is_dir"`
			} `json:"content"`
		} `json:"data"`
	}
	err := c.postJSON(ctx, "/api/fs/search", map[string]any{
		"parent":   "/",
		"keywords": keyword,
		"page":     1,
		"per_page": 50,
	}, true, &out)
	if err != nil {
		return nil, err
	}
	if out.Code != 200 {
		return nil, fmt.Errorf("alist search failed (%d): %s", out.Code, out.Message)
	}
	items := make([]core.Item, 0, len(out.Data.Content))
	for _, entry := range out.Data.Content {
		fullPath := path.Join(entry.Parent, entry.Name)
		kind := core.KindFile
		if entry.IsDir {
			kind = core.KindFolder
		}
		items = append(items, core.Item{
			Ref:      core.ItemRef{Source: c.sourceID, Kind: kind, ID: fullPath},
			Title:    entry.Name,
			Subtitle: entry.Parent,
			Playable: !entry.IsDir,
		})
	}
	return items, nil
}

func (c *Client) postJSON(ctx context.Context, apiPath string, body any, withAuth bool, dst any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+apiPath, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if withAuth {
		c.mu.RLock()
		tok := c.token
		c.mu.RUnlock()
		if tok != "" {
			req.Header.Set("Authorization", tok)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("alist %s status %d", apiPath, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}
