package player

import (
	"fmt"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
)

// AudioStage renders the lightweight audio playback view with album art,
// transport controls, synced lyrics, and sibling playlist drawer.
func AudioStage(c *ui.Context, st *PlayerViewState, img *imageloader.Loader) {
	pal := theme.ResolvePalette(c.Theme(), "")
	now := c.Now()
	_ = now

	var curItem core.Item
	if st.Session != nil && st.Session.Queue != nil {
		curItem, _ = st.Session.Queue.Active()
	}
	title := curItem.Title
	if title == "" && st.Session != nil && st.Session.Source != nil {
		title = st.Session.Source.Title
	}
	if title == "" {
		title = "正在播放音频"
	}
	subtitle := curItem.Subtitle
	cover := curItem.Poster

	pos := st.Snap.Position
	if st.Seeking {
		pos = st.SeekTarget
	}
	dur := st.Snap.Duration
	activeLyric := ActiveLyricIndex(st.Lyrics, pos)

	topPad := float32(theme.TitleBarHeight + 16)
	ui.Box(c).Fill().Children(func() {
		ui.Row(c).Fill().Padding(topPad, 24, 24, 24).Gap(20).Children(func() {
			// Main audio player column
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Center().Gap(18).Children(func() {
				// Album cover or music emblem
				ui.Box(c).Size(172, 172).Radius(18).Clip().Background(pal.WashChip).Border(1, pal.Border).Center().Children(func() {
					if img != nil && cover != "" {
						if bmp, alpha := img.Get(c, cover); bmp != nil {
							ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
							return
						}
					}
					ui.Icon(c, theme.IconMusic).Size(56, 56).TextColor(pal.Accent)
				})

				ui.Column(c).Center().Gap(4).MaxWidth(480).Children(func() {
					ui.Text(c, title).FontSize(20).Bold().TextColor(pal.Text).SingleLine()
					if subtitle != "" {
						ui.Text(c, subtitle).FontSize(12.5).TextColor(pal.TextMuted).SingleLine()
					}
				})

				// Seek bar + clock
				ui.Column(c).Width(420).Gap(6).Children(func() {
					maxDur := dur
					if maxDur <= 0 {
						maxDur = 1
					}
					v := pos
					sl := ui.Slider(c.Key("audio-seek"), &v, 0, maxDur).FillWidth()
					if sl.Changed() {
						st.Seeking = true
						st.SeekTarget = v
					}
					if st.Seeking && !sl.Pressed() {
						st.Seeking = false
						if st.OnSeek != nil {
							st.OnSeek(v)
						}
					}
					ui.Row(c).FillWidth().Children(func() {
						ui.Text(c, formatClock(pos)).FontSize(11.5).TextColor(pal.TextMuted).FontFeatures("tnum")
						ui.Spacer(c)
						ui.Text(c, formatClock(dur)).FontSize(11.5).TextColor(pal.TextMuted).FontFeatures("tnum")
					})
				})

				// Transport buttons
				ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
					hasPrev := st.Session != nil && st.Session.Queue != nil && st.Session.Queue.HasPrev()
					hasNext := st.Session != nil && st.Session.Queue != nil && st.Session.Queue.HasNext()

					prevBtn := ui.ButtonBase(c.Key("audio-prev")).Size(36, 36).Radius(18).Cursor(ui.CursorPointer)
					if !hasPrev {
						prevBtn.Disabled(true).Background(pal.SurfaceDisabled)
					} else {
						prevBtn.Background(prevBtn.AnimateColor("bg", theme.FilledSurface(pal, prevBtn.Hovered()),
							ui.Animation{Duration: theme.HoverAnimDuration}))
					}
					prevBtn.Children(func() {
						ui.Box(c).Fill().Center().Children(func() {
							ui.Icon(c, theme.IconPrev).Size(16, 16).TextColor(pal.Text)
						})
					})
					if prevBtn.Clicked() && hasPrev && st.OnPrev != nil {
						st.OnPrev()
					}

					playIc := theme.IconPause
					if st.Snap.Paused {
						playIc = theme.IconPlay
					}
					playBtn := ui.ButtonBase(c.Key("audio-play")).Size(48, 48).Radius(24).Background(pal.Accent).Cursor(ui.CursorPointer)
					playBtn.Children(func() {
						ui.Box(c).Fill().Center().Children(func() {
							ui.Icon(c, playIc).Size(20, 20).TextColor(pal.AccentText)
						})
					})
					if playBtn.Clicked() && st.OnTogglePlay != nil {
						st.OnTogglePlay()
					}

					nextBtn := ui.ButtonBase(c.Key("audio-next")).Size(36, 36).Radius(18).Cursor(ui.CursorPointer)
					if !hasNext {
						nextBtn.Disabled(true).Background(pal.SurfaceDisabled)
					} else {
						nextBtn.Background(nextBtn.AnimateColor("bg", theme.FilledSurface(pal, nextBtn.Hovered()),
							ui.Animation{Duration: theme.HoverAnimDuration}))
					}
					nextBtn.Children(func() {
						ui.Box(c).Fill().Center().Children(func() {
							ui.Icon(c, theme.IconNext).Size(16, 16).TextColor(pal.Text)
						})
					})
					if nextBtn.Clicked() && hasNext && st.OnNext != nil {
						st.OnNext()
					}

					modeLbl := "顺序"
					switch st.PlayMode {
					case "loop_all":
						modeLbl = "列表循环"
					case "loop_one":
						modeLbl = "单曲循环"
					case "shuffle":
						modeLbl = "随机"
					}
					if theme.SecondaryButton(c, "audio-playmode", pal, nil, modeLbl) && st.OnCyclePlayMode != nil {
						st.OnCyclePlayMode()
					}
				})

				// Volume + Speed + Playlist toggle
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					volIc := theme.IconVolume
					if st.Snap.Muted || st.Snap.Volume <= 0 {
						volIc = theme.IconMuted
					}
					muteBtn := ui.ButtonBase(c.Key("audio-mute")).Size(28, 28).Radius(6).Cursor(ui.CursorPointer)
					if muteBtn.Hovered() {
						muteBtn.Background(pal.WashHover)
					}
					muteBtn.Children(func() {
						ui.Box(c).Fill().Center().Children(func() {
							ui.Icon(c, volIc).Size(15, 15).TextColor(pal.Text)
						})
					})
					if muteBtn.Clicked() && st.OnToggleMute != nil {
						st.OnToggleMute()
					}

					vol := st.Snap.Volume
					if ui.Slider(c.Key("audio-vol"), &vol, 0, 100).Width(100).Changed() && st.OnVolume != nil {
						st.OnVolume(vol)
					}

					spd := st.Snap.Speed
					if spd <= 0 {
						spd = 1
					}
					if theme.SecondaryButton(c, "audio-speed", pal, nil, fmt.Sprintf("%.2gx", spd)) && st.OnSpeed != nil {
						speeds := []float64{0.75, 1.0, 1.25, 1.5, 2.0}
						next := speeds[0]
						for i, s := range speeds {
							if spd < s-0.01 {
								next = s
								break
							}
							if i == len(speeds)-1 {
								next = speeds[0]
							}
						}
						st.OnSpeed(next)
					}
					if theme.SecondaryButton(c, "audio-list", pal, nil, "播放列表") {
						st.DrawerOpen = !st.DrawerOpen
					}
				})

				// Compact synced lyrics preview when available
				if len(st.Lyrics) > 0 {
					ui.Column(c).MaxWidth(440).MaxHeight(140).Padding(10, 14).Radius(10).
						Background(pal.WashChip).Gap(4).Center().Children(func() {
						start := max(0, activeLyric-1)
						end := min(len(st.Lyrics), start+4)
						for i := start; i < end; i++ {
							col := pal.TextMuted
							fw := 400
							if i == activeLyric {
								col = pal.Accent
								fw = 600
							}
							ui.Text(c, st.Lyrics[i].Text).FontSize(13).FontWeight(fw).TextColor(col).SingleLine()
						}
					})
				}
			})

			// Optional playlist drawer
			if st.DrawerOpen && st.Session != nil && st.Session.Queue != nil {
				items := st.Session.Queue.Items
				curIdx := st.Session.Queue.Current
				ui.Column(c).Width(260).FillHeight().Padding(12, 12).Radius(12).
					Background(pal.WashChip).Border(1, pal.Border).Gap(8).Children(func() {
					ui.Textf(c, "播放列表（%d）", len(items)).FontSize(13.5).FontWeight(600).TextColor(pal.Text)
					ui.List(c, &st.DrawerList, len(items), func(i int) {
						it := items[i]
						active := i == curIdx
						row := ui.ButtonBase(c.Key("aud-q-"+it.Ref.ID)).FillWidth().Height(36).Padding(0, 10).Radius(6).Cursor(ui.CursorPointer)
						col := pal.Text
						if active {
							row.Background(pal.Acrylic.Selection)
							col = pal.Acrylic.Accent
						} else if row.Hovered() {
							row.Background(pal.WashHover)
						}
						row.Children(func() {
							ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Textf(c, "%d.", i+1).FontSize(11).TextColor(col).FontFeatures("tnum")
								ui.Text(c, it.Title).FontSize(12.5).TextColor(col).SingleLine().Grow(1).MinWidth(0)
							})
						})
						if row.Clicked() && st.OnJumpQueue != nil {
							st.OnJumpQueue(i)
						}
					}).Grow(1).FillWidth()
				})
			}
		})

		// Top bar
		bar := c.TitleBar()
		leftPad := max(float32(16), bar.Left+12)
		rightPad := max(float32(16), bar.Right+12)
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(theme.TitleBarHeight + 6).
			PassThrough().Material(glass.ScrollEdge{})
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(theme.TitleBarHeight+6).
			Padding(4, rightPad, 0, leftPad).AlignItems(ui.Center).Gap(10).DragWindow().Children(func() {
			if st.OnBack != nil {
				bb := ui.ButtonBase(c.Key("audio-back")).Height(30).Padding(0, 10).Radius(7).Cursor(ui.CursorPointer)
				bb.Background(bb.AnimateColor("bg", theme.FilledSurface(pal, bb.Hovered()),
					ui.Animation{Duration: theme.HoverAnimDuration}))
				bb.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
						ui.Icon(c, theme.IconBack).Size(15, 15).TextColor(pal.Text)
						ui.Text(c, "返回").FontSize(12.5).TextColor(pal.Text)
					})
				})
				if bb.Clicked() {
					st.OnBack()
				}
			}
			ui.Text(c, "音频播放").FontSize(15).FontWeight(600).TextColor(pal.Text)
		})
	})
}

func formatClock(sec float64) string {
	s := int(sec)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}
