package shell

import (
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/player"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
	"github.com/xiangkunzhang/Velan/internal/core"
)

// PlayerHostMode identifies where the active playback surface is currently hosted.
type PlayerHostMode int

const (
	HostNone PlayerHostMode = iota
	HostEmbedded
	HostStandaloneFull
	HostMini
)

func (a *App) activePlayerWindow() *mygo.Window {
	if (a.hostMode == HostStandaloneFull || a.hostMode == HostMini) && a.playerWin != nil && !a.playerWin.IsDestroyed() {
		return a.playerWin
	}
	return a.win
}

func (a *App) activePlayerProfile() player.PlayerProfile {
	switch {
	case a.isIPTVPlayback():
		return a.iptvProfile
	case a.isOnlinePlayback():
		return a.seriesProfile
	default:
		return a.vodProfile
	}
}

func (a *App) miniWindowSize() (int, int) {
	vw := a.playerState.Snap.VideoWidth
	vh := a.playerState.Snap.VideoHeight
	if vh > vw && vh > 0 {
		return 300, 520
	}
	return 480, 270
}

func (a *App) playerWindowView(c *ui.Context) {
	if a.hostMode == HostMini {
		c.Root().Background(ui.Transparent)
		player.MiniStage(c, &a.playerState, a.surf)
		return
	}
	c.Root().Background(ui.Transparent)
	player.Stage(c, &a.playerState, a.activePlayerProfile(), a.surf, 0)
}

func (a *App) ensurePlayerWindow(mode PlayerHostMode) {
	w, h := 1120, 660
	minW, minH := 800, 500
	pin := a.playerState.AlwaysOnTop
	if mode == HostMini {
		w, h = a.miniWindowSize()
		minW, minH = 260, 180
		pin = true
	}

	created := false
	if a.playerWin == nil || a.playerWin.IsDestroyed() {
		if a.win == nil {
			// Headless test mode: no OS windows created.
			return
		}
		created = true
		pw := mygo.NewWindow(mygo.WindowOptions{
			Title:           "Velan 播放",
			Width:           w,
			Height:          h,
			MinWidth:        minW,
			MinHeight:       minH,
			AlwaysOnTop:     pin,
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  theme.TitleBarHeight,
			Transparent:     runtime.GOOS == "windows",
			BackgroundColor: "#000000",
			Content:         ui.View(a.playerWindowView),
		})
		pw.OnEnterFullScreen(func() {
			a.update(func() { a.playerState.Fullscreen = true })
		})
		pw.OnLeaveFullScreen(func() {
			a.update(func() { a.playerState.Fullscreen = false })
		})
		pw.OnClose(func(*mygo.CloseEvent) {
			if a.miniClosingProgrammatic {
				return
			}
			// Reclaim the native surface before AppKit/Win32 tears down playerWin.
			if a.surf != nil && a.win != nil && !a.win.IsDestroyed() {
				_ = a.surf.Reparent(a.win.NativeHandle())
				a.surf.Show(false)
			}
			a.playerWin = nil
			a.leavePlayerCleanup()
		})
		a.playerWin = pw
	}

	if created || a.hostMode != mode {
		a.playerWin.SetMinimumSize(minW, minH)
		a.playerWin.SetSize(w, h)
		a.playerWin.SetAlwaysOnTop(pin)
		a.playerWin.Show()
		if mode == HostStandaloneFull && !a.playerState.Fullscreen {
			a.playerWin.Focus()
		}
	}
}

func (a *App) closePlayerWindowProgrammatic() {
	if a.playerWin == nil || a.playerWin.IsDestroyed() {
		a.playerWin = nil
		return
	}
	if a.surf != nil && a.win != nil && !a.win.IsDestroyed() {
		_ = a.surf.Reparent(a.win.NativeHandle())
	}
	a.miniClosingProgrammatic = true
	a.playerWin.Close()
	a.miniClosingProgrammatic = false
	a.playerWin = nil
}

// activatePlayerHost positions the playback surface in either the main window
// (single mode) or an independent player window (multi mode), preserving
// existing fullscreen / resized / mini window state during episode transitions.
func (a *App) activatePlayerHost(nextItem core.Item, keepMiniIfActive bool) {
	a.playerState.WindowMode = a.settings.WindowMode()
	if keepMiniIfActive && a.hostMode == HostMini && (a.win == nil || (a.playerWin != nil && !a.playerWin.IsDestroyed())) {
		a.onPlayer = true
		a.playerState.IsMini = true
		return
	}

	if nextItem.Ref.Kind == core.KindAudio {
		if a.surf != nil {
			a.surf.Show(false)
		}
		if a.playerWin != nil && !a.playerWin.IsDestroyed() {
			a.closePlayerWindowProgrammatic()
		}
		a.hostMode = HostEmbedded
		a.playerState.IsMini = false
		a.onPlayer = true
		if a.router.Path() != RoutePlayer {
			a.router.Push(RoutePlayer)
		}
		return
	}

	if a.settings.WindowMode() == "multi" && a.win != nil && !a.win.IsDestroyed() {
		if a.hostMode == HostEmbedded && a.router.Path() == RoutePlayer {
			a.goHome()
		}
		alreadyFull := a.hostMode == HostStandaloneFull && a.playerWin != nil && !a.playerWin.IsDestroyed()
		a.ensurePlayerWindow(HostStandaloneFull)
		if !alreadyFull && a.surf != nil && a.playerWin != nil {
			_ = a.surf.Reparent(a.playerWin.NativeHandle())
			a.surf.Show(true)
		}
		if !a.autoAdvancing && a.playerWin != nil && !a.playerWin.IsDestroyed() {
			a.playerWin.Show()
			a.playerWin.Focus()
		}
		a.hostMode = HostStandaloneFull
		a.playerState.IsMini = false
		a.onPlayer = true
		if !alreadyFull && strings.HasPrefix(nextItem.Ref.Source, "online:") {
			a.playerState.DrawerOpen = true
		}
		return
	}

	// Single-window mode: host inside main window /play.
	if a.hostMode == HostMini || a.hostMode == HostStandaloneFull {
		a.closePlayerWindowProgrammatic()
	}
	wasEmbedded := a.hostMode == HostEmbedded
	a.hostMode = HostEmbedded
	a.playerState.IsMini = false
	a.onPlayer = true
	if !wasEmbedded && a.surf != nil && a.win != nil && !a.win.IsDestroyed() {
		_ = a.surf.Reparent(a.win.NativeHandle())
	}
	if a.router.Path() != RoutePlayer {
		a.router.Push(RoutePlayer)
	}
}

// enterMiniFromEmbedded detaches playback into an always-on-top mini window
// while returning the main window to the browse page without interrupting playback.
func (a *App) enterMiniFromEmbedded() {
	if a.hostMode != HostEmbedded {
		return
	}
	a.hostMode = HostMini
	a.playerState.IsMini = true
	a.playerState.DrawerOpen = false
	a.playerState.ActiveMenu = ""
	a.onPlayer = true

	if a.win != nil && !a.win.IsDestroyed() {
		a.ensurePlayerWindow(HostMini)
		if a.surf != nil && a.playerWin != nil {
			_ = a.surf.Reparent(a.playerWin.NativeHandle())
			a.surf.Show(true)
		}
	}
	a.goHome()
}

// toggleMiniMode switches between full player and compact always-on-top mini window.
func (a *App) toggleMiniMode() {
	switch a.hostMode {
	case HostEmbedded:
		a.enterMiniFromEmbedded()

	case HostStandaloneFull:
		a.savedFullPin = a.playerState.AlwaysOnTop
		if a.playerWin != nil && !a.playerWin.IsDestroyed() {
			if a.playerState.Fullscreen {
				a.playerState.Fullscreen = false
				a.playerWin.SetFullScreen(false)
			}
			a.savedFullBounds = a.playerWin.Bounds()
			a.hasSavedFullBounds = true
			w, h := a.miniWindowSize()
			a.playerWin.SetMinimumSize(260, 180)
			a.playerWin.SetSize(w, h)
			a.playerWin.SetAlwaysOnTop(true)
			a.playerWin.Invalidate()
		}
		a.hostMode = HostMini
		a.playerState.IsMini = true
		a.playerState.AlwaysOnTop = true
		a.playerState.DrawerOpen = false
		a.playerState.ActiveMenu = ""

	case HostMini:
		if a.settings.WindowMode() == "multi" {
			a.hostMode = HostStandaloneFull
			a.playerState.IsMini = false
			a.playerState.AlwaysOnTop = a.savedFullPin
			if a.isOnlinePlayback() {
				a.playerState.DrawerOpen = true
			}
			if a.playerWin != nil && !a.playerWin.IsDestroyed() {
				a.playerWin.SetMinimumSize(800, 500)
				if a.hasSavedFullBounds && a.savedFullBounds.Width >= 600 && a.savedFullBounds.Height >= 400 {
					a.playerWin.SetBounds(a.savedFullBounds)
				} else {
					a.playerWin.SetSize(1120, 660)
				}
				a.playerWin.SetAlwaysOnTop(a.savedFullPin)
				a.playerWin.Focus()
				a.playerWin.Invalidate()
			}
			return
		}
		// Single-window mode: restore playback into main window.
		a.closePlayerWindowProgrammatic()
		a.hostMode = HostEmbedded
		a.playerState.IsMini = false
		a.playerState.AlwaysOnTop = a.savedFullPin
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.SetAlwaysOnTop(a.savedFullPin)
			a.win.Show()
			a.win.Focus()
		}
		if a.router.Path() != RoutePlayer {
			a.router.Push(RoutePlayer)
		}
	}
}

// togglePlayerWindowMode switches between single-window and multi-window modes
// and immediately migrates the active player if needed.
func (a *App) togglePlayerWindowMode() {
	if a.settings.WindowMode() == "multi" {
		a.settings.PlayerWindowMode = "single"
	} else {
		a.settings.PlayerWindowMode = "multi"
	}
	if a.settingsStore != nil {
		a.settingsStore.Put(a.settings)
	}
	a.playerState.WindowMode = a.settings.WindowMode()

	switch {
	case a.settings.WindowMode() == "multi" && a.hostMode == HostEmbedded:
		if a.win != nil && !a.win.IsDestroyed() {
			a.ensurePlayerWindow(HostStandaloneFull)
			if a.surf != nil && a.playerWin != nil {
				_ = a.surf.Reparent(a.playerWin.NativeHandle())
				a.surf.Show(true)
			}
		}
		a.hostMode = HostStandaloneFull
		a.playerState.IsMini = false
		if a.isOnlinePlayback() {
			a.playerState.DrawerOpen = true
		}
		a.goHome()
		a.playerState.ShowOSD(time.Now(), "已切换至多窗口模式")

	case a.settings.WindowMode() == "single" && a.hostMode == HostStandaloneFull:
		a.closePlayerWindowProgrammatic()
		a.hostMode = HostEmbedded
		a.playerState.IsMini = false
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Show()
			a.win.Focus()
		}
		if a.router.Path() != RoutePlayer {
			a.router.Push(RoutePlayer)
		}
		a.playerState.ShowOSD(time.Now(), "已切换至单窗口模式")

	default:
		msg := "已切换至单窗口模式"
		if a.settings.WindowMode() == "multi" {
			msg = "已切换至多窗口模式"
		}
		a.playerState.ShowOSD(time.Now(), msg)
	}
}
