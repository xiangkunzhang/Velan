// Package favorites implements the cross-source favorites center.
package favorites

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// Actions wires favorite item clicks and removals to the shell.
type Actions struct {
	OnOpen   func(fav core.FavoriteItem)
	OnRemove func(ref core.ItemRef)
}

// State holds the favorites category filter.
type State struct {
	Filter string // "" | "vod" | "live" | "folder"
}

// View renders the cross-source favorites page.
func View(c *ui.Context, pal theme.Palette, st *State, items []core.FavoriteItem, act Actions) {
	ui.Box(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		ui.Text(c, "收藏").FontSize(22).FontWeight(700).TextColor(pal.Text)

		ui.Row(c).Gap(8).Children(func() {
			for _, tab := range []struct {
				id    string
				label string
			}{
				{"", "全部"},
				{"vod", "影视剧集"},
				{"live", "直播频道"},
				{"folder", "目录与歌单"},
			} {
				bg := pal.Surface
				fg := pal.TextBody
				if st.Filter == tab.id {
					bg = pal.SelectedChip
					fg = pal.Accent
				}
				if ui.Button(c.Key("fav-tab-"+tab.id), tab.label).
					Height(26).Padding(0, 12).Radius(6).
					Background(bg).TextColor(fg).FontSize(12).Clicked() {
					st.Filter = tab.id
				}
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Gap(8).Children(func() {
			if len(items) == 0 {
				ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Background(pal.Surface).Center().Children(func() {
					ui.Text(c, "暂无跨源收藏内容。").FontSize(13).TextColor(pal.TextMuted)
				})
				return
			}
			for i, fav := range items {
				if st.Filter == "live" && fav.Item.Ref.Kind != core.KindChannel && fav.Item.Ref.Kind != core.KindLiveRoom {
					continue
				}
				if st.Filter == "folder" && fav.Item.Ref.Kind != core.KindFolder {
					continue
				}
				row := ui.Row(c.Key(fmt.Sprintf("fav-%d-%s", i, fav.Item.Ref.ID))).
					FillWidth().Padding(12, 14).Radius(theme.ControlRadius).
					Background(pal.Surface).Border(1, pal.Border).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
				if row.Clicked() && act.OnOpen != nil {
					act.OnOpen(fav)
				}
				row.Children(func() {
					ui.Box(c).Padding(2, 6).Radius(6).Background(pal.SurfaceHover).Children(func() {
						ui.Text(c, fav.Item.Ref.Source).FontSize(10.5).TextColor(pal.Accent)
					})
					ui.Text(c, fav.Item.Title).FontSize(13.5).FontWeight(500).TextColor(pal.Text).Grow(1).MaxLines(1)
					if ui.Button(c.Key(fmt.Sprintf("fav-rm-%d", i)), "取消收藏").
						Height(24).Padding(0, 8).Radius(6).
						Background(pal.SurfaceHover).TextColor(pal.TextMuted).FontSize(11).Clicked() && act.OnRemove != nil {
						act.OnRemove(fav.Item.Ref)
					}
				})
			}
		})
	})
}
