package mediaserver

import (
	"testing"

	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
)

func TestOpenSourceCapabilities(t *testing.T) {
	fn, err := OpenSource(ServerEntry{ID: "f1", Name: "飞牛", Kind: KindFnOS, BaseURL: "http://127.0.0.1:5666"}, Secret{})
	if err != nil {
		t.Fatalf("OpenSource fnos: %v", err)
	}
	fnCaps := core.ProbeCaps(fn)
	if !fnCaps[core.CapSearch] || !fnCaps[core.CapResolve] || fnCaps[core.CapBrowse] {
		t.Fatalf("unexpected fnos caps: %+v", fnCaps)
	}

	al, err := OpenSource(ServerEntry{ID: "a1", Name: "Alist", Kind: KindAlist, BaseURL: "http://127.0.0.1:5244"}, Secret{})
	if err != nil {
		t.Fatalf("OpenSource alist: %v", err)
	}
	if !al.Can(core.CapBrowse) || !al.Can(core.CapSearch) {
		t.Fatalf("expected alist browse+search caps")
	}

	wd, err := OpenSource(ServerEntry{ID: "w1", Name: "WebDAV", Kind: KindWebDAV, BaseURL: "http://127.0.0.1:8080"}, Secret{})
	if err != nil {
		t.Fatalf("OpenSource webdav: %v", err)
	}
	if _, ok := core.ToSearchAdapter(wd, "WebDAV"); !ok {
		t.Fatal("expected webdav ToSearchAdapter to succeed")
	}

	jf := OpenJFEmbySource(jfemby.ServerConfig{ID: "j1", Name: "Emby", Type: jfemby.ServerEmby, BaseURL: "http://127.0.0.1:8096"})
	if !jf.Can(core.CapSearch) || !jf.Can(core.CapResolve) || jf.Can(core.CapBrowse) {
		t.Fatalf("unexpected jfemby caps: %+v", core.ProbeCaps(jf))
	}
}
