package webdav

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestWebDAVBrowseAndResolve(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Basic dXNlcjpwYXNz" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != "PROPFIND" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Depth") == "0" {
			w.WriteHeader(http.StatusMultiStatus)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?>
<d:multistatus xmlns:d="DAV:">
  <d:response>
    <d:href>/dav/</d:href>
    <d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop></d:propstat>
  </d:response>
  <d:response>
    <d:href>/dav/Movies/</d:href>
    <d:propstat><d:prop><d:displayname>Movies</d:displayname><d:resourcetype><d:collection/></d:resourcetype></d:prop></d:propstat>
  </d:response>
  <d:response>
    <d:href>/dav/demo.mkv</d:href>
    <d:propstat><d:prop><d:displayname>demo.mkv</d:displayname><d:getcontentlength>1024</d:getcontentlength></d:prop></d:propstat>
  </d:response>
</d:multistatus>`)
	}))
	defer srv.Close()

	cl, err := New(Config{
		SourceID: "webdav:test",
		BaseURL:  srv.URL + "/dav",
		Username: "user",
		Password: "pass",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := cl.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	items, err := cl.Browse(context.Background(), "/")
	if err != nil {
		t.Fatalf("Browse: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d: %+v", len(items), items)
	}
	if items[0].Ref.Kind != core.KindFolder || items[0].Title != "Movies" {
		t.Fatalf("unexpected folder item: %+v", items[0])
	}
	if items[1].Ref.Kind != core.KindFile || !items[1].Playable {
		t.Fatalf("unexpected file item: %+v", items[1])
	}

	ps := cl.ResolvePlay("/demo.mkv", "")
	if ps.Headers["Authorization"] != "Basic dXNlcjpwYXNz" {
		t.Fatalf("expected Authorization header in PlaySource, got %+v", ps.Headers)
	}
}
