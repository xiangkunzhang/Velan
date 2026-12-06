package list

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/infra/imageloader"
	"github.com/xiangkunzhang/Velan/internal/provider/local"
)

// FileBrowserState holds UI state for the local/folder file browser page.
type FileBrowserState struct {
	CurrentDir string
	Items      []core.Item
	DirMeta    *local.NFOInfo
	ViewMode   string // "list" | "photos"
	Loading    bool
	Err        string
	ListState  ui.ListState
	PhotoGrid  ui.GridState

	// Bookmarks are pinned directories listed in the left pane.
	Bookmarks []string
	// Queue is the lightweight temporary playback queue shown in the
	// right pane. Its entries are core.Items so that they survive frames.
	Queue []core.Item
	// ShowQueue toggles the right queue pane.
	ShowQueue bool
	// PathInput backs the "jump to directory" field.
	PathInput string
}

// HasBookmark reports whether dir is already pinned.
func (s *FileBrowserState) HasBookmark(dir string) bool {
	if dir == "" {
		return false
	}
	for _, b := range s.Bookmarks {
		if b == dir {
			return true
		}
	}
	return false
}

// PinBookmark adds dir to the bookmarks and reports whether it was added.
// Pinning the same directory twice is a no-op, so the bookmark rows keep
// one stable widget key each.
func (s *FileBrowserState) PinBookmark(dir string) bool {
	if dir == "" || s.HasBookmark(dir) {
		return false
	}
	s.Bookmarks = append(s.Bookmarks, dir)
	return true
}

// UnpinBookmark drops dir from the bookmarks and reports whether it was there.
func (s *FileBrowserState) UnpinBookmark(dir string) bool {
	for i, b := range s.Bookmarks {
		if b == dir {
			s.Bookmarks = append(s.Bookmarks[:i], s.Bookmarks[i+1:]...)
			return true
		}
	}
	return false
}

// AddToQueue appends item to the temporary queue. A file already in the queue
// is not added twice: the queue rows are keyed by the item identity, and two
// rows sharing one key would make MyGo's tester abort.
func (s *FileBrowserState) AddToQueue(item core.Item) bool {
	for _, q := range s.Queue {
		if q.Ref == item.Ref {
			return false
		}
	}
	s.Queue = append(s.Queue, item)
	return true
}

// RemoveFromQueue drops the entry with the given identity and reports whether
// it was there.
func (s *FileBrowserState) RemoveFromQueue(ref core.ItemRef) bool {
	for i, q := range s.Queue {
		if q.Ref == ref {
			s.Queue = append(s.Queue[:i], s.Queue[i+1:]...)
			return true
		}
	}
	return false
}

// FileBrowserActions connects FileBrowserPage to the app shell.
type FileBrowserActions struct {
	Images             *imageloader.Loader
	OnOpenFolderDialog func()
	OnOpenFileDialog   func()
	OnNavigateDir      func(dir string)
	OnPlayFile         func(item core.Item)
	// OnSaveBookmarks persists the pinned directories.
	OnSaveBookmarks func(bookmarks []string)
	// OnConvertToLib turns the current directory into a local media library.
	OnConvertToLib func(dir string)
}

// FileBrowserPage renders a directory/file browser with breadcrumb navigation,
// optional offline NFO metadata banner, and photo wall view. The left pane
// holds the pinned bookmarks, the right pane the temporary playback queue.
func FileBrowserPage(c *ui.Context, st *FileBrowserState, act FileBrowserActions) {
	t := c.Theme()
	pal := theme.ResolvePalette(t, "")
	if st.ViewMode == "" {
		st.ViewMode = "list"
	}
	Shell(c, "本地目录", 38,
		func() {
			modeLbl := "照片墙"
			if st.ViewMode == "photos" {
				modeLbl = "文件列表"
			}
			if theme.SecondaryButton(c, "fb-view-mode", pal, nil, modeLbl) {
				if st.ViewMode == "photos" {
					st.ViewMode = "list"
				} else {
					st.ViewMode = "photos"
				}
			}
			if theme.SecondaryButton(c, "fb-open-file", pal, nil, "打开文件…") && act.OnOpenFileDialog != nil {
				act.OnOpenFileDialog()
			}
			if theme.SecondaryButton(c, "fb-open-dir", pal, nil, "选择文件夹…") && act.OnOpenFolderDialog != nil {
				act.OnOpenFolderDialog()
			}
		},
		func() {
			parent := filepath.Dir(st.CurrentDir)
			canUp := st.CurrentDir != "" && parent != st.CurrentDir
			if theme.SecondaryButtonState(c, "fb-up", pal, nil, "上级目录", !canUp) &&
				canUp && act.OnNavigateDir != nil {
				act.OnNavigateDir(parent)
			}
			placeholder := st.CurrentDir
			if placeholder == "" {
				placeholder = "输入目录路径后回车"
			}
			path := ui.TextInput(c.Key("fb-path"), &st.PathInput).Background(pal.WashChip).Border(1, pal.Border).
				Placeholder(placeholder).Grow(1).MinWidth(0).
				Background(pal.WashChip).Border(1, pal.Border).
				TextColor(t.Text).FontSize(12.5)
			if path.Submitted() {
				target := st.PathInput
				if target != "" && act.OnNavigateDir != nil {
					act.OnNavigateDir(target)
				}
			}
			if theme.AccentButton(c, "fb-to-lib", pal, nil, "转为本地媒体库").Clicked() &&
				act.OnConvertToLib != nil && st.CurrentDir != "" {
				act.OnConvertToLib(st.CurrentDir)
			}
			qLabel := "收起队列"
			if !st.ShowQueue {
				qLabel = "播放队列"
			}
			if theme.SecondaryButton(c, "fb-toggle-q", pal, nil, qLabel) {
				st.ShowQueue = !st.ShowQueue
			}
		},
		func() {
			ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
				fileBrowserBookmarks(c, st, act, pal)
				ui.Box(c).Width(1).Background(pal.Border)
				fileBrowserCenter(c, st, act, pal)
				if st.ShowQueue {
					ui.Box(c).Width(1).Background(pal.Border)
					fileBrowserQueue(c, st, act, pal)
				}
			})
		},
	)
}

// fileBrowserBookmarks renders the left pane: the pinned directories and the
// button that pins the current one.
func fileBrowserBookmarks(c *ui.Context, st *FileBrowserState, act FileBrowserActions, pal theme.Palette) {
	ui.Box(c).Width(196).Shrink(0).Padding(14, 10).Gap(8).Children(func() {
		ui.Text(c, "快捷书签").FontSize(12).FontWeight(600).TextColor(pal.TextMuted)
		if theme.AccentButton(c, "fb-pin", pal, nil, "+ 固定当前目录").FillWidth().Clicked() {
			if st.PinBookmark(st.CurrentDir) && act.OnSaveBookmarks != nil {
				act.OnSaveBookmarks(st.Bookmarks)
			}
		}
		if len(st.Bookmarks) == 0 {
			ui.Text(c, "固定常用目录，之后一键回到。").FontSize(11.5).TextColor(pal.TextMuted)
		}
		for _, bm := range st.Bookmarks {
			label := filepath.Base(bm)
			if label == "" || label == "." {
				label = bm
			}
			row := ui.Row(c.Key("fb-bm-" + bm)).FillWidth().Padding(6, 8).Radius(6).
				AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			if bm == st.CurrentDir {
				row = row.Background(pal.Acrylic.Selection)
			}
			if row.Clicked() && act.OnNavigateDir != nil {
				act.OnNavigateDir(bm)
			}
			row.Children(func() {
				ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(pal.Accent).Shrink(0)
				ui.Text(c, label).FontSize(12.5).TextColor(pal.TextBody).MaxLines(1).Grow(1).MinWidth(0)
			})
		}
	})
}

// fileBrowserQueue renders the right pane: the temporary playback queue.
func fileBrowserQueue(c *ui.Context, st *FileBrowserState, act FileBrowserActions, pal theme.Palette) {
	ui.Box(c).Width(220).Shrink(0).Padding(14, 10).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "临时播放队列").FontSize(12).FontWeight(600).TextColor(pal.TextMuted)
			ui.Box(c).Grow(1)
			if len(st.Queue) > 0 {
				if theme.SecondaryButton(c, "fb-q-clear", pal, nil, "清空") {
					st.Queue = nil
				}
			}
		})
		if len(st.Queue) == 0 {
			ui.Text(c, "点击文件右侧「+ 队列」加入轻量播单。").FontSize(11.5).TextColor(pal.TextMuted)
		}
		for _, q := range st.Queue {
			qid := queueKey(q)
			row := ui.Row(c.Key("fb-q-" + qid)).FillWidth().Padding(6, 8).Radius(6).
				Background(pal.WashChip).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			if row.Clicked() && act.OnPlayFile != nil {
				act.OnPlayFile(q)
			}
			row.Children(func() {
				ui.Text(c, q.Title).FontSize(12).TextColor(pal.TextBody).MaxLines(1).Grow(1).MinWidth(0)
				if theme.SecondaryButton(c, "fb-qrm-"+qid, pal, nil, "移除") {
					st.RemoveFromQueue(q.Ref)
				}
			})
		}
	})
}

// queueKey is the stable identity of a queue entry: the source and the item
// id, never the position in the slice.
func queueKey(it core.Item) string {
	return it.Ref.Source + "-" + it.Ref.ID
}

// fileBrowserCenter renders the directory listing: metadata banner, photo
// wall or file list.
func fileBrowserCenter(c *ui.Context, st *FileBrowserState, act FileBrowserActions, pal theme.Palette) {
	t := c.Theme()
	topPad := float32(12)
	switch {
	case st.Loading && len(st.Items) == 0:
		ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Children(func() {
			ui.Spinner(c).FontSize(22).Label("正在读取目录")
		})
	case st.Err != "":
		ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Gap(8).Children(func() {
			ui.Text(c, "无法打开目录").FontSize(15).FontWeight(600)
			ui.Text(c, st.Err).FontSize(12).TextColor(t.TextMuted)
		})
	case len(st.Items) == 0:
		ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Gap(10).Children(func() {
			ui.Text(c, "当前目录没有可播放或查看的媒体文件").FontSize(14).TextColor(t.TextMuted)
			if theme.SecondaryButton(c, "fb-empty-open", pal, nil, "打开媒体文件…") && act.OnOpenFileDialog != nil {
				act.OnOpenFileDialog()
			}
		})
	default:
		if st.ViewMode == "photos" {
			var photos []core.Item
			for _, it := range st.Items {
				if it.Ref.Kind == core.KindImage {
					photos = append(photos, it)
				}
			}
			if len(photos) == 0 {
				ui.Column(c).Fill().Padding(topPad, 24, 24, 24).Center().Gap(8).Children(func() {
					ui.Icon(c, theme.IconImage).Size(36, 36).TextColor(pal.TextMuted.Alpha(0.55))
					ui.Text(c, "当前目录暂无图片").FontSize(14).TextColor(pal.TextMuted)
				})
				return
			}
			ui.GridView(c, &st.PhotoGrid, len(photos), float32(160), float32(190), func(i int) {
				it := photos[i]
				card := ui.ButtonBase(c.Key("fb-ph-" + it.Ref.ID)).Fill().Radius(10).Cursor(ui.CursorPointer)
				card.Children(func() {
					ui.Column(c).Fill().Gap(5).Children(func() {
						ui.Box(c).FillWidth().Grow(1).MinHeight(0).Radius(10).Clip().
							Background(pal.WashChip).Children(func() {
							if act.Images != nil {
								if bmp, alpha := act.Images.Get(c, it.Ref.ID); bmp != nil {
									ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
									return
								}
							}
							ui.Box(c).Fill().Center().Children(func() {
								ui.Icon(c, theme.IconImage).Size(28, 28).TextColor(pal.TextMuted.Alpha(0.5))
							})
						})
						ui.Text(c, it.Title).FontSize(11.5).TextColor(pal.Text).SingleLine()
					})
				})
				if card.Clicked() && act.OnPlayFile != nil {
					act.OnPlayFile(it)
				}
			}).Fill().Padding(topPad, 20, 24, 20).ScrollbarInsets(topPad, 0, 0, 0)
			return
		}

		ui.Column(c).Fill().Padding(topPad, 20, 24, 20).Gap(12).Children(func() {
			if st.DirMeta != nil && (st.DirMeta.Poster != "" || st.DirMeta.Plot != "") {
				ui.Row(c).FillWidth().Padding(12, 14).Radius(12).
					Border(1, pal.Border).Gap(14).AlignItems(ui.Start).Children(func() {
					if st.DirMeta.Poster != "" && act.Images != nil {
						ui.Box(c).Size(66, 92).Shrink(0).Radius(8).Clip().Background(pal.WashHover).Children(func() {
							if bmp, alpha := act.Images.Get(c, st.DirMeta.Poster); bmp != nil {
								ui.Image(c, bmp).Fill().Fit(ui.Cover).Opacity(alpha)
							}
						})
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						title := st.DirMeta.Title
						if st.DirMeta.Year > 0 {
							title = fmt.Sprintf("%s (%d)", title, st.DirMeta.Year)
						}
						if st.DirMeta.Rating > 0 {
							title = fmt.Sprintf("%s · ★ %.1f", title, st.DirMeta.Rating)
						}
						ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(pal.Text).SingleLine()
						if st.DirMeta.Plot != "" {
							ui.Text(c, st.DirMeta.Plot).FontSize(12).TextColor(pal.TextBody).MaxLines(3)
						}
					})
				})
			}

			ui.List(c, &st.ListState, len(st.Items), func(i int) {
				it := st.Items[i]
				row := ui.ButtonBase(c.Key(it.Ref.ID)).FillWidth().Height(40).
					Padding(0, 14).Radius(8).Cursor(ui.CursorPointer)
				if row.Hovered() {
					row.Background(t.Text.Alpha(0.06))
				}
				row.Children(func() {
					ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
						ic := theme.IconFilm
						icColor := t.Accent
						switch it.Ref.Kind {
						case core.KindFolder:
							ic = theme.IconFolder
							icColor = t.TextMuted
						case core.KindAudio:
							ic = theme.IconMusic
						case core.KindImage:
							ic = theme.IconImage
						}
						ui.Icon(c, ic).Size(16, 16).TextColor(icColor).Shrink(0)
						ui.Text(c, it.Title).FontSize(13.5).SingleLine().Grow(1).MinWidth(0)
						ui.Text(c, it.Subtitle).FontSize(12).TextColor(t.TextMuted).FontFeatures("tnum").Shrink(0)
						if it.Ref.Kind != core.KindFolder {
							if theme.SecondaryButton(c, "fb-qadd-"+it.Ref.ID, pal, nil, "+ 队列") {
								st.AddToQueue(it)
							}
						}
					})
				})
				if row.Clicked() {
					if it.Ref.Kind == core.KindFolder {
						if act.OnNavigateDir != nil {
							act.OnNavigateDir(it.Ref.ID)
						}
					} else if act.OnPlayFile != nil {
						act.OnPlayFile(it)
					}
				}
			}).Grow(1).FillWidth()
		})
	}
}
