//go:build !darwin && !windows

package wakelock

type platformState struct{}

func applyPlatform(Mode, *platformState) {}
