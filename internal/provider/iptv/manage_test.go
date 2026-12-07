package iptv

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOverridesSurviveRefreshAndGroupManagement(t *testing.T) {
	dir := t.TempDir()
	m3uPath := filepath.Join(dir, "list.m3u")
	m3u := `#EXTM3U
#EXTINF:-1 group-title="央视",CCTV-1
http://example.com/cctv1.m3u8
#EXTINF:-1 group-title="卫视",湖南卫视
http://example.com/hunan.m3u8
#EXTINF:-1 group-title="购物",购物台
http://example.com/shop.m3u8
`
	if err := os.WriteFile(m3uPath, []byte(m3u), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(filepath.Join(dir, "cache"), []Subscription{{
		ID:      "sub1",
		Name:    "本地测试",
		URL:     m3uPath,
		Enabled: true,
	}})
	mgr.SetOverrides(Overrides{
		GroupRenames: map[string]string{"央视": "央视频道"},
		HiddenGroups: map[string]bool{"购物": true},
		GroupOrder:   []string{"卫视", "央视频道"},
		CustomChannels: []CustomChannel{
			{ID: "c-custom", Name: "自定义台", Group: "央视频道", URL: "http://example.com/custom.m3u8"},
		},
	})

	if err := mgr.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	chs, groups, _ := mgr.Snapshot()
	if len(groups) != 2 || groups[0] != "卫视" || groups[1] != "央视频道" {
		t.Fatalf("groups = %v, want [卫视 央视频道]", groups)
	}
	if len(chs) != 3 {
		t.Fatalf("len(chs) = %d, want 3 (shopping hidden + custom added)", len(chs))
	}
}

func TestProbeGroupAndHideDeadChannels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.m3u8":
			_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:10,\nseg.ts\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	m3uPath := filepath.Join(dir, "probe.m3u")
	m3u := "#EXTM3U\n" +
		"#EXTINF:-1 group-title=\"测试\",活台\n" + srv.URL + "/ok.m3u8\n" +
		"#EXTINF:-1 group-title=\"测试\",死台\n" + srv.URL + "/dead.m3u8\n"
	if err := os.WriteFile(m3uPath, []byte(m3u), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(filepath.Join(dir, "cache"), []Subscription{{
		ID:      "s1",
		Name:    "测活源",
		URL:     m3uPath,
		Enabled: true,
	}})
	if err := mgr.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	res := mgr.ProbeGroup(context.Background(), "测试", 2, nil)
	if len(res) != 2 {
		t.Fatalf("len(res) = %d, want 2", len(res))
	}
	aliveCount := 0
	for _, r := range res {
		if r.Alive {
			aliveCount++
		}
	}
	if aliveCount != 1 {
		t.Fatalf("aliveCount = %d, want 1 (%+v)", aliveCount, res)
	}

	hidden := mgr.HideDeadChannels("测试")
	if hidden != 1 {
		t.Fatalf("HideDeadChannels = %d, want 1", hidden)
	}
	chs, _, _ := mgr.Snapshot()
	if len(chs) != 1 || chs[0].Name != "活台" {
		t.Fatalf("remaining channels = %+v, want only 活台", chs)
	}
}

func TestProbeGroupPublishesResultsIncrementally(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/m3u":
			w.Write([]byte("#EXTM3U\n#EXTINF:-1 group-title=\"测活\",台1\nhttp://" + r.Host + "/s1.m3u8\n#EXTINF:-1 group-title=\"测活\",台2\nhttp://" + r.Host + "/s2.m3u8\n"))
		case "/s1.m3u8":
			w.Write([]byte("#EXTM3U\n#EXTINF:6,\nseg.ts\n"))
		case "/s2.m3u8":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), []Subscription{{ID: "s1", Name: "s1", URL: srv.URL + "/m3u", Enabled: true}})
	if err := mgr.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	seenIncremental := false
	mgr.ProbeGroup(context.Background(), "测活", 1, func(done, total int) {
		if done == 1 && total == 2 {
			if len(mgr.ProbeResults()) == 1 {
				seenIncremental = true
			}
		}
	})
	if !seenIncremental {
		t.Fatal("expected ProbeResults to be populated incrementally on first channel completion")
	}
}
