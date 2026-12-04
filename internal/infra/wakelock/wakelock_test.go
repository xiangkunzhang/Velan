package wakelock

import "testing"

func TestManagerDeduplicatesAndTransitions(t *testing.T) {
	var calls []Mode
	m := &Manager{
		onApply: func(mode Mode, _ *platformState) {
			calls = append(calls, mode)
		},
	}

	m.Set(ModeNone) // already ModeNone -> no-op
	m.Set(ModeDisplay)
	m.Set(ModeDisplay) // duplicate -> no-op
	m.Set(ModeSystem)
	m.Release()
	m.Release() // already ModeNone -> no-op

	want := []Mode{ModeDisplay, ModeSystem, ModeNone}
	if len(calls) != len(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("calls[%d] = %v, want %v", i, calls[i], want[i])
		}
	}
	if m.Mode() != ModeNone {
		t.Fatalf("final Mode = %v, want ModeNone", m.Mode())
	}
}
