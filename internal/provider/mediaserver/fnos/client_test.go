package fnos

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestFnOSClientLifecycle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v/api/v1/sys/info":
			_, _ = w.Write([]byte(`{"code":0,"data":{"version":"1.0"}}`))
		case "/v/api/v1/login":
			_, _ = w.Write([]byte(`{"code":0,"data":{"token":"fnos-tok"}}`))
		case "/v/api/v1/item/list":
			if r.Header.Get("Authorization") != "Bearer fnos-tok" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"list": []map[string]any{
						{"guid": "g1", "title": "三体", "type": "series", "poster": "/img/g1.jpg"},
					},
				},
			})
		case "/v/api/v1/play/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"url": "/v/stream/g1.mp4"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl, err := New(Config{
		SourceID: "fnos:nas",
		BaseURL:  srv.URL,
		Username: "ekko",
		Password: "pw",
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
	items, err := cl.ListItems(context.Background(), 1, 20)
	if err != nil || len(items) != 1 || items[0].Ref.Kind != core.KindSeries {
		t.Fatalf("ListItems = (%+v, %v)", items, err)
	}
	ps, err := cl.ResolvePlay(context.Background(), "g1", "三体")
	if err != nil || ps.URL != srv.URL+"/v/stream/g1.mp4" {
		t.Fatalf("ResolvePlay = (%+v, %v)", ps, err)
	}
}
