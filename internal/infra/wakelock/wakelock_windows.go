//go:build windows

package wakelock

import "syscall"

type platformState struct{}

const (
	esContinuous      uintptr = 0x80000000
	esSystemRequired  uintptr = 0x00000001
	esDisplayRequired uintptr = 0x00000002
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procSetThreadExecState = kernel32.NewProc("SetThreadExecutionState")
)

func applyPlatform(mode Mode, _ *platformState) {
	flags := esContinuous
	switch mode {
	case ModeDisplay:
		flags |= esSystemRequired | esDisplayRequired
	case ModeSystem:
		flags |= esSystemRequired
	}
	_, _, _ = procSetThreadExecState.Call(flags)
}
