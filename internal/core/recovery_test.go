package core

import (
	"testing"
	"time"
)

func TestPlaybackWaitDetection(t *testing.T) {
	var w PlaybackWait
	t0 := time.Unix(1000, 0)

	// Initial loading starts timer without failing.
	if msg := w.Check(t0, false, true, false, 0); msg != "" {
		t.Fatalf("unexpected early stall: %q", msg)
	}
	if msg := w.Check(t0.Add(29*time.Second), false, true, false, 0); msg != "" {
		t.Fatalf("unexpected stall before 30s: %q", msg)
	}
	if msg := w.Check(t0.Add(30*time.Second), false, true, false, 0); msg == "" {
		t.Fatal("expected stall error at 30s unloaded")
	}

	// Pausing resets the timer.
	if msg := w.Check(t0.Add(31*time.Second), false, true, true, 0); msg != "" {
		t.Fatalf("paused should reset stall, got %q", msg)
	}

	// Buffering with advancing position does not trigger stall.
	if msg := w.Check(t0.Add(40*time.Second), true, true, false, 12.0); msg != "" {
		t.Fatalf("unexpected stall: %q", msg)
	}
	if msg := w.Check(t0.Add(69*time.Second), true, true, false, 12.5); msg != "" {
		t.Fatalf("position advanced, should not stall: %q", msg)
	}
	if msg := w.Check(t0.Add(99*time.Second), true, true, false, 12.5); msg == "" {
		t.Fatal("expected buffering stall error after 30s with no progress")
	}
}

func TestSourceMemoryPrefersRealPlaybackAndTracksHealth(t *testing.T) {
	sm := NewSourceMemory(nil)
	now := time.Unix(2000, 0)
	key := "title:沙丘"

	// Failure alone must not mark a preferred source.
	sm.RecordFailure(key, "emby:1", "主线路", now)
	if _, _, ok := sm.Preferred(key); ok {
		t.Fatal("failure must not promote preferred source")
	}

	// Three consecutive failures mark it unhealthy within cooldown.
	sm.RecordFailure(key, "emby:1", "主线路", now.Add(time.Second))
	sm.RecordFailure(key, "emby:1", "主线路", now.Add(2*time.Second))
	if sm.IsHealthy(key, "emby:1", "主线路", now.Add(3*time.Second)) {
		t.Fatal("expected source to be marked unhealthy after 3 consecutive failures")
	}

	// Real playback success promotes and clears consecutive failures.
	sm.RecordSuccess(key, "fnos:2", "原画", 420*time.Millisecond, now.Add(5*time.Second))
	src, line, ok := sm.Preferred(key)
	if !ok || src != "fnos:2" || line != "原画" {
		t.Fatalf("preferred = (%q, %q, %v), want (fnos:2, 原画, true)", src, line, ok)
	}
	// Failure on another source must not overwrite the proven working preferred source.
	sm.RecordFailure(key, "alist:3", "默认", now.Add(6*time.Second))
	src, _, _ = sm.Preferred(key)
	if src != "fnos:2" {
		t.Fatalf("preferred overwritten by failure: got %q, want fnos:2", src)
	}
}

func TestSeriesSkipAndPlaybackEnd(t *testing.T) {
	cfg := SeriesSkipConfig{Enabled: true, IntroSec: 90, OutroSec: 45}
	if got := EffectiveIntroSkip(cfg, 0); got != 90 {
		t.Fatalf("EffectiveIntroSkip(0) = %v, want 90", got)
	}
	if got := EffectiveIntroSkip(cfg, 120); got != 0 {
		t.Fatalf("EffectiveIntroSkip(120) = %v, want 0", got)
	}
	if !ShouldSkipOutro(cfg, 560, 600, true, true) {
		t.Fatal("expected outro skip when 40s left <= 45s")
	}
	if ShouldSkipOutro(cfg, 560, 600, false, true) {
		t.Fatal("outro skip must not fire when autoNext=false")
	}
	if ShouldSkipOutro(cfg, 560, 600, true, false) {
		t.Fatal("outro skip must not fire when hasNext=false")
	}

	var end PlaybackEnd
	t0 := time.Unix(3000, 0)
	if end.Check(t0, true, false, false, 99.8, 100.0) {
		t.Fatal("must not fire immediately at near-end")
	}
	if end.Check(t0.Add(1500*time.Millisecond), true, false, false, 99.8, 100.0) {
		t.Fatal("must not fire before 2s")
	}
	if !end.Check(t0.Add(2*time.Second), true, false, false, 99.8, 100.0) {
		t.Fatal("expected PlaybackEnd after 2s frozen near EOF")
	}
}
