// Package locallib implements multi-library SQLite local media management.
package locallib

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
)

// Actions wires local library management & playback to the app shell.
type Actions struct {
	OnCreateLib func(name, dir, colType string)
	OnScanLib   func(libID string)
	OnSelectLib func(libID string)
	OnPlayItem  func(item core.Item)
}

// State holds the local libraries list and active grid state.
type State struct {
	Libraries  []local.Library
	SelectedID string
	Items      []core.Item
	Scanning   bool
	ShowCreate bool
	NewName    string
	NewDir     string
	NewKind    string
	StatusMsg  string
}

// View renders the multi-library management bar and 2:3 poster/item grid.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		// Top library selector & actions
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "本地媒体库").FontSize(22).FontWeight(700).TextColor(pal.Text)
			ui.Box(c).Grow(1)
			if st.SelectedID != "" {
				scanText := "增量扫描"
				if st.Scanning {
					scanText = "扫描中..."
				}
				if ui.Button(c.Key("ll-scan"), scanText).
					Height(30).Padding(0, 12).Radius(theme.ControlRadius).
					Background(pal.Surface).TextColor(pal.TextBody).FontSize(12).Clicked() && act.OnScanLib != nil {
					act.OnScanLib(st.SelectedID)
				}
			}
			if ui.Button(c.Key("ll-new"), "+ 新建媒体库").
				Height(30).Padding(0, 14).Radius(theme.ControlRadius).
				Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() {
				st.ShowCreate = !st.ShowCreate
			}
		})

		// Library tabs
		if len(st.Libraries) > 0 {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				for _, lib := range st.Libraries {
					bg := pal.Surface
					fg := pal.TextBody
					if lib.ID == st.SelectedID {
						bg = pal.SelectedChip
						fg = pal.Accent
					}
					if ui.Button(c.Key("ll-tab-"+lib.ID), lib.Name).
						Height(28).Padding(0, 12).Radius(6).
						Background(bg).TextColor(fg).FontSize(12).Clicked() && act.OnSelectLib != nil {
						act.OnSelectLib(lib.ID)
					}
				}
			})
		}

		// Create library inline panel
		if st.ShowCreate {
			ui.Box(c.Key("ll-create-panel")).
				FillWidth().Padding(14, 16).Radius(theme.CardRadius).
				Background(pal.Surface).Border(1, pal.Border).Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.TextInput(c.Key("ll-name"), &st.NewName).Grow(1).Placeholder("自定义库名称 (如 4K电影)").TextColor(pal.Text).FontSize(12.5)
					ui.TextInput(c.Key("ll-dir"), &st.NewDir).Grow(2).Placeholder("本地目录路径").TextColor(pal.Text).FontSize(12.5)
				})
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					for _, kt := range []struct {
						label string
						val   string
					}{
						{"电影剧集", "movies"},
						{"音乐", "music"},
						{"相册", "photos"},
					} {
						bg := pal.SurfaceHover
						fg := pal.TextBody
						if st.NewKind == kt.val || (st.NewKind == "" && kt.val == "movies") {
							bg = pal.SelectedChip
							fg = pal.Accent
						}
						if ui.Button(c.Key("ll-kind-"+kt.val), kt.label).
							Height(26).Padding(0, 10).Radius(6).Background(bg).TextColor(fg).FontSize(11.5).Clicked() {
							st.NewKind = kt.val
						}
					}
					ui.Box(c).Grow(1)
					if ui.Button(c.Key("ll-save"), "创建并扫描").
						Height(28).Padding(0, 14).Radius(theme.ControlRadius).
						Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() && act.OnCreateLib != nil {
						kind := st.NewKind
						if kind == "" {
							kind = "movies"
						}
						act.OnCreateLib(st.NewName, st.NewDir, kind)
						st.ShowCreate = false
					}
				})
			})
		}

		if st.StatusMsg != "" {
			ui.Text(c, st.StatusMsg).FontSize(12).TextColor(pal.NoticeText)
		}

		// Items grid
		ui.Scroll(c).Grow(1).FillWidth().Gap(theme.CardGap).Children(func() {
			if len(st.Items) == 0 {
				ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Background(pal.Surface).Center().Children(func() {
					ui.Text(c, fmt.Sprintf("当前库共 0 项媒体，点击右上角「+ 新建媒体库」或「增量扫描」。")).
						FontSize(13).TextColor(pal.TextMuted)
				})
				return
			}
			for i := 0; i < len(st.Items); i += 4 {
				end := i + 4
				if end > len(st.Items) {
					end = len(st.Items)
				}
				ui.Row(c).FillWidth().Gap(theme.CardGap).Children(func() {
					for _, it := range st.Items[i:end] {
						card := ui.Box(c.Key("ll-it-"+it.Ref.ID)).
							Grow(1).Padding(12, 12).Radius(theme.CardRadius).
							Background(pal.Surface).Border(1, pal.Border).Gap(6).Cursor(ui.CursorPointer)
						if card.Clicked() && act.OnPlayItem != nil {
							act.OnPlayItem(it)
						}
						card.Children(func() {
							ui.Box(c).FillWidth().Height(140).Radius(8).Background(pal.SurfaceHover).Center().Children(func() {
								ui.Icon(c, theme.IconFilm).Size(24, 24).TextColor(pal.Accent)
							})
							ui.Text(c, it.Title).FontSize(13).FontWeight(500).TextColor(pal.Text).MaxLines(1)
							if it.Subtitle != "" {
								ui.Text(c, it.Subtitle).FontSize(11).TextColor(pal.TextMuted).MaxLines(1)
							}
						})
					}
					for pad := end - i; pad < 4; pad++ {
						ui.Box(c).Grow(1)
					}
				})
			}
		})
	})
}
