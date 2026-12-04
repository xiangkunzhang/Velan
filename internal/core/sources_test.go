package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSourceRegistryConcurrentProbe(t *testing.T) {
	reg := NewSourceRegistry()
	reg.SetSources([]SourceCard{
		{ID: "local:1", Name: "4K电影", Category: SourceLocalLib, Endpoint: "/Movies"},
		{ID: "emby:1", Name: "主力Emby", Category: SourceEmby, Endpoint: "http://nas:8096"},
		{ID: "fnos:1", Name: "飞牛NAS", Category: SourceFnOS, Endpoint: "http://fnos:5666"},
	})

	out := reg.ProbeAll(context.Background(), 500*time.Millisecond, func(_ context.Context, c SourceCard) (time.Duration, error) {
		switch c.ID {
		case "local:1":
			return 2 * time.Millisecond, nil
		case "emby:1":
			return 950 * time.Millisecond, nil
		default:
			return 0, errors.New("connection refused")
		}
	})

	if len(out) != 3 {
		t.Fatalf("expected 3 sources, got %d", len(out))
	}
	if out[0].Status != HealthOnline {
		t.Fatalf("local:1 status = %v, want Online", out[0].Status)
	}
	if out[1].Status != HealthWarn {
		t.Fatalf("emby:1 status = %v, want Warn", out[1].Status)
	}
	if out[2].Status != HealthOffline || out[2].Error == "" {
		t.Fatalf("fnos:1 = %+v, want Offline with error", out[2])
	}
}
