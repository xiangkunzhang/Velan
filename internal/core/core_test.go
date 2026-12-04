package core

import (
	"testing"
	"time"
)

func TestQueueNavigation(t *testing.T) {
	items := []Item{
		{Ref: ItemRef{Source: "local", Kind: KindFile, ID: "/a.mp4"}, Title: "a"},
		{Ref: ItemRef{Source: "local", Kind: KindFile, ID: "/b.mp4"}, Title: "b"},
		{Ref: ItemRef{Source: "local", Kind: KindFile, ID: "/c.mp4"}, Title: "c"},
	}
	q := NewQueue(items, 1)
	if cur, ok := q.Active(); !ok || cur.Title != "b" {
		t.Fatalf("got %+v, ok=%v", cur, ok)
	}
	if nxt, ok := q.Next(); !ok || nxt.Title != "c" || q.HasNext() {
		t.Fatalf("next=%+v ok=%v hasNext=%v", nxt, ok, q.HasNext())
	}
	if prv, ok := q.Prev(); !ok || prv.Title != "b" {
		t.Fatalf("prev=%+v ok=%v", prv, ok)
	}
}

func TestHistoryResume(t *testing.T) {
	h := NewHistory(nil)
	ref := ItemRef{Source: "local", Kind: KindFile, ID: "/movie.mp4"}
	h.Record(WatchRecord{Ref: ref, Title: "Movie", Position: 120, Duration: 600})
	if got := h.ResumePosition(ref); got != 117*time.Second {
		t.Fatalf("resume = %v, want 117s", got)
	}
	h.Record(WatchRecord{Ref: ref, Title: "Movie", Position: 580, Duration: 600})
	if got := h.ResumePosition(ref); got != 0 {
		t.Fatalf("completed resume = %v, want 0", got)
	}
}

func TestSessionRecovery(t *testing.T) {
	s := NewPlaybackSession()
	gen := s.BeginResolve(nil)
	src := &PlaySource{
		URL: "http://line1",
		Lines: []Line{
			{ID: "1", URL: "http://line1"},
			{ID: "2", URL: "http://line2"},
		},
	}
	if !s.SetResolved(gen, src) {
		t.Fatal("SetResolved failed")
	}
	for i := 0; i < 2; i++ {
		if ok, idx := s.HandleFailure("timeout"); !ok || idx != 0 {
			t.Fatalf("retry %d: ok=%v idx=%d", i, ok, idx)
		}
	}
	if ok, idx := s.HandleFailure("timeout"); !ok || idx != 1 {
		t.Fatalf("expected switch to line 1, got ok=%v idx=%d", ok, idx)
	}
	s.HandleFailure("timeout")
	s.HandleFailure("timeout")
	if ok, _ := s.HandleFailure("timeout"); ok || s.Phase != PhaseFailed {
		t.Fatalf("expected PhaseFailed, got ok=%v phase=%v", ok, s.Phase)
	}
}

func TestShortcutScopeConflicts(t *testing.T) {
	defs := DefaultShortcuts()
	// VOD VolUp ("Up") and IPTV ChannelUp ("Up") must NOT conflict across disjoint scopes.
	if c, ok := FindShortcutConflict(defs, ActionVolUp, "Up"); ok {
		t.Fatalf("unexpected conflict between VOD and IPTV scopes: %+v", c)
	}
	// VOD VolUp ("Space") conflicts with ScopeAll PlayPause ("Space").
	if c, ok := FindShortcutConflict(defs, ActionVolUp, "Space"); !ok || c.Action != ActionPlayPause {
		t.Fatalf("expected conflict with ActionPlayPause, got (%+v, %v)", c, ok)
	}
}

func TestHistoryManagement(t *testing.T) {
	h := NewHistory([]WatchRecord{
		{Ref: ItemRef{Source: "local", Kind: KindFile, ID: "/a.mp4"}, Title: "Alpha"},
		{Ref: ItemRef{Source: "mediaserver:emby", Kind: KindSeries, ID: "s1"}, SeriesID: "s1", Title: "Beta"},
		{Ref: ItemRef{Source: "iptv", Kind: KindChannel, ID: "c1"}, Title: "CCTV-1"},
	})
	if got := h.Filter("mediaserver", "be"); len(got) != 1 || got[0].Title != "Beta" {
		t.Fatalf("Filter(mediaserver, be) = %+v", got)
	}
	if !h.MarkCompleted(ItemRef{Source: "local", Kind: KindFile, ID: "/a.mp4"}, true) {
		t.Fatal("MarkCompleted returned false")
	}
	if rec, ok := h.Get(ItemRef{Source: "local", Kind: KindFile, ID: "/a.mp4"}); !ok || !rec.Completed {
		t.Fatalf("expected Alpha completed, got %+v", rec)
	}
	if !h.Delete(ItemRef{Source: "iptv", Kind: KindChannel, ID: "c1"}) {
		t.Fatal("Delete returned false")
	}
	if removed := h.Clear("mediaserver"); removed != 1 || len(h.Records) != 1 {
		t.Fatalf("Clear(mediaserver) removed=%d len=%d", removed, len(h.Records))
	}
}
