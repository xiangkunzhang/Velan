// Package folder implements the Local Folder browser, quick bookmarks, and
// lightweight temporary playlist queue.
package folder

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
)

// Entry represents a file or subdirectory in the current directory.
type Entry struct {
	Name  string
	Path  string
	IsDir bool
	Size  int64
}

// Actions wires folder page actions to the shell.
type Actions struct {
	OnPlayFile      func(path string)
	OnConvertToLib  func(dirPath string)
	OnSaveBookmarks func(bookmarks []string)
}

// State holds the folder browser, bookmarks, and lightweight queue state.
type State struct {
	CurrentDir string
	Bookmarks  []string
	Entries    []Entry
	Queue      []Entry
	ShowQueue  bool
	PathInput  string
	ErrMsg     string
}

// NewState initializes a folder browser at startDir (defaulting to user home).
func NewState(startDir string, bookmarks []string) State {
	if startDir == "" {
		if h, err := os.UserHomeDir(); err == nil {
			startDir = h
		} else {
			startDir = "/"
		}
	}
	st := State{
		CurrentDir: startDir,
		PathInput:  startDir,
		Bookmarks:  append([]string(nil), bookmarks...),
		ShowQueue:  true,
	}
	st.LoadDir(startDir)
	return st
}

// LoadDir reads directory entries from disk, sorting directories first.
func (s *State) LoadDir(dir string) {
	clean := filepath.Clean(dir)
	ents, err := os.ReadDir(clean)
	if err != nil {
		s.ErrMsg = err.Error()
		return
	}
	s.ErrMsg = ""
	s.CurrentDir = clean
	s.PathInput = clean
	s.Entries = s.Entries[:0]
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, _ := e.Info()
		var sz int64
		if info != nil {
			sz = info.Size()
		}
		s.Entries = append(s.Entries, Entry{
			Name:  e.Name(),
			Path:  filepath.Join(clean, e.Name()),
			IsDir: e.IsDir(),
			Size:  sz,
		})
	}
	sort.Slice(s.Entries, func(i, j int) bool {
		if s.Entries[i].IsDir != s.Entries[j].IsDir {
			return s.Entries[i].IsDir
		}
		return strings.ToLower(s.Entries[i].Name) < strings.ToLower(s.Entries[j].Name)
	})
}

// View renders the 3-pane Local Folder browser: Bookmarks | File List | Temp Queue.
func View(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		// Left pane: Bookmarks
		ui.Box(c).Width(200).Shrink(0).Padding(16, 12).Gap(8).Background(pal.BgSidebar).Children(func() {
			ui.Text(c, "快捷书签").FontSize(12).FontWeight(600).TextColor(pal.TextMuted)
			if ui.Button(c.Key("fb-pin"), "+ 固定当前目录").
				FillWidth().Height(28).Radius(theme.ControlRadius).
				Background(pal.Surface).TextColor(pal.Accent).FontSize(11.5).Clicked() {
				pinned := false
				for _, b := range st.Bookmarks {
					if b == st.CurrentDir {
						pinned = true
						break
					}
				}
				if !pinned {
					st.Bookmarks = append(st.Bookmarks, st.CurrentDir)
					if act.OnSaveBookmarks != nil {
						act.OnSaveBookmarks(st.Bookmarks)
					}
				}
			}
			for _, bm := range st.Bookmarks {
				label := filepath.Base(bm)
				if label == "" || label == "." {
					label = bm
				}
				row := ui.Row(c.Key("bm-"+bm)).FillWidth().Padding(6, 8).Radius(6).
					AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				if bm == st.CurrentDir {
					row = row.Background(pal.SelectedChip)
				}
				if row.Clicked() {
					st.LoadDir(bm)
				}
				row.Children(func() {
					ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(pal.Accent)
					ui.Text(c, label).FontSize(12.5).TextColor(pal.TextBody).MaxLines(1)
				})
			}
		})

		ui.Box(c).Width(1).Background(pal.Border)

		// Center pane: Directory browser
		ui.Box(c).Grow(1).FillHeight().Padding(16, 20).Gap(12).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c.Key("fb-up"), "上级").
					Height(30).Padding(0, 10).Radius(theme.ControlRadius).
					Background(pal.Surface).TextColor(pal.TextBody).Clicked() {
					st.LoadDir(filepath.Dir(st.CurrentDir))
				}
				tf := ui.TextInput(c.Key("fb-path"), &st.PathInput).
					Grow(1).TextColor(pal.Text).FontSize(12.5)
				if tf.Submitted() {
					st.LoadDir(st.PathInput)
				}
				if ui.Button(c.Key("fb-to-lib"), "转为本地媒体库").
					Height(30).Padding(0, 12).Radius(theme.ControlRadius).
					Background(pal.Surface).TextColor(pal.Accent).FontSize(12).Clicked() && act.OnConvertToLib != nil {
					act.OnConvertToLib(st.CurrentDir)
				}
				qLabel := "收起队列"
				if !st.ShowQueue {
					qLabel = "播放队列"
				}
				if ui.Button(c.Key("fb-toggle-q"), qLabel).
					Height(30).Padding(0, 10).Radius(theme.ControlRadius).
					Background(pal.Surface).TextColor(pal.TextBody).FontSize(12).Clicked() {
					st.ShowQueue = !st.ShowQueue
				}
			})

			if st.ErrMsg != "" {
				ui.Text(c, st.ErrMsg).FontSize(12).TextColor(pal.DangerText)
			}

			ui.Scroll(c).Grow(1).FillWidth().Gap(4).Children(func() {
				for _, ent := range st.Entries {
					row := ui.Row(c.Key("ent-"+ent.Path)).
						FillWidth().Padding(8, 12).Radius(theme.ControlRadius).
						Background(pal.Surface).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
					if row.Clicked() {
						if ent.IsDir {
							st.LoadDir(ent.Path)
						} else if act.OnPlayFile != nil {
							act.OnPlayFile(ent.Path)
						}
					}
					row.Children(func() {
						ic := theme.IconFilm
						if ent.IsDir {
							ic = theme.IconFolder
						}
						ui.Icon(c, ic).Size(15, 15).TextColor(pal.Accent)
						ui.Text(c, ent.Name).FontSize(13).TextColor(pal.Text).Grow(1).MaxLines(1)
						if !ent.IsDir {
							if ui.Button(c.Key("qadd-"+ent.Path), "+ 队列").
								Height(22).Padding(0, 8).Radius(6).
								Background(pal.SurfaceHover).TextColor(pal.TextBody).FontSize(11).Clicked() {
								st.Queue = append(st.Queue, ent)
							}
						}
					})
				}
			})
		})

		// Right pane: Collapsible temporary playlist queue
		if st.ShowQueue {
			ui.Box(c).Width(1).Background(pal.Border)
			ui.Box(c).Width(220).Shrink(0).Padding(16, 12).Gap(8).Background(pal.BgSidebar).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "临时播放队列").FontSize(12).FontWeight(600).TextColor(pal.TextMuted)
					ui.Box(c).Grow(1)
					if len(st.Queue) > 0 {
						if ui.Button(c.Key("fb-q-clear"), "清空").
							Height(22).Padding(0, 6).Radius(6).
							Background(pal.Surface).TextColor(pal.TextMuted).FontSize(11).Clicked() {
							st.Queue = nil
						}
					}
				})
				if len(st.Queue) == 0 {
					ui.Text(c, "点击文件右侧「+ 队列」加入轻量播单。").FontSize(11.5).TextColor(pal.TextMuted)
				}
				for idx, q := range st.Queue {
					row := ui.Row(c.Key(q.Path)).FillWidth().Padding(6, 8).Radius(6).
						Background(pal.Surface).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
					if row.Clicked() && act.OnPlayFile != nil {
						act.OnPlayFile(q.Path)
					}
					row.Children(func() {
						ui.Text(c, string(rune('1'+idx%9))+". "+q.Name).FontSize(12).TextColor(pal.TextBody).MaxLines(1)
					})
				}
			})
		}
	})
}
