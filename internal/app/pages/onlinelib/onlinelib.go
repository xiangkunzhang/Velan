// Package onlinelib implements the unified Online Media Library page for
// Emby, Jellyfin, fnOS, Alist, and WebDAV servers.
package onlinelib

import (
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver"
)

// Actions wires online media server actions to the shell.
type Actions struct {
	OnAddServer    func(name string, kind mediaserver.ServerKind, baseURL, user, pass string)
	OnSelectServer func(serverID string)
	OnOpenItem     func(item core.Item)
}

// State holds online server configs, add-form state, and browsed items.
type State struct {
	Servers    []mediaserver.ServerEntry
	SelectedID string
	Items      []core.Item
	ShowAdd    bool
	NewKind    mediaserver.ServerKind
	NewName    string
	NewURL     string
	NewUser    string
	NewPass    string
	StatusMsg  string
}

// View renders the Online Media Library page.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "在线媒体库").FontSize(22).FontWeight(700).TextColor(pal.Text)
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("ol-add-btn"), "+ 接入媒体服务器").
				Height(30).Padding(0, 14).Radius(theme.ControlRadius).
				Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() {
				st.ShowAdd = !st.ShowAdd
			}
		})

		if len(st.Servers) > 0 {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				for _, srv := range st.Servers {
					bg := pal.Surface
					fg := pal.TextBody
					if srv.ID == st.SelectedID {
						bg = pal.SelectedChip
						fg = pal.Accent
					}
					label := srv.Name + " (" + string(srv.Kind) + ")"
					if ui.Button(c.Key("ol-srv-"+srv.ID), label).
						Height(28).Padding(0, 12).Radius(6).
						Background(bg).TextColor(fg).FontSize(12).Clicked() && act.OnSelectServer != nil {
						act.OnSelectServer(srv.ID)
					}
				}
			})
		}

		if st.ShowAdd {
			renderAddForm(c, pal, st, act)
		}

		if st.StatusMsg != "" {
			ui.Text(c, st.StatusMsg).FontSize(12).TextColor(pal.NoticeText)
		}

		ui.Scroll(c).Grow(1).FillWidth().Gap(8).Children(func() {
			if len(st.Items) == 0 {
				ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Background(pal.Surface).Center().Children(func() {
					ui.Text(c, "支持 Emby / Jellyfin / 飞牛 fnOS / Alist / WebDAV，凭据安全存储于系统原生密钥链。").
						FontSize(13).TextColor(pal.TextMuted)
				})
				return
			}
			for _, it := range st.Items {
				row := ui.Row(c.Key("ol-it-"+it.Ref.ID)).
					FillWidth().Padding(10, 14).Radius(theme.ControlRadius).
					Background(pal.Surface).Border(1, pal.Border).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
				if row.Clicked() && act.OnOpenItem != nil {
					act.OnOpenItem(it)
				}
				row.Children(func() {
					ic := theme.IconFilm
					if it.Ref.Kind == core.KindFolder {
						ic = theme.IconFolder
					}
					ui.Icon(c, ic).Size(15, 15).TextColor(pal.Accent)
					ui.Text(c, it.Title).FontSize(13).TextColor(pal.Text).Grow(1).MaxLines(1)
					if it.Subtitle != "" {
						ui.Text(c, it.Subtitle).FontSize(11.5).TextColor(pal.TextMuted)
					}
				})
			}
		})
	})
}

func renderAddForm(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	if st.NewKind == "" {
		st.NewKind = mediaserver.KindEmby
	}
	ui.Box(c.Key("ol-add-form")).
		FillWidth().Padding(14, 16).Radius(theme.CardRadius).
		Background(pal.Surface).Border(1, pal.Border).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			for _, k := range []mediaserver.ServerKind{
				mediaserver.KindEmby,
				mediaserver.KindJellyfin,
				mediaserver.KindFnOS,
				mediaserver.KindAlist,
				mediaserver.KindWebDAV,
			} {
				bg := pal.SurfaceHover
				fg := pal.TextBody
				if st.NewKind == k {
					bg = pal.SelectedChip
					fg = pal.Accent
				}
				if ui.Button(c.Key("ol-k-"+string(k)), string(k)).
					Height(26).Padding(0, 10).Radius(6).Background(bg).TextColor(fg).FontSize(11.5).Clicked() {
					st.NewKind = k
				}
			}
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.TextInput(c.Key("ol-name"), &st.NewName).Grow(1).Placeholder("自定义名称 (如 家里飞牛NAS)").TextColor(pal.Text).FontSize(12.5)
			ui.TextInput(c.Key("ol-url"), &st.NewURL).Grow(2).Placeholder("服务器地址 (http://...)").TextColor(pal.Text).FontSize(12.5)
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.TextInput(c.Key("ol-user"), &st.NewUser).Grow(1).Placeholder("用户名").TextColor(pal.Text).FontSize(12.5)
			ui.TextInput(c.Key("ol-pass"), &st.NewPass).Grow(1).Placeholder("密码 / Token (存入系统密钥链)").TextColor(pal.Text).FontSize(12.5)
			if ui.Button(c.Key("ol-save"), "保存接入").
				Height(30).Padding(0, 16).Radius(theme.ControlRadius).
				Background(pal.Accent).TextColor(pal.AccentText).FontSize(12).Clicked() && act.OnAddServer != nil {
				act.OnAddServer(st.NewName, st.NewKind, st.NewURL, st.NewUser, st.NewPass)
				st.ShowAdd = false
				st.NewPass = ""
			}
		})
	})
}
