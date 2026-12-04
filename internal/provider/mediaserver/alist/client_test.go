package alist

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestAlistLoginBrowseSearchResolve(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/public/settings":
			_, _ = w.Write([]byte(`{"code":200,"data":{"version":"v3"}}`))
		case "/api/auth/login":
			_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt-abc"}}`))
		case "/api/fs/list":
			if r.Header.Get("Authorization") != "jwt-abc" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{
					"content": []map[string]any{
						{"name": "Anime", "is_dir": true},
						{"name": "movie.mp4", "is_dir": false, "size": 2048},
					},
				},
			})
		case "/api/fs/get":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{
					"name":    "movie.mp4",
					"raw_url": "https://cdn.example.com/movie.mp4",
				},
			})
		case "/api/fs/search":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{
					"content": []map[string]any{
						{"parent": "/Movies", "name": "Dune.mkv", "is_dir": false},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl, err := New(Config{
		SourceID: "alist:home",
		BaseURL:  srv.URL,
		Username: "admin",
		Password: "secret",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := cl.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if err := cl.Login(context.Background()); err != nil {
		t.Fatalf("Login: %v", err)
	}
	items, err := cl.Browse(context.Background(), "/")
	if err != nil || len(items) != 2 {
		t.Fatalf("Browse got (%d, %v)", len(items), err)
	}
	if items[0].Ref.Kind != core.KindFolder || items[1].Ref.Kind != core.KindFile {
		t.Fatalf("unexpected item kinds: %+v", items)
	}
	ps, err := cl.ResolvePlay(context.Background(), "/movie.mp4")
	if err != nil || ps.URL != "https://cdn.example.com/movie.mp4" {
		t.Fatalf("ResolvePlay = (%+v, %v)", ps, err)
	}
	res, err := cl.Search(context.Background(), "Dune")
	if err != nil || len(res) != 1 || res[0].Ref.ID != "/Movies/Dune.mkv" {
		t.Fatalf("Search = (%+v, %v)", res, err)
	}
}
