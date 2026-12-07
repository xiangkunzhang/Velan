package iptv

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestParseM3UMergeLinesAndHeaders(t *testing.T) {
	sample := `#EXTM3U x-tvg-url="https://example.com/epg.xml.gz"
#EXTINF:-1 tvg-id="cctv1" tvg-logo="http://logo/1.png" group-title="央视",CCTV-1 综合
#EXTVLCOPT:http-user-agent=CustomAgent/1.0
http://stream1/cctv1.m3u8
#EXTINF:-1 tvg-id="cctv1" group-title="央视",CCTV-1 综合
http://stream2/cctv1.m3u8
#EXTINF:-1 tvg-id="hunan" group-title="卫视",湖南卫视
http://stream1/hunan.m3u8
`
	pl, err := ParseM3U(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if pl.EPGURL != "https://example.com/epg.xml.gz" {
		t.Fatalf("epg url=%q", pl.EPGURL)
	}
	if len(pl.Channels) != 2 {
		t.Fatalf("got %d channels, want 2", len(pl.Channels))
	}
	c1 := pl.Channels[0]
	if len(c1.Lines) != 2 {
		t.Fatalf("cctv1 lines=%d, want 2", len(c1.Lines))
	}
	if c1.Lines[0].Headers["User-Agent"] != "CustomAgent/1.0" {
		t.Fatalf("missing EXTVLCOPT UA: %+v", c1.Lines[0].Headers)
	}
}

func TestParseXMLTVAndGzip(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 11, 26, 15, 0, 0, 0, cst)
	xmlBody := `<?xml version="1.0" encoding="UTF-8"?>
<tv>
  <channel id="cctv1"><display-name>CCTV-1 综合</display-name></channel>
  <programme start="20261126143000 +0800" stop="20261126153000 +0800" channel="cctv1">
    <title>新闻联播</title>
  </programme>
  <programme start="20261126153000 +0800" stop="20261126163000 +0800" channel="cctv1">
    <title>焦点访谈</title>
  </programme>
</tv>`

	var gzBuf bytes.Buffer
	zw := gzip.NewWriter(&gzBuf)
	_, _ = zw.Write([]byte(xmlBody))
	_ = zw.Close()

	store, err := ParseXMLTV(gzBuf.Bytes(), now)
	if err != nil {
		t.Fatal(err)
	}
	cur, next := store.NowAndNext("cctv1", "CCTV-1 综合", now)
	if cur == nil || cur.Title != "新闻联播" {
		t.Fatalf("cur=%+v", cur)
	}
	if next == nil || next.Title != "焦点访谈" {
		t.Fatalf("next=%+v", next)
	}
}

func TestManagerResolveAndRememberLine(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	m.mu.Lock()
	m.channels = []Channel{{
		ID:     "ch1",
		Number: 1,
		Name:   "CCTV-1",
		Group:  "央视",
		Lines: []core.Line{
			{ID: "line-1", Label: "线路 1", URL: "http://a.m3u8"},
			{ID: "line-2", Label: "线路 2", URL: "http://b.m3u8"},
		},
	}}
	m.mu.Unlock()

	m.RememberWorkingLine("ch1", "line-2")
	src, err := m.Resolve(context.Background(), core.ItemRef{Source: SourceID, Kind: core.KindChannel, ID: "ch1"}, core.ResolveOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if src.URL != "http://b.m3u8" || len(src.Lines) != 2 {
		t.Fatalf("expected remembered line-2 first, got %+v", src)
	}
}

// TestChannelExtraCarriesTVGID pins the key the channel list publishes.
//
// The player reads the tvg-id from the item extras to look up the EPG. The
// writer and the reader must use the same key, otherwise the lookup silently
// falls back to the channel name and the programme never matches.
func TestChannelExtraCarriesTVGID(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	m.mu.Lock()
	m.channels = []Channel{{
		ID:     "ch1",
		Number: 1,
		Name:   "CCTV-1 综合",
		Group:  "央视",
		TVGID:  "cctv1",
		Lines:  []core.Line{{ID: "line-1", Label: "线路 1", URL: "http://a.m3u8"}},
	}}
	m.mu.Unlock()

	items, err := m.Channels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	extra := items[0].Extra
	if extra == nil {
		t.Fatal("extras missing")
	}
	if got := extra[ExtraTVGID]; got != "cctv1" {
		t.Fatalf("%s = %q, want cctv1", ExtraTVGID, got)
	}
	if _, ok := extra["tvgId"]; ok {
		t.Fatal("the legacy tvgId key must not be written any more")
	}
	if got := extra[ExtraGroup]; got != "央视" {
		t.Fatalf("%s = %q, want 央视", ExtraGroup, got)
	}
}

// TestNowAndNextHitsByTVGID checks that a programme is found by the tvg-id
// even when the channel name does not match the EPG display name.
func TestNowAndNextHitsByTVGID(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 11, 26, 15, 0, 0, 0, cst)
	xmlBody := `<?xml version="1.0" encoding="UTF-8"?>
<tv>
  <channel id="cctv1"><display-name>CCTV-1 综合</display-name></channel>
  <programme start="20261126143000 +0800" stop="20261126153000 +0800" channel="cctv1">
    <title>新闻联播</title>
  </programme>
</tv>`
	store, err := ParseXMLTV([]byte(xmlBody), now)
	if err != nil {
		t.Fatal(err)
	}

	// 名称对不上，只能靠 id 命中。
	cur, _ := store.NowAndNext("cctv1", "完全不同的名字", now)
	if cur == nil || cur.Title != "新闻联播" {
		t.Fatalf("cur=%+v, want 新闻联播", cur)
	}
}

func TestProbeGroupStoresPerLineLatencyAndPrefersFastest(t *testing.T) {
	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer deadSrv.Close()

	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(40 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer slowSrv.Close()

	fastSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer fastSrv.Close()

	m := NewManager(t.TempDir(), nil)
	m.mu.Lock()
	m.channels = []Channel{{
		ID:     "ch1",
		Number: 1,
		Name:   "CCTV-1",
		Group:  "央视",
		Lines: []core.Line{
			{ID: "l1", Label: "线路 1", URL: deadSrv.URL + "/live.ts"},
			{ID: "l2", Label: "线路 2", URL: slowSrv.URL + "/live.ts"},
			{ID: "l3", Label: "线路 3", URL: fastSrv.URL + "/live.ts"},
		},
	}}
	m.mu.Unlock()

	m.ProbeGroup(context.Background(), "", 2, nil)
	src, err := m.Resolve(context.Background(), core.ItemRef{Source: SourceID, Kind: core.KindChannel, ID: "ch1"}, core.ResolveOpts{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(src.Lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(src.Lines))
	}
	// Fastest live line (线路 3) must be selected first, and failed line (线路 1) must be marked fail and placed last.
	if src.Lines[0].ID != "l3" {
		t.Fatalf("expected fastest live line l3 first, got %s (%+v)", src.Lines[0].ID, src.Lines)
	}
	if !strings.HasPrefix(src.Lines[0].Probe, "ok:") {
		t.Fatalf("expected ok probe on l3, got %q", src.Lines[0].Probe)
	}
	if src.Lines[2].ID != "l1" || !strings.HasPrefix(src.Lines[2].Probe, "fail:") {
		t.Fatalf("expected failed line l1 last with fail probe, got %+v", src.Lines[2])
	}
}
