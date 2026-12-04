package theme

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	ModeSystem = "system"
	ModeLight  = "light"
	ModeDark   = "dark"
)

// Deep Sea Ripple (深海微澜) brand & status color tokens.
var (
	// Brand accents
	AccentPrimary   = ui.RGB(45, 212, 191) // #2DD4BF 青澜绿
	AccentSecondary = ui.RGB(56, 189, 248) // #38BDF8 天际蓝

	// Status indicators
	StatusOnline = ui.RGB(16, 185, 129) // #10B981 在线/正常
	StatusWarn   = ui.RGB(245, 158, 11) // #F59E0B 探测中/弱网
	StatusError  = ui.RGB(239, 68, 68)  // #EF4444 离线/凭据失效

	// Dark cinema surfaces
	DarkBgCanvas       = ui.RGB(11, 14, 20)         // #0B0E14
	DarkBgSidebar      = ui.RGB(16, 21, 31)         // #10151F
	DarkBgSurface      = ui.RGB(22, 29, 43)         // #161D2B
	DarkBgSurfaceHover = ui.RGB(30, 39, 58)         // #1E273A
	DarkBgOverlay      = ui.RGBA(11, 14, 20, 199)   // rgba(11, 14, 20, 0.78)
	DarkBorderSubtle   = ui.RGBA(255, 255, 255, 18) // rgba(255, 255, 255, 0.07)

	// Light mode surfaces
	LightBgCanvas       = ui.RGB(248, 250, 252) // #F8FAFC
	LightBgSidebar      = ui.RGB(241, 245, 249) // #F1F5F9
	LightBgSurface      = ui.RGB(255, 255, 255) // #FFFFFF
	LightBgSurfaceHover = ui.RGB(226, 232, 240) // #E2E8F0
	LightBgOverlay      = ui.RGBA(15, 23, 42, 199)
	LightBorderSubtle   = ui.RGBA(15, 23, 42, 20)
)

// MygoSource maps a persisted ThemeMode ("light" | "dark" | "system") to mygo's ThemeSource.
func MygoSource(mode string) mygo.ThemeSource {
	switch mode {
	case ModeLight:
		return mygo.ThemeLight
	case ModeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// Palette holds semantic surface, text, accent, and status tokens derived from
// the active theme mode.
type Palette struct {
	Name             string
	Dark             bool
	BgCanvas         ui.Color
	BgSidebar        ui.Color
	BgOverlay        ui.Color
	Text             ui.Color
	TextBody         ui.Color
	TextMuted        ui.Color
	TextDisabled     ui.Color
	Surface          ui.Color
	SurfaceHover     ui.Color
	SurfaceActive    ui.Color
	SurfaceDisabled  ui.Color
	Border           ui.Color
	Accent           ui.Color
	AccentSecondary  ui.Color
	AccentText       ui.Color
	StatusOnline     ui.Color
	StatusWarn       ui.Color
	StatusError      ui.Color
	SelectedChip     ui.Color
	SelectedChipText ui.Color
	FloatPanel       ui.Color
	FloatPanelBorder ui.Color
	NoticeBg         ui.Color
	NoticeText       ui.Color
	DangerText       ui.Color
}

// ResolvePalette computes the Deep Sea Ripple Palette for the given ui.Theme.
func ResolvePalette(t *ui.Theme) Palette {
	if t == nil {
		t = ui.DarkTheme()
	}
	if t.Dark {
		return Palette{
			Name:             "deep-sea-dark",
			Dark:             true,
			BgCanvas:         DarkBgCanvas,
			BgSidebar:        DarkBgSidebar,
			BgOverlay:        DarkBgOverlay,
			Text:             ui.RGB(241, 245, 249),
			TextBody:         ui.RGB(203, 213, 225),
			TextMuted:        ui.RGB(148, 163, 184),
			TextDisabled:     ui.RGB(100, 116, 139),
			Surface:          DarkBgSurface,
			SurfaceHover:     DarkBgSurfaceHover,
			SurfaceActive:    ui.RGB(38, 49, 71),
			SurfaceDisabled:  ui.RGBA(22, 29, 43, 128),
			Border:           DarkBorderSubtle,
			Accent:           AccentPrimary,
			AccentSecondary:  AccentSecondary,
			AccentText:       ui.RGB(11, 14, 20),
			StatusOnline:     StatusOnline,
			StatusWarn:       StatusWarn,
			StatusError:      StatusError,
			SelectedChip:     ui.RGBA(45, 212, 191, 40),
			SelectedChipText: AccentPrimary,
			FloatPanel:       ui.RGB(20, 26, 39),
			FloatPanelBorder: ui.RGBA(255, 255, 255, 28),
			NoticeBg:         ui.RGBA(56, 189, 248, 32),
			NoticeText:       AccentSecondary,
			DangerText:       StatusError,
		}
	}
	return Palette{
		Name:             "deep-sea-light",
		Dark:             false,
		BgCanvas:         LightBgCanvas,
		BgSidebar:        LightBgSidebar,
		BgOverlay:        LightBgOverlay,
		Text:             ui.RGB(15, 23, 42),
		TextBody:         ui.RGB(51, 65, 85),
		TextMuted:        ui.RGB(100, 116, 139),
		TextDisabled:     ui.RGB(148, 163, 184),
		Surface:          LightBgSurface,
		SurfaceHover:     LightBgSurfaceHover,
		SurfaceActive:    ui.RGB(203, 213, 225),
		SurfaceDisabled:  ui.RGBA(241, 245, 249, 180),
		Border:           LightBorderSubtle,
		Accent:           ui.RGB(13, 148, 136), // #0D9488 high-contrast teal on light
		AccentSecondary:  ui.RGB(2, 132, 199),  // #0284C7
		AccentText:       ui.RGB(255, 255, 255),
		StatusOnline:     StatusOnline,
		StatusWarn:       StatusWarn,
		StatusError:      StatusError,
		SelectedChip:     ui.RGBA(13, 148, 136, 28),
		SelectedChipText: ui.RGB(15, 118, 110),
		FloatPanel:       LightBgSurface,
		FloatPanelBorder: ui.RGBA(15, 23, 42, 32),
		NoticeBg:         ui.RGBA(2, 132, 199, 24),
		NoticeText:       ui.RGB(3, 105, 161),
		DangerText:       ui.RGB(220, 38, 38),
	}
}

// BrandTheme returns a ui.Theme configured with Deep Sea Ripple's accent color.
func BrandTheme(dark bool) *ui.Theme {
	if dark {
		return ui.DarkTheme().WithAccent(AccentPrimary)
	}
	return ui.LightTheme().WithAccent(ui.RGB(13, 148, 136))
}
