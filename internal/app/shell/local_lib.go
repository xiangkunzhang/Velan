package shell

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/pages/locallib"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/safego"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
)

func (a *App) initLocalIndex() {
	db, err := local.OpenIndex(filepath.Join(a.dataDir, "local_index.db"))
	if err != nil {
		a.logger.Printf("local index open failed: %v", err)
		return
	}
	a.localIndex = db
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if libs, err := db.ListLibraries(ctx); err == nil {
		a.localLibState.Libraries = libs
	}
}

func (a *App) renderLocalLibManageRoute(c *ui.Context) {
	if len(a.localLibState.Libraries) == 0 && !a.localLibState.Loading && a.localIndex != nil && a.localLibState.Err == "" {
		a.loadLocalLibView("")
	}
	locallib.ManagePage(c, &a.localLibState, a.localLibActions())
}

func (a *App) renderLocalLibBrowseRoute(c *ui.Context, libID string) {
	if !a.localLibState.Loading && (a.localLibState.ActiveLibID != libID || len(a.localLibState.Libraries) == 0 && a.localLibState.Err == "") {
		a.loadLocalLibView(libID)
	}
	locallib.Page(c, &a.localLibState, a.img, a.localLibActions())
}

func (a *App) localLibTitle(libID string) string {
	for _, lb := range a.localLibState.Libraries {
		if lb.ID == libID && lb.Name != "" {
			return lb.Name
		}
	}
	return "本地媒体库"
}

func (a *App) localLibActions() locallib.Actions {
	st := &a.localLibState
	return locallib.Actions{
		OnSelectLib: func(libID string) {
			st.ActiveGenre = ""
			st.ActiveYear = 0
			a.loadLocalLibView(libID)
		},
		OnSearch: func(q string) {
			st.Query = q
			a.loadLocalLibView(st.ActiveLibID)
		},
		OnCycleFilter: func() {
			switch st.FilterMode {
			case "":
				st.FilterMode = "unplayed"
			case "unplayed":
				st.FilterMode = "played"
			case "played":
				st.FilterMode = "favorite"
			default:
				st.FilterMode = ""
			}
			a.loadLocalLibView(st.ActiveLibID)
		},
		OnSelectGenre: func(g string) {
			st.ActiveGenre = g
			a.loadLocalLibView(st.ActiveLibID)
		},
		OnCycleYear: func() {
			next := 0
			if len(st.Years) > 0 {
				if st.ActiveYear == 0 {
					next = st.Years[0]
				} else {
					for i, y := range st.Years {
						if y == st.ActiveYear && i+1 < len(st.Years) {
							next = st.Years[i+1]
							break
						}
					}
				}
			}
			st.ActiveYear = next
			a.loadLocalLibView(st.ActiveLibID)
		},
		OnSelectSort: func(sortBy string) {
			st.SortBy = sortBy
			a.loadLocalLibView(st.ActiveLibID)
		},
		OnLoadMore:  a.loadMoreLocalLibItems,
		OnScan:      func() { a.scanLocalLibs("") },
		OnRemoveLib: a.removeActiveLocalLib,
		OnBrowseLib: func(libID string) {
			a.localLibState.ActiveGenre = ""
			a.localLibState.ActiveYear = 0
			a.loadLocalLibView(libID)
			a.router.Push(RouteLocalLib + "/" + libID)
		},
		OnScanLib: func(libID string) { a.scanLocalLibs(libID) },
		OnRemoveLibByID: func(libID string) {
			a.removeLocalLibByID(libID)
		},
		OnOpenItem: a.openLocalLibItem,
		OnOpenAdd: func() {
			st.AddOpen = true
			st.AddName = ""
			st.AddPath = ""
			st.AddType = "movies"
		},
		OnPickFolder: func() {
			safego.Go("ll-pick-dir", a.logger.Printf, func() {
				dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:    a.win,
					Title:     "选择本地媒体库目录",
					Directory: true,
				})
				if err == nil && len(dirs) > 0 {
					a.update(func() {
						st.AddPath = dirs[0]
						if st.AddName == "" {
							st.AddName = filepath.Base(dirs[0])
						}
					})
				}
			})
		},
		OnSubmitAdd: a.submitAddLocalLib,
	}
}

func (a *App) loadLocalLibView(libID string) {
	if a.localIndex == nil {
		return
	}
	st := &a.localLibState
	st.ActiveLibID = libID
	st.Loading = true
	st.Err = ""
	safego.Go("ll-query", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		libs, err := a.localIndex.ListLibraries(ctx)
		if err != nil {
			a.update(func() {
				st.Loading = false
				st.Err = err.Error()
			})
			return
		}
		genres, _ := a.localIndex.ListGenres(ctx, libID)
		years, _ := a.localIndex.ListYears(ctx, libID)
		res, qerr := a.localIndex.QueryItems(ctx, local.QueryOpts{
			LibraryID:  libID,
			Genre:      st.ActiveGenre,
			Year:       st.ActiveYear,
			FilterMode: st.FilterMode,
			Search:     st.Query,
			SortBy:     st.SortBy,
			Offset:     0,
			Limit:      80,
		})
		var items []core.Item
		for _, r := range res.Items {
			items = append(items, r.ToCoreItem())
		}
		a.update(func() {
			st.Loading = false
			st.Libraries = libs
			st.Genres = genres
			st.Years = years
			if qerr != nil {
				st.Err = qerr.Error()
				return
			}
			st.Items = items
			st.Total = res.Total
		})
	})
}

func (a *App) loadMoreLocalLibItems() {
	st := &a.localLibState
	if a.localIndex == nil || st.Loading || st.LoadingMore || len(st.Items) >= st.Total {
		return
	}
	st.LoadingMore = true
	offset := len(st.Items)
	safego.Go("ll-load-more", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := a.localIndex.QueryItems(ctx, local.QueryOpts{
			LibraryID:  st.ActiveLibID,
			Genre:      st.ActiveGenre,
			Year:       st.ActiveYear,
			FilterMode: st.FilterMode,
			Search:     st.Query,
			SortBy:     st.SortBy,
			Offset:     offset,
			Limit:      80,
		})
		var more []core.Item
		for _, r := range res.Items {
			more = append(more, r.ToCoreItem())
		}
		a.update(func() {
			st.LoadingMore = false
			if err != nil {
				st.Notice = "加载更多失败: " + err.Error()
				return
			}
			st.Items = append(st.Items, more...)
			st.Total = res.Total
		})
	})
}

func (a *App) submitAddLocalLib() {
	st := &a.localLibState
	if a.localIndex == nil || strings.TrimSpace(st.AddPath) == "" {
		return
	}
	name := strings.TrimSpace(st.AddName)
	path := strings.TrimSpace(st.AddPath)
	colType := st.AddType
	st.AddOpen = false
	st.Scanning = true
	st.Notice = "正在添加并扫描本地媒体库…"
	safego.Go("ll-add-scan", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		lib, err := a.localIndex.AddLibrary(ctx, name, path, colType)
		if err != nil {
			a.update(func() {
				st.Scanning = false
				st.Notice = "添加失败: " + err.Error()
			})
			return
		}
		stats, serr := a.localIndex.ScanLibrary(ctx, lib.ID)
		a.update(func() {
			st.Scanning = false
			if serr != nil {
				st.Notice = "扫描失败: " + serr.Error()
			} else {
				st.Notice = fmt.Sprintf("扫描完成：共 %d 文件，更新 %d，清理 %d", stats.ScannedFiles, stats.Upserted, stats.Removed)
			}
			a.loadLocalLibView(lib.ID)
		})
	})
}

func (a *App) scanLocalLibs(libID string) {
	st := &a.localLibState
	if a.localIndex == nil || st.Scanning {
		return
	}
	st.Scanning = true
	st.Notice = "正在增量扫描…"
	safego.Go("ll-scan", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		var targets []string
		if libID != "" {
			targets = []string{libID}
		} else {
			for _, lb := range st.Libraries {
				targets = append(targets, lb.ID)
			}
		}
		var totalFiles, totalUpserted, totalRemoved int
		var lastErr error
		for _, id := range targets {
			s, err := a.localIndex.ScanLibrary(ctx, id)
			if err != nil {
				lastErr = err
				continue
			}
			totalFiles += s.ScannedFiles
			totalUpserted += s.Upserted
			totalRemoved += s.Removed
		}
		a.update(func() {
			st.Scanning = false
			if lastErr != nil {
				st.Notice = "扫描部分失败: " + lastErr.Error()
			} else {
				st.Notice = fmt.Sprintf("扫描完成：%d 文件，更新 %d，清理 %d", totalFiles, totalUpserted, totalRemoved)
			}
			a.loadLocalLibView(st.ActiveLibID)
		})
	})
}

func (a *App) removeActiveLocalLib() {
	a.removeLocalLibByID(a.localLibState.ActiveLibID)
}

func (a *App) removeLocalLibByID(libID string) {
	st := &a.localLibState
	if a.localIndex == nil || libID == "" {
		return
	}
	safego.Go("ll-remove", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.localIndex.RemoveLibrary(ctx, libID)
		a.update(func() {
			st.ActiveGenre = ""
			st.ActiveYear = 0
			if st.ActiveLibID == libID {
				st.ActiveLibID = ""
			}
			st.Notice = "已移除本地媒体库"
			a.loadLocalLibView(st.ActiveLibID)
		})
	})
}

func (a *App) openLocalLibItem(it core.Item) {
	p := it.Extra["path"]
	switch it.Ref.Kind {
	case core.KindSeries:
		a.openDetail(it)
	case core.KindImage:
		if p != "" {
			a.openImagePath(p)
		}
	default:
		if p != "" {
			a.playLocalPath(p)
		}
	}
}

func (a *App) openLocalLibDetail(it core.Item) {
	if a.localIndex == nil {
		a.detailState.Loading = false
		a.detailState.Err = "本地索引库未初始化"
		return
	}
	a.detailGen++
	gen := a.detailGen
	safego.Go("ll-detail", a.logger.Printf, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		row, err := a.localIndex.GetItem(ctx, it.Ref.ID)
		if err != nil {
			a.update(func() {
				if a.detailGen == gen {
					a.detailState.Loading = false
					a.detailState.Err = err.Error()
				}
			})
			return
		}
		epRows, _ := a.localIndex.GetSeriesEpisodes(ctx, row.ID)
		var eps []core.Item
		for i, ep := range epRows {
			eps = append(eps, core.Item{
				Ref:      core.ItemRef{Source: "local", Kind: core.KindFile, ID: ep.Path},
				Title:    fmt.Sprintf("S%02dE%02d · %s", ep.SeasonNo, ep.EpisodeNo, ep.Title),
				Index:    i + 1,
				Playable: true,
				Extra:    map[string]string{"path": ep.Path},
			})
		}
		detailItem := row.ToCoreItem()
		a.update(func() {
			if a.detailGen != gen {
				return
			}
			a.detailState.Loading = false
			a.detailState.Item = detailItem
			a.detailState.IsPlayed = row.IsPlayed
			d := &core.Detail{
				Item:     detailItem,
				Episodes: eps,
			}
			a.detailState.Detail = d
			a.seriesProfile.SeriesItem = detailItem
			a.seriesProfile.SeriesDetail = d
		})
	})
}
