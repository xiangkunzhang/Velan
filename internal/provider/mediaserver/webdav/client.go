// Package webdav implements a zero-dependency WebDAV media browser and
// playback source resolver.
package webdav

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

// Client connects to a WebDAV server using PROPFIND and HTTP Basic/Bearer auth.
type Client struct {
	sourceID string
	baseURL  *url.URL
	authHdr  string
	http     *http.Client
}

// Config configures a WebDAV Client.
type Config struct {
	SourceID string
	BaseURL  string
	Username string
	Password string
	Token    string
	HTTP     *http.Client
}

// New creates a WebDAV Client.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("webdav: invalid base URL %q", cfg.BaseURL)
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	var auth string
	if cfg.Token != "" {
		auth = "Bearer " + cfg.Token
	} else if cfg.Username != "" || cfg.Password != "" {
		auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(cfg.Username+":"+cfg.Password))
	}
	src := cfg.SourceID
	if src == "" {
		src = "webdav:" + u.Host
	}
	return &Client{
		sourceID: src,
		baseURL:  u,
		authHdr:  auth,
		http:     hc,
	}, nil
}

// Ping performs a lightweight Depth:0 PROPFIND to check server reachability.
func (c *Client) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", c.baseURL.String()+"/", nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Depth", "0")
	if c.authHdr != "" {
		req.Header.Set("Authorization", c.authHdr)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("webdav ping status %d", resp.StatusCode)
	}
	return time.Since(start), nil
}

// Browse lists folders and media files at relPath (e.g. "/" or "/Movies").
func (c *Client) Browse(ctx context.Context, relPath string) ([]core.Item, error) {
	target := c.resolvePath(relPath)
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", target, strings.NewReader(`<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:displayname/><d:resourcetype/><d:getcontentlength/><d:getcontenttype/></d:prop></d:propfind>`))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml")
	if c.authHdr != "" {
		req.Header.Set("Authorization", c.authHdr)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("webdav propfind status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return c.parseMultistatus(body, target)
}

// ResolvePlay builds a core.PlaySource for the given WebDAV file path.
func (c *Client) ResolvePlay(relPath, title string) *core.PlaySource {
	u := c.resolvePath(relPath)
	var hdrs map[string]string
	if c.authHdr != "" {
		hdrs = map[string]string{"Authorization": c.authHdr}
	}
	if title == "" {
		title = path.Base(relPath)
	}
	return &core.PlaySource{
		Ref:     core.ItemRef{Source: c.sourceID, Kind: core.KindFile, ID: relPath},
		Title:   title,
		URL:     u,
		Kind:    core.StreamMP4,
		Headers: hdrs,
	}
}

func (c *Client) resolvePath(relPath string) string {
	clean := "/" + strings.TrimLeft(relPath, "/")
	u := *c.baseURL
	u.Path = strings.TrimRight(c.baseURL.Path, "/") + clean
	return u.String()
}

type multistatusXML struct {
	Responses []responseXML `xml:"response"`
}

type responseXML struct {
	Href     string      `xml:"href"`
	Propstat propstatXML `xml:"propstat"`
}

type propstatXML struct {
	Prop propXML `xml:"prop"`
}

type propXML struct {
	DisplayName   string          `xml:"displayname"`
	ContentLength int64           `xml:"getcontentlength"`
	ContentType   string          `xml:"getcontenttype"`
	ResourceType  resourceTypeXML `xml:"resourcetype"`
}

type resourceTypeXML struct {
	Collection *struct{} `xml:"collection"`
}

func (c *Client) parseMultistatus(data []byte, reqURL string) ([]core.Item, error) {
	var ms multistatusXML
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("webdav parse xml: %w", err)
	}
	reqU, _ := url.Parse(reqURL)
	reqPath := ""
	if reqU != nil {
		reqPath = strings.TrimRight(reqU.Path, "/")
	}

	var items []core.Item
	for _, r := range ms.Responses {
		hrefU, err := url.Parse(r.Href)
		if err != nil {
			continue
		}
		p := hrefU.Path
		if strings.TrimRight(p, "/") == reqPath {
			continue // skip self
		}
		rel := strings.TrimPrefix(p, strings.TrimRight(c.baseURL.Path, "/"))
		if rel == "" {
			rel = "/"
		}
		name := strings.TrimSpace(r.Propstat.Prop.DisplayName)
		if name == "" {
			name = path.Base(strings.TrimRight(p, "/"))
		}
		isDir := r.Propstat.Prop.ResourceType.Collection != nil || strings.HasSuffix(p, "/")
		kind := classifyMediaExt(name, isDir)
		items = append(items, core.Item{
			Ref: core.ItemRef{
				Source: c.sourceID,
				Kind:   kind,
				ID:     rel,
			},
			Title:    name,
			Playable: !isDir,
		})
	}
	return items, nil
}

func classifyMediaExt(name string, isDir bool) core.Kind {
	if isDir {
		return core.KindFolder
	}
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".mp3", ".flac", ".aac", ".wav", ".m4a", ".ogg", ".opus":
		return core.KindAudio
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic":
		return core.KindImage
	default:
		return core.KindFile
	}
}
