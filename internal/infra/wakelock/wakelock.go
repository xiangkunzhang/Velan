// Package wakelock prevents system sleep and display dimming during active
// media playback without CGO on macOS (IOKit) and Windows (kernel32).
package wakelock

import "sync"

// Mode describes the requested wake lock level.
type Mode int

const (
	// ModeNone allows normal system sleep and display dimming.
	ModeNone Mode = iota
	// ModeSystem prevents system sleep while allowing display dimming (audio playback).
	ModeSystem
	// ModeDisplay prevents both system sleep and display dimming (video playback).
	ModeDisplay
)

// Manager tracks the active wake lock state and deduplicates platform calls.
type Manager struct {
	mu      sync.Mutex
	mode    Mode
	state   platformState
	onApply func(Mode, *platformState)
}

var defaultManager = &Manager{
	onApply: applyPlatform,
}

// Set updates the process wake lock to mode.
func Set(mode Mode) {
	defaultManager.Set(mode)
}

// Release restores normal system sleep and display behavior.
func Release() {
	defaultManager.Release()
}

// Set transitions the manager to mode if it differs from the current mode.
func (m *Manager) Set(mode Mode) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mode == mode {
		return
	}
	m.mode = mode
	if m.onApply != nil {
		m.onApply(mode, &m.state)
	}
}

// Release transitions the manager to ModeNone.
func (m *Manager) Release() {
	m.Set(ModeNone)
}

// Mode returns the current wake lock mode.
func (m *Manager) Mode() Mode {
	if m == nil {
		return ModeNone
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mode
}
