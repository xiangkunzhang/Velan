// Package detail renders the series/movie detail page with
// 100-episode range tabs and related/sequel recommendations.
package detail

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/acrylic"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
)

// StreamOption describes a selectable audio or subtitle stream on /detail.
type StreamOption struct {
	Index int32
	Label string
}

// MediaVersionOption describes one playable MediaSource version and its tracks.
type MediaVersionOption struct {
	ID          string
	Label       string
	TechSummary string
	AudioTracks []StreamOption
	SubTracks   []StreamOption
}

// PersonChip describes one cast/crew member on /detail.
type PersonChip struct {
	Name string
	Role string
	Type string
}

type State struct {
	Item     core.Item
	Detail   *core.Detail
	Related  []core.Item
	Loading  bool
	Err      string
	RangeIdx int

	IsPlayed          bool
	MediaVersions     []MediaVersionOption
	SelectedVersionID string
	SelectedAudioIdx  int32
	SelectedSubIdx    int32
	People            []PersonChip
	TechLines         []string

	// Comments is the review page of the series.
	Comments core.ReviewPage
	// CommentsErr carries the failure of the comments request.
	CommentsErr string
	// CommentsLoading is true while a comments request is in flight.
	CommentsLoading bool
	// CommentsMore is true while another page of comments can be fetched.
	CommentsMore bool
	// ExpandedReplies holds the ids of the reviews whose replies are shown.
	ExpandedReplies map[string]bool
	// PlatformNotice warns that the cover or the stream of this platform may
	// not be available. It must never be silently omitted.
	PlatformNotice string
	// PendingAnchor triggers a one-shot ScrollIntoView on the target section.
	PendingAnchor string
}

type Actions struct {
	OnBack         func()
	OnGoHome       func()
	OnPlayEpisode  func(epIndex int)
	OnSelectSeason func(item core.Item)
	OnToggleFav    func()
	OnOpenRelated  func(item core.Item)
	OnRetry        func()

	// OnLoadComments requests the first page of reviews.
	OnLoadComments func()
	// OnLoadMoreComments requests the next page of reviews.
	OnLoadMoreComments func()
	// OnToggleReplies shows or hides the replies of one review.
	OnToggleReplies func(reviewID string)
	// OnDismissNotice hides the platform notice.
	OnDismissNotice func()
	// OnRefreshMeta triggers server metadata refresh (for Jellyfin/Emby).
	OnRefreshMeta func()
	// OnRematch opens remote metadata search/rematch (for Jellyfin/Emby).
	OnRematch func()
	// OnEditMeta opens metadata editor modal (for Jellyfin/Emby).
	OnEditMeta func()
	// OnManageCover opens cover picker modal (for Jellyfin/Emby).
	OnManageCover func()
	// OnSelectTag filters the source library by the clicked tag/genre.
	OnSelectTag func(tag string)
	// OnTogglePlayed toggles watched state on the media server.
	OnTogglePlayed func()
	// OnSelectVersion picks a MediaSource version before playback.
	OnSelectVersion func(versionID string)
	// OnSelectAudio picks an audio stream index before playback.
	OnSelectAudio func(idx int32)
	// OnSelectSub picks a subtitle stream index before playback (-1 = off).
	OnSelectSub func(idx int32)
	// OnSelectPerson searches the media server for the clicked person.
	OnSelectPerson func(name string)
	// OnAddToCollection opens the add-to-collection modal (for Jellyfin/Emby).
	OnAddToCollection func()
	// OnAddToPlaylist opens the add-to-playlist modal (for Jellyfin/Emby).
	OnAddToPlaylist func()
}

func Page(c *ui.Context, st *State, img *imageloader.Loader, isFav bool, resumeEp int, act Actions) {
	pal := theme.ResolvePalette(c.Theme(), "")

	ui.Box(c).Fill().Children(func() {
		// Top bar (left sidebar is visible on /detail, so traffic lights live in sidebar)
		bar := c.TitleBar()
		rightPad := max(float32(20), bar.Right+12)
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(theme.TitleBarHeight+6).
			Padding(6, rightPad, 0, 20).AlignItems(ui.Center).Gap(10).DragWindow().Children(func() {
			b := ui.ButtonBase(c.Key("dt-back")).Height(30).Padding(0, 10).Radius(7).Cursor(ui.CursorPointer)
			b.Background(b.AnimateColor("bg", theme.FilledSurface(pal, b.Hovered()),
				ui.Animation{Duration: theme.HoverAnimDuration}))
			b.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Icon(c, theme.IconBack).Size(15, 15).TextColor(pal.Text)
					ui.Text(c, "返回").FontSize(12.5).TextColor(pal.Text)
				})
			})
			if b.Clicked() && act.OnBack != nil {
				act.OnBack()
			}
			if act.OnGoHome != nil {
				hb := ui.ButtonBase(c.Key("dt-home")).Height(30).Padding(0, 10).Radius(7).Cursor(ui.CursorPointer)
				hb.Background(hb.AnimateColor("bg", theme.FilledSurface(pal, hb.Hovered()),
					ui.Animation{Duration: theme.HoverAnimDuration}))
				hb.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
						ui.Icon(c, theme.IconHome).Size(14, 14).TextColor(pal.Text)
						ui.Text(c, "主页").FontSize(12.5).TextColor(pal.Text)
					})
				})
				if hb.Clicked() {
					act.OnGoHome()
				}
			}
			topTitle := st.Item.Title
			if st.Detail != nil && st.Detail.Item.Title != "" {
				topTitle = st.Detail.Item.Title
			}
			ui.Text(c, topTitle).FontSize(15).FontWeight(600).TextColor(pal.Text).SingleLine().Grow(1).MinWidth(0)
		})

		topPad := float32(theme.TitleBarHeight + 18)
		winW, _ := c.Size()
		ui.Scroll(c.Key("detail-scroll")).Fill().Padding(topPad, 28, 36, 28).Children(func() {
			ui.Column(c).FillWidth().Gap(24).Children(func() {
				// 平台可用性提示：不能静默地让用户面对空封面或播不了的流。
				if st.PlatformNotice != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).
						Padding(10, 12).Radius(8).Background(pal.WashChip).Children(func() {
						ui.Text(c, st.PlatformNotice).FontSize(12.5).TextColor(pal.NoticeText).Grow(1).MinWidth(0)
						if theme.SecondaryButton(c, "dt-notice-close", pal, nil, "知道了") && act.OnDismissNotice != nil {
							act.OnDismissNotice()
						}
					})
				}

				// Hero header: poster + metadata + primary actions
				hero := ui.Row(c).FillWidth().Gap(22).AlignItems(ui.Start)
				if st.PendingAnchor == "top" {
					hero.ScrollIntoView()
					st.PendingAnchor = ""
				}
				hero.Children(func() {
					ui.Box(c).Width(170).Height(238).Shrink(0).Radius(12).Clip().
						Background(pal.WashChip).Children(func() {
						cover := st.Item.Poster
						if cover == "" && st.Detail != nil {
							cover = st.Detail.Item.Poster
						}
						if bmp, alpha := img.Get(c, cover); bmp != nil {
							ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
						}
					})

					ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
						title := st.Item.Title
						overview := st.Item.Overview
						sub := st.Item.Subtitle
						var actors []string
						var tags []string
						if st.Detail != nil {
							if st.Detail.Item.Title != "" {
								title = st.Detail.Item.Title
							}
							if st.Detail.Item.Overview != "" {
								overview = st.Detail.Item.Overview
							}
							if st.Detail.Item.Subtitle != "" {
								sub = st.Detail.Item.Subtitle
							}
							actors = st.Detail.Actors
							tags = st.Detail.Item.Tags
						}
						ui.Text(c, title).FontSize(26).Bold().TextColor(pal.Text)
						if sub != "" {
							ui.Text(c, sub).FontSize(13).TextColor(pal.TextMuted)
						}
						if len(tags) > 0 {
							ui.Row(c).Gap(6).Children(func() {
								for i, tg := range tags {
									if i >= 6 {
										break
									}
									if act.OnSelectTag != nil {
										tb := ui.ButtonBase(c.Key("dt-tag-"+tg)).Padding(3, 8).Radius(6).Cursor(ui.CursorPointer)
										tb.Background(tb.AnimateColor("bg", theme.FilledSurface(pal, tb.Hovered()),
											ui.Animation{Duration: theme.HoverAnimDuration}))
										tb.Children(func() {
											ui.Text(c, tg).FontSize(11.5).TextColor(pal.TextBody)
										})
										if tb.Clicked() {
											act.OnSelectTag(tg)
										}
									} else {
										ui.Box(c).Padding(3, 8).Radius(6).Background(pal.WashChip).Children(func() {
											ui.Text(c, tg).FontSize(11.5).TextColor(pal.TextBody)
										})
									}
								}
							})
						}
						if len(actors) > 0 {
							ui.Text(c, "主演："+joinLimit(actors, 5)).FontSize(12.5).TextColor(pal.TextMuted).SingleLine()
						}
						if overview != "" {
							ui.Text(c, overview).FontSize(13).TextColor(pal.TextBody)
						}

						ui.Row(c).Padding(6, 0, 0, 0).Gap(10).Children(func() {
							playLabel := "播放第 1 集"
							playIdx := 0
							if resumeEp > 0 {
								playLabel = fmt.Sprintf("继续看第 %d 集", resumeEp)
								playIdx = resumeEp - 1
							}
							pb := ui.PrimaryButton(c.Key("dt-play"), playLabel)
							if st.Detail == nil || len(st.Detail.Episodes) == 0 {
								pb.Disabled(true)
							}
							if pb.Clicked() && act.OnPlayEpisode != nil {
								act.OnPlayEpisode(playIdx)
							}

							favLabel := "☆ 收藏"
							if isFav {
								favLabel = "★ 已收藏"
							}
							fb := ui.ButtonBase(c.Key("dt-fav")).Height(32).Padding(0, 14).Radius(8).Cursor(ui.CursorPointer)
							fb.Background(fb.AnimateColor("bg", theme.FilledSurface(pal, fb.Hovered()),
								ui.Animation{Duration: theme.HoverAnimDuration}))
							fb.Children(func() {
								ui.Row(c).Fill().Center().Children(func() {
									ui.Text(c, favLabel).FontSize(13).TextColor(pal.Text)
								})
							})
							if fb.Clicked() && act.OnToggleFav != nil {
								act.OnToggleFav()
							}
							if act.OnTogglePlayed != nil {
								playedLbl := "○ 标记已看"
								if st.IsPlayed {
									playedLbl = "✓ 已看"
								}
								if theme.SecondaryButton(c, "dt-played", pal, nil, playedLbl) {
									act.OnTogglePlayed()
								}
							}
							if act.OnEditMeta != nil {
								if theme.SecondaryButton(c, "dt-edit-meta", pal, nil, "编辑信息") {
									act.OnEditMeta()
								}
							}
							if act.OnManageCover != nil {
								if theme.SecondaryButton(c, "dt-manage-cover", pal, nil, "封面管理") {
									act.OnManageCover()
								}
							}
							if act.OnRefreshMeta != nil {
								if theme.SecondaryButton(c, "dt-refresh-meta", pal, nil, "刷新元数据") {
									act.OnRefreshMeta()
								}
							}
							if act.OnRematch != nil {
								if theme.SecondaryButton(c, "dt-rematch", pal, nil, "重匹配") {
									act.OnRematch()
								}
							}
							if act.OnAddToCollection != nil {
								if theme.SecondaryButton(c, "dt-add-col", pal, nil, "加入合集") {
									act.OnAddToCollection()
								}
							}
							if act.OnAddToPlaylist != nil {
								if theme.SecondaryButton(c, "dt-add-pl", pal, nil, "加入歌单") {
									act.OnAddToPlaylist()
								}
							}
						})
					})
				})

				if st.Loading {
					ui.Row(c).FillWidth().Center().Padding(16, 0).Children(func() {
						theme.BrandLoader(c, 52, "正在加载剧集列表…", pal.TextMuted, true)
					})
				} else if st.Err != "" {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "加载失败："+st.Err).FontSize(13).TextColor(pal.DangerText)
						if theme.SecondaryButton(c, "dt-retry", pal, nil, "重试") && act.OnRetry != nil {
							act.OnRetry()
						}
					})
				}

				// Media version / audio / subtitle pre-selection + tech info
				if len(st.MediaVersions) > 0 || len(st.TechLines) > 0 {
					renderMediaTechSection(c, st, pal, act)
				}

				// Cast & Crew horizontal chips
				if len(st.People) > 0 {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "演职员").FontSize(14).FontWeight(600).TextColor(pal.Text)
						ui.ScrollHorizontal(c.Key("dt-people-scroll")).FillWidth().Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								for i, p := range st.People {
									lbl := p.Name
									if p.Role != "" {
										lbl += " · " + p.Role
									} else if p.Type != "" && p.Type != "Actor" {
										lbl += " · " + p.Type
									}
									pb := ui.ButtonBase(c.Key(fmt.Sprintf("dt-person-%d", i))).
										Height(28).Padding(0, 12).Radius(14).Cursor(ui.CursorPointer)
									pb.Background(pb.AnimateColor("bg", theme.FilledSurface(pal, pb.Hovered()),
										ui.Animation{Duration: theme.HoverAnimDuration}))
									pb.Children(func() {
										ui.Box(c).Fill().Center().Children(func() {
											ui.Text(c, lbl).FontSize(12).TextColor(pal.Text)
										})
									})
									if pb.Clicked() && act.OnSelectPerson != nil {
										act.OnSelectPerson(p.Name)
									}
								}
							})
						})
					})
				}

				// Seasons horizontal strip (multi-season series)
				if st.Detail != nil && len(st.Detail.Seasons) > 1 {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Textf(c, "分季（共 %d 季）", len(st.Detail.Seasons)).FontSize(14).FontWeight(600).TextColor(pal.Text)
						ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
							for _, se := range st.Detail.Seasons {
								lbl := se.Extra["label"]
								if lbl == "" {
									lbl = fmt.Sprintf("第 %d 季", se.Index)
								}
								active := se.Ref.ID == st.Item.Ref.ID
								sb := ui.ButtonBase(c.Key("dt-se-"+se.Ref.ID)).Height(28).Padding(0, 12).Radius(14).Cursor(ui.CursorPointer)
								switch {
								case active:
									sb.Background(pal.Acrylic.Selection)
								case !se.Playable:
									sb.Background(pal.SurfaceDisabled).Disabled(true).Tooltip("即将上线")
								default:
									sb.Background(sb.AnimateColor("bg", theme.FilledSurface(pal, sb.Hovered()),
										ui.Animation{Duration: theme.HoverAnimDuration}))
								}
								sb.Children(func() {
									ui.Box(c).Fill().Center().Children(func() {
										col := pal.Text
										if active {
											col = pal.Acrylic.Accent
										} else if !se.Playable {
											col = pal.TextDisabled
										}
										ui.Text(c, lbl).FontSize(12).TextColor(col)
									})
								})
								if sb.Clicked() && se.Playable && !active && act.OnSelectSeason != nil {
									act.OnSelectSeason(se)
								}
							}
						})
					})
				}

				// Episodes in chunks of 100
				if st.Detail != nil && len(st.Detail.Episodes) > 0 {
					eps := st.Detail.Episodes
					epBlock := ui.Column(c).FillWidth().Gap(12)
					if st.PendingAnchor == "episodes" {
						epBlock.ScrollIntoView()
						st.PendingAnchor = ""
					}
					epBlock.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
							ui.Textf(c, "选集（共 %d 集）", len(eps)).FontSize(16).FontWeight(600).TextColor(pal.Text)
							chunks := (len(eps) + 99) / 100
							if chunks > 1 {
								for ci := 0; ci < chunks; ci++ {
									lo := ci*100 + 1
									hi := min((ci+1)*100, len(eps))
									active := st.RangeIdx == ci
									rb := ui.ButtonBase(c.Key(fmt.Sprintf("rng-%d", ci))).Height(26).Padding(0, 10).Radius(6).Cursor(ui.CursorPointer)
									col := pal.Text
									if active {
										rb.Background(pal.Acrylic.Selection)
										col = pal.Acrylic.Accent
									} else {
										rb.Background(rb.AnimateColor("bg", theme.FilledSurface(pal, rb.Hovered()),
											ui.Animation{Duration: theme.HoverAnimDuration}))
									}
									rb.Children(func() {
										ui.Textf(c, "%d–%d", lo, hi).FontSize(12).TextColor(col).FontFeatures("tnum")
									})
									if rb.Clicked() {
										st.RangeIdx = ci
									}
								}
							}
						})

						start := st.RangeIdx * 100
						if start >= len(eps) {
							start = 0
						}
						end := min(start+100, len(eps))
						slice := eps[start:end]

						// Responsive columns based on window width
						perRow := max(5, int((winW-56+8)/(68+8)))
						for rowStart := 0; rowStart < len(slice); rowStart += perRow {
							rowEnd := min(rowStart+perRow, len(slice))
							ui.Row(c).FillWidth().Gap(8).Children(func() {
								for j := rowStart; j < rowEnd; j++ {
									ep := slice[j]
									idx := start + j
									lbl := fmt.Sprintf("%d", ep.Index)
									if ep.Locked {
										lbl += " 🔒"
									}
									eb := ui.ButtonBase(c.Key(fmt.Sprintf("ep-%d", idx))).
										Width(68).Height(36).Radius(8).Cursor(ui.CursorPointer)
									col := pal.Text
									if idx+1 == resumeEp {
										eb.Background(pal.Acrylic.Selection)
										col = pal.Acrylic.Accent
									} else {
										eb.Background(eb.AnimateColor("bg", theme.FilledSurface(pal, eb.Hovered()),
											ui.Animation{Duration: theme.HoverAnimDuration}))
									}
									eb.Children(func() {
										ui.Box(c).Fill().Center().Children(func() {
											ui.Text(c, lbl).FontSize(12.5).TextColor(col).FontFeatures("tnum")
										})
									})
									if eb.Clicked() && !ep.Locked && act.OnPlayEpisode != nil {
										act.OnPlayEpisode(idx)
									}
								}
							})
						}
					})
				}

				// Related works / sequels
				if len(st.Related) > 0 {
					relBlock := ui.Column(c).FillWidth().Gap(10)
					if st.PendingAnchor == "related" {
						relBlock.ScrollIntoView()
						st.PendingAnchor = ""
					}
					relBlock.Children(func() {
						ui.Text(c, "相关推荐 / 同系列").FontSize(16).FontWeight(600).TextColor(pal.Text)
						ui.ScrollHorizontal(c.Key("dt-rel-scroll")).FillWidth().Children(func() {
							ui.Row(c).Gap(12).Padding(0, 0, 8, 0).Children(func() {
								for _, rel := range st.Related {
									rb := ui.ButtonBase(c.Key("rel-" + rel.Ref.ID)).Width(136).Shrink(0).Cursor(ui.CursorPointer)
									rb.Children(func() {
										ui.Column(c).FillWidth().Gap(6).Children(func() {
											ui.Box(c).Width(136).Height(184).Radius(9).Clip().
												Background(pal.WashChip).Children(func() {
												if bmp, alpha := img.Get(c, rel.Poster); bmp != nil {
													ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
												}
											})
											ui.Text(c, rel.Title).FontSize(12.5).TextColor(pal.Text).SingleLine()
											ui.Text(c, rel.Subtitle).FontSize(11).TextColor(pal.TextMuted).SingleLine()
										})
									})
									if rb.Clicked() && act.OnOpenRelated != nil {
										act.OnOpenRelated(rel)
									}
								}
							})
						})
					})
				}

				// 剧集评论（私有片库无评论体系，避免展示空区块）
				if !strings.HasPrefix(st.Item.Ref.Source, "mediaserver:") {
					commentsSection(c, st, img, pal, act)
				}
			})
		})

		// Right-side floating local anchor bar for quick section jumps.
		acrylic.PopoverSurface(
			ui.Column(c.Key("dt-anchor-bar")).Absolute().Top(topPad+8).Right(14).
				Padding(6, 6).Radius(10).Gap(4).
				Border(1, pal.Acrylic.HairlineStrong),
			pal.Acrylic,
		).Children(func() {
			anchorBtn := func(key, label, target string) {
				ab := ui.ButtonBase(c.Key(key)).Padding(4, 8).Radius(6).Cursor(ui.CursorPointer)
				if ab.Hovered() {
					ab.Background(pal.WashHover)
				}
				ab.Children(func() {
					ui.Text(c, label).FontSize(11).TextColor(pal.TextBody)
				})
				if ab.Clicked() {
					st.PendingAnchor = target
				}
			}
			anchorBtn("anc-top", "简介", "top")
			if st.Detail != nil && len(st.Detail.Episodes) > 0 {
				anchorBtn("anc-eps", "选集", "episodes")
			}
			if len(st.Related) > 0 {
				anchorBtn("anc-rel", "推荐", "related")
			}
			if !strings.HasPrefix(st.Item.Ref.Source, "mediaserver:") {
				anchorBtn("anc-cmt", "评论", "comments")
			}
		})
	})
}

// ApplyComments merges a comments response into the state.
//
// The loading flag is always cleared, on success and on failure alike: a
// request that never clears it leaves the page stuck on "正在加载评论…".
// more=true appends to the existing page instead of replacing it.
func (s *State) ApplyComments(page core.ReviewPage, err error, more bool) {
	s.CommentsLoading = false
	if err != nil {
		s.CommentsErr = err.Error()
		return
	}
	s.CommentsErr = ""
	if more {
		s.Comments.Items = append(s.Comments.Items, page.Items...)
		s.Comments.NextCursor = page.NextCursor
		s.Comments.HasMore = page.HasMore
		s.Comments.Total = page.Total
	} else {
		s.Comments = page
	}
	s.CommentsMore = s.Comments.HasMore
}

// commentsSection renders the review block of the series.
func commentsSection(c *ui.Context, st *State, img *imageloader.Loader, pal theme.Palette, act Actions) {
	col := ui.Column(c).FillWidth().Gap(10)
	if st.PendingAnchor == "comments" {
		col.ScrollIntoView()
		st.PendingAnchor = ""
	}
	col.Children(func() {
		head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "剧集评论").FontSize(16).FontWeight(600).TextColor(pal.Text)
			if n := len(st.Comments.Items); n > 0 {
				ui.Textf(c, "（%d）", n).FontSize(13).TextColor(pal.TextMuted)
			}
		})
		_ = head

		// 降级提示：官网兜底路径只能给出被截断的预览，必须让用户知道。
		if st.Comments.Limited {
			ui.Text(c, "评论来自官网预览，数据已截断").FontSize(12).TextColor(pal.NoticeText)
		}

		if st.CommentsLoading {
			ui.Row(c).FillWidth().Center().Padding(10, 0).Children(func() {
				theme.BrandLoader(c, 40, "正在加载评论…", pal.TextMuted, true)
			})
			return
		}
		if st.CommentsErr != "" {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, st.CommentsErr).FontSize(12.5).TextColor(pal.TextMuted)
				if theme.SecondaryButton(c, "dt-cmt-retry", pal, nil, "重试") && act.OnLoadComments != nil {
					act.OnLoadComments()
				}
			})
			return
		}
		if len(st.Comments.Items) == 0 {
			ui.Text(c, "暂无评论").FontSize(12.5).TextColor(pal.TextMuted)
			return
		}

		for _, rv := range st.Comments.Items {
			reviewRow(c, st, rv, img, pal, act)
		}

		if st.CommentsMore {
			ui.Row(c).Center().Padding(4, 0).Children(func() {
				if theme.SecondaryButton(c, "dt-cmt-more", pal, nil, "加载更多评论") && act.OnLoadMoreComments != nil {
					act.OnLoadMoreComments()
				}
			})
		}
	})
}

// reviewRow renders one review and its replies.
func reviewRow(c *ui.Context, st *State, rv core.Review, img *imageloader.Loader, pal theme.Palette, act Actions) {
	ui.Column(c).FillWidth().Gap(6).Padding(10, 0).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Width(26).Height(26).Radius(13).Clip().
				Background(pal.WashChip).Children(func() {
				if bmp, alpha := img.Get(c, rv.Avatar); bmp != nil {
					ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
				}
			})
			ui.Text(c, rv.Author).FontSize(13).TextColor(pal.Text).SingleLine()
			if rv.Likes > 0 {
				ui.Textf(c, "赞 %d", rv.Likes).FontSize(11.5).TextColor(pal.TextMuted).SingleLine()
			}
			if rv.TimeText != "" {
				ui.Text(c, rv.TimeText).FontSize(11.5).TextColor(pal.TextMuted).SingleLine()
			}
		})
		ui.Text(c, rv.Content).FontSize(13).TextColor(pal.TextBody)

		if len(rv.Replies) > 0 {
			expanded := st.ExpandedReplies[rv.ID]
			label := fmt.Sprintf("展开 %d 条回复", len(rv.Replies))
			if expanded {
				label = "收起回复"
			}
			if theme.SecondaryButton(c, "dt-cmt-rep-"+rv.ID, pal, nil, label) && act.OnToggleReplies != nil {
				act.OnToggleReplies(rv.ID)
			}
			if expanded {
				for _, rep := range rv.Replies {
					ui.Column(c).FillWidth().Gap(4).Padding(8, 0, 0, 12).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, rep.Author).FontSize(12.5).TextColor(pal.Text).SingleLine()
							if rep.Likes > 0 {
								ui.Textf(c, "赞 %d", rep.Likes).FontSize(11).TextColor(pal.TextMuted).SingleLine()
							}
							if rep.TimeText != "" {
								ui.Text(c, rep.TimeText).FontSize(11).TextColor(pal.TextMuted).SingleLine()
							}
						})
						ui.Text(c, rep.Content).FontSize(12.5).TextColor(pal.TextBody)
					})
				}
			}
		}
	})
}

func joinLimit(items []string, maxN int) string {
	if len(items) > maxN {
		items = items[:maxN]
	}
	out := ""
	for i, s := range items {
		if i > 0 {
			out += " · "
		}
		out += s
	}
	return out
}

func renderMediaTechSection(c *ui.Context, st *State, pal theme.Palette, act Actions) {
	var curVer *MediaVersionOption
	for i := range st.MediaVersions {
		if st.MediaVersions[i].ID == st.SelectedVersionID || (st.SelectedVersionID == "" && i == 0) {
			curVer = &st.MediaVersions[i]
			break
		}
	}
	if curVer == nil && len(st.MediaVersions) > 0 {
		curVer = &st.MediaVersions[0]
	}

	ui.Column(c).FillWidth().Gap(8).Padding(12, 14).Radius(10).Border(1, pal.Border).Children(func() {
		if len(st.MediaVersions) > 1 {
			ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "版本:").FontSize(12).TextColor(pal.TextMuted)
				for _, v := range st.MediaVersions {
					active := curVer != nil && v.ID == curVer.ID
					chipBtn(c, pal, "dt-ver-"+v.ID, v.Label, active, func() {
						if act.OnSelectVersion != nil {
							act.OnSelectVersion(v.ID)
						}
					})
				}
			})
		}
		if curVer != nil && len(curVer.AudioTracks) > 1 {
			ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "音轨:").FontSize(12).TextColor(pal.TextMuted)
				for _, tr := range curVer.AudioTracks {
					active := st.SelectedAudioIdx == tr.Index
					chipBtn(c, pal, fmt.Sprintf("dt-aud-%d", tr.Index), tr.Label, active, func() {
						if act.OnSelectAudio != nil {
							act.OnSelectAudio(tr.Index)
						}
					})
				}
			})
		}
		if curVer != nil && len(curVer.SubTracks) > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "字幕:").FontSize(12).TextColor(pal.TextMuted)
				chipBtn(c, pal, "dt-sub-off", "关闭", st.SelectedSubIdx < 0, func() {
					if act.OnSelectSub != nil {
						act.OnSelectSub(-1)
					}
				})
				for _, tr := range curVer.SubTracks {
					active := st.SelectedSubIdx == tr.Index
					chipBtn(c, pal, fmt.Sprintf("dt-sub-%d", tr.Index), tr.Label, active, func() {
						if act.OnSelectSub != nil {
							act.OnSelectSub(tr.Index)
						}
					})
				}
			})
		}
		if len(st.TechLines) > 0 {
			for _, line := range st.TechLines {
				ui.Text(c, line).FontSize(11.5).TextColor(pal.TextMuted).SingleLine()
			}
		}
	})
}

func chipBtn(c *ui.Context, pal theme.Palette, key, label string, active bool, onClick func()) {
	b := ui.ButtonBase(c.Key(key)).Height(24).Padding(0, 10).Radius(12).Cursor(ui.CursorPointer)
	switch {
	case active:
		b.Background(pal.Acrylic.Selection)
	default:
		b.Background(b.AnimateColor("bg", theme.FilledSurface(pal, b.Hovered()),
			ui.Animation{Duration: theme.HoverAnimDuration}))
	}
	b.Children(func() {
		col := pal.Text
		if active {
			col = pal.Acrylic.Accent
		}
		ui.Box(c).Fill().Center().Children(func() {
			ui.Text(c, label).FontSize(11.5).TextColor(col).SingleLine()
		})
	})
	if b.Clicked() && onClick != nil {
		onClick()
	}
}
