package shell

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/app/theme"
)

// SafeAreaMetrics holds the resolved top-bar and window-control clearances for
// the current desktop platform.
type SafeAreaMetrics struct {
	TopHeight     float32
	LeftReserved  float32
	RightReserved float32
}

// TitleBarStyleForOS returns the mygo TitleBarStyle suited to the host OS.
func TitleBarStyleForOS(goos string) mygo.TitleBarStyle {
	switch goos {
	case "darwin":
		return mygo.TitleBarHiddenInset
	case "windows", "linux":
		return mygo.TitleBarHidden
	default:
		return mygo.TitleBarDefault
	}
}

// ResolveSafeArea computes platform-safe title bar padding from mygo's
// reported TitleBar metrics and desktop OS conventions.
func ResolveSafeArea(goos string, tb ui.TitleBar) SafeAreaMetrics {
	h := tb.Height
	if h < theme.TitleBarHeight {
		h = theme.TitleBarHeight
	}
	left := tb.Left
	right := tb.Right

	switch goos {
	case "darwin":
		if left < theme.MacTrafficLightWidth {
			left = theme.MacTrafficLightWidth
		}
	case "windows":
		if right < theme.WinCaptionButtonsWidth {
			right = theme.WinCaptionButtonsWidth
		}
	case "linux":
		// GTK headerbars may place controls on either side; respect tb.Left/tb.Right.
	}

	return SafeAreaMetrics{
		TopHeight:     h,
		LeftReserved:  left,
		RightReserved: right,
	}
}

func currentSafeArea(c *ui.Context) SafeAreaMetrics {
	return ResolveSafeArea(runtime.GOOS, c.TitleBar())
}

func primaryShortcutMod() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Super
	}
	return ui.Ctrl
}

func shortcutHintLabel() string {
	if runtime.GOOS == "darwin" {
		return "⌘K"
	}
	return "Ctrl+K"
}
