package jfemby

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

// Client communicates with a single Jellyfin or Emby server.
type Client struct {
	cfg  ServerConfig
	http *http.Client
}

// NewClient constructs a Client for cfg.
func NewClient(cfg ServerConfig) *Client {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.Type == "" {
		cfg.Type = ServerJellyfin
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) Config() ServerConfig { return c.cfg }

func (c *Client) prefix() string {
	if c.cfg.Type == ServerEmby {
		return "/emby"
	}
	return ""
}

func (c *Client) endpoint(p string) string {
	return c.cfg.BaseURL + c.prefix() + p
}

func (c *Client) authHeader() string {
	h := `MediaBrowser Client="Velan", Device="Desktop", DeviceId="velan-desktop", Version="0.4.0"`
	if c.cfg.AccessToken != "" {
		h += fmt.Sprintf(`, Token="%s"`, c.cfg.AccessToken)
	}
	return h
}

func (c *Client) doJSON(ctx context.Context, method, fullURL string, body any, out any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, reqBody)
	if err != nil {
		return err
	}
	auth := c.authHeader()
	req.Header.Set("X-Emby-Authorization", auth)
	req.Header.Set("Authorization", auth)
	if c.cfg.AccessToken != "" {
		req.Header.Set("X-Emby-Token", c.cfg.AccessToken)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

// ProbePublicInfo auto-detects whether baseURL is Jellyfin or Emby and returns server info.
// Emby serves both /System/Info/Public and /emby/System/Info/Public (often with an empty
// ProductName), whereas Jellyfin only serves /System/Info/Public, so /emby is probed first.
func ProbePublicInfo(ctx context.Context, baseURL string) (serverType string, info PublicSystemInfo, err error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "", PublicSystemInfo{}, fmt.Errorf("服务器地址不能为空")
	}
	for _, cand := range []struct {
		typ  string
		path string
	}{
		{ServerEmby, "/emby/System/Info/Public"},
		{ServerJellyfin, "/System/Info/Public"},
	} {
		cl := NewClient(ServerConfig{BaseURL: base, Type: cand.typ})
		var res PublicSystemInfo
		if e := cl.doJSON(ctx, http.MethodGet, base+cand.path, nil, &res); e == nil && (res.ServerName != "" || res.ID != "") {
			detected := cand.typ
			if strings.Contains(strings.ToLower(res.ProductName), "emby") {
				detected = ServerEmby
			} else if strings.Contains(strings.ToLower(res.ProductName), "jellyfin") {
				detected = ServerJellyfin
			}
			return detected, res, nil
		} else {
			err = e
		}
	}
	if err == nil {
		err = fmt.Errorf("无法识别 Jellyfin 或 Emby 服务器")
	}
	return "", PublicSystemInfo{}, err
}

// AuthenticateByName logs in with username and password and stores the resulting token on c.
func (c *Client) AuthenticateByName(ctx context.Context, username, password string) (AuthenticationResult, error) {
	var res AuthenticationResult
	err := c.doJSON(ctx, http.MethodPost, c.endpoint("/Users/AuthenticateByName"), map[string]string{
		"Username": username,
		"Pw":       password,
	}, &res)
	if err != nil {
		return res, err
	}
	c.cfg.AccessToken = res.AccessToken
	c.cfg.UserID = res.User.ID
	c.cfg.Username = res.User.Name
	c.cfg.ServerID = res.ServerID
	return res, nil
}

// QuickConnectEnabled checks whether Jellyfin QuickConnect is enabled.
func (c *Client) QuickConnectEnabled(ctx context.Context) (bool, error) {
	var enabled bool
	err := c.doJSON(ctx, http.MethodGet, c.endpoint("/QuickConnect/Enabled"), nil, &enabled)
	return enabled, err
}

// QuickConnectInitiate starts a Jellyfin QuickConnect session.
func (c *Client) QuickConnectInitiate(ctx context.Context) (QuickConnectResult, error) {
	var res QuickConnectResult
	err := c.doJSON(ctx, http.MethodPost, c.endpoint("/QuickConnect/Initiate"), nil, &res)
	return res, err
}

// QuickConnectPoll checks whether the user approved the QuickConnect code.
func (c *Client) QuickConnectPoll(ctx context.Context, secret string) (QuickConnectResult, error) {
	var res QuickConnectResult
	u := c.endpoint("/QuickConnect/Connect") + "?secret=" + url.QueryEscape(secret)
	err := c.doJSON(ctx, http.MethodGet, u, nil, &res)
	return res, err
}

// AuthenticateWithQuickConnect exchanges an approved QuickConnect secret for an AccessToken.
func (c *Client) AuthenticateWithQuickConnect(ctx context.Context, secret string) (AuthenticationResult, error) {
	var res AuthenticationResult
	err := c.doJSON(ctx, http.MethodPost, c.endpoint("/Users/AuthenticateWithQuickConnect"), map[string]string{
		"Secret": secret,
	}, &res)
	if err != nil {
		return res, err
	}
	c.cfg.AccessToken = res.AccessToken
	c.cfg.UserID = res.User.ID
	c.cfg.Username = res.User.Name
	c.cfg.ServerID = res.ServerID
	return res, nil
}

// UserViews returns top-level media library views (movies, tvshows, music, etc.).
func (c *Client) UserViews(ctx context.Context) ([]BaseItemDto, error) {
	var u string
	if c.cfg.Type == ServerEmby {
		u = c.endpoint(fmt.Sprintf("/Users/%s/Views", url.PathEscape(c.cfg.UserID)))
	} else {
		u = c.endpoint("/UserViews?userId=" + url.QueryEscape(c.cfg.UserID))
	}
	var res QueryResult[BaseItemDto]
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

// ItemQueryOpts configures a library query.
type ItemQueryOpts struct {
	ParentID         string
	Recursive        bool
	IncludeItemTypes string
	Filters          string
	Genres           string
	Tags             string
	Years            string
	NameStartsWith   string
	PersonIDs        string
	SearchTerm       string
	SortBy           string
	SortOrder        string
	StartIndex       int
	Limit            int
}

// Items queries library items.
func (c *Client) Items(ctx context.Context, opts ItemQueryOpts) (QueryResult[BaseItemDto], error) {
	q := url.Values{}
	if c.cfg.Type != ServerEmby && c.cfg.UserID != "" {
		q.Set("userId", c.cfg.UserID)
	}
	if opts.ParentID != "" {
		q.Set("parentId", opts.ParentID)
	}
	if opts.Recursive {
		q.Set("recursive", "true")
	}
	if opts.IncludeItemTypes != "" {
		q.Set("includeItemTypes", opts.IncludeItemTypes)
	}
	if opts.Filters != "" {
		q.Set("filters", opts.Filters)
	}
	if opts.Genres != "" {
		q.Set("genres", opts.Genres)
	}
	if opts.Tags != "" {
		q.Set("tags", opts.Tags)
	}
	if opts.Years != "" {
		q.Set("years", opts.Years)
	}
	if opts.NameStartsWith != "" {
		q.Set("nameStartsWith", opts.NameStartsWith)
	}
	if opts.PersonIDs != "" {
		q.Set("personIds", opts.PersonIDs)
	}
	if opts.SearchTerm != "" {
		q.Set("searchTerm", opts.SearchTerm)
	}
	if opts.SortBy != "" {
		q.Set("sortBy", opts.SortBy)
	}
	if opts.SortOrder != "" {
		q.Set("sortOrder", opts.SortOrder)
	}
	q.Set("fields", "Overview,Genres,PrimaryImageAspectRatio,ProviderIds")
	q.Set("startIndex", strconv.Itoa(max(0, opts.StartIndex)))
	if opts.Limit > 0 {
		q.Set("limit", strconv.Itoa(opts.Limit))
	}

	var base string
	if c.cfg.Type == ServerEmby {
		base = c.endpoint(fmt.Sprintf("/Users/%s/Items", url.PathEscape(c.cfg.UserID)))
	} else {
		base = c.endpoint("/Items")
	}
	var res QueryResult[BaseItemDto]
	err := c.doJSON(ctx, http.MethodGet, base+"?"+q.Encode(), nil, &res)
	return res, err
}

// ResumeItems returns resumable items ("Continue Watching").
func (c *Client) ResumeItems(ctx context.Context, limit int) ([]BaseItemDto, error) {
	if limit <= 0 {
		limit = 24
	}
	q := url.Values{}
	q.Set("limit", strconv.Itoa(limit))
	q.Set("mediaTypes", "Video")
	q.Set("fields", "PrimaryImageAspectRatio,Overview")
	var base string
	if c.cfg.Type == ServerEmby {
		base = c.endpoint(fmt.Sprintf("/Users/%s/Items/Resume", url.PathEscape(c.cfg.UserID)))
	} else {
		q.Set("userId", c.cfg.UserID)
		base = c.endpoint("/UserItems/Resume")
	}
	var res QueryResult[BaseItemDto]
	if err := c.doJSON(ctx, http.MethodGet, base+"?"+q.Encode(), nil, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

// LatestItems returns recently added items.
func (c *Client) LatestItems(ctx context.Context, parentID string, limit int) ([]BaseItemDto, error) {
	if limit <= 0 {
		limit = 24
	}
	q := url.Values{}
	q.Set("limit", strconv.Itoa(limit))
	q.Set("fields", "PrimaryImageAspectRatio,Overview")
	if parentID != "" {
		q.Set("parentId", parentID)
	}
	var base string
	if c.cfg.Type == ServerEmby {
		base = c.endpoint(fmt.Sprintf("/Users/%s/Items/Latest", url.PathEscape(c.cfg.UserID)))
	} else {
		q.Set("userId", c.cfg.UserID)
		base = c.endpoint("/Items/Latest")
	}
	var res []BaseItemDto
	if err := c.doJSON(ctx, http.MethodGet, base+"?"+q.Encode(), nil, &res); err != nil {
		return nil, err
	}
	return res, nil
}

// ItemDetail returns full metadata for one item.
func (c *Client) ItemDetail(ctx context.Context, itemID string) (BaseItemDto, error) {
	u := c.endpoint(fmt.Sprintf("/Users/%s/Items/%s", url.PathEscape(c.cfg.UserID), url.PathEscape(itemID)))
	var res BaseItemDto
	err := c.doJSON(ctx, http.MethodGet, u, nil, &res)
	return res, err
}

// Seasons lists all seasons of a series.
func (c *Client) Seasons(ctx context.Context, seriesID string) ([]BaseItemDto, error) {
	u := c.endpoint(fmt.Sprintf("/Shows/%s/Seasons?userId=%s&fields=ItemCounts,PrimaryImageAspectRatio",
		url.PathEscape(seriesID), url.QueryEscape(c.cfg.UserID)))
	var res QueryResult[BaseItemDto]
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

// Episodes lists episodes for a series (optionally filtered by seasonID).
func (c *Client) Episodes(ctx context.Context, seriesID, seasonID string) ([]BaseItemDto, error) {
	q := url.Values{}
	q.Set("userId", c.cfg.UserID)
	q.Set("fields", "Overview,MediaSources,MediaStreams")
	if seasonID != "" {
		q.Set("seasonId", seasonID)
	}
	u := c.endpoint(fmt.Sprintf("/Shows/%s/Episodes?%s", url.PathEscape(seriesID), q.Encode()))
	var res QueryResult[BaseItemDto]
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

// PlaybackInfo negotiates media sources and playSessionId for itemID.
func (c *Client) PlaybackInfo(ctx context.Context, itemID string) (PlaybackInfoResponse, error) {
	u := c.endpoint(fmt.Sprintf("/Items/%s/PlaybackInfo", url.PathEscape(itemID)))
	body := map[string]any{
		"UserId":               c.cfg.UserID,
		"MaxStreamingBitrate":  140_000_000,
		"StartTimeTicks":       0,
		"EnableDirectPlay":     true,
		"EnableDirectStream":   true,
		"EnableTranscoding":    true,
		"AllowVideoStreamCopy": true,
		"AllowAudioStreamCopy": true,
	}
	var res PlaybackInfoResponse
	err := c.doJSON(ctx, http.MethodPost, u, body, &res)
	return res, err
}

func (c *Client) ReportPlaying(ctx context.Context, p PlaybackProgressPayload) error {
	return c.doJSON(ctx, http.MethodPost, c.endpoint("/Sessions/Playing"), p, nil)
}

func (c *Client) ReportProgress(ctx context.Context, p PlaybackProgressPayload) error {
	return c.doJSON(ctx, http.MethodPost, c.endpoint("/Sessions/Playing/Progress"), p, nil)
}

func (c *Client) ReportStopped(ctx context.Context, p PlaybackStopPayload) error {
	return c.doJSON(ctx, http.MethodPost, c.endpoint("/Sessions/Playing/Stopped"), p, nil)
}

// AudioLyrics fetches Jellyfin's structured lyrics for an audio item.
func (c *Client) AudioLyrics(ctx context.Context, itemID string) (LyricDto, error) {
	var res LyricDto
	u := c.endpoint(fmt.Sprintf("/Audio/%s/Lyrics", url.PathEscape(itemID)))
	err := c.doJSON(ctx, http.MethodGet, u, nil, &res)
	return res, err
}

// RefreshLibrary triggers a full library scan.
func (c *Client) RefreshLibrary(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, c.endpoint("/Library/Refresh"), nil, nil)
}

// RefreshItem refreshes metadata and images for one item.
func (c *Client) RefreshItem(ctx context.Context, itemID string) error {
	return c.RefreshItemMode(ctx, itemID, "all", true)
}

// RefreshItemMode refreshes metadata with explicit mode ("scan" | "missing" | "all").
func (c *Client) RefreshItemMode(ctx context.Context, itemID, mode string, replaceImages bool) error {
	q := url.Values{}
	q.Set("Recursive", "true")
	switch mode {
	case "scan":
		q.Set("MetadataRefreshMode", "Default")
		q.Set("ImageRefreshMode", "Default")
		q.Set("ReplaceAllMetadata", "false")
		q.Set("ReplaceAllImages", "false")
	case "all":
		q.Set("MetadataRefreshMode", "FullRefresh")
		q.Set("ImageRefreshMode", "FullRefresh")
		q.Set("ReplaceAllMetadata", "true")
		q.Set("ReplaceAllImages", strconv.FormatBool(replaceImages))
	default: // "missing"
		q.Set("MetadataRefreshMode", "FullRefresh")
		q.Set("ImageRefreshMode", "FullRefresh")
		q.Set("ReplaceAllMetadata", "false")
		q.Set("ReplaceAllImages", strconv.FormatBool(replaceImages))
	}
	u := c.endpoint(fmt.Sprintf("/Items/%s/Refresh?%s", url.PathEscape(itemID), q.Encode()))
	return c.doJSON(ctx, http.MethodPost, u, nil, nil)
}

// RemoteSearch searches remote metadata providers on the server for Movie or Series.
func (c *Client) RemoteSearch(ctx context.Context, mediaType, itemID, name string, year int32) ([]RemoteSearchResult, error) {
	return c.RemoteSearchWithProviders(ctx, mediaType, itemID, name, year, nil)
}

// RemoteSearchWithProviders searches remote metadata providers with optional year and external ProviderIds.
func (c *Client) RemoteSearchWithProviders(ctx context.Context, mediaType, itemID, name string, year int32, providerIDs map[string]string) ([]RemoteSearchResult, error) {
	kindPath := "Movie"
	switch {
	case strings.EqualFold(mediaType, "Series"):
		kindPath = "Series"
	case strings.EqualFold(mediaType, "MusicAlbum"):
		kindPath = "MusicAlbum"
	case strings.EqualFold(mediaType, "MusicArtist"):
		kindPath = "MusicArtist"
	case strings.EqualFold(mediaType, "Person"):
		kindPath = "Person"
	}
	u := c.endpoint("/Items/RemoteSearch/" + kindPath)
	searchInfo := map[string]any{}
	if name != "" {
		searchInfo["Name"] = name
	}
	if year > 0 {
		searchInfo["Year"] = year
	}
	if len(providerIDs) > 0 {
		searchInfo["ProviderIds"] = providerIDs
	}
	body := map[string]any{
		"ItemId":                   itemID,
		"IncludeDisabledProviders": false,
		"SearchInfo":               searchInfo,
	}
	var res []RemoteSearchResult
	err := c.doJSON(ctx, http.MethodPost, u, body, &res)
	return res, err
}

// ApplyRemoteSearch applies a chosen RemoteSearchResult to itemID.
func (c *Client) ApplyRemoteSearch(ctx context.Context, itemID string, res RemoteSearchResult) error {
	return c.ApplyRemoteSearchWithOptions(ctx, itemID, res, true)
}

// ApplyRemoteSearchWithOptions applies a chosen RemoteSearchResult with configurable image replacement.
func (c *Client) ApplyRemoteSearchWithOptions(ctx context.Context, itemID string, res RemoteSearchResult, replaceAllImages bool) error {
	u := c.endpoint(fmt.Sprintf("/Items/RemoteSearch/Apply/%s?replaceAllImages=%s", url.PathEscape(itemID), strconv.FormatBool(replaceAllImages)))
	return c.doJSON(ctx, http.MethodPost, u, res, nil)
}

// ListGenres returns available genre names under parentID (or whole library if empty).
func (c *Client) ListGenres(ctx context.Context, parentID string) ([]string, error) {
	q := url.Values{}
	if c.cfg.UserID != "" {
		q.Set("userId", c.cfg.UserID)
	}
	if parentID != "" {
		q.Set("parentId", parentID)
	}
	q.Set("sortBy", "SortName")
	q.Set("sortOrder", "Ascending")
	var res QueryResult[BaseItemDto]
	if err := c.doJSON(ctx, http.MethodGet, c.endpoint("/Genres?"+q.Encode()), nil, &res); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(res.Items))
	for _, g := range res.Items {
		if g.Name != "" {
			out = append(out, g.Name)
		}
	}
	return out, nil
}

// SimilarItems returns similar/related items for itemID.
func (c *Client) SimilarItems(ctx context.Context, itemID string, limit int) ([]BaseItemDto, error) {
	if limit <= 0 {
		limit = 12
	}
	q := url.Values{}
	if c.cfg.UserID != "" {
		q.Set("userId", c.cfg.UserID)
	}
	q.Set("limit", strconv.Itoa(limit))
	q.Set("fields", "PrimaryImageAspectRatio,Overview")
	var res QueryResult[BaseItemDto]
	u := c.endpoint(fmt.Sprintf("/Items/%s/Similar?%s", url.PathEscape(itemID), q.Encode()))
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

// Artists returns artists or album artists under parentID.
func (c *Client) Artists(ctx context.Context, parentID string, albumArtistsOnly bool, limit int) ([]BaseItemDto, error) {
	if limit <= 0 {
		limit = 80
	}
	path := "/Artists"
	if albumArtistsOnly {
		path = "/Artists/AlbumArtists"
	}
	q := url.Values{}
	if c.cfg.UserID != "" {
		q.Set("userId", c.cfg.UserID)
	}
	if parentID != "" {
		q.Set("parentId", parentID)
	}
	q.Set("limit", strconv.Itoa(limit))
	q.Set("fields", "PrimaryImageAspectRatio,Overview")
	var res QueryResult[BaseItemDto]
	if err := c.doJSON(ctx, http.MethodGet, c.endpoint(path+"?"+q.Encode()), nil, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

// NextUp returns upcoming episodes for a TV library or whole user view.
func (c *Client) NextUp(ctx context.Context, parentID string, limit int) ([]BaseItemDto, error) {
	if limit <= 0 {
		limit = 30
	}
	q := url.Values{}
	if c.cfg.UserID != "" {
		q.Set("userId", c.cfg.UserID)
	}
	if parentID != "" {
		q.Set("parentId", parentID)
	}
	q.Set("limit", strconv.Itoa(limit))
	q.Set("fields", "PrimaryImageAspectRatio,Overview,Genres,SeriesInfo")
	var res QueryResult[BaseItemDto]
	u := c.endpoint("/Shows/NextUp?" + q.Encode())
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

// SetFavorite marks or unmarks itemID as a favorite on the server.
func (c *Client) SetFavorite(ctx context.Context, itemID string, favorite bool) error {
	method := http.MethodPost
	if !favorite {
		method = http.MethodDelete
	}
	u := c.endpoint(fmt.Sprintf("/Users/%s/FavoriteItems/%s", url.PathEscape(c.cfg.UserID), url.PathEscape(itemID)))
	return c.doJSON(ctx, method, u, nil, nil)
}

// SetPlayed marks or unmarks itemID as played on the server.
func (c *Client) SetPlayed(ctx context.Context, itemID string, played bool) error {
	method := http.MethodPost
	if !played {
		method = http.MethodDelete
	}
	u := c.endpoint(fmt.Sprintf("/Users/%s/PlayedItems/%s", url.PathEscape(c.cfg.UserID), url.PathEscape(itemID)))
	return c.doJSON(ctx, method, u, nil, nil)
}

// ListTags returns available tag names under parentID (or whole library if empty).
func (c *Client) ListTags(ctx context.Context, parentID string) ([]string, error) {
	q := url.Values{}
	if c.cfg.UserID != "" {
		q.Set("userId", c.cfg.UserID)
	}
	if parentID != "" {
		q.Set("parentId", parentID)
	}
	var res QueryResult[BaseItemDto]
	if err := c.doJSON(ctx, http.MethodGet, c.endpoint("/Tags?"+q.Encode()), nil, &res); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(res.Items))
	for _, g := range res.Items {
		if g.Name != "" {
			out = append(out, g.Name)
		}
	}
	return out, nil
}

// GetRawItem fetches the complete raw item JSON map so edits can preserve all server fields.
func (c *Client) GetRawItem(ctx context.Context, itemID string) (map[string]any, error) {
	u := c.endpoint(fmt.Sprintf("/Users/%s/Items/%s", url.PathEscape(c.cfg.UserID), url.PathEscape(itemID)))
	var raw map[string]any
	err := c.doJSON(ctx, http.MethodGet, u, nil, &raw)
	return raw, err
}

// UpdateItem safely updates metadata fields on Jellyfin/Emby using read-merge-write
// so unedited fields (ProviderIds, People, LockData, Studios, etc.) are never wiped.
func (c *Client) UpdateItem(ctx context.Context, itemID string, payload ItemUpdatePayload) error {
	raw, err := c.GetRawItem(ctx, itemID)
	if err != nil {
		return err
	}
	if raw == nil {
		raw = make(map[string]any)
	}
	raw["Id"] = itemID
	if payload.Name != "" {
		raw["Name"] = payload.Name
	}
	raw["OriginalTitle"] = payload.OriginalTitle
	if payload.SortName != "" {
		raw["SortName"] = payload.SortName
		raw["ForcedSortName"] = payload.SortName
	}
	raw["Overview"] = payload.Overview
	if payload.ProductionYear > 0 {
		raw["ProductionYear"] = payload.ProductionYear
	}
	if payload.PremiereDate != "" {
		raw["PremiereDate"] = payload.PremiereDate
	}
	if payload.OfficialRating != "" {
		raw["OfficialRating"] = payload.OfficialRating
	}
	if payload.CommunityRating != nil {
		raw["CommunityRating"] = *payload.CommunityRating
	}
	if payload.Genres != nil {
		raw["Genres"] = payload.Genres
	}
	if payload.Tags != nil {
		raw["Tags"] = payload.Tags
	}
	if payload.Studios != nil {
		studios := make([]map[string]string, 0, len(payload.Studios))
		for _, s := range payload.Studios {
			if s != "" {
				studios = append(studios, map[string]string{"Name": s})
			}
		}
		raw["Studios"] = studios
	}
	if len(payload.ProviderIds) > 0 {
		existing, _ := raw["ProviderIds"].(map[string]any)
		if existing == nil {
			existing = map[string]any{}
		}
		for k, v := range payload.ProviderIds {
			if v == "" {
				delete(existing, k)
			} else {
				existing[k] = v
			}
		}
		raw["ProviderIds"] = existing
	}
	if payload.People != nil {
		raw["People"] = payload.People
	}
	if payload.LockData != nil {
		raw["LockData"] = *payload.LockData
	}
	if payload.LockedFields != nil {
		raw["LockedFields"] = payload.LockedFields
	}
	if payload.Album != "" {
		raw["Album"] = payload.Album
	}
	if payload.AlbumArtist != "" {
		raw["AlbumArtist"] = payload.AlbumArtist
	}
	if payload.Artists != nil {
		raw["Artists"] = payload.Artists
	}
	if payload.ParentIndexNumber != nil {
		raw["ParentIndexNumber"] = *payload.ParentIndexNumber
	}
	if payload.IndexNumber != nil {
		raw["IndexNumber"] = *payload.IndexNumber
	}
	u := c.endpoint(fmt.Sprintf("/Items/%s", url.PathEscape(itemID)))
	return c.doJSON(ctx, http.MethodPost, u, raw, nil)
}

// DeleteItemImage deletes an item image of imgType (and backdrop index when index >= 0).
func (c *Client) DeleteItemImage(ctx context.Context, itemID, imgType string, index int) error {
	if imgType == "" {
		imgType = "Primary"
	}
	p := fmt.Sprintf("/Items/%s/Images/%s", url.PathEscape(itemID), url.PathEscape(imgType))
	if imgType == "Backdrop" && index >= 0 {
		p += "/" + strconv.Itoa(index)
	}
	return c.doJSON(ctx, http.MethodDelete, c.endpoint(p), nil, nil)
}

// UploadItemImage uploads raw image bytes (base64-encoded per Emby/Jellyfin spec) for imgType.
func (c *Client) UploadItemImage(ctx context.Context, itemID, imgType string, data []byte, contentType string) error {
	if imgType == "" {
		imgType = "Primary"
	}
	if contentType == "" {
		contentType = "image/jpeg"
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	u := c.endpoint(fmt.Sprintf("/Items/%s/Images/%s", url.PathEscape(itemID), url.PathEscape(imgType)))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", c.authHeader())
	if c.cfg.AccessToken != "" {
		req.Header.Set("X-Emby-Token", c.cfg.AccessToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}
	return nil
}

// DeleteItem deletes an item from the server.
func (c *Client) DeleteItem(ctx context.Context, itemID string) error {
	u := c.endpoint(fmt.Sprintf("/Items/%s", url.PathEscape(itemID)))
	return c.doJSON(ctx, http.MethodDelete, u, nil, nil)
}

// AddToCollection adds itemID to an existing BoxSet collection.
func (c *Client) AddToCollection(ctx context.Context, collectionID, itemID string) error {
	q := url.Values{}
	q.Set("ids", itemID)
	u := c.endpoint(fmt.Sprintf("/Collections/%s/Items?%s", url.PathEscape(collectionID), q.Encode()))
	return c.doJSON(ctx, http.MethodPost, u, nil, nil)
}

// CreateCollection creates a new BoxSet collection containing itemID.
func (c *Client) CreateCollection(ctx context.Context, name, itemID string) error {
	q := url.Values{}
	q.Set("name", name)
	if itemID != "" {
		q.Set("ids", itemID)
	}
	u := c.endpoint("/Collections?" + q.Encode())
	return c.doJSON(ctx, http.MethodPost, u, nil, nil)
}

// AddToPlaylist adds itemID to an existing Playlist.
func (c *Client) AddToPlaylist(ctx context.Context, playlistID, itemID string) error {
	q := url.Values{}
	q.Set("ids", itemID)
	if c.cfg.UserID != "" {
		q.Set("userId", c.cfg.UserID)
	}
	u := c.endpoint(fmt.Sprintf("/Playlists/%s/Items?%s", url.PathEscape(playlistID), q.Encode()))
	return c.doJSON(ctx, http.MethodPost, u, nil, nil)
}

// CreatePlaylist creates a new Playlist containing itemID.
func (c *Client) CreatePlaylist(ctx context.Context, name, itemID string) error {
	body := map[string]any{
		"Name":   name,
		"UserId": c.cfg.UserID,
	}
	if itemID != "" {
		body["Ids"] = []string{itemID}
	}
	return c.doJSON(ctx, http.MethodPost, c.endpoint("/Playlists"), body, nil)
}

// RemoteImages lists remote cover/backdrop candidates for itemID.
func (c *Client) RemoteImages(ctx context.Context, itemID, imgType string) ([]RemoteImageInfo, error) {
	if imgType == "" {
		imgType = "Primary"
	}
	q := url.Values{}
	q.Set("type", imgType)
	q.Set("includeAllLanguages", "true")
	var res RemoteImagesResult
	u := c.endpoint(fmt.Sprintf("/Items/%s/RemoteImages?%s", url.PathEscape(itemID), q.Encode()))
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	return res.Images, nil
}

// DownloadRemoteImage sets a remote image as the server's Primary/Backdrop cover.
func (c *Client) DownloadRemoteImage(ctx context.Context, itemID, imgType, imageURL, provider string) error {
	if imgType == "" {
		imgType = "Primary"
	}
	q := url.Values{}
	q.Set("type", imgType)
	q.Set("imageUrl", imageURL)
	if provider != "" {
		q.Set("providerName", provider)
	}
	u := c.endpoint(fmt.Sprintf("/Items/%s/RemoteImages/Download?%s", url.PathEscape(itemID), q.Encode()))
	return c.doJSON(ctx, http.MethodPost, u, nil, nil)
}

// Plugins returns installed plugins on the server.
func (c *Client) Plugins(ctx context.Context) ([]PluginInfo, error) {
	var res []PluginInfo
	err := c.doJSON(ctx, http.MethodGet, c.endpoint("/Plugins"), nil, &res)
	return res, err
}

// SetPluginEnabled enables or disables a plugin.
func (c *Client) SetPluginEnabled(ctx context.Context, pluginID, version string, enabled bool) error {
	action := "Disable"
	if enabled {
		action = "Enable"
	}
	var u string
	if c.cfg.Type == ServerEmby || version == "" {
		u = c.endpoint(fmt.Sprintf("/Plugins/%s/%s", url.PathEscape(pluginID), action))
	} else {
		u = c.endpoint(fmt.Sprintf("/Plugins/%s/%s/%s", url.PathEscape(pluginID), url.PathEscape(version), action))
	}
	return c.doJSON(ctx, http.MethodPost, u, nil, nil)
}

// ImageURL builds a cached image stream URL for itemID.
func (c *Client) ImageURL(itemID, imgType, tag string, maxWidth int) string {
	if itemID == "" {
		return ""
	}
	q := url.Values{}
	if tag != "" {
		q.Set("tag", tag)
	}
	if maxWidth > 0 {
		q.Set("maxWidth", strconv.Itoa(maxWidth))
	}
	q.Set("quality", "90")
	return c.endpoint(fmt.Sprintf("/Items/%s/Images/%s?%s", url.PathEscape(itemID), url.PathEscape(imgType), q.Encode()))
}

// VideoStreamURL builds a static DirectPlay video stream URL.
func (c *Client) VideoStreamURL(itemID, container, mediaSourceID string) string {
	ext := strings.TrimPrefix(container, ".")
	path := fmt.Sprintf("/Videos/%s/stream", url.PathEscape(itemID))
	if ext != "" {
		path += "." + ext
	}
	q := url.Values{}
	q.Set("static", "true")
	if mediaSourceID != "" {
		q.Set("mediaSourceId", mediaSourceID)
	}
	if c.cfg.AccessToken != "" {
		q.Set("api_key", c.cfg.AccessToken)
	}
	return c.endpoint(path + "?" + q.Encode())
}

// AudioStreamURL builds a static DirectPlay audio stream URL.
func (c *Client) AudioStreamURL(itemID, container, mediaSourceID string) string {
	ext := strings.TrimPrefix(container, ".")
	path := fmt.Sprintf("/Audio/%s/stream", url.PathEscape(itemID))
	if ext != "" {
		path += "." + ext
	}
	q := url.Values{}
	q.Set("static", "true")
	if mediaSourceID != "" {
		q.Set("mediaSourceId", mediaSourceID)
	}
	if c.cfg.AccessToken != "" {
		q.Set("api_key", c.cfg.AccessToken)
	}
	return c.endpoint(path + "?" + q.Encode())
}

// SubtitleStreamURL builds an external/converted subtitle stream URL.
func (c *Client) SubtitleStreamURL(itemID, mediaSourceID string, index int32, format string) string {
	if format == "" {
		format = "srt"
	}
	u := c.endpoint(fmt.Sprintf("/Videos/%s/%s/Subtitles/%d/Stream.%s",
		url.PathEscape(itemID), url.PathEscape(mediaSourceID), index, url.PathEscape(format)))
	if c.cfg.AccessToken != "" {
		u += "?api_key=" + url.QueryEscape(c.cfg.AccessToken)
	}
	return u
}

// ToCoreItem converts a BaseItemDto to Velan's core.Item.
func (c *Client) ToCoreItem(dto BaseItemDto) core.Item {
	kind := core.KindMovie
	playable := true
	switch dto.Type {
	case "Series":
		kind = core.KindSeries
		playable = false
	case "Season":
		kind = core.KindSeason
		playable = false
	case "Episode":
		kind = core.KindEpisode
	case "Audio":
		kind = core.KindAudio
	case "MusicAlbum", "BoxSet", "Folder", "CollectionFolder", "PhotoAlbum", "Playlist", "MusicArtist", "Person":
		kind = core.KindFolder
		playable = false
	case "Photo":
		kind = core.KindImage
		playable = false
	}

	poster := ""
	imageTag := dto.ImageTags["Primary"]
	if imageTag != "" {
		poster = c.ImageURL(dto.ID, "Primary", imageTag, 400)
	} else if dto.SeriesID != "" {
		poster = c.ImageURL(dto.SeriesID, "Primary", "", 400)
	}

	extra := map[string]string{
		"dtoType": dto.Type,
	}
	if imageTag != "" {
		extra["imageTag"] = imageTag
	}
	if dto.SeriesID != "" {
		extra["seriesId"] = dto.SeriesID
	}
	if dto.SeriesName != "" {
		extra["seriesTitle"] = dto.SeriesName
	}
	if dto.ProductionYear > 0 {
		extra["year"] = strconv.Itoa(int(dto.ProductionYear))
	}

	return core.Item{
		Ref:      core.ItemRef{Source: c.cfg.SourceID(), Kind: kind, ID: dto.ID},
		Title:    dto.Name,
		Subtitle: formatTicksSubtitle(dto),
		Poster:   poster,
		Overview: dto.Overview,
		Tags:     dto.Genres,
		Rating:   dto.CommunityRating,
		Duration: TicksToDuration(dto.RunTimeTicks),
		Index:    int(dto.IndexNumber),
		Playable: playable,
		Extra:    extra,
	}
}

// ResolvePlaySource negotiates PlaybackInfo and constructs a core.PlaySource using default streams.
func (c *Client) ResolvePlaySource(ctx context.Context, item core.Item) (src *core.PlaySource, mediaSourceID, playSessionID string, err error) {
	return c.ResolvePlaySourceWithOptions(ctx, item, "", -1, -1)
}

// ResolvePlaySourceWithOptions negotiates PlaybackInfo, picks the requested MediaSource
// (with transcoding URL fallback when DirectPlay is unsupported), and orders subtitle tracks.
func (c *Client) ResolvePlaySourceWithOptions(ctx context.Context, item core.Item, preferredSourceID string, audioIdx, subIdx int32) (src *core.PlaySource, mediaSourceID, playSessionID string, err error) {
	info, err := c.PlaybackInfo(ctx, item.Ref.ID)
	if err != nil {
		return nil, "", "", err
	}
	if info.ErrorCode != "" {
		return nil, "", "", fmt.Errorf("服务器拒绝播放: %s", info.ErrorCode)
	}
	if len(info.MediaSources) == 0 {
		return nil, "", "", fmt.Errorf("未找到可用媒体源")
	}
	ms := info.MediaSources[0]
	if preferredSourceID != "" {
		for _, cand := range info.MediaSources {
			if cand.ID == preferredSourceID {
				ms = cand
				break
			}
		}
	}

	var streamURL string
	streamKind := core.StreamMP4
	if !ms.SupportsDirectPlay && ms.TranscodingURL != "" {
		streamURL = c.endpoint(ms.TranscodingURL)
		if strings.Contains(ms.TranscodingURL, ".m3u8") {
			streamKind = core.StreamHLS
		}
	} else if item.Ref.Kind == core.KindAudio {
		streamURL = c.AudioStreamURL(item.Ref.ID, ms.Container, ms.ID)
	} else {
		streamURL = c.VideoStreamURL(item.Ref.ID, ms.Container, ms.ID)
	}

	var subs []core.SubtitleTrack
	for _, st := range ms.MediaStreams {
		if st.Type != "Subtitle" {
			continue
		}
		fmtExt := "srt"
		if strings.EqualFold(st.Codec, "ass") || strings.EqualFold(st.Codec, "ssa") {
			fmtExt = strings.ToLower(st.Codec)
		} else if strings.EqualFold(st.Codec, "vtt") || strings.EqualFold(st.Codec, "webvtt") {
			fmtExt = "vtt"
		}
		lbl := st.DisplayTitle
		if lbl == "" {
			lbl = st.Title
		}
		if lbl == "" {
			lbl = st.Language
		}
		trk := core.SubtitleTrack{
			Label:    lbl,
			Language: st.Language,
			URL:      c.SubtitleStreamURL(item.Ref.ID, ms.ID, st.Index, fmtExt),
		}
		if subIdx >= 0 && st.Index == subIdx {
			subs = append([]core.SubtitleTrack{trk}, subs...)
		} else {
			subs = append(subs, trk)
		}
	}

	return &core.PlaySource{
		Ref:   item.Ref,
		Title: item.Title,
		URL:   streamURL,
		Kind:  streamKind,
		Headers: map[string]string{
			"X-Emby-Token": c.cfg.AccessToken,
		},
		Subtitles: subs,
	}, ms.ID, info.PlaySessionID, nil
}
