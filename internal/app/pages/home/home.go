// Package home implements Velan's Launchpad & Source Matrix home page.
package home

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// Actions wires callbacks from the Home Launchpad to the app shell.
type Actions struct {
	OnOpenFile     func()
	OnOpenFolder   func()
	OnPlayURL      func(rawURL, referer, userAgent, cookie string)
	OnAddSource    func()
	OnProbeSources func()
	OnOpenSource   func(card core.SourceCard)
}

// State holds transient UI state for the Home page.
type State struct {
	ShowURLPanel bool
	URLInput     string
	RefererInput string
	UAInput      string
	CookieInput  string
	Probing      bool
}

// View renders the Home Launchpad (4 quick-launch cards) and Source Matrix.
func View(c *ui.Context, pal theme.Palette, st *State, sources []core.SourceCard, act Actions) {
	ui.Scroll(c).Fill().Padding(20, 24).Gap(20).Children(func() {
		// Upper zone: Quick-launch action bar (4 equal-width cards).
		ui.Text(c, "极速起播").FontSize(15).FontWeight(600).TextColor(pal.Text)
		ui.Row(c).FillWidth().Gap(theme.CardGap).Children(func() {
			quickCard(c, pal, "qc-file", "打开文件", "拖放或选择视频/音频/M3U", theme.IconFilm, act.OnOpenFile)
			quickCard(c, pal, "qc-folder", "打开文件夹", "浏览目录或连续播放", theme.IconFolder, act.OnOpenFolder)
			quickCard(c, pal, "qc-url", "粘贴网络 URL", "支持自定义 Referer / UA / Cookie", theme.IconGlobe, func() {
				st.ShowURLPanel = !st.ShowURLPanel
			})
			quickCard(c, pal, "qc-add", "添加媒体源", "本地库 / Emby / fnOS / Alist / IPTV", theme.IconServer, act.OnAddSource)
		})

		// Expandable custom-header URL panel.
		if st.ShowURLPanel {
			renderURLPanel(c, pal, st, act)
		}

		// Lower zone: Source Matrix with non-blocking health indicator dots.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "已接入媒体源矩阵").FontSize(15).FontWeight(600).TextColor(pal.Text)
			ui.Box(c).Grow(1)
			probeLabel := "刷新状态"
			if st.Probing {
				probeLabel = "探测中..."
			}
			if ui.Button(c.Key("home-probe"), probeLabel).
				Height(28).
				Padding(0, 12).
				Radius(theme.ControlRadius).
				Background(pal.Surface).
				TextColor(pal.TextBody).
				FontSize(12).
				Clicked() && act.OnProbeSources != nil {
				act.OnProbeSources()
			}
		})

		if len(sources) == 0 {
			ui.Box(c).
				FillWidth().
				Padding(28, 24).
				Radius(theme.CardRadius).
				Background(pal.Surface).
				Border(1, pal.Border).
				Center().
				Gap(8).
				Children(func() {
					ui.Text(c, "尚未接入媒体源").FontSize(14).FontWeight(600).TextColor(pal.Text)
					ui.Text(c, "点击上方「添加媒体源」接入本地影视库、Emby/Jellyfin/fnOS/Alist/WebDAV 或 IPTV 订阅。").
						FontSize(12.5).TextColor(pal.TextMuted)
				})
			return
		}

		// Render source cards in rows of 3.
		for i := 0; i < len(sources); i += 3 {
			end := i + 3
			if end > len(sources) {
				end = len(sources)
			}
			ui.Row(c).FillWidth().Gap(theme.CardGap).Children(func() {
				for _, card := range sources[i:end] {
					renderSourceCard(c, pal, card, act.OnOpenSource)
				}
				for pad := end - i; pad < 3; pad++ {
					ui.Box(c).Grow(1)
				}
			})
		}
	})
}

func quickCard(c *ui.Context, pal theme.Palette, key, title, desc string, icon *ui.SVG, onClick func()) {
	box := ui.Box(c.Key(key)).
		Grow(1).
		Padding(14, 16).
		Radius(theme.CardRadius).
		Background(pal.Surface).
		Border(1, pal.Border).
		Gap(6).
		Cursor(ui.CursorPointer)
	if box.Clicked() && onClick != nil {
		onClick()
	}
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(16, 16).TextColor(pal.Accent)
			}
			ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(pal.Text)
		})
		ui.Text(c, desc).FontSize(11.5).TextColor(pal.TextMuted).MaxLines(1)
	})
}

func renderURLPanel(c *ui.Context, pal theme.Palette, st *State, act Actions) {
	ui.Box(c.Key("home-url-panel")).
		FillWidth().
		Padding(16, 16).
		Radius(theme.CardRadius).
		Background(pal.Surface).
		Border(1, pal.Border).
		Gap(10).
		Children(func() {
			ui.TextInput(c.Key("home-url-in"), &st.URLInput).
				FillWidth().
				Placeholder("输入媒体流 URL (http/https/rtmp/m3u8)...").
				TextColor(pal.Text).
				FontSize(13)
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				ui.TextInput(c.Key("home-ref-in"), &st.RefererInput).
					Grow(1).Placeholder("可选 Referer").TextColor(pal.Text).FontSize(12)
				ui.TextInput(c.Key("home-ua-in"), &st.UAInput).
					Grow(1).Placeholder("可选 User-Agent").TextColor(pal.Text).FontSize(12)
				ui.TextInput(c.Key("home-ck-in"), &st.CookieInput).
					Grow(1).Placeholder("可选 Cookie").TextColor(pal.Text).FontSize(12)
			})
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				ui.Box(c).Grow(1)
				if ui.Button(c.Key("home-url-cancel"), "收起").
					Height(30).Padding(0, 14).Radius(theme.ControlRadius).
					Background(pal.SurfaceHover).TextColor(pal.TextBody).Clicked() {
					st.ShowURLPanel = false
				}
				if ui.Button(c.Key("home-url-go"), "立即播放").
					Height(30).Padding(0, 16).Radius(theme.ControlRadius).
					Background(pal.Accent).TextColor(pal.AccentText).Clicked() && act.OnPlayURL != nil {
					act.OnPlayURL(st.URLInput, st.RefererInput, st.UAInput, st.CookieInput)
				}
			})
		})
}

func renderSourceCard(c *ui.Context, pal theme.Palette, card core.SourceCard, onOpen func(core.SourceCard)) {
	dotColor := pal.TextMuted
	statusText := "未检测"
	switch card.Status {
	case core.HealthProbing:
		dotColor = pal.StatusWarn
		statusText = "探测中"
	case core.HealthOnline:
		dotColor = pal.StatusOnline
		statusText = fmt.Sprintf("%dms", card.LatencyMs)
	case core.HealthWarn:
		dotColor = pal.StatusWarn
		statusText = fmt.Sprintf("弱网 %dms", card.LatencyMs)
	case core.HealthOffline:
		dotColor = pal.StatusError
		statusText = "离线 · 点击修复"
	}

	box := ui.Box(c.Key("src-" + card.ID)).
		Grow(1).
		Padding(14, 16).
		Radius(theme.CardRadius).
		Background(pal.Surface).
		Border(1, pal.Border).
		Gap(8).
		Cursor(ui.CursorPointer)
	if box.Clicked() && onOpen != nil {
		onOpen(card)
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, card.Name).FontSize(14).FontWeight(600).TextColor(pal.Text).MaxLines(1)
			ui.Box(c).Grow(1)
			ui.Box(c).Size(7, 7).Radius(4).Background(dotColor)
			ui.Text(c, statusText).FontSize(11).TextColor(pal.TextMuted)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Padding(2, 6).Radius(6).Background(pal.SurfaceHover).Children(func() {
				ui.Text(c, string(card.Category)).FontSize(10.5).TextColor(pal.Accent)
			})
			ui.Text(c, card.Endpoint).FontSize(11.5).TextColor(pal.TextMuted).MaxLines(1)
		})
	})
}
