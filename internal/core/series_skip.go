package core

import (
	"path/filepath"
	"strings"
)

const MaxSeriesSkipSeconds = 3600

// SeriesSkipConfig holds per-series or per-directory intro/outro skip durations in seconds.
type SeriesSkipConfig struct {
	Enabled  bool    `json:"enabled"`
	IntroSec float64 `json:"introSec,omitempty"`
	OutroSec float64 `json:"outroSec,omitempty"`
}

// Clamp bounds intro/outro seconds to [0, MaxSeriesSkipSeconds].
func (c SeriesSkipConfig) Clamp() SeriesSkipConfig {
	if c.IntroSec < 0 {
		c.IntroSec = 0
	} else if c.IntroSec > MaxSeriesSkipSeconds {
		c.IntroSec = MaxSeriesSkipSeconds
	}
	if c.OutroSec < 0 {
		c.OutroSec = 0
	} else if c.OutroSec > MaxSeriesSkipSeconds {
		c.OutroSec = MaxSeriesSkipSeconds
	}
	return c
}

// SeriesSkipKey derives a persistent key for an item (normalized series title or local directory).
func SeriesSkipKey(it Item) string {
	if st := strings.TrimSpace(it.Extra["seriesTitle"]); st != "" {
		if n := NormalizeWorkTitle(st); n != "" {
			return "series:" + n
		}
		return "series:" + strings.ToLower(st)
	}
	if it.Ref.Source == "local" && it.Ref.ID != "" {
		dir := filepath.Clean(filepath.Dir(it.Ref.ID))
		if dir != "" && dir != "." {
			return "local-dir:" + filepath.ToSlash(dir)
		}
	}
	if it.Ref.Kind == KindSeries || it.Ref.Kind == KindEpisode {
		if n := NormalizeWorkTitle(it.Title); n != "" {
			return "series:" + n
		}
	}
	return ""
}

// EffectiveIntroSkip returns the target seek position in seconds when intro skip applies,
// or 0 if intro skip should not trigger for this playback start.
func EffectiveIntroSkip(cfg SeriesSkipConfig, startAtSec float64) float64 {
	cfg = cfg.Clamp()
	if !cfg.Enabled || cfg.IntroSec <= 0 {
		return 0
	}
	if startAtSec >= cfg.IntroSec {
		return 0
	}
	return cfg.IntroSec
}

// ShouldSkipOutro reports whether playback has reached the configured outro window
// and should advance to the next episode.
func ShouldSkipOutro(cfg SeriesSkipConfig, posSec, durSec float64, autoNext, hasNext bool) bool {
	cfg = cfg.Clamp()
	if !cfg.Enabled || cfg.OutroSec <= 0 || !autoNext || !hasNext {
		return false
	}
	if durSec <= 0 || posSec <= 0 {
		return false
	}
	// Never trigger if outro is longer than the video itself.
	if cfg.OutroSec >= durSec-5 {
		return false
	}
	return durSec-posSec <= cfg.OutroSec
}
