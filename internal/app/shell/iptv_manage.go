package shell

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
	"github.com/xiangkunzhang/Velan/internal/provider/iptv"
)

type iptvManageState struct {
	SubsOpen   bool
	GroupsOpen bool

	EditingSubID string
	SubName      string
	SubURL       string
	SubEPG       string

	RenamingGroup string
	GroupNewName  string

	ChannelModalOpen bool
	IsNewChannel     bool
	ChannelID        string
	ChannelName      string
	ChannelGroup     string
	ChannelURL       string

	ProbeCancel context.CancelFunc
}

func (a *App) syncIPTVListFromManager() {
	if a.iptvMgr == nil {
		return
	}
	items, _ := a.iptvMgr.Channels(context.Background())
	_, groups, _ := a.iptvMgr.Snapshot()
	a.iptvList.Channels = items
	a.iptvList.Groups = groups
}

func (a *App) persistIPTVOverrides() {
	if a.iptvOverridesStore != nil && a.iptvMgr != nil {
		a.iptvOverridesStore.Put(a.iptvMgr.Overrides())
	}
	a.syncIPTVListFromManager()
}

func (a *App) persistIPTVSubscriptions() {
	if a.sourcesStore != nil && a.iptvMgr != nil {
		a.sourcesStore.Put(a.iptvMgr.Subscriptions())
	}
}

func (a *App) probeIPTVGroup() {
	if a.iptvMgr == nil || a.iptvList.Probing {
		return
	}
	group := a.iptvList.ActiveGroup
	if group == "__fav__" {
		group = ""
	}
	if a.iptvManage.ProbeCancel != nil {
		a.iptvManage.ProbeCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	a.iptvManage.ProbeCancel = cancel
	a.iptvList.Probing = true
	a.iptvList.ProbeDone = 0
	a.iptvList.ProbeTotal = len(a.iptvList.Channels)

	safego.Go("iptv-probe", a.logger.Printf, func() {
		defer cancel()
		a.iptvMgr.ProbeGroup(ctx, group, 8, func(done, total int) {
			a.update(func() {
				a.iptvList.ProbeDone = done
				a.iptvList.ProbeTotal = total
				a.syncIPTVListFromManager()
			})
		})
		a.update(func() {
			a.iptvList.Probing = false
			a.syncIPTVListFromManager()
		})
	})
}

func (a *App) hideDeadIPTVChannels() {
	if a.iptvMgr == nil {
		return
	}
	group := a.iptvList.ActiveGroup
	if group == "__fav__" {
		group = ""
	}
	if a.iptvMgr.HideDeadChannels(group) > 0 {
		a.persistIPTVOverrides()
	}
}

func (a *App) openEditIPTVChannel(it core.Item) {
	a.iptvManage.ChannelModalOpen = true
	a.iptvManage.IsNewChannel = false
	a.iptvManage.ChannelID = it.Ref.ID
	a.iptvManage.ChannelName = it.Title
	a.iptvManage.ChannelGroup = it.Extra[iptv.ExtraGroup]
	a.iptvManage.ChannelURL = ""
}

func (a *App) openAddIPTVChannel() {
	a.iptvManage.ChannelModalOpen = true
	a.iptvManage.IsNewChannel = true
	a.iptvManage.ChannelID = ""
	a.iptvManage.ChannelName = ""
	a.iptvManage.ChannelGroup = a.iptvList.ActiveGroup
	if a.iptvManage.ChannelGroup == "__fav__" || a.iptvManage.ChannelGroup == "" {
		a.iptvManage.ChannelGroup = "自定义"
	}
	a.iptvManage.ChannelURL = ""
}

func (a *App) iptvManageModals(c *ui.Context) {
	pal := theme.ResolvePalette(c.Theme(), "")
	if a.iptvManage.SubsOpen {
		a.iptvSubsModal(c, pal)
	}
	if a.iptvManage.GroupsOpen {
		a.iptvGroupsModal(c, pal)
	}
	if a.iptvManage.ChannelModalOpen {
		a.iptvChannelEditModal(c, pal)
	}
}

func (a *App) iptvSubsModal(c *ui.Context, pal theme.Palette) {
	subs := a.iptvMgr.Subscriptions()
	ui.Box(c.Key("iptv-subs-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(560).MaxHeight(520).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "IPTV 上游订阅管理").FontSize(15.5).FontWeight(600).TextColor(pal.Text).Grow(1)
				if theme.SecondaryButton(c, "iptv-subs-add", pal, nil, "+ 新增") {
					a.iptvManage.SubsOpen = false
					a.iptvModalOpen = true
				}
				if theme.SecondaryButton(c, "iptv-subs-close", pal, nil, "关闭") {
					a.iptvManage.SubsOpen = false
					a.iptvManage.EditingSubID = ""
				}
			})

			if a.iptvManage.EditingSubID != "" {
				ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Gap(8).Children(func() {
					ui.Text(c, "编辑订阅源").FontSize(13).FontWeight(600).TextColor(pal.Text)
					ui.TextInput(c.Key("iptv-sub-ed-name"), &a.iptvManage.SubName).Background(pal.WashChip).Border(1, pal.Border).Placeholder("订阅名称").FillWidth()
					ui.TextInput(c.Key("iptv-sub-ed-url"), &a.iptvManage.SubURL).Background(pal.WashChip).Border(1, pal.Border).Placeholder("M3U / M3U8 地址").FillWidth()
					ui.TextInput(c.Key("iptv-sub-ed-epg"), &a.iptvManage.SubEPG).Background(pal.WashChip).Border(1, pal.Border).Placeholder("EPG XMLTV 地址（可选）").FillWidth()
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						ui.Spacer(c)
						if theme.SecondaryButton(c, "iptv-sub-ed-cancel", pal, nil, "取消") {
							a.iptvManage.EditingSubID = ""
						}
						if ui.PrimaryButton(c.Key("iptv-sub-ed-save"), "保存并刷新").Clicked() {
							for _, s := range subs {
								if s.ID == a.iptvManage.EditingSubID {
									s.Name = strings.TrimSpace(a.iptvManage.SubName)
									s.URL = strings.TrimSpace(a.iptvManage.SubURL)
									s.EPGURL = strings.TrimSpace(a.iptvManage.SubEPG)
									a.iptvMgr.UpdateSubscription(s)
									break
								}
							}
							a.iptvManage.EditingSubID = ""
							a.persistIPTVSubscriptions()
							a.refreshIPTV()
						}
					})
				})
			}

			if len(subs) == 0 {
				ui.Text(c, "暂无订阅源，点击右上角「+ 新增」添加").FontSize(13).TextColor(pal.TextMuted)
			} else {
				ui.Scroll(c.Key("iptv-subs-scroll")).FillWidth().MaxHeight(340).Children(func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						for _, s := range subs {
							ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(pal.WashChip).AlignItems(ui.Center).Gap(8).Children(func() {
								en := s.Enabled
								if ui.Switch(c.Key("iptv-sub-en-"+s.ID), &en).Changed() {
									s.Enabled = en
									a.iptvMgr.UpdateSubscription(s)
									a.persistIPTVSubscriptions()
									a.refreshIPTV()
								}
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									meta := fmt.Sprintf("%d 频道", s.ChannelCount)
									if s.LastError != "" {
										meta = "异常: " + s.LastError
									} else if !s.LastUpdated.IsZero() {
										meta = fmt.Sprintf("%d 频道 · 更新于 %s", s.ChannelCount, s.LastUpdated.Format("15:04"))
									}
									ui.Text(c, s.Name).FontSize(13).FontWeight(500).TextColor(pal.Text).SingleLine()
									ui.Text(c, meta+" · "+s.URL).FontSize(11).TextColor(pal.TextMuted).SingleLine()
								})
								if theme.SecondaryButton(c, "iptv-sub-up-"+s.ID, pal, nil, "↑") {
									a.iptvMgr.MoveSubscription(s.ID, -1)
									a.persistIPTVSubscriptions()
								}
								if theme.SecondaryButton(c, "iptv-sub-edit-"+s.ID, pal, nil, "编辑") {
									a.iptvManage.EditingSubID = s.ID
									a.iptvManage.SubName = s.Name
									a.iptvManage.SubURL = s.URL
									a.iptvManage.SubEPG = s.EPGURL
								}
								if theme.SecondaryButton(c, "iptv-sub-del-"+s.ID, pal, nil, "删除") {
									a.iptvMgr.DeleteSubscription(s.ID)
									a.persistIPTVSubscriptions()
									a.refreshIPTV()
								}
							})
						}
					})
				})
			}
		})
	})
}

func (a *App) iptvGroupsModal(c *ui.Context, pal theme.Palette) {
	groups := a.iptvMgr.AllGroupsRaw()
	ov := a.iptvMgr.Overrides()
	ui.Box(c.Key("iptv-grps-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(480).MaxHeight(500).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "IPTV 分组管理").FontSize(15.5).FontWeight(600).TextColor(pal.Text).Grow(1)
				if theme.SecondaryButton(c, "iptv-grps-close", pal, nil, "关闭") {
					a.iptvManage.GroupsOpen = false
					a.iptvManage.RenamingGroup = ""
				}
			})

			if a.iptvManage.RenamingGroup != "" {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("iptv-grp-rn-in"), &a.iptvManage.GroupNewName).Background(pal.WashChip).Border(1, pal.Border).Placeholder("输入新分组名称").Grow(1)
					if ui.PrimaryButton(c.Key("iptv-grp-rn-ok"), "保存").Clicked() {
						a.iptvMgr.RenameGroup(a.iptvManage.RenamingGroup, a.iptvManage.GroupNewName)
						a.iptvManage.RenamingGroup = ""
						a.persistIPTVOverrides()
					}
				})
			}

			if len(groups) == 0 {
				ui.Text(c, "暂无分组").FontSize(13).TextColor(pal.TextMuted)
			} else {
				ui.Scroll(c.Key("iptv-grps-scroll")).FillWidth().MaxHeight(340).Children(func() {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						for _, g := range groups {
							display := g
							rn := ov.GroupRenames[g]
							if rn != "" {
								display = rn + "（原:" + g + "）"
							}
							hidden := ov.HiddenGroups[g] || (rn != "" && ov.HiddenGroups[rn])
							ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(pal.WashChip).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, display).FontSize(13).TextColor(pal.Text).Grow(1).SingleLine()
								if theme.SecondaryButton(c, "iptv-grp-up-"+g, pal, nil, "↑") {
									a.iptvMgr.MoveGroup(g, -1)
									a.persistIPTVOverrides()
								}
								if theme.SecondaryButton(c, "iptv-grp-rn-"+g, pal, nil, "重命名") {
									a.iptvManage.RenamingGroup = g
									a.iptvManage.GroupNewName = g
								}
								visLbl := "隐藏"
								if hidden {
									visLbl = "显示"
								}
								if theme.SecondaryButton(c, "iptv-grp-hid-"+g, pal, nil, visLbl) {
									a.iptvMgr.ToggleGroupHidden(g)
									a.persistIPTVOverrides()
								}
							})
						}
					})
				})
			}
		})
	})
}

func (a *App) iptvChannelEditModal(c *ui.Context, pal theme.Palette) {
	ui.Box(c.Key("iptv-ch-backdrop")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, 0.45)).Center().Children(func() {
		ui.Column(c).Width(440).Padding(18, 20).Radius(14).
			Background(c.Theme().Background).Border(1, pal.Border).Gap(10).Children(func() {
			title := "编辑频道"
			if a.iptvManage.IsNewChannel {
				title = "新增自定义频道"
			}
			ui.Text(c, title).FontSize(15.5).FontWeight(600).TextColor(pal.Text)
			ui.TextInput(c.Key("iptv-ch-name"), &a.iptvManage.ChannelName).Background(pal.WashChip).Border(1, pal.Border).Placeholder("频道名称").FillWidth()
			ui.TextInput(c.Key("iptv-ch-grp"), &a.iptvManage.ChannelGroup).Background(pal.WashChip).Border(1, pal.Border).Placeholder("所属分组").FillWidth()
			if a.iptvManage.IsNewChannel {
				ui.TextInput(c.Key("iptv-ch-url"), &a.iptvManage.ChannelURL).Background(pal.WashChip).Border(1, pal.Border).Placeholder("播放流地址 (http://... / .m3u8)").FillWidth()
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				if !a.iptvManage.IsNewChannel {
					if theme.SecondaryButton(c, "iptv-ch-hide", pal, nil, "隐藏该频道") {
						a.iptvMgr.EditChannel(a.iptvManage.ChannelID, iptv.ChannelOverride{Hidden: true})
						a.iptvManage.ChannelModalOpen = false
						a.persistIPTVOverrides()
					}
				}
				ui.Spacer(c)
				if theme.SecondaryButton(c, "iptv-ch-cancel", pal, nil, "取消") {
					a.iptvManage.ChannelModalOpen = false
				}
				if ui.PrimaryButton(c.Key("iptv-ch-save"), "保存").Clicked() {
					if a.iptvManage.IsNewChannel {
						a.iptvMgr.AddCustomChannel(iptv.CustomChannel{
							Name:  strings.TrimSpace(a.iptvManage.ChannelName),
							Group: strings.TrimSpace(a.iptvManage.ChannelGroup),
							URL:   strings.TrimSpace(a.iptvManage.ChannelURL),
						})
					} else {
						a.iptvMgr.EditChannel(a.iptvManage.ChannelID, iptv.ChannelOverride{
							Name:  strings.TrimSpace(a.iptvManage.ChannelName),
							Group: strings.TrimSpace(a.iptvManage.ChannelGroup),
						})
					}
					a.iptvManage.ChannelModalOpen = false
					a.persistIPTVOverrides()
				}
			})
		})
	})
}
