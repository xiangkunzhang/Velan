package theme

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/acrylic"
)

const (
	ModeSystem = "system"
	ModeLight  = "light"
	ModeDark   = "dark"
)

// Deep Sea Ripple (深海微澜) brand & status color tokens.
// NOTE: mygo's ui.RGBA expects alpha in [0.0, 1.0], NOT 0..255.
var (
	// Brand accents
	AccentPrimary   = ui.RGB(45, 212, 191) // #2DD4BF 青澜绿
	AccentSecondary = ui.RGB(56, 189, 248) // #38BDF8 天际蓝

	// Status indicators
	StatusOnline = ui.RGB(16, 185, 129) // #10B981 在线/正常
	StatusWarn   = ui.RGB(245, 158, 11) // #F59E0B 探测中/弱网
	StatusError  = ui.RGB(239, 68, 68)  // #EF4444 离线/凭据失效

	// Dark cinema surfaces (Deep Sea Ripple)
	DarkBgCanvas       = ui.RGB(11, 14, 20)             // #0B0E14
	DarkBgSidebar      = ui.RGB(16, 21, 31)             // #10151F
	DarkBgSurface      = ui.RGB(22, 29, 43)             // #161D2B card surface
	DarkBgSurfaceHover = ui.RGB(30, 39, 58)             // #1E273A hover surface
	DarkBgOverlay      = ui.RGBA(11, 14, 20, 0.78)      // HUD overlay
	DarkBorderSubtle   = ui.RGBA(255, 255, 255, 0.06)   // subtle card hairline border

	// Light mode surfaces
	LightBgCanvas       = ui.RGB(244, 246, 249)         // #F4F6F9
	LightBgSidebar      = ui.RGB(234, 239, 245)         // #EAEFF5
	LightBgSurface      = ui.RGBA(15, 23, 42, 0.04)     // subtle wash
	LightBgSurfaceHover = ui.RGBA(15, 23, 42, 0.08)     // hover wash
	LightBgOverlay      = ui.RGBA(255, 255, 255, 0.86)
	LightBorderSubtle   = ui.RGBA(15, 23, 42, 0.08)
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
// the active theme mode, paired with the acrylic palette for wash-based controls.
//
// Two kinds of color live here and they must not be mixed:
//
//   - layer colors (BgCanvas, BgSidebar, Surface, FloatPanel, NoticeBg, and
//     the acrylic Ground/Card/Popover/Modal/Code) are opaque faces. They are
//     the ground of exactly one layer and never a control's resting fill —
//     an opaque fill on a frosted window is a solid board punched through the
//     material.
//   - wash colors (WashHover, WashChip, WashSelected, WashKbd) are
//     translucent. They are what controls, chips, rows and strips use.
type Palette struct {
	Name             string
	Dark             bool
	Acrylic          acrylic.Palette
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

	// Wash ladder: translucent fills for controls, chips, rows and strips.
	// From light to heavy: transparent -> WashHover -> WashChip ->
	// WashSelected. WashKbd backs keyboard hints.
	WashHover    ui.Color
	WashChip     ui.Color
	WashSelected ui.Color
	WashKbd      ui.Color
}

// AcrylicPalette returns an acrylic.Palette tuned to Deep Sea Ripple's accent.
func AcrylicPalette(dark bool) acrylic.Palette {
	p := acrylic.For(dark)
	if dark {
		p.Ground = DarkBgCanvas
		p.Card = DarkBgSidebar
		p.Accent = AccentPrimary
		p.AccentHover = ui.RGB(94, 234, 212)
		p.AccentPressed = ui.RGB(20, 184, 166)
		p.Selection = ui.RGBA(45, 212, 191, 0.12)
		p.Hairline = DarkBorderSubtle
		p.HairlineStrong = ui.RGBA(255, 255, 255, 0.16)
	} else {
		p.Accent = ui.RGB(13, 148, 136)
		p.AccentHover = ui.RGB(15, 118, 110)
		p.AccentPressed = ui.RGB(17, 94, 89)
		p.Selection = ui.RGBA(13, 148, 136, 0.12)
		p.Hairline = LightBorderSubtle
		p.HairlineStrong = ui.RGBA(15, 23, 42, 0.16)
	}
	return p
}

// ResolvePalette computes the Deep Sea Ripple Palette for the given ui.Theme.
func ResolvePalette(t *ui.Theme, _ ...string) Palette {
	if t == nil {
		t = ui.DarkTheme()
	}
	ap := AcrylicPalette(t.Dark)
	if t.Dark {
		return Palette{
			Name:             "deep-sea-dark",
			Dark:             true,
			Acrylic:          ap,
			BgCanvas:         DarkBgCanvas,
			BgSidebar:        DarkBgSidebar,
			BgOverlay:        DarkBgOverlay,
			Text:             ap.Ink,
			TextBody:         ap.InkMuted,
			TextMuted:        ap.InkSubtle,
			TextDisabled:     ap.InkTertiary,
			Surface:          DarkBgSurface,
			SurfaceHover:     DarkBgSurfaceHover,
			SurfaceActive:    ui.RGBA(255, 255, 255, 0.14),
			SurfaceDisabled:  ui.RGBA(255, 255, 255, 0.025),
			Border:           DarkBorderSubtle,
			Accent:           ap.Accent,
			AccentSecondary:  AccentSecondary,
			AccentText:       ui.RGB(11, 14, 20),
			StatusOnline:     StatusOnline,
			StatusWarn:       StatusWarn,
			StatusError:      StatusError,
			SelectedChip:     ap.Selection,
			SelectedChipText: ap.Accent,
			FloatPanel:       ap.Popover,
			FloatPanelBorder: ap.HairlineStrong,
			NoticeBg:         ui.RGBA(56, 189, 248, 0.12),
			NoticeText:       AccentSecondary,
			DangerText:       StatusError,

			WashHover:    ap.WashHover,
			WashChip:     ap.WashChip,
			WashSelected: ap.WashSelected,
			WashKbd:      ap.WashKbd,
		}
	}
	return Palette{
		Name:             "deep-sea-light",
		Dark:             false,
		Acrylic:          ap,
		BgCanvas:         LightBgCanvas,
		BgSidebar:        LightBgSidebar,
		BgOverlay:        LightBgOverlay,
		Text:             ap.Ink,
		TextBody:         ap.InkMuted,
		TextMuted:        ap.InkSubtle,
		TextDisabled:     ap.InkTertiary,
		Surface:          ap.WashChip,
		SurfaceHover:     ap.WashSelected,
		SurfaceActive:    ui.RGBA(15, 23, 42, 0.14),
		SurfaceDisabled:  ui.RGBA(15, 23, 42, 0.025),
		Border:           ap.Hairline,
		Accent:           ap.Accent,
		AccentSecondary:  ui.RGB(2, 132, 199),
		AccentText:       ui.RGB(255, 255, 255),
		StatusOnline:     StatusOnline,
		StatusWarn:       StatusWarn,
		StatusError:      StatusError,
		SelectedChip:     ap.Selection,
		SelectedChipText: ap.Accent,
		FloatPanel:       ap.Popover,
		FloatPanelBorder: ap.HairlineStrong,
		NoticeBg:         ui.RGBA(2, 132, 199, 0.10),
		NoticeText:       ui.RGB(3, 105, 161),
		DangerText:       ui.RGB(220, 38, 38),

		WashHover:    ap.WashHover,
		WashChip:     ap.WashChip,
		WashSelected: ap.WashSelected,
		WashKbd:      ap.WashKbd,
	}
}

// BrandTheme returns a ui.Theme configured with Deep Sea Ripple's acrylic palette.
func BrandTheme(dark bool) *ui.Theme {
	return acrylic.Theme(AcrylicPalette(dark))
}

// ApplyAcrylicWindow fills the mygo window options for the acrylic shell: the
// material, the blur tier and the ground the first frame shows.
//
// The brand ground wins over the acrylic package's neutral one — the acrylic
// package is the material system, Deep Sea Ripple owns the color.
//
// Linux keeps the window opaque: X11 has no material to compose (Vibrancy is
// macOS and Windows 11 only), and a transparent frameless window there paints
// black before anything is drawn.
func ApplyAcrylicWindow(o *mygo.WindowOptions, dark bool, blur acrylic.Blur) {
	acrylic.Window(o, dark, blur)
	o.BackgroundColor = HexColor(AcrylicPalette(dark).Ground)
	if runtime.GOOS == "linux" {
		o.Transparent = false
	}
}

// HexColor renders a color as the CSS hex string mygo's window options take.
func HexColor(c ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// ApplyPreset returns t adjusted by the named preset (currently a no-op for "default").
func ApplyPreset(t *ui.Theme, _ string) *ui.Theme {
	return t
}
