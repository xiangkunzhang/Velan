// Package detail implements the media detail page with a 100-episode
// segmented selector and multi-source switcher.
package detail

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/player"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

const episodesPerSegment = 100

// Actions wires detail page actions to the app shell.
type Actions struct {
	OnBack         func()
	OnPlayEpisode  func(epIdx int)
	OnSwitchSource func(srcIdx int)
	OnToggleFav    func()
}

// State holds media metadata, episodes, multi-source options, and segment tab.
type State struct {
	Item            core.Item
	Episodes        []core.Item
	Sources         []player.SourceOption
	ActiveSourceIdx int
	ActiveEpisode   int
	ActiveSegment   int
	Favorited       bool
}

// SegmentRanges returns 100-episode segment labels (e.g. "1-100", "101-200").
func SegmentRanges(total int) []string {
	if total <= 0 {
		return nil
	}
	var out []string
	for start := 1; start <= total; start += episodesPerSegment {
		end := start + episodesPerSegment - 1
		if end > total {
			end = total
		}
		out = append(out, fmt.Sprintf("%d-%d", start, end))
	}
	return out
}

// View renders the media detail page.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Scroll(c).Fill().Padding(20, 24).Gap(20).Children(func() {
		// Top header with 2:3 poster + metadata + primary Play button
		ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Size(140, 210).Shrink(0).Radius(theme.CardRadius).
				Background(pal.Surface).Border(1, pal.Border).Center().Children(func() {
				ui.Icon(c, theme.IconFilm).Size(36, 36).TextColor(pal.Accent)
			})
			ui.Box(c).Grow(1).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					if ui.Button(c.Key("det-back"), "返回").
						Height(26).Padding(0, 10).Radius(6).
						Background(pal.Surface).TextColor(pal.TextBody).FontSize(11.5).Clicked() && act.OnBack != nil {
						act.OnBack()
					}
					ui.Text(c, st.Item.Title).FontSize(22).FontWeight(700).TextColor(pal.Text)
				})
				if st.Item.Subtitle != "" {
					ui.Text(c, st.Item.Subtitle).FontSize(12.5).TextColor(pal.TextMuted)
				}
				if st.Item.Overview != "" {
					ui.Text(c, st.Item.Overview).FontSize(13).TextColor(pal.TextBody).MaxLines(4)
				}
				ui.Row(c).Gap(10).Children(func() {
					if ui.Button(c.Key("det-play"), "▶ 立即播放").
						Height(34).Padding(0, 18).Radius(theme.ControlRadius).
						Background(pal.Accent).TextColor(pal.AccentText).FontSize(13).Clicked() && act.OnPlayEpisode != nil {
						act.OnPlayEpisode(st.ActiveEpisode)
					}
					favLabel := "☆ 收藏"
					if st.Favorited {
						favLabel = "★ 已收藏"
					}
					if ui.Button(c.Key("det-fav"), favLabel).
						Height(34).Padding(0, 14).Radius(theme.ControlRadius).
						Background(pal.Surface).TextColor(pal.TextBody).FontSize(12.5).Clicked() && act.OnToggleFav != nil {
						act.OnToggleFav()
					}
				})
			})
		})

		// Multi-source switcher capsule bar
		if len(st.Sources) > 0 {
			ui.Box(c).FillWidth().Padding(14, 16).Radius(theme.CardRadius).
				Background(pal.Surface).Border(1, pal.Border).Gap(8).Children(func() {
				ui.Text(c, "播放源切换（切换时保持当前集数与进度）").FontSize(12).FontWeight(600).TextColor(pal.TextMuted)
				ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
					for i, src := range st.Sources {
						bg := pal.SurfaceHover
						fg := pal.TextBody
						if i == st.ActiveSourceIdx {
							bg = pal.SelectedChip
							fg = pal.Accent
						}
						if ui.Button(c.Key("det-src-"+src.SourceID), src.Label).
							Height(28).Padding(0, 12).Radius(6).
							Background(bg).TextColor(fg).FontSize(12).Clicked() && act.OnSwitchSource != nil {
							st.ActiveSourceIdx = i
							act.OnSwitchSource(i)
						}
					}
				})
			})
		}

		// 100-episode segmented selector
		if len(st.Episodes) > 0 {
			segs := SegmentRanges(len(st.Episodes))
			if st.ActiveSegment >= len(segs) {
				st.ActiveSegment = 0
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
				ui.Text(c, fmt.Sprintf("选集 (%d 集)", len(st.Episodes))).FontSize(15).FontWeight(600).TextColor(pal.Text)
				for si, label := range segs {
					bg := pal.Surface
					fg := pal.TextBody
					if si == st.ActiveSegment {
						bg = pal.SelectedChip
						fg = pal.Accent
					}
					if ui.Button(c.Key("det-seg-"+label), label).
						Height(26).Padding(0, 10).Radius(6).
						Background(bg).TextColor(fg).FontSize(11.5).Clicked() {
						st.ActiveSegment = si
					}
				}
			})

			start := st.ActiveSegment * episodesPerSegment
			end := start + episodesPerSegment
			if end > len(st.Episodes) {
				end = len(st.Episodes)
			}
			ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
				for idx := start; idx < end; idx++ {
					ep := st.Episodes[idx]
					label := ep.Title
					if label == "" {
						label = fmt.Sprintf("第 %d 集", idx+1)
					}
					bg := pal.Surface
					fg := pal.TextBody
					if idx == st.ActiveEpisode {
						bg = pal.Accent
						fg = pal.AccentText
					}
					if ui.Button(c.Key(fmt.Sprintf("det-ep-%d", idx)), label).
						Height(32).Padding(0, 12).Radius(6).
						Background(bg).TextColor(fg).FontSize(12).Clicked() && act.OnPlayEpisode != nil {
						st.ActiveEpisode = idx
						act.OnPlayEpisode(idx)
					}
				}
			})
		}
	})
}
