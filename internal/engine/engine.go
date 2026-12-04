// Package engine defines Velan's cross-platform media playback engine
// abstraction implemented by desktop libmpv (purego) and future native
// mobile/TV backends (Android Media3/ExoPlayer, iOS & tvOS AVPlayer).
package engine

import "github.com/xiangkunzhang/Velan/internal/core"

// PlaybackState summarizes the current engine state without UI dependencies.
type PlaybackState struct {
	Epoch    uint64
	Playing  bool
	Paused   bool
	EOF      bool
	PosSec   float64
	DurSec   float64
	Speed    float64
	Muted    bool
	Volume   float64
	Backend  string
}

// Engine is the unified playback contract across desktop, mobile, and TV.
type Engine interface {
	Load(src *core.PlaySource) error
	Play() error
	Pause() error
	Seek(seconds float64) error
	SetSpeed(speed float64) error
	SetMuted(muted bool) error
	SetVolume(vol float64) error
	Snapshot() PlaybackState
	Close() error
}
