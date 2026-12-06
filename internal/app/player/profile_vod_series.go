package player

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
)

const seriesDrawerWidth = 300

// VODSeriesProfile extends VODSingleProfile for multi-episode online/library series
// with a 3-tier right panel:
//  1. Fixed series metadata (cover, title, progress, actors, expandable overview)
//  2. Compact 5-column numeric episode grid (with 100-episode range pills)
//  3. Dual-tab bottom panel (default: 本集评论, secondary: 推荐剧集)
type VODSeriesProfile struct {
	VODSingleProfile
	BottomTab        int // 0 = episode comments (default), 1 = recommended series
	OverviewExpanded bool
	RangeIdx         int
	lastActiveIdx    int

	SeriesItem      core.Item
	SeriesDetail    *core.Detail
	Related         []core.Item
	Comments        core.ReviewPage
	CommentsLoading bool
	CommentsErr     string
	CommentsKey     string
	Images          *imageloader.Loader
	OnOpenRelated   func(core.Item)
	OnSelectSeason  func(core.Item)
	OnRandomNext    func()
	OnLoadComments  func(more bool)
}

func NewVODSeriesProfile() *VODSeriesProfile {
	return &VODSeriesProfile{lastActiveIdx: -1}
}

func (p *VODSeriesProfile) ID() string { return "vod_series" }

func (p *VODSeriesProfile) DrawerWidth() float32 { return seriesDrawerWidth }

func (p *VODSeriesProfile) BottomBar(c *ui.Context, st *PlayerViewState) {
	renderVODBottomBar(c, st, p.OnRandomNext)
}

func (p *VODSeriesProfile) SideOrOverlay(c *ui.Context, st *PlayerViewState) {
	white := theme.White()
	ui.Column(c.Key("series-drawer")).Width(seriesDrawerWidth).FillHeight().
		Background(ui.Hex("#14161b")).Border(1, ui.RGBA(255, 255, 255, 0.08)).
		Padding(12, 12, 12, 12).Gap(8).Children(func() {
		p.renderSeriesHeader(c, st, white)

		ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, 0.08)).Shrink(0)

		p.renderEpisodeGrid(c, st, white)

		ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, 0.08)).Shrink(0)

		// Bottom section: [本集评论 | 推荐剧集]
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
			if pillBtn(c, "tab-cmt", "本集评论", p.BottomTab == 0).Clicked() {
				p.BottomTab = 0
			}
			if pillBtn(c, "tab-rel", "推荐剧集", p.BottomTab == 1).Clicked() {
				p.BottomTab = 1
			}
		})

		if p.BottomTab == 1 {
			p.renderRelatedTab(c, white)
			return
		}
		if p.OnLoadComments != nil && p.CommentsKey == "" && !p.CommentsLoading && p.CommentsErr == "" {
			p.OnLoadComments(false)
		}
		p.renderEpisodeCommentsTab(c, white)
	})
}

func (p *VODSeriesProfile) renderSeriesHeader(c *ui.Context, st *PlayerViewState, white ui.Color) {
	title, poster, overview, subtitle, actors := p.resolveSeriesMeta(st)
	muted := ui.RGBA(255, 255, 255, 0.6)

	curEp, totalEp := 0, 0
	if st != nil && st.Session != nil && st.Session.Queue != nil {
		totalEp = len(st.Session.Queue.Items)
		if it, ok := st.Session.Queue.Active(); ok {
			if it.Index > 0 {
				curEp = it.Index
			} else {
				curEp = st.Session.Queue.Current + 1
			}
		}
	}

	ui.Column(c).FillWidth().Gap(6).Shrink(0).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			hdrTitle := title
			if hdrTitle == "" {
				hdrTitle = "剧集详情"
			}
			ui.Text(c, hdrTitle).FontSize(13.5).FontWeight(600).TextColor(white).SingleLine().Grow(1).MinWidth(0)
			if pillBtn(c, "close-series-drawer", "收起", false).Clicked() {
				st.DrawerOpen = false
			}
		})

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Width(50).Height(70).Shrink(0).Radius(6).Clip().
				Background(ui.RGBA(255, 255, 255, 0.08)).Children(func() {
				if p.Images != nil && poster != "" {
					if bmp, alpha := p.Images.Get(c, poster); bmp != nil {
						ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
					}
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				if totalEp > 0 {
					ui.Textf(c, "第 %d 集 / 共 %d 集", curEp, totalEp).
						FontSize(11.5).TextColor(ui.Hex("#7cc0ff")).FontFeatures("tnum").SingleLine()
				}
				if subtitle != "" {
					ui.Text(c, subtitle).FontSize(11).TextColor(muted).SingleLine()
				}
				if len(actors) > 0 {
					limit := min(4, len(actors))
					ui.Text(c, "主演："+strings.Join(actors[:limit], " / ")).
						FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.7)).MaxLines(2)
				}
			})
		})

		if overview != "" {
			ovText := ui.Text(c, overview).FontSize(11).LineHeight(1.45).TextColor(ui.RGBA(255, 255, 255, 0.72))
			if !p.OverviewExpanded {
				ovText.MaxLines(2)
			}
			if len([]rune(overview)) > 46 {
				lbl := "展开简介"
				if p.OverviewExpanded {
					lbl = "收起简介"
				}
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					b := ui.ButtonBase(c.Key("ov-toggle")).Padding(2, 6).Radius(4).Cursor(ui.CursorPointer)
					if b.Hovered() {
						b.Background(ui.RGBA(255, 255, 255, 0.08))
					}
					b.Children(func() {
						ui.Text(c, lbl).FontSize(10.5).TextColor(ui.Hex("#7cc0ff"))
					})
					if b.Clicked() {
						p.OverviewExpanded = !p.OverviewExpanded
					}
				})
			}
		}
	})
}

func (p *VODSeriesProfile) renderEpisodeGrid(c *ui.Context, st *PlayerViewState, white ui.Color) {
	if st == nil || st.Session == nil || st.Session.Queue == nil || len(st.Session.Queue.Items) == 0 {
		return
	}
	q := st.Session.Queue
	total := len(q.Items)

	reveal := q.Current != p.lastActiveIdx
	if reveal {
		p.lastActiveIdx = q.Current
		p.RangeIdx = q.Current / 100
	}

	chunks := (total + 99) / 100
	if p.RangeIdx >= chunks {
		p.RangeIdx = 0
	}
	if p.SeriesDetail != nil && len(p.SeriesDetail.Seasons) > 1 {
		curSeriesID := p.SeriesItem.Ref.ID
		if p.SeriesDetail.Item.Ref.ID != "" {
			curSeriesID = p.SeriesDetail.Item.Ref.ID
		}
		ui.Row(c).FillWidth().Wrap().Gap(5).Shrink(0).Children(func() {
			for _, se := range p.SeriesDetail.Seasons {
				lbl := se.Extra["label"]
				if lbl == "" {
					lbl = fmt.Sprintf("第 %d 季", se.Index)
				}
				active := se.Ref.ID == curSeriesID
				sb := ui.ButtonBase(c.Key("sp-se-"+se.Ref.ID)).Height(24).Padding(0, 9).Radius(12).Cursor(ui.CursorPointer)
				switch {
				case active:
					sb.Background(ui.Hex("#1f6feb"))
				case !se.Playable:
					sb.Background(ui.RGBA(255, 255, 255, 0.04)).Disabled(true).Tooltip("即将上线")
				case sb.Hovered():
					sb.Background(ui.RGBA(255, 255, 255, 0.16))
				default:
					sb.Background(ui.RGBA(255, 255, 255, 0.08))
				}
				sb.Children(func() {
					col := ui.RGBA(255, 255, 255, 0.88)
					if active {
						col = white
					} else if !se.Playable {
						col = ui.RGBA(255, 255, 255, 0.35)
					}
					ui.Text(c, lbl).FontSize(11).TextColor(col)
				})
				if sb.Clicked() && se.Playable && !active && p.OnSelectSeason != nil {
					p.OnSelectSeason(se)
				}
			}
		})
	}
	if chunks > 1 {
		ui.Row(c).FillWidth().Wrap().Gap(6).Shrink(0).Children(func() {
			for ci := 0; ci < chunks; ci++ {
				lo := ci*100 + 1
				hi := min((ci+1)*100, total)
				if pillBtn(c, fmt.Sprintf("sp-rng-%d", ci), fmt.Sprintf("%d–%d", lo, hi), p.RangeIdx == ci).Clicked() {
					p.RangeIdx = ci
				}
			}
		})
	}

	start := p.RangeIdx * 100
	end := min(start+100, total)
	const cols = 5

	progress := float32(0)
	if st.Snap.Duration > 0 && st.Snap.Position > 0 {
		progress = float32(min(1.0, max(0.0, st.Snap.Position/st.Snap.Duration)))
	}

	ui.Scroll(c.Key("sp-ep-grid-scroll")).FillWidth().MaxHeight(200).Shrink(0).Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			for rowStart := start; rowStart < end; rowStart += cols {
				rowEnd := min(rowStart+cols, end)
				ui.Row(c).FillWidth().Gap(6).Children(func() {
					for idx := rowStart; idx < rowEnd; idx++ {
						it := q.Items[idx]
						active := idx == q.Current
						epNum := it.Index
						if epNum <= 0 {
							epNum = idx + 1
						}
						lbl := fmt.Sprintf("%d", epNum)
						if it.Locked {
							lbl += "🔒"
						}

						cell := ui.ButtonBase(c.Key(fmt.Sprintf("sep-%d-%s", idx, it.Ref.ID))).
							Grow(1).MinWidth(0).Height(34).Radius(7).Cursor(ui.CursorPointer)
						switch {
						case active:
							cell.Background(ui.Hex("#1f6feb"))
						case it.Locked:
							cell.Background(ui.RGBA(255, 255, 255, 0.04))
						case cell.Hovered():
							cell.Background(ui.RGBA(255, 255, 255, 0.16))
						default:
							cell.Background(ui.RGBA(255, 255, 255, 0.08))
						}
						cell.Children(func() {
							ui.Box(c).Fill().Children(func() {
								ui.Box(c).Fill().Center().Children(func() {
									col := ui.RGBA(255, 255, 255, 0.88)
									if active {
										col = white
									} else if it.Locked {
										col = ui.RGBA(255, 255, 255, 0.35)
									}
									txt := ui.Text(c, lbl).FontSize(12).TextColor(col).FontFeatures("tnum")
									if active {
										txt.FontWeight(600)
									}
								})
								if active && progress > 0 {
									ui.Box(c).Absolute().Left(4).Right(4).Bottom(3).Height(2).Radius(1).
										Background(ui.RGBA(255, 255, 255, 0.25)).Children(func() {
										ui.Box(c).FillWidth().WidthPercent(progress * 100).FillHeight().Radius(1).
											Background(white)
									})
								}
							})
						})
						if reveal && active {
							cell.ScrollIntoView()
						}
						if cell.Clicked() && !it.Locked && !active && st.OnJumpQueue != nil {
							st.Touch(c.Now())
							st.OnJumpQueue(idx)
						}
					}
					for pad := rowEnd - rowStart; pad < cols; pad++ {
						ui.Box(c).Grow(1).MinWidth(0).Height(34)
					}
				})
			}
		})
	})
}

func (p *VODSeriesProfile) renderRelatedTab(c *ui.Context, white ui.Color) {
	if len(p.Related) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			ui.Text(c, "暂无推荐剧集").FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.5))
		})
		return
	}
	ui.Scroll(c.Key("series-rel-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			for i, rel := range p.Related {
				row := ui.ButtonBase(c.Key(fmt.Sprintf("rel-d-%d-%s", i, rel.Ref.ID))).
					FillWidth().Height(66).Padding(6, 8).Radius(8).Cursor(ui.CursorPointer)
				if row.Hovered() {
					row.Background(ui.RGBA(255, 255, 255, 0.08))
				}
				row.Children(func() {
					ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).Width(40).Height(54).Shrink(0).Radius(6).Clip().
							Background(ui.RGBA(255, 255, 255, 0.08)).Children(func() {
							if p.Images != nil && rel.Poster != "" {
								if bmp, alpha := p.Images.Get(c, rel.Poster); bmp != nil {
									ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
								}
							}
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Text(c, rel.Title).FontSize(13).FontWeight(500).TextColor(white).SingleLine()
							if rel.Subtitle != "" {
								ui.Text(c, rel.Subtitle).FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.55)).SingleLine()
							}
						})
					})
				})
				if row.Clicked() && p.OnOpenRelated != nil {
					p.OnOpenRelated(rel)
				}
			}
		})
	})
}

func (p *VODSeriesProfile) resolveSeriesMeta(st *PlayerViewState) (title, poster, overview, subtitle string, actors []string) {
	title = p.SeriesItem.Title
	poster = p.SeriesItem.Poster
	overview = p.SeriesItem.Overview
	subtitle = p.SeriesItem.Subtitle
	if p.SeriesDetail != nil {
		if p.SeriesDetail.Item.Title != "" {
			title = p.SeriesDetail.Item.Title
		}
		if poster == "" && p.SeriesDetail.Item.Poster != "" {
			poster = p.SeriesDetail.Item.Poster
		}
		if p.SeriesDetail.Item.Overview != "" {
			overview = p.SeriesDetail.Item.Overview
		}
		if p.SeriesDetail.Item.Subtitle != "" {
			subtitle = p.SeriesDetail.Item.Subtitle
		}
		actors = p.SeriesDetail.Actors
	}
	if st != nil && st.Session != nil && st.Session.Queue != nil {
		if it, ok := st.Session.Queue.Active(); ok {
			if title == "" {
				title = it.Extra["seriesTitle"]
			}
			if poster == "" {
				poster = it.Poster
			}
		}
	}
	return title, poster, overview, subtitle, actors
}

// ApplyComments updates the episode comments panel state (always clearing loading).
func (p *VODSeriesProfile) ApplyComments(key string, page core.ReviewPage, err error, more bool) {
	p.CommentsLoading = false
	if err != nil {
		p.CommentsErr = err.Error()
		return
	}
	p.CommentsKey = key
	p.CommentsErr = ""
	if more {
		p.Comments.Items = append(p.Comments.Items, page.Items...)
		p.Comments.NextCursor = page.NextCursor
		p.Comments.HasMore = page.HasMore
		p.Comments.Total = page.Total
	} else {
		p.Comments = page
	}
}

func (p *VODSeriesProfile) renderEpisodeCommentsTab(c *ui.Context, white ui.Color) {
	muted := ui.RGBA(255, 255, 255, 0.58)
	if p.Comments.Limited {
		ui.Text(c, "评论来自官网预览，数据已截断").FontSize(11.5).TextColor(ui.Hex("#e3b341")).Shrink(0)
	}
	if p.CommentsLoading && len(p.Comments.Items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			theme.BrandLoader(c, 44, "正在加载本集评论…", muted, true)
		})
		return
	}
	if p.CommentsErr != "" && len(p.Comments.Items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Gap(8).Children(func() {
			ui.Text(c, p.CommentsErr).FontSize(12).TextColor(muted).TextAlign(ui.Center)
			if p.OnLoadComments != nil && pillBtn(c, "sp-cmt-retry", "重试", false).Clicked() {
				p.OnLoadComments(false)
			}
		})
		return
	}
	if len(p.Comments.Items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			ui.Text(c, "暂无本集评论").FontSize(12.5).TextColor(muted)
		})
		return
	}

	ui.Scroll(c.Key("series-cmt-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			for i, rv := range p.Comments.Items {
				ui.Column(c.Key(fmt.Sprintf("sp-rv-%d-%s", i, rv.ID))).FillWidth().Gap(4).
					Padding(8, 10).Radius(8).Background(ui.RGBA(255, 255, 255, 0.04)).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Box(c).Width(20).Height(20).Shrink(0).Radius(10).Clip().
							Background(ui.RGBA(255, 255, 255, 0.12)).Children(func() {
							if p.Images != nil && rv.Avatar != "" {
								if bmp, alpha := p.Images.Get(c, rv.Avatar); bmp != nil {
									ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
								}
							}
						})
						author := rv.Author
						if author == "" {
							author = "观众"
						}
						ui.Text(c, author).FontSize(11.5).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, 0.85)).SingleLine().Grow(1).MinWidth(0)
						if rv.Likes > 0 {
							ui.Textf(c, "👍 %d", rv.Likes).FontSize(11).TextColor(muted).FontFeatures("tnum")
						}
					})
					ui.Text(c, rv.Content).FontSize(12).LineHeight(1.45).TextColor(white)
				})
			}
			if p.Comments.HasMore && p.OnLoadComments != nil {
				lbl := "加载更多评论"
				if p.CommentsLoading {
					lbl = "加载中…"
				}
				ui.Row(c).FillWidth().Center().Padding(4, 0).Children(func() {
					if pillBtn(c, "sp-cmt-more", lbl, false).Clicked() && !p.CommentsLoading {
						p.OnLoadComments(true)
					}
				})
			}
		})
	})
}
