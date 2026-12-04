// Package iptv implements the IPTV M3U subscription and XMLTV EPG browser page.
package iptv

import (
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// Actions wires IPTV subscription and channel actions to the shell.
type Actions struct {
	OnAddSub      func(name, m3uURL, epgURL string)
	OnSelectGroup func(group string)
	OnPlayChannel func(item core.Item)
}

// State holds IPTV groups, channels, and subscription form state.
type State struct {
	Groups        []string
	SelectedGroup string
	Channels      []core.Item
	ShowAdd       bool
	SubName       string
	SubURL        string
	SubEPG        string
	StatusMsg     string
}

// View renders the IPTV channel group + channel list + EPG preview page.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "IPTV 直播").FontSize(22).FontWeight(700).TextColor(pal.Text)
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("iptv-add"), "+ 导入 M3U 订阅").
				Height(30).Padding(0, 14).Radius(theme.ControlRadius).
				Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() {
				st.ShowAdd = !st.ShowAdd
			}
		})

		if st.ShowAdd {
			ui.Box(c.Key("iptv-add-box")).
				FillWidth().Padding(14, 16).Radius(theme.CardRadius).
				Background(pal.Surface).Border(1, pal.Border).Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.TextInput(c.Key("iptv-name"), &st.SubName).Grow(1).Placeholder("订阅名称").TextColor(pal.Text).FontSize(12.5)
					ui.TextInput(c.Key("iptv-url"), &st.SubURL).Grow(2).Placeholder("M3U 订阅链接或本地路径").TextColor(pal.Text).FontSize(12.5)
				})
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.TextInput(c.Key("iptv-epg"), &st.SubEPG).Grow(1).Placeholder("可选 XMLTV EPG 地址").TextColor(pal.Text).FontSize(12.5)
					if ui.Button(c.Key("iptv-save"), "导入订阅").
						Height(30).Padding(0, 16).Radius(theme.ControlRadius).
						Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() && act.OnAddSub != nil {
						act.OnAddSub(st.SubName, st.SubURL, st.SubEPG)
						st.ShowAdd = false
					}
				})
			})
		}

		if st.StatusMsg != "" {
			ui.Text(c, st.StatusMsg).FontSize(12).TextColor(pal.NoticeText)
		}

		ui.Row(c).Grow(1).FillWidth().Gap(16).AlignItems(ui.Stretch).Children(func() {
			// Left channel groups
			ui.Scroll(c).Width(180).Shrink(0).Padding(10, 8).Radius(theme.CardRadius).
				Background(pal.Surface).Border(1, pal.Border).Gap(4).Children(func() {
				ui.Text(c, "频道分组").FontSize(11.5).FontWeight(600).TextColor(pal.TextMuted).Padding(4, 8)
				for _, grp := range st.Groups {
					bg := ui.Color{}
					fg := pal.TextBody
					if grp == st.SelectedGroup {
						bg = pal.SelectedChip
						fg = pal.Accent
					}
					if ui.Button(c.Key("iptv-grp-"+grp), grp).
						FillWidth().Height(28).Radius(6).Background(bg).TextColor(fg).FontSize(12).Clicked() && act.OnSelectGroup != nil {
						act.OnSelectGroup(grp)
					}
				}
			})

			// Right channel list with EPG subtitle
			ui.Scroll(c).Grow(1).FillHeight().Gap(8).Children(func() {
				if len(st.Channels) == 0 {
					ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Background(pal.Surface).Center().Children(func() {
						ui.Text(c, "暂无频道，点击右上角「+ 导入 M3U 订阅」添加直播源。").FontSize(13).TextColor(pal.TextMuted)
					})
					return
				}
				for _, ch := range st.Channels {
					row := ui.Row(c.Key("ch-"+ch.Ref.ID)).
						FillWidth().Padding(10, 14).Radius(theme.ControlRadius).
						Background(pal.Surface).Border(1, pal.Border).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
					if row.Clicked() && act.OnPlayChannel != nil {
						act.OnPlayChannel(ch)
					}
					row.Children(func() {
						ui.Icon(c, theme.IconTV).Size(15, 15).TextColor(pal.Accent)
						ui.Text(c, ch.Title).FontSize(13.5).FontWeight(500).TextColor(pal.Text).MaxLines(1)
						ui.Box(c).Grow(1)
						if ch.Subtitle != "" {
							ui.Text(c, ch.Subtitle).FontSize(11.5).TextColor(pal.TextMuted).MaxLines(1)
						}
					})
				}
			})
		})
	})
}
