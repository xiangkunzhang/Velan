// Package search implements the cross-source aggregated search results page.
package search

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// Actions wires search result interactions to the app shell.
type Actions struct {
	OnOpenDetail func(work core.AggregatedWork, hitIdx int)
	OnPlayHit    func(work core.AggregatedWork, hit core.SourceHit)
}

// State holds the current search query, loading flag, and merged works.
type State struct {
	Query   string
	Loading bool
	Works   []core.AggregatedWork
}

// View renders the cross-source aggregated search results.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			title := "聚合搜索"
			if st.Query != "" {
				title = fmt.Sprintf("聚合搜索：%s", st.Query)
			}
			ui.Text(c, title).FontSize(22).FontWeight(700).TextColor(pal.Text)
			ui.Box(c).Grow(1)
			if st.Loading {
				ui.Text(c, "并发检索各媒体源中...").FontSize(12).TextColor(pal.Accent)
			} else {
				ui.Text(c, fmt.Sprintf("共归并 %d 部作品", len(st.Works))).FontSize(12).TextColor(pal.TextMuted)
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Gap(12).Children(func() {
			if len(st.Works) == 0 && !st.Loading {
				ui.Box(c).FillWidth().Padding(32, 24).Radius(theme.CardRadius).Background(pal.Surface).Center().Children(func() {
					ui.Text(c, "输入关键词后按回车，跨所有本地库、在线媒体库与 IPTV 聚合检索并归并同名作品。").
						FontSize(13).TextColor(pal.TextMuted)
				})
				return
			}

			for wi, work := range st.Works {
				renderWorkCard(c, pal, wi, work, act)
			}
		})
	})
}

func renderWorkCard(c *ui.Context, pal theme.Palette, idx int, work core.AggregatedWork, act Actions) {
	ui.Box(c.Key(fmt.Sprintf("srch-w-%d-%s", idx, work.Key))).
		FillWidth().
		Padding(16, 16).
		Radius(theme.CardRadius).
		Background(pal.Surface).
		Border(1, pal.Border).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Box(c).Size(44, 66).Radius(6).Background(pal.SurfaceHover).Center().Children(func() {
					ui.Icon(c, theme.IconFilm).Size(18, 18).TextColor(pal.Accent)
				})
				ui.Box(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, work.Title).FontSize(15).FontWeight(600).TextColor(pal.Text).MaxLines(1)
					if work.Overview != "" {
						ui.Text(c, work.Overview).FontSize(12).TextColor(pal.TextMuted).MaxLines(2)
					} else {
						ui.Text(c, fmt.Sprintf("命中 %d 个可用来源", len(work.Hits))).FontSize(12).TextColor(pal.TextMuted)
					}
				})
				if ui.Button(c.Key(fmt.Sprintf("srch-det-%d", idx)), "详情选集").
					Height(28).Padding(0, 12).Radius(6).
					Background(pal.SurfaceHover).TextColor(pal.TextBody).FontSize(12).Clicked() && act.OnOpenDetail != nil {
					act.OnOpenDetail(work, 0)
				}
			})

			// Direct-play source tags
			ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
				for hi, hit := range work.Hits {
					badge := hit.Badge
					if badge == "" {
						badge = hit.SourceName
					}
					if ui.Button(c.Key(fmt.Sprintf("srch-hit-%d-%d-%s", idx, hi, hit.SourceID)), badge).
						Height(26).Padding(0, 10).Radius(6).
						Background(pal.SelectedChip).TextColor(pal.Accent).FontSize(11.5).Clicked() && act.OnPlayHit != nil {
						act.OnPlayHit(work, hit)
					}
				}
			})
		})
}
