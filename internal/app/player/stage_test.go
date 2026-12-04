package player

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
)

func TestStageHUDAutoHideAndEpochDedup(t *testing.T) {
	st := NewStageState()
	st.Playing = true
	base := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	st.TouchActivity(base)

	if !st.HUDVisible(base.Add(2 * time.Second)) {
		t.Fatal("HUD should be visible before 2.5s")
	}
	if st.HUDVisible(base.Add(2500 * time.Millisecond)) {
		t.Fatal("HUD should auto-hide at 2.5s")
	}
	st.Paused = true
	if !st.HUDVisible(base.Add(10 * time.Second)) {
		t.Fatal("HUD should stay visible while paused")
	}

	// Epoch deduplication prevents double-advance on stale EOF events.
	st.Epoch = 3
	if st.ShouldAdvanceOnEOF(2) {
		t.Fatal("stale epoch 2 must not advance")
	}
	if !st.ShouldAdvanceOnEOF(3) {
		t.Fatal("current epoch 3 should advance once")
	}
	if st.ShouldAdvanceOnEOF(3) {
		t.Fatal("duplicate epoch 3 EOF must not advance twice")
	}

	if area := st.EffectiveDanmakuArea(1.0); area != 0.85 {
		t.Fatalf("expected 0.85 subtitle-safe area, got %v", area)
	}
}

func TestStageHeadlessRender(t *testing.T) {
	st := NewStageState()
	st.Title = "沙丘"
	st.EpisodeTitle = "第 1 集"
	st.Playing = true
	st.PosSec = 125
	st.DurSec = 600
	st.Sources = []SourceOption{
		{SourceID: "emby:1", Label: "Emby · 4K"},
		{SourceID: "fnos:1", Label: "飞牛NAS · 1080P"},
	}

	pal := theme.ResolvePalette(theme.BrandTheme(true))
	img := ui.Render(func(c *ui.Context) {
		View(c, pal, &st, StageActions{})
	}, 1280, 720, 1)
	if img == nil || img.Bounds().Dx() != 1280 {
		t.Fatalf("unexpected stage render bounds: %v", img)
	}
}
