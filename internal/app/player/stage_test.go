package player

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/engine/mpv"
)

func TestPlayerViewStateTouchAndOSD(t *testing.T) {
	st := &PlayerViewState{}
	now := time.Unix(1000, 0)

	st.Touch(now)
	if !st.LastActivity.Equal(now) {
		t.Fatalf("LastActivity = %v, want %v", st.LastActivity, now)
	}

	st.ShowOSD(now, "已静音")
	if st.OSDMessage != "已静音" {
		t.Fatalf("OSDMessage = %q, want %q", st.OSDMessage, "已静音")
	}
	if !st.OSDUntil.Equal(now.Add(2 * time.Second)) {
		t.Fatalf("OSDUntil = %v, want %v", st.OSDUntil, now.Add(2*time.Second))
	}
}

func TestPlayerViewStateChromeVisible(t *testing.T) {
	base := time.Unix(2000, 0)

	tests := []struct {
		name string
		st   PlayerViewState
		now  time.Time
		want bool
	}{
		{
			name: "zero activity stays visible",
			st:   PlayerViewState{},
			now:  base,
			want: true,
		},
		{
			name: "within hide delay stays visible",
			st:   PlayerViewState{LastActivity: base},
			now:  base.Add(controlsHideDelay - time.Millisecond),
			want: true,
		},
		{
			name: "past hide delay hides chrome",
			st:   PlayerViewState{LastActivity: base},
			now:  base.Add(controlsHideDelay),
			want: false,
		},
		{
			name: "paused keeps chrome visible",
			st:   PlayerViewState{LastActivity: base, Snap: mpv.Snapshot{Paused: true}},
			now:  base.Add(10 * time.Second),
			want: true,
		},
		{
			name: "drawer open allows chrome auto-hide after delay",
			st:   PlayerViewState{LastActivity: base, DrawerOpen: true},
			now:  base.Add(10 * time.Second),
			want: false,
		},
		{
			name: "active menu keeps chrome visible",
			st:   PlayerViewState{LastActivity: base, ActiveMenu: "sub"},
			now:  base.Add(10 * time.Second),
			want: true,
		},
		{
			name: "seeking keeps chrome visible",
			st:   PlayerViewState{LastActivity: base, Seeking: true},
			now:  base.Add(10 * time.Second),
			want: true,
		},
		{
			name: "recovering phase keeps chrome visible",
			st: PlayerViewState{
				LastActivity: base,
				Session:      &core.PlaybackSession{Phase: core.PhaseRecovering},
			},
			now:  base.Add(10 * time.Second),
			want: true,
		},
		{
			name: "playing phase past delay hides chrome",
			st: PlayerViewState{
				LastActivity: base,
				Session:      &core.PlaybackSession{Phase: core.PhasePlaying},
			},
			now:  base.Add(10 * time.Second),
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.st.ChromeVisible(tc.now); got != tc.want {
				t.Fatalf("ChromeVisible() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFilterAndFormatTracks(t *testing.T) {
	tracks := []mpv.Track{
		{ID: 1, Type: "video", Title: "HEVC"},
		{ID: 1, Type: "audio", Title: "Japanese", Lang: "jpn", Selected: true},
		{ID: 2, Type: "audio", Lang: "eng"},
		{ID: 1, Type: "sub", Title: "简体中文", Lang: "chi", External: true, Selected: true},
		{ID: 2, Type: "sub"},
	}

	audio := filterTracks(tracks, "audio")
	if len(audio) != 2 {
		t.Fatalf("audio count = %d, want 2", len(audio))
	}
	subs := filterTracks(tracks, "sub")
	if len(subs) != 2 {
		t.Fatalf("sub count = %d, want 2", len(subs))
	}

	if got := formatTrackLabel(audio[0]); got != "Japanese [jpn]" {
		t.Fatalf("formatTrackLabel(audio[0]) = %q", got)
	}
	if got := formatTrackLabel(audio[1]); got != "轨道 #2 (eng)" {
		t.Fatalf("formatTrackLabel(audio[1]) = %q", got)
	}
	if got := formatTrackLabel(subs[0]); got != "简体中文 [chi] · 外挂" {
		t.Fatalf("formatTrackLabel(subs[0]) = %q", got)
	}
	if got := formatTrackLabel(subs[1]); got != "轨道 #2" {
		t.Fatalf("formatTrackLabel(subs[1]) = %q", got)
	}
}

func TestProfileIDs(t *testing.T) {
	if got := NewVODSingleProfile().ID(); got != "vod_single" {
		t.Fatalf("VODSingleProfile.ID() = %q", got)
	}
	if got := NewVODSeriesProfile().ID(); got != "vod_series" {
		t.Fatalf("VODSeriesProfile.ID() = %q", got)
	}
}

func TestVODSeriesProfileApplyComments(t *testing.T) {
	p := NewVODSeriesProfile()
	p.CommentsLoading = true
	p.ApplyComments("s1:v1", core.ReviewPage{
		Items:      []core.Review{{ID: "1", Content: "first"}},
		HasMore:    true,
		NextCursor: "20",
	}, nil, false)
	if p.CommentsLoading || p.CommentsErr != "" || p.CommentsKey != "s1:v1" || len(p.Comments.Items) != 1 {
		t.Fatalf("unexpected state after first page: %+v", p.Comments)
	}

	p.CommentsLoading = true
	p.ApplyComments("s1:v1", core.ReviewPage{
		Items:   []core.Review{{ID: "2", Content: "second"}},
		HasMore: false,
	}, nil, true)
	if p.CommentsLoading || len(p.Comments.Items) != 2 || p.Comments.HasMore {
		t.Fatalf("unexpected state after append: %+v", p.Comments)
	}

	p.CommentsLoading = true
	p.ApplyComments("s1:v1", core.ReviewPage{}, contextDeadlineErr{}, false)
	if p.CommentsLoading || p.CommentsErr == "" {
		t.Fatalf("expected error and cleared loading")
	}
}

type contextDeadlineErr struct{}

func (contextDeadlineErr) Error() string { return "timeout" }

func TestVODSeriesProfileThreeTierLayoutAndBottomBar(t *testing.T) {
	p := NewVODSeriesProfile()
	if p.DrawerWidth() != seriesDrawerWidth {
		t.Fatalf("DrawerWidth() = %v, want %v", p.DrawerWidth(), seriesDrawerWidth)
	}
	q := core.NewQueue([]core.Item{
		{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindEpisode, ID: "v1"}, Title: "第 1 集", Index: 1, Playable: true},
		{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindEpisode, ID: "v2"}, Title: "第 2 集", Index: 2, Playable: true},
	}, 0)
	p.SeriesItem = core.Item{
		Ref:      core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "s1"},
		Title:    "测试短剧",
		Overview: "这是一段简介",
	}
	p.Related = []core.Item{
		{Ref: core.ItemRef{Source: "online:hongguo", Kind: core.KindSeries, ID: "s2"}, Title: "推荐短剧甲"},
	}
	p.Comments = core.ReviewPage{
		Items: []core.Review{{ID: "r1", Author: "观众A", Content: "本集高能"}},
	}
	p.CommentsKey = "s1:v1"

	var seekDelta float64
	st := &PlayerViewState{
		Session:    &core.PlaybackSession{Queue: q, Phase: core.PhasePlaying},
		DrawerOpen: true,
		OnSeekRel:  func(d float64) { seekDelta = d },
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			p.SideOrOverlay(c, st)
			p.BottomBar(c, st)
		})
	}, 1180, 740)
	tt.Advance(1e9)

	if !tt.HasText("测试短剧") || !tt.HasText("本集评论") || !tt.HasText("推荐剧集") || !tt.HasText("本集高能") {
		t.Fatalf("missing expected 3-tier drawer content: %v", tt.Texts())
	}
	if !tt.HasText("-10s") || !tt.HasText("+10s") {
		t.Fatalf("missing ±10s seek buttons: %v", tt.Texts())
	}
	if err := tt.Click("+10s"); err != nil {
		t.Fatal(err)
	}
	if seekDelta != 10 {
		t.Fatalf("seekDelta = %v, want 10", seekDelta)
	}
	if err := tt.Click("推荐剧集"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(1e9)
	if p.BottomTab != 1 || !tt.HasText("推荐短剧甲") {
		t.Fatalf("expected related tab active and showing 推荐短剧甲, tab=%d texts=%v", p.BottomTab, tt.Texts())
	}
}

func TestMiniStageControls(t *testing.T) {
	restoreClicked := false
	closeClicked := false
	dmToggled := false
	var seekDelta float64
	st := &PlayerViewState{
		IsMini:          true,
		OnToggleMini:    func() { restoreClicked = true },
		OnCloseMini:     func() { closeClicked = true },
		OnSeekRel:       func(d float64) { seekDelta = d },
		OnToggleDanmaku: func() { dmToggled = true },
	}
	st.Snap.Duration = 120
	st.Snap.Position = 30
	tt := ui.NewTester(func(c *ui.Context) {
		MiniStage(c, st, nil)
	}, 480, 270)
	tt.Advance(1e9)

	if !tt.HasText("还原") || !tt.HasText("关闭") || !tt.HasText("-10s") || !tt.HasText("+10s") || !tt.HasText("00:30/02:00") || !tt.HasText("弹") {
		t.Fatalf("missing mini stage controls: %v", tt.Texts())
	}
	if err := tt.Click("弹"); err != nil {
		t.Fatal(err)
	}
	if !dmToggled {
		t.Fatal("OnToggleDanmaku not triggered")
	}
	if err := tt.Click("-10s"); err != nil {
		t.Fatal(err)
	}
	if seekDelta != -10 {
		t.Fatalf("seekDelta = %v, want -10", seekDelta)
	}
	if err := tt.Click("还原"); err != nil {
		t.Fatal(err)
	}
	if !restoreClicked {
		t.Fatal("OnToggleMini not triggered")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if !closeClicked {
		t.Fatal("OnCloseMini not triggered")
	}
}

func TestStageControlBarsBlockCanvasClickThrough(t *testing.T) {
	toggledPlay := 0
	toggledFS := 0
	prof := NewVODSingleProfile()
	st := &PlayerViewState{
		Session: &core.PlaybackSession{
			Phase:  core.PhasePlaying,
			Source: &core.PlaySource{Title: "测试标题栏不透传"},
		},
		OnTogglePlay:       func() { toggledPlay++ },
		OnToggleFullscreen: func() { toggledFS++ },
	}
	tt := ui.NewTester(func(c *ui.Context) {
		Stage(c, st, prof, nil, 0)
	}, 960, 600)
	tt.Advance(1e9)

	// Clicking the top bar title text must NOT toggle play/pause on the canvas.
	if err := tt.Click("测试标题栏不透传"); err != nil {
		t.Fatal(err)
	}
	// Clicking the bottom bar clock text must NOT toggle play/pause on the canvas.
	if err := tt.Click("00:00 / 00:00"); err != nil {
		t.Fatal(err)
	}
	if toggledPlay != 0 || toggledFS != 0 {
		t.Fatalf("control bar click leaked to canvas: toggledPlay=%d toggledFS=%d", toggledPlay, toggledFS)
	}
}

func TestShortcutParseFormatAndBinding(t *testing.T) {
	mods, key, ok := ParseShortcut("Shift+Left")
	if !ok || mods != ui.Shift || key != ui.KeyLeft {
		t.Fatalf("ParseShortcut(Shift+Left) = (%v, %v, %v)", mods, key, ok)
	}
	spec, ok := FormatShortcut(mods, key)
	if !ok || spec != "Shift+Left" {
		t.Fatalf("FormatShortcut = (%q, %v)", spec, ok)
	}
	if _, ok := FormatShortcut(0, ui.Key(0)); ok {
		t.Fatal("expected unknown key to fail FormatShortcut")
	}
}

func TestStageDoubleClickDoesNotTogglePlay(t *testing.T) {
	toggledPlay := 0
	toggledFS := 0
	prof := NewVODSingleProfile()
	st := &PlayerViewState{
		Session: &core.PlaybackSession{
			Phase:  core.PhasePlaying,
			Source: &core.PlaySource{Title: "双击测试"},
		},
		OnTogglePlay:       func() { toggledPlay++ },
		OnToggleFullscreen: func() { toggledFS++ },
	}
	tt := ui.NewTester(func(c *ui.Context) {
		Stage(c, st, prof, nil, 0)
	}, 960, 600)
	tt.Advance(1e9)

	// Two rapid clicks on the video canvas = double click -> fullscreen only, no play/pause.
	tt.ClickAt(480, 300)
	tt.Advance(50 * time.Millisecond)
	tt.ClickAt(480, 300)
	tt.Advance(300 * time.Millisecond)

	if toggledFS != 1 {
		t.Fatalf("toggledFS = %d, want 1", toggledFS)
	}
	if toggledPlay != 0 {
		t.Fatalf("toggledPlay = %d, want 0 on double-click", toggledPlay)
	}
}

func TestStageSingleClickTogglesPlayAfterDelay(t *testing.T) {
	toggledPlay := 0
	toggledFS := 0
	prof := NewVODSingleProfile()
	st := &PlayerViewState{
		Session: &core.PlaybackSession{
			Phase:  core.PhasePlaying,
			Source: &core.PlaySource{Title: "单击测试"},
		},
		OnTogglePlay:       func() { toggledPlay++ },
		OnToggleFullscreen: func() { toggledFS++ },
	}
	tt := ui.NewTester(func(c *ui.Context) {
		Stage(c, st, prof, nil, 0)
	}, 960, 600)
	tt.Advance(1e9)

	tt.ClickAt(480, 300)
	if toggledPlay != 0 {
		t.Fatalf("toggledPlay = %d immediately after first click, want 0 before debounce window", toggledPlay)
	}
	tt.Advance(300 * time.Millisecond)
	if toggledPlay != 1 || toggledFS != 0 {
		t.Fatalf("after debounce: toggledPlay=%d toggledFS=%d, want 1, 0", toggledPlay, toggledFS)
	}
}
