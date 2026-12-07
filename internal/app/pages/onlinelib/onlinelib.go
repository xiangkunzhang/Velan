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
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
)

// Actions wires online media server actions to the shell.
type Actions struct {
	OnAddServer    func(name string, kind mediaserver.ServerKind, baseURL, user, pass string)
	OnUpdateServer func(serverID, name string, kind mediaserver.ServerKind, baseURL, user, pass string)
	OnSelectServer func(serverID string)
	OnRemoveServer func(serverID string)
	OnRefresh      func()
	OnGoUp         func()
	OnSearch       func(query string)
	OnOpenItem     func(item core.Item)
}

// State holds online server configs, add/edit modal state, and browsed items.
type State struct {
	Servers     []mediaserver.ServerEntry
	SelectedID  string
	CurrentPath string
	Query       string
	Loading     bool
	Items       []core.Item
	Latencies   map[string]time.Duration
	ShowAdd     bool
	EditingID   string
	NewKind     mediaserver.ServerKind
	NewName     string
	NewURL      string
	NewUser     string
	NewPass     string
	StatusMsg   string
}

// ManageActions wires the Online Media Library management page (/online-lib).
type ManageActions struct {
	Actions
	OnBrowseOnlineLib func(serverID string)
	OnBrowseJFEmby    func(serverID string)
	OnRemoveJFEmby    func(serverID string)
	OnUpdateJFEmby    func(serverID, name, baseURL string)
}

func openAddModal(st *State) {
	st.EditingID = ""
	if st.NewKind == "" {
		st.NewKind = mediaserver.KindFnOS
	}
	st.NewName = ""
	st.NewURL = ""
	st.NewUser = ""
	st.NewPass = ""
	st.ShowAdd = true
}

// ManageView renders the Online Media Library management page (/online-lib).
func ManageView(c *ui.Context, pal theme.Palette, st *State, jfembyServers []jfemby.ServerConfig, act ManageActions) {
	ui.Column(c).Fill().Padding(20, 28, 24, 28).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "在线媒体库管理").FontSize(20).FontWeight(700).TextColor(pal.Text)
				ui.Text(c, "统一管理 Emby / Jellyfin / 飞牛 fnOS / Alist / WebDAV，左侧栏可直达各个媒体库").
					FontSize(12).TextColor(pal.TextMuted)
			})
			if theme.PrimaryButton(c, "olm-add-btn", pal, theme.IconPlus, "接入媒体服务器") {
				openAddModal(st)
			}
		})

		if st.StatusMsg != "" {
			ui.Text(c, st.StatusMsg).FontSize(12).TextColor(pal.NoticeText)
		}

		ui.Scroll(c.Key("olm-scroll")).Grow(1).FillWidth().Gap(10).Children(func() {
			if len(st.Servers) == 0 && len(jfembyServers) == 0 {
				theme.EmptyState(c, pal, theme.IconGlobe, "尚未接入在线媒体库",
					"支持 Emby / Jellyfin / 飞牛 fnOS / Alist / WebDAV，凭据安全存储于系统原生密钥链",
					"接入媒体服务器", func() { openAddModal(st) })
				return
			}

			for _, js := range jfembyServers {
				srv := js
				kindLabel := "Emby"
				kind := mediaserver.KindEmby
				if strings.EqualFold(srv.Type, jfemby.ServerJellyfin) {
					kindLabel = "Jellyfin"
					kind = mediaserver.KindJellyfin
				}
				renderManageServerRow(c, pal, "ms-"+srv.ID, srv.Name, kindLabel, srv.BaseURL, -1,
					func() {
						if act.OnBrowseJFEmby != nil {
							act.OnBrowseJFEmby(srv.ID)
						}
					},
					func() {
						st.EditingID = "ms:" + srv.ID
						st.NewKind = kind
						st.NewName = srv.Name
						st.NewURL = srv.BaseURL
						st.NewUser = ""
						st.NewPass = ""
						st.ShowAdd = true
					},
					func() {
						if act.OnRemoveJFEmby != nil {
							act.OnRemoveJFEmby(srv.ID)
						}
					},
				)
			}

			for _, osrv := range st.Servers {
				srv := osrv
				lat := int64(-1)
				if d, ok := st.Latencies[srv.ID]; ok {
					if d > 0 {
						lat = d.Milliseconds()
					} else {
						lat = 0
					}
				}
				renderManageServerRow(c, pal, "ol-"+srv.ID, srv.Name, strings.ToUpper(string(srv.Kind)), srv.BaseURL, lat,
					func() {
						if act.OnBrowseOnlineLib != nil {
							act.OnBrowseOnlineLib(srv.ID)
						}
					},
					func() {
						st.EditingID = srv.ID
						st.NewKind = srv.Kind
						st.NewName = srv.Name
						st.NewURL = srv.BaseURL
						st.NewUser = srv.Username
						st.NewPass = ""
						st.ShowAdd = true
					},
					func() {
						if act.OnRemoveServer != nil {
							act.OnRemoveServer(srv.ID)
						}
					},
				)
			}
		})
	})
}

func renderManageServerRow(c *ui.Context, pal theme.Palette, key, name, kindLabel, baseURL string, latencyMs int64, onBrowse, onEdit, onRemove func()) {
	row := ui.Row(c.Key("olm-row-"+key)).
		FillWidth().Padding(14, 16).Radius(theme.CardRadius).
		Background(pal.WashChip).AlignItems(ui.Center).Gap(14)
	row.Children(func() {
		ui.Box(c).Size(36, 36).Radius(9).Background(pal.Acrylic.Selection).Center().Shrink(0).Children(func() {
			ui.Icon(c, theme.IconServer).Size(18, 18).TextColor(pal.Accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(pal.Text).SingleLine()
				ui.Box(c).Padding(2, 7).Radius(5).Background(pal.WashHover).Children(func() {
					ui.Text(c, kindLabel).FontSize(10.5).TextColor(pal.Accent)
				})
				if latencyMs >= 0 {
					dotCol := pal.StatusOnline
					txtCol := pal.StatusOnlineText
					latText := fmt.Sprintf("在线 · %dms", latencyMs)
					if latencyMs == 0 {
						dotCol = pal.StatusWarn
						txtCol = pal.StatusWarnText
						latText = "离线/未探测"
					}
					ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
					ui.Text(c, latText).FontSize(11).TextColor(txtCol).FontFeatures("tnum")
				}
			})
			ui.Text(c, baseURL).FontSize(11.5).TextColor(pal.TextMuted).SingleLine()
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			if theme.SecondaryButton(c, "olm-open-"+key, pal, nil, "浏览") && onBrowse != nil {
				onBrowse()
			}
			if theme.SecondaryButton(c, "olm-edit-"+key, pal, nil, "编辑") && onEdit != nil {
				onEdit()
			}
			if theme.SecondaryButton(c, "olm-del-"+key, pal, theme.IconTrash, "移除") && onRemove != nil {
				onRemove()
			}
		})
	})
}

// View renders the Online Media Library browser page (/online-lib/<id>).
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
			if theme.PrimaryButton(c, "ol-add-btn", pal, theme.IconPlus, "接入媒体服务器") {
				openAddModal(st)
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

// RenderModal renders the add/edit online media server modal overlay.
func RenderModal(c *ui.Context, pal theme.Palette, st *State, act ManageActions) {
	if st == nil || !st.ShowAdd {
		return
	}
	if st.NewKind == "" {
		st.NewKind = mediaserver.KindFnOS
	}
	isEdit := st.EditingID != ""
	isMS := strings.HasPrefix(st.EditingID, "ms:")
	title := "接入在线媒体服务器"
	saveLabel := "保存接入"
	if isEdit {
		title = "编辑在线媒体服务器"
		saveLabel = "保存修改"
	}

	ui.Box(c.Key("ol-modal-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(480).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(15.5).FontWeight(600).TextColor(pal.Text).Grow(1)
				if theme.SecondaryButton(c, "ol-modal-close", pal, nil, "关闭") {
					st.ShowAdd = false
					st.EditingID = ""
					st.NewPass = ""
				}
			})

			if !isMS {
				ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
					kinds := []mediaserver.ServerKind{
						mediaserver.KindFnOS,
						mediaserver.KindAlist,
						mediaserver.KindWebDAV,
					}
					if !isEdit {
						kinds = append(kinds, mediaserver.KindEmby, mediaserver.KindJellyfin)
					}
					for _, k := range kinds {
						if theme.ChoiceButton(c, "ol-k-"+string(k), pal, string(k), st.NewKind == k) {
							st.NewKind = k
						}
					}
				})
			}

			ui.TextInput(c.Key("ol-name"), &st.NewName).Background(pal.WashChip).Border(1, pal.Border).FillWidth().Placeholder("自定义名称 (如 家里飞牛NAS)").TextColor(pal.Text).FontSize(12.5)
			ui.TextInput(c.Key("ol-url"), &st.NewURL).Background(pal.WashChip).Border(1, pal.Border).FillWidth().Placeholder("服务器地址 (http://...)").TextColor(pal.Text).FontSize(12.5)

			if !isMS {
				ui.TextInput(c.Key("ol-user"), &st.NewUser).Background(pal.WashChip).Border(1, pal.Border).FillWidth().Placeholder("用户名（WebDAV / Alist / fnOS 可选）").TextColor(pal.Text).FontSize(12.5)
				passPH := "密码 / Token (存入系统密钥链)"
				if isEdit {
					passPH = "密码 / Token（留空保持原密码不变）"
				}
				ui.TextInput(c.Key("ol-pass"), &st.NewPass).Background(pal.WashChip).Border(1, pal.Border).FillWidth().Placeholder(passPH).TextColor(pal.Text).FontSize(12.5)
			}

			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if theme.SecondaryButton(c, "ol-modal-cancel", pal, nil, "取消") {
					st.ShowAdd = false
					st.EditingID = ""
					st.NewPass = ""
				}
				if theme.PrimaryButton(c, "ol-save", pal, nil, saveLabel) {
					if isMS {
						if act.OnUpdateJFEmby != nil {
							act.OnUpdateJFEmby(strings.TrimPrefix(st.EditingID, "ms:"), st.NewName, st.NewURL)
						}
					} else if isEdit {
						if act.OnUpdateServer != nil {
							act.OnUpdateServer(st.EditingID, st.NewName, st.NewKind, st.NewURL, st.NewUser, st.NewPass)
						}
					} else if act.OnAddServer != nil {
						act.OnAddServer(st.NewName, st.NewKind, st.NewURL, st.NewUser, st.NewPass)
					}
					st.ShowAdd = false
					st.EditingID = ""
					st.NewPass = ""
				}
			})
		})
	})
}
