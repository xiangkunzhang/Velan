// Package history implements the cross-source watch history & resume center.
package history

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// Actions wires history interactions to the shell.
type Actions struct {
	OnResume        func(rec core.WatchRecord)
	OnDelete        func(ref core.ItemRef)
	OnTogglePrivate func()
}

// State holds the watch history filter and incognito flag.
type State struct {
	Filter    string // "" | "video" | "live" | "audio"
	Incognito bool
}

// View renders the cross-source watch history list.
func View(c *ui.Context, pal theme.Palette, st *State, records []core.WatchRecord, act Actions) {
	ui.Box(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "最近播放").FontSize(22).FontWeight(700).TextColor(pal.Text)
			ui.Box(c).Grow(1)
			privLabel := "无痕暂停记录：关"
			bg := pal.Surface
			fg := pal.TextBody
			if st.Incognito {
				privLabel = "无痕暂停记录：开"
				bg = pal.SelectedChip
				fg = pal.Accent
			}
			if ui.Button(c.Key("hist-priv"), privLabel).
				Height(28).Padding(0, 12).Radius(6).
				Background(bg).TextColor(fg).FontSize(12).Clicked() && act.OnTogglePrivate != nil {
				act.OnTogglePrivate()
			}
		})

		ui.Row(c).Gap(8).Children(func() {
			for _, tab := range []struct {
				id    string
				label string
			}{
				{"", "全部"},
				{"video", "视频"},
				{"live", "直播"},
				{"audio", "音频"},
			} {
				bg := pal.Surface
				fg := pal.TextBody
				if st.Filter == tab.id {
					bg = pal.SelectedChip
					fg = pal.Accent
				}
				if ui.Button(c.Key("hist-tab-"+tab.id), tab.label).
					Height(26).Padding(0, 12).Radius(6).
					Background(bg).TextColor(fg).FontSize(12).Clicked() {
					st.Filter = tab.id
				}
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Gap(8).Children(func() {
			if len(records) == 0 {
				ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Background(pal.Surface).Center().Children(func() {
					ui.Text(c, "暂无播放历史记录。").FontSize(13).TextColor(pal.TextMuted)
				})
				return
			}
			for i, rec := range records {
				if st.Filter == "live" && rec.Ref.Kind != core.KindChannel && rec.Ref.Kind != core.KindLiveRoom {
					continue
				}
				if st.Filter == "audio" && rec.Ref.Kind != core.KindAudio {
					continue
				}
				row := ui.Row(c.Key(fmt.Sprintf("hist-%d-%s", i, rec.Ref.ID))).
					FillWidth().Padding(12, 14).Radius(theme.ControlRadius).
					Background(pal.Surface).Border(1, pal.Border).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
				if row.Clicked() && act.OnResume != nil {
					act.OnResume(rec)
				}
				row.Children(func() {
					ui.Box(c).Padding(2, 6).Radius(6).Background(pal.SurfaceHover).Children(func() {
						ui.Text(c, rec.Ref.Source).FontSize(10.5).TextColor(pal.Accent)
					})
					ui.Text(c, rec.Title).FontSize(13.5).FontWeight(500).TextColor(pal.Text).Grow(1).MaxLines(1)
					if rec.Duration > 0 {
						pct := int((rec.Position / rec.Duration) * 100)
						ui.Text(c, fmt.Sprintf("%d%%", pct)).FontSize(11.5).TextColor(pal.TextMuted)
					}
					if ui.Button(c.Key(fmt.Sprintf("hist-del-%d", i)), "删除").
						Height(24).Padding(0, 8).Radius(6).
						Background(pal.SurfaceHover).TextColor(pal.DangerText).FontSize(11).Clicked() && act.OnDelete != nil {
						act.OnDelete(rec.Ref)
					}
				})
			}
		})
	})
}
