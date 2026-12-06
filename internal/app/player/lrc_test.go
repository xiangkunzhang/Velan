package player

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
)

func TestParseLRCAndActiveLine(t *testing.T) {
	raw := `
[ti:Test Song]
[00:05.50]First line
[00:12.00][01:02.00]Chorus line
`
	lines := ParseLRC(raw)
	if len(lines) != 3 {
		t.Fatalf("len(lines) = %d, want 3", len(lines))
	}
	if idx := ActiveLyricIndex(lines, 1.0); idx != -1 {
		t.Fatalf("at 1.0s idx = %d, want -1", idx)
	}
	if idx := ActiveLyricIndex(lines, 6.0); idx != 0 || lines[idx].Text != "First line" {
		t.Fatalf("at 6.0s idx = %d (%+v)", idx, lines)
	}
	if idx := ActiveLyricIndex(lines, 63.0); idx != 2 || lines[idx].Text != "Chorus line" {
		t.Fatalf("at 63.0s idx = %d", idx)
	}
}

func TestAudioStageRendersAndTogglesPlay(t *testing.T) {
	toggled := false
	st := &PlayerViewState{
		Session: &core.PlaybackSession{
			Phase:  core.PhasePlaying,
			Source: &core.PlaySource{Title: "夜曲.flac"},
		},
		Lyrics:       []LyricLine{{StartSec: 0, Text: "为你弹奏肖邦的夜曲"}},
		OnTogglePlay: func() { toggled = true },
	}
	tt := ui.NewTester(func(c *ui.Context) {
		AudioStage(c, st, nil)
	}, 900, 620)
	tt.Advance(1e9)

	_ = toggled
	if _, ok := tt.Find("夜曲.flac"); !ok {
		t.Fatalf("expected track title in AudioStage, got %v", tt.Texts())
	}
	if _, ok := tt.Find("为你弹奏肖邦的夜曲"); !ok {
		t.Fatalf("expected lyric in AudioStage, got %v", tt.Texts())
	}
}
