package shell

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/home"
	"github.com/xiangkunzhang/Velan/internal/app/pages/onlinelib"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
	msconfig "github.com/xiangkunzhang/Velan/internal/provider/mediaserver"
	"github.com/xiangkunzhang/Velan/internal/provider/mediaserver/jfemby"
)

func (a *App) initOnlineLibs() {
	if a.onlineLibState.Latencies == nil {
		a.onlineLibState.Latencies = make(map[string]time.Duration)
	}
	a.onlineLibState.Servers = append([]msconfig.ServerEntry(nil), a.onlineLibs...)
	for _, srv := range a.onlineLibs {
		s := srv
		safego.Go("ol-ping-"+s.ID, a.logger.Printf, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			lat, err := a.pingOnlineLib(ctx, s)
			a.update(func() {
				if a.onlineLibState.Latencies == nil {
					a.onlineLibState.Latencies = make(map[string]time.Duration)
				}
				if err == nil && lat > 0 {
					a.onlineLibState.Latencies[s.ID] = lat
				} else {
					a.onlineLibState.Latencies[s.ID] = 0
				}
			})
		})
	}
	if len(a.onlineLibs) > 0 && a.onlineLibState.SelectedID == "" {
		a.selectOnlineLibServer(a.onlineLibs[0].ID)
	}
}

func (a *App) findOnlineLib(id string) (msconfig.ServerEntry, bool) {
	for _, s := range a.onlineLibs {
		if s.ID == id {
			return s, true
		}
	}
	return msconfig.ServerEntry{}, false
}

func (a *App) openOnlineSource(srv msconfig.ServerEntry) (core.MediaSource, error) {
	var sec msconfig.Secret
	if s, err := msconfig.LoadSecret(nil, srv.ID); err == nil {
		sec = s
	}
	return msconfig.OpenSource(srv, sec)
}

func (a *App) pingOnlineLib(ctx context.Context, srv msconfig.ServerEntry) (time.Duration, error) {
	src, err := a.openOnlineSource(srv)
	if err != nil {
		return 0, err
	}
	if !src.Can(core.CapPing) {
		return 0, core.ErrUnsupported
	}
	return src.Ping(ctx)
}

func (a *App) onlineLibManageActions() onlinelib.ManageActions {
	return onlinelib.ManageActions{
		Actions: onlinelib.Actions{
			OnAddServer:    a.addOnlineLibServer,
			OnUpdateServer: a.updateOnlineLibServer,
			OnSelectServer: a.selectOnlineLibServer,
			OnRemoveServer: a.removeOnlineLibServer,
			OnOpenItem:     a.openOnlineLibItem,
		},
		OnBrowseOnlineLib: func(serverID string) {
			a.selectOnlineLibServer(serverID)
			a.router.Push(RouteOnlineLib + "/" + serverID)
		},
		OnBrowseJFEmby: func(serverID string) {
			a.router.Push(RouteMediaServer + "/" + serverID)
		},
		OnRemoveJFEmby: a.removeMediaServer,
		OnUpdateJFEmby: a.updateJFEmbyServer,
	}
}

func (a *App) renderOnlineLibManageRoute(c *ui.Context) {
	pal := theme.ResolvePalette(c.Theme(), a.settings.ThemeName)
	onlinelib.ManageView(c, pal, &a.onlineLibState, a.servers, a.onlineLibManageActions())
}

func (a *App) renderOnlineLibModal(c *ui.Context) {
	pal := theme.ResolvePalette(c.Theme(), a.settings.ThemeName)
	onlinelib.RenderModal(c, pal, &a.onlineLibState, a.onlineLibManageActions())
}

func (a *App) renderOnlineLibBrowseRoute(c *ui.Context, serverID string) {
	if serverID != "" && a.onlineLibState.SelectedID != serverID {
		a.selectOnlineLibServer(serverID)
	}
	pal := theme.ResolvePalette(c.Theme(), a.settings.ThemeName)
	onlinelib.View(c, pal, &a.onlineLibState, onlinelib.Actions{
		OnAddServer:    a.addOnlineLibServer,
		OnSelectServer: a.selectOnlineLibServer,
		OnRemoveServer: a.removeOnlineLibServer,
		OnRefresh: func() {
			if a.onlineLibState.SelectedID != "" {
				if srv, ok := a.findOnlineLib(a.onlineLibState.SelectedID); ok {
					a.loadOnlineLibDir(srv, a.onlineLibState.CurrentPath)
				}
			}
		},
		OnGoUp: func() {
			srv, ok := a.findOnlineLib(a.onlineLibState.SelectedID)
			if !ok {
				return
			}
			cur := strings.TrimSuffix(a.onlineLibState.CurrentPath, "/")
			if cur == "" || cur == "/" {
				return
			}
			parent := path.Dir(cur)
			if parent == "." {
				parent = "/"
			}
			a.loadOnlineLibDir(srv, parent)
		},
		OnSearch:   a.searchOnlineLib,
		OnOpenItem: a.openOnlineLibItem,
	})
}

func (a *App) onlineLibTitle(serverID string) string {
	if srv, ok := a.findOnlineLib(serverID); ok && srv.Name != "" {
		return srv.Name
	}
	return "在线媒体库"
}

func (a *App) addOnlineLibServer(name string, kind msconfig.ServerKind, baseURL, user, pass string) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		a.onlineLibState.StatusMsg = "请填写服务器地址"
		return
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	if strings.TrimSpace(name) == "" {
		name = strings.ToUpper(string(kind)) + " 媒体库"
	}

	// Emby / Jellyfin servers integrate into the rich jfemby browser.
	if kind == msconfig.KindEmby || kind == msconfig.KindJellyfin {
		a.msModal = msModalState{
			Open:     true,
			URL:      base,
			Name:     name,
			Type:     string(kind),
			Username: user,
			Password: pass,
		}
		if kind == msconfig.KindEmby {
			a.msModal.Type = jfemby.ServerEmby
		} else {
			a.msModal.Type = jfemby.ServerJellyfin
		}
		a.loginMediaServerModal()
		return
	}

	id := fmt.Sprintf("ol-%d", time.Now().UnixNano())
	entry := msconfig.ServerEntry{
		ID:        id,
		Name:      strings.TrimSpace(name),
		Kind:      kind,
		BaseURL:   base,
		Username:  strings.TrimSpace(user),
		CreatedAt: time.Now(),
	}
	if err := msconfig.SaveSecret(nil, id, msconfig.Secret{Password: pass}); err != nil {
		a.logger.Printf("onlinelib save secret: %v", err)
	}
	a.onlineLibs = append(a.onlineLibs, entry)
	a.onlineLibsStore.Put(append([]msconfig.ServerEntry(nil), a.onlineLibs...))
	a.onlineLibState.Servers = append([]msconfig.ServerEntry(nil), a.onlineLibs...)
	a.onlineLibState.StatusMsg = ""
	a.selectOnlineLibServer(entry.ID)
}

func (a *App) updateOnlineLibServer(serverID, name string, kind msconfig.ServerKind, baseURL, user, pass string) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		a.onlineLibState.StatusMsg = "请填写服务器地址"
		return
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		trimmedName = strings.ToUpper(string(kind)) + " 媒体库"
	}
	for i := range a.onlineLibs {
		if a.onlineLibs[i].ID == serverID {
			a.onlineLibs[i].Name = trimmedName
			if kind != "" {
				a.onlineLibs[i].Kind = kind
			}
			a.onlineLibs[i].BaseURL = base
			a.onlineLibs[i].Username = strings.TrimSpace(user)
			break
		}
	}
	if pass != "" {
		if err := msconfig.SaveSecret(nil, serverID, msconfig.Secret{Password: pass}); err != nil {
			a.logger.Printf("onlinelib save secret: %v", err)
		}
	}
	a.onlineLibsStore.Put(append([]msconfig.ServerEntry(nil), a.onlineLibs...))
	a.onlineLibState.Servers = append([]msconfig.ServerEntry(nil), a.onlineLibs...)
	a.onlineLibState.StatusMsg = ""
	if a.onlineLibState.SelectedID == serverID {
		a.selectOnlineLibServer(serverID)
	}
}

func (a *App) updateJFEmbyServer(serverID, name, baseURL string) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		a.onlineLibState.StatusMsg = "请填写服务器地址"
		return
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	trimmedName := strings.TrimSpace(name)
	for i := range a.servers {
		if a.servers[i].ID == serverID {
			if trimmedName != "" {
				a.servers[i].Name = trimmedName
			}
			a.servers[i].BaseURL = base
			break
		}
	}
	if a.serversStore != nil {
		a.serversStore.Put(append([]jfemby.ServerConfig(nil), a.servers...))
	}
	a.onlineLibState.StatusMsg = ""
}

func (a *App) removeOnlineLibServer(serverID string) {
	kept := make([]msconfig.ServerEntry, 0, len(a.onlineLibs))
	for _, s := range a.onlineLibs {
		if s.ID != serverID {
			kept = append(kept, s)
		}
	}
	a.onlineLibs = kept
	a.onlineLibsStore.Put(append([]msconfig.ServerEntry(nil), a.onlineLibs...))
	_ = msconfig.DeleteSecret(nil, serverID)
	a.onlineLibState.Servers = append([]msconfig.ServerEntry(nil), a.onlineLibs...)
	if a.onlineLibState.SelectedID == serverID {
		a.onlineLibState.SelectedID = ""
		a.onlineLibState.Items = nil
		a.onlineLibState.CurrentPath = ""
		if len(a.onlineLibs) > 0 {
			a.selectOnlineLibServer(a.onlineLibs[0].ID)
		}
	}
}

func (a *App) selectOnlineLibServer(serverID string) {
	srv, ok := a.findOnlineLib(serverID)
	if !ok {
		return
	}
	a.onlineLibState.SelectedID = serverID
	a.onlineLibState.Query = ""
	rootPath := "/"
	if srv.Kind == msconfig.KindFnOS {
		rootPath = ""
	}
	a.loadOnlineLibDir(srv, rootPath)
}

func (a *App) loadOnlineLibDir(srv msconfig.ServerEntry, remotePath string) {
	a.onlineLibState.Loading = true
	a.onlineLibState.StatusMsg = ""
	a.onlineLibState.CurrentPath = remotePath

	safego.Go("ol-load-dir", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		var items []core.Item
		start := time.Now()
		src, err := a.openOnlineSource(srv)
		if err == nil {
			items, err = src.Browse(ctx, remotePath)
		}
		lat := time.Since(start)

		a.update(func() {
			if a.onlineLibState.SelectedID != srv.ID {
				return
			}
			a.onlineLibState.Loading = false
			if err != nil {
				a.onlineLibState.StatusMsg = "加载失败: " + err.Error()
				a.onlineLibState.Items = nil
				if a.onlineLibState.Latencies != nil {
					a.onlineLibState.Latencies[srv.ID] = 0
				}
				return
			}
			if a.onlineLibState.Latencies != nil {
				a.onlineLibState.Latencies[srv.ID] = lat
			}
			a.onlineLibState.Items = items
		})
	})
}

func (a *App) searchOnlineLib(query string) {
	srv, ok := a.findOnlineLib(a.onlineLibState.SelectedID)
	if !ok {
		return
	}
	kw := strings.TrimSpace(query)
	if kw == "" {
		a.loadOnlineLibDir(srv, a.onlineLibState.CurrentPath)
		return
	}
	a.onlineLibState.Loading = true
	a.onlineLibState.StatusMsg = ""

	safego.Go("ol-search", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		var items []core.Item
		src, err := a.openOnlineSource(srv)
		if err == nil {
			if !src.Can(core.CapSearch) {
				err = core.ErrUnsupported
			} else {
				items, err = src.Search(ctx, kw)
			}
		}

		a.update(func() {
			if a.onlineLibState.SelectedID != srv.ID {
				return
			}
			a.onlineLibState.Loading = false
			if err != nil {
				a.onlineLibState.StatusMsg = "搜索失败: " + err.Error()
				return
			}
			a.onlineLibState.Items = items
		})
	})
}

func (a *App) openOnlineLibItem(it core.Item) {
	srv, ok := a.findOnlineLibBySource(it.Ref.Source)
	if !ok {
		if srvCur, okCur := a.findOnlineLib(a.onlineLibState.SelectedID); okCur {
			srv = srvCur
			ok = true
		}
	}
	if !ok {
		return
	}

	if it.Ref.Kind == core.KindFolder {
		a.loadOnlineLibDir(srv, it.Ref.ID)
		return
	}

	if it.Ref.Kind == core.KindImage || local.IsImageFile(it.Title) {
		safego.Go("ol-open-image", a.logger.Printf, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			src, err := a.resolveOnlineLibSource(ctx, it)
			if err != nil || src == nil {
				a.update(func() {
					if err != nil {
						a.onlineLibState.StatusMsg = "打开图片失败: " + err.Error()
					}
				})
				return
			}
			a.update(func() {
				a.openImagePath(src.URL)
			})
		})
		return
	}

	// Build a queue from sibling playable items in the current listing.
	var qItems []core.Item
	startIdx := 0
	for _, cand := range a.onlineLibState.Items {
		if cand.Ref.Kind == core.KindFolder || cand.Ref.Kind == core.KindImage || local.IsImageFile(cand.Title) {
			continue
		}
		if cand.Ref.ID == it.Ref.ID {
			startIdx = len(qItems)
		}
		qItems = append(qItems, cand)
	}
	if len(qItems) == 0 {
		qItems = []core.Item{it}
	}
	a.startQueue(core.NewQueue(qItems, startIdx))
}

func (a *App) findOnlineLibBySource(source string) (msconfig.ServerEntry, bool) {
	for _, prefix := range []string{"fnos:", "alist:", "webdav:"} {
		if strings.HasPrefix(source, prefix) {
			id := strings.TrimPrefix(source, prefix)
			return a.findOnlineLib(id)
		}
	}
	return msconfig.ServerEntry{}, false
}

func (a *App) resolveOnlineLibSource(ctx context.Context, it core.Item) (*core.PlaySource, error) {
	srv, ok := a.findOnlineLibBySource(it.Ref.Source)
	if !ok {
		return nil, fmt.Errorf("未找到在线媒体源 %s", it.Ref.Source)
	}
	src, err := a.openOnlineSource(srv)
	if err != nil {
		return nil, err
	}
	if !src.Can(core.CapResolve) {
		return nil, core.ErrUnsupported
	}
	return src.ResolvePlay(ctx, it)
}

func (a *App) homeSourceCards() []home.SourceCard {
	var cards []home.SourceCard
	for _, lib := range a.localLibState.Libraries {
		cards = append(cards, home.SourceCard{
			ID:        "ll-" + lib.ID,
			Name:      lib.Name,
			Kind:      "Local",
			Address:   lib.RootPath,
			Online:    true,
			LatencyMs: 0,
			Route:     RouteLocalLib,
		})
	}
	for _, s := range a.servers {
		kind := "Emby"
		if strings.EqualFold(s.Type, jfemby.ServerJellyfin) {
			kind = "Jellyfin"
		}
		cards = append(cards, home.SourceCard{
			ID:        "ms-" + s.ID,
			Name:      s.Name,
			Kind:      kind,
			Address:   s.BaseURL,
			Online:    true,
			LatencyMs: 12,
			Route:     RouteMediaServer + "/" + s.ID,
		})
	}
	for _, s := range a.onlineLibs {
		lat := a.onlineLibState.Latencies[s.ID]
		cards = append(cards, home.SourceCard{
			ID:        "ol-" + s.ID,
			Name:      s.Name,
			Kind:      strings.ToUpper(string(s.Kind)),
			Address:   s.BaseURL,
			Online:    lat > 0,
			LatencyMs: int(lat.Milliseconds()),
			Route:     RouteOnlineLib,
		})
	}
	if a.iptvMgr != nil && len(a.iptvMgr.Subscriptions()) > 0 {
		chs, _, _ := a.iptvMgr.Snapshot()
		cards = append(cards, home.SourceCard{
			ID:        "iptv",
			Name:      "IPTV 电视直播",
			Kind:      "IPTV",
			Address:   fmt.Sprintf("%d 个频道", len(chs)),
			Online:    len(chs) > 0,
			LatencyMs: 0,
			Route:     RouteIPTV,
		})
	}
	return cards
}
