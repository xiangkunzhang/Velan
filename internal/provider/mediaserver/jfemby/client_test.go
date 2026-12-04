package jfemby

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProbeAndAuthJellyfinAndEmby(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/System/Info/Public":
			http.NotFound(w, r)
		case "/emby/System/Info/Public":
			_ = json.NewEncoder(w).Encode(PublicSystemInfo{
				ID:          "emby-1",
				ServerName:  "Home Emby",
				ProductName: "Emby Server",
				Version:     "4.8.10",
			})
		case "/emby/Users/AuthenticateByName":
			if !strings.Contains(r.Header.Get("X-Emby-Authorization"), `Client="Velan"`) {
				t.Fatalf("missing X-Emby-Authorization header: %q", r.Header.Get("X-Emby-Authorization"))
			}
			_ = json.NewEncoder(w).Encode(AuthenticationResult{
				AccessToken: "tok-emby",
				ServerID:    "emby-1",
				User: struct {
					ID              string `json:"Id"`
					Name            string `json:"Name"`
					PrimaryImageTag string `json:"PrimaryImageTag"`
				}{ID: "u1", Name: "alice"},
			})
		case "/emby/Users/u1/Views":
			if r.Header.Get("X-Emby-Token") != "tok-emby" {
				t.Fatalf("missing token header")
			}
			_ = json.NewEncoder(w).Encode(QueryResult[BaseItemDto]{
				Items: []BaseItemDto{{ID: "lib1", Name: "电影", CollectionType: "movies"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	typ, info, err := ProbePublicInfo(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("ProbePublicInfo failed: %v", err)
	}
	if typ != ServerEmby || info.ServerName != "Home Emby" {
		t.Fatalf("got typ=%q info=%+v", typ, info)
	}

	cl := NewClient(ServerConfig{ID: "s1", Type: typ, BaseURL: srv.URL})
	auth, err := cl.AuthenticateByName(context.Background(), "alice", "secret")
	if err != nil || auth.AccessToken != "tok-emby" {
		t.Fatalf("AuthenticateByName failed: auth=%+v err=%v", auth, err)
	}
	views, err := cl.UserViews(context.Background())
	if err != nil || len(views) != 1 || views[0].Name != "电影" {
		t.Fatalf("UserViews failed: views=%+v err=%v", views, err)
	}
}

func TestPlaybackInfoSubtitlesAndProgress(t *testing.T) {
	var gotProgress PlaybackProgressPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Items/m1/PlaybackInfo":
			_ = json.NewEncoder(w).Encode(PlaybackInfoResponse{
				PlaySessionID: "ps-1",
				MediaSources: []MediaSourceInfo{{
					ID:        "ms-1",
					Container: "mkv",
					MediaStreams: []MediaStream{
						{Index: 2, Type: "Subtitle", Codec: "ass", DisplayTitle: "简中特效", Language: "chi"},
					},
				}},
			})
		case "/Sessions/Playing/Progress":
			_ = json.NewDecoder(r.Body).Decode(&gotProgress)
			w.WriteHeader(http.StatusNoContent)
		case "/Items/RemoteSearch/Movie":
			_ = json.NewEncoder(w).Encode([]RemoteSearchResult{
				{Name: "星际穿越", ProductionYear: 2014, ProviderIds: map[string]string{"Tmdb": "157336"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(ServerConfig{ID: "jf1", Type: ServerJellyfin, BaseURL: srv.URL, UserID: "u1", AccessToken: "tok"})
	item := cl.ToCoreItem(BaseItemDto{ID: "m1", Name: "Interstellar", Type: "Movie", ProductionYear: 2014})
	src, msID, psID, err := cl.ResolvePlaySource(context.Background(), item)
	if err != nil {
		t.Fatalf("ResolvePlaySource failed: %v", err)
	}
	if !strings.Contains(src.URL, "/Videos/m1/stream.mkv") || !strings.Contains(src.URL, "static=true") {
		t.Fatalf("unexpected VideoStreamURL: %q", src.URL)
	}
	if len(src.Subtitles) != 1 || !strings.Contains(src.Subtitles[0].URL, "/Subtitles/2/Stream.ass") {
		t.Fatalf("unexpected Subtitles: %+v", src.Subtitles)
	}
	if psID != "ps-1" || msID != "ms-1" {
		t.Fatalf("playSessionId = %q, mediaSourceId = %q", psID, msID)
	}

	ticks := DurationToTicks(15 * time.Second)
	if ticks != 15*TicksPerSecond {
		t.Fatalf("ticks = %d, want %d", ticks, 15*TicksPerSecond)
	}
	if err := cl.ReportProgress(context.Background(), PlaybackProgressPayload{
		ItemID: "m1", PlaySessionID: "ps-1", PositionTicks: ticks, PlayMethod: "DirectPlay",
	}); err != nil {
		t.Fatalf("ReportProgress failed: %v", err)
	}
	if gotProgress.PositionTicks != 15*TicksPerSecond {
		t.Fatalf("gotProgress = %+v", gotProgress)
	}

	res, err := cl.RemoteSearch(context.Background(), "Movie", "m1", "Interstellar", 2014)
	if err != nil || len(res) != 1 || res[0].Name != "星际穿越" {
		t.Fatalf("RemoteSearch = %+v, err=%v", res, err)
	}
}

func TestProbeEmbyWhenBothSystemPathsRespondWithEmptyProductName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/System/Info/Public", "/emby/System/Info/Public":
			_ = json.NewEncoder(w).Encode(PublicSystemInfo{
				ID:         "emby-nas",
				ServerName: "ZXK-NAS",
				Version:    "4.8.10",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	typ, info, err := ProbePublicInfo(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("ProbePublicInfo failed: %v", err)
	}
	if typ != ServerEmby || info.ServerName != "ZXK-NAS" {
		t.Fatalf("got typ=%q info=%+v, want ServerEmby", typ, info)
	}
}

func TestGenresSimilarUpdateAndRemoteImages(t *testing.T) {
	var savedPayload map[string]any
	var downloadedURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/emby/Genres":
			_ = json.NewEncoder(w).Encode(QueryResult[BaseItemDto]{
				Items: []BaseItemDto{{Name: "科幻"}, {Name: "悬疑"}},
			})
		case "/emby/Items/m1/Similar":
			_ = json.NewEncoder(w).Encode(QueryResult[BaseItemDto]{
				Items: []BaseItemDto{{ID: "m2", Name: "盗梦空间", Type: "Movie"}},
			})
		case "/emby/Users/u1/Items/m1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Id":          "m1",
				"Name":        "星际穿越",
				"ProviderIds": map[string]string{"Tmdb": "157336"},
				"LockData":    true,
			})
		case "/emby/Items/m1":
			_ = json.NewDecoder(r.Body).Decode(&savedPayload)
			w.WriteHeader(http.StatusNoContent)
		case "/emby/Items/m1/RemoteImages":
			_ = json.NewEncoder(w).Encode(RemoteImagesResult{
				Images: []RemoteImageInfo{{ProviderName: "TheMovieDb", URL: "https://img/p.jpg", Type: "Primary"}},
			})
		case "/emby/Items/m1/RemoteImages/Download":
			downloadedURL = r.URL.Query().Get("imageUrl")
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(ServerConfig{ID: "e1", Type: ServerEmby, BaseURL: srv.URL, UserID: "u1", AccessToken: "tok"})
	genres, err := cl.ListGenres(context.Background(), "lib1")
	if err != nil || len(genres) != 2 || genres[0] != "科幻" {
		t.Fatalf("ListGenres = %v, err=%v", genres, err)
	}
	sim, err := cl.SimilarItems(context.Background(), "m1", 8)
	if err != nil || len(sim) != 1 || sim[0].Name != "盗梦空间" {
		t.Fatalf("SimilarItems = %+v, err=%v", sim, err)
	}
	if err := cl.UpdateItem(context.Background(), "m1", ItemUpdatePayload{Name: "星际穿越（重制版）", Tags: []string{"4K"}}); err != nil {
		t.Fatalf("UpdateItem failed: %v", err)
	}
	if savedPayload["Name"] != "星际穿越（重制版）" || savedPayload["LockData"] != true {
		t.Fatalf("UpdateItem did not merge safely: %+v", savedPayload)
	}
	imgs, err := cl.RemoteImages(context.Background(), "m1", "Primary")
	if err != nil || len(imgs) != 1 {
		t.Fatalf("RemoteImages = %+v, err=%v", imgs, err)
	}
	if err := cl.DownloadRemoteImage(context.Background(), "m1", "Primary", imgs[0].URL, imgs[0].ProviderName); err != nil || downloadedURL != "https://img/p.jpg" {
		t.Fatalf("DownloadRemoteImage failed: downloadedURL=%q err=%v", downloadedURL, err)
	}
}
