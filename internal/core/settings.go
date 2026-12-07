package core

// Settings holds persisted application preferences.
type Settings struct {
	Volume        float64           `json:"volume"`
	Muted         bool              `json:"muted"`
	PlaybackSpeed float64           `json:"playbackSpeed"`
	AutoNext      bool              `json:"autoNext"`
	AspectRatio   string            `json:"aspectRatio"` // auto | 16:9 | 4:3 | fill
	Hwdec         string            `json:"hwdec"`       // auto-safe | no
	LastFolder    string            `json:"lastFolder,omitempty"`
	Shortcuts     map[string]string `json:"shortcuts,omitempty"`
	// Bookmarks are the pinned local directories of the file browser.
	Bookmarks []string `json:"bookmarks,omitempty"`

	DanmakuEnabled  bool     `json:"danmakuEnabled"`
	DanmakuFontSize float64  `json:"danmakuFontSize"`
	DanmakuOpacity  float64  `json:"danmakuOpacity"`
	DanmakuSpeed    float64  `json:"danmakuSpeed"`
	DanmakuArea     float64  `json:"danmakuArea"`
	DanmakuKeywords []string `json:"danmakuKeywords,omitempty"`

	ShowExtraOnlinePlatforms bool                        `json:"showExtraOnlinePlatforms,omitempty"`
	LiveLinePref             map[string]string           `json:"liveLinePref,omitempty"`
	SeriesSkips              map[string]SeriesSkipConfig `json:"seriesSkips,omitempty"`
	PlayerWindowMode         string                      `json:"playerWindowMode,omitempty"` // "single" | "multi"
	PreventSleep             *bool             `json:"preventSleep,omitempty"`     // nil => true
	ThemeMode                string            `json:"themeMode,omitempty"`        // "system" | "light" | "dark"
	ThemeName                string            `json:"themeName,omitempty"`        // future extensible theme preset name

	// AcrylicOpacity is the opacity of the working card, 0.30 to 1.00.
	// Zero means "not set yet" and falls back to the acrylic default.
	AcrylicOpacity float64 `json:"acrylicOpacity,omitempty"`
	// AcrylicBlur is the material tier: "none" | "subtle" | "medium" | "deep".
	AcrylicBlur string `json:"acrylicBlur,omitempty"`
}

// AllowPreventSleep returns whether sleep prevention during active playback is enabled (defaults to true).
func (s Settings) AllowPreventSleep() bool {
	if s.PreventSleep == nil {
		return true
	}
	return *s.PreventSleep
}

// WindowMode returns the normalized player window mode ("single" or "multi").
func (s Settings) WindowMode() string {
	if s.PlayerWindowMode == "multi" {
		return "multi"
	}
	return "single"
}

// NormalizedThemeMode returns "light", "dark" (default), or "system".
func (s Settings) NormalizedThemeMode() string {
	switch s.ThemeMode {
	case "light", "dark", "system":
		return s.ThemeMode
	default:
		return "dark"
	}
}

func DefaultSettings() Settings {
	return Settings{
		Volume:           80,
		Muted:            false,
		PlaybackSpeed:    1.0,
		AutoNext:         true,
		AspectRatio:      "auto",
		Hwdec:            "auto-safe",
		Shortcuts:        DefaultShortcuts(),
		DanmakuEnabled:   true,
		DanmakuFontSize:  20,
		DanmakuOpacity:   0.88,
		DanmakuSpeed:     1.0,
		DanmakuArea:      0.50,
		PlayerWindowMode: "single",
		ThemeMode:        "dark",
		ThemeName:        "default",
		AcrylicOpacity:   0.80,
		AcrylicBlur:      "subtle",
	}
}
