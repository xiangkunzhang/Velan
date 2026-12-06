// Package onlinelib implements the unified Online Media Library page for
// fnOS, Alist, WebDAV, Emby, and Jellyfin servers.
package onlinelib

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver"
)

// Actions wires online media server actions to the shell.
type Actions struct {
	OnAddServer    func(name string, kind mediaserver.ServerKind, baseURL, user, pass string)
	OnSelectServer func(serverID string)
	OnRemoveServer func(serverID string)
	OnRefresh      func()
	OnGoUp         func()
	OnSearch       func(query string)
	OnOpenItem     func(item core.Item)
}

// State holds online server configs, add-form state, and browsed items.
type State struct {
	Servers     []mediaserver.ServerEntry
	SelectedID  string
	CurrentPath string
	Query       string
	Loading     bool
	Items       []core.Item
	Latencies   map[string]time.Duration
	ShowAdd     bool
	NewKind     mediaserver.ServerKind
	NewName     string
	NewURL      string
	NewUser     string
	NewPass     string
	StatusMsg   string
}

// View renders the Online Media Library page.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c).Fill().Padding(24, 28).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "在线媒体库").FontSize(22).FontWeight(700).TextColor(pal.Text)
			ui.Text(c, "fnOS · Alist · WebDAV").FontSize(12).TextColor(pal.TextMuted)
			ui.Box(c).Grow(1)
			if st.SelectedID != "" && act.OnRefresh != nil {
				if theme.SecondaryButton(c, "ol-refresh", pal, nil, "刷新") {
					act.OnRefresh()
				}
			}
			if theme.PrimaryButton(c, "ol-add-btn", pal, theme.IconPlus, "+ 接入媒体服务器") {
				st.ShowAdd = !st.ShowAdd
			}
		})

		if len(st.Servers) > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				for _, srv := range st.Servers {
					selected := srv.ID == st.SelectedID
					bg := pal.WashChip
					fg := pal.TextBody
					border := pal.Border
					if selected {
						bg = pal.Acrylic.Selection
						fg = pal.Accent
						border = pal.Accent.Alpha(0.35)
					}
					chip := ui.Row(c.Key("ol-srv-"+srv.ID)).
						Height(30).Padding(0, 12).Radius(8).
						Background(bg).Border(1, border).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
					if chip.Clicked() && act.OnSelectServer != nil {
						act.OnSelectServer(srv.ID)
					}
					chip.Children(func() {
						dotCol := pal.TextMuted
						if lat, ok := st.Latencies[srv.ID]; ok {
							if lat > 0 {
								dotCol = pal.StatusOnline
							} else {
								dotCol = pal.StatusError
							}
						}
						ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
						ui.Text(c, fmt.Sprintf("%s (%s)", srv.Name, strings.ToUpper(string(srv.Kind)))).
							FontSize(12).TextColor(fg)
						if lat, ok := st.Latencies[srv.ID]; ok && lat > 0 {
							ui.Text(c, fmt.Sprintf("%dms", lat.Milliseconds())).FontSize(10.5).TextColor(pal.TextMuted)
						}
						if selected && act.OnRemoveServer != nil {
							if theme.IconButton(c, "ol-del-"+srv.ID, pal, "移除服务器", theme.IconTrash, false).Clicked() {
								act.OnRemoveServer(srv.ID)
							}
						}
					})
				}
			})
		}

		if st.ShowAdd {
			renderAddForm(c, pal, st, act)
		}

		if st.SelectedID != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if st.CurrentPath != "" && st.CurrentPath != "/" && act.OnGoUp != nil {
					if theme.SecondaryButton(c, "ol-up", pal, theme.IconBack, "上级目录") {
						act.OnGoUp()
					}
				}
				if st.CurrentPath != "" {
					ui.Text(c, "路径: "+st.CurrentPath).FontSize(12).TextColor(pal.TextMuted).SingleLine().Grow(1)
				} else {
					ui.Box(c).Grow(1)
				}
				if act.OnSearch != nil {
					inp := ui.TextInput(c.Key("ol-search"), &st.Query).Background(pal.WashChip).Border(1, pal.Border).
						Width(220).Placeholder("搜索当前媒体库…").FontSize(12).TextColor(pal.Text)
					if inp.Submitted() {
						act.OnSearch(st.Query)
					}
					if theme.SecondaryButton(c, "ol-search-btn", pal, theme.IconSearch, "搜索") {
						act.OnSearch(st.Query)
					}
				}
			})
		}

		if st.StatusMsg != "" {
			ui.Text(c, st.StatusMsg).FontSize(12).TextColor(pal.NoticeText)
		}

		ui.Scroll(c).Grow(1).FillWidth().Gap(8).Children(func() {
			if st.Loading {
				ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Center().Children(func() {
					ui.Text(c, "正在加载媒体目录…").FontSize(13).TextColor(pal.Accent)
				})
				return
			}
			if len(st.Items) == 0 {
				ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Border(1, pal.Border).Center().Children(func() {
					ui.Text(c, "支持飞牛 fnOS / Alist / WebDAV（以及 Emby / Jellyfin），凭据安全存储于系统原生密钥链。").
						FontSize(13).TextColor(pal.TextMuted)
				})
				return
			}
			for i, it := range st.Items {
				row := ui.Row(c.Key(fmt.Sprintf("ol-it-%d-%s", i, it.Ref.ID))).
					FillWidth().Padding(10, 14).Radius(theme.ControlRadius).
					Background(pal.WashChip).Border(1, pal.Border).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
				if row.Clicked() && act.OnOpenItem != nil {
					act.OnOpenItem(it)
				}
				row.Children(func() {
					ic := theme.IconFilm
					switch it.Ref.Kind {
					case core.KindFolder:
						ic = theme.IconFolder
					case core.KindAudio:
						ic = theme.IconMusic
					case core.KindImage:
						ic = theme.IconImage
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
		st.NewKind = mediaserver.KindFnOS
	}
	ui.Box(c.Key("ol-add-form")).
		FillWidth().Padding(14, 16).Radius(theme.CardRadius).
		Border(1, pal.Border).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			for _, k := range []mediaserver.ServerKind{
				mediaserver.KindFnOS,
				mediaserver.KindAlist,
				mediaserver.KindWebDAV,
				mediaserver.KindEmby,
				mediaserver.KindJellyfin,
			} {
				if theme.ChoiceButton(c, "ol-k-"+string(k), pal, string(k), st.NewKind == k) {
					st.NewKind = k
				}
			}
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.TextInput(c.Key("ol-name"), &st.NewName).Background(pal.WashChip).Border(1, pal.Border).Grow(1).Placeholder("自定义名称 (如 家里飞牛NAS)").TextColor(pal.Text).FontSize(12.5)
			ui.TextInput(c.Key("ol-url"), &st.NewURL).Background(pal.WashChip).Border(1, pal.Border).Grow(2).Placeholder("服务器地址 (http://...)").TextColor(pal.Text).FontSize(12.5)
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.TextInput(c.Key("ol-user"), &st.NewUser).Background(pal.WashChip).Border(1, pal.Border).Grow(1).Placeholder("用户名（WebDAV / Alist / fnOS 可选）").TextColor(pal.Text).FontSize(12.5)
			ui.TextInput(c.Key("ol-pass"), &st.NewPass).Background(pal.WashChip).Border(1, pal.Border).Grow(1).Placeholder("密码 / Token (存入系统密钥链)").TextColor(pal.Text).FontSize(12.5)
			if theme.PrimaryButton(c, "ol-save", pal, nil, "保存接入") && act.OnAddServer != nil {
				act.OnAddServer(st.NewName, st.NewKind, st.NewURL, st.NewUser, st.NewPass)
				st.ShowAdd = false
				st.NewPass = ""
			}
		})
	})
}
