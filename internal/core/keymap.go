package core

import "strings"

// KeymapScope distinguishes shortcut bindings across player profiles.
type KeymapScope string

const (
	ScopeAll      KeymapScope = "all"
	ScopeVOD      KeymapScope = "vod"
	ScopeIPTV     KeymapScope = "iptv"
	ScopeLiveRoom KeymapScope = "live"
)

// Action names a logical player command.
type Action string

const (
	ActionPlayPause     Action = "playPause"
	ActionSeekBack5     Action = "seekBack5"
	ActionSeekFwd5      Action = "seekFwd5"
	ActionSeekBack10    Action = "seekBack10"
	ActionSeekFwd10     Action = "seekFwd10"
	ActionSeekBack30    Action = "seekBack30"
	ActionSeekFwd30     Action = "seekFwd30"
	ActionVolUp         Action = "volUp"
	ActionVolDown       Action = "volDown"
	ActionMute          Action = "mute"
	ActionFullscreen    Action = "fullscreen"
	ActionSpeedDown     Action = "speedDown"
	ActionSpeedUp       Action = "speedUp"
	ActionSpeedReset    Action = "speedReset"
	ActionPrevItem      Action = "prevItem"
	ActionNextItem      Action = "nextItem"
	ActionCycleSub      Action = "cycleSub"
	ActionCycleAudio    Action = "cycleAudio"
	ActionScreenshot    Action = "screenshot"
	ActionAlwaysOnTop   Action = "alwaysOnTop"
	ActionToggleList    Action = "toggleList"
	ActionDanmakuToggle Action = "danmakuToggle"
	ActionToggleMini    Action = "toggleMini"
	ActionChannelUp     Action = "channelUp"
	ActionChannelDown   Action = "channelDown"
)

// ShortcutMeta describes a user-editable shortcut action and its conflict scope.
type ShortcutMeta struct {
	Action Action
	Label  string
	Scope  KeymapScope
}

// ShortcutCatalog returns all editable shortcut actions in display order.
func ShortcutCatalog() []ShortcutMeta {
	return []ShortcutMeta{
		{Action: ActionPlayPause, Label: "播放 / 暂停", Scope: ScopeAll},
		{Action: ActionSeekBack5, Label: "快退 5 秒", Scope: ScopeVOD},
		{Action: ActionSeekFwd5, Label: "快进 5 秒", Scope: ScopeVOD},
		{Action: ActionSeekBack10, Label: "快退 10 秒", Scope: ScopeVOD},
		{Action: ActionSeekFwd10, Label: "快进 10 秒", Scope: ScopeVOD},
		{Action: ActionSeekBack30, Label: "快退 30 秒", Scope: ScopeVOD},
		{Action: ActionSeekFwd30, Label: "快进 30 秒", Scope: ScopeVOD},
		{Action: ActionVolUp, Label: "音量加", Scope: ScopeVOD},
		{Action: ActionVolDown, Label: "音量减", Scope: ScopeVOD},
		{Action: ActionMute, Label: "静音", Scope: ScopeAll},
		{Action: ActionFullscreen, Label: "全屏", Scope: ScopeAll},
		{Action: ActionAlwaysOnTop, Label: "窗口置顶", Scope: ScopeAll},
		{Action: ActionToggleMini, Label: "精简小窗", Scope: ScopeAll},
		{Action: ActionToggleList, Label: "侧栏 / 列表", Scope: ScopeAll},
		{Action: ActionDanmakuToggle, Label: "弹幕开关", Scope: ScopeAll},
		{Action: ActionSpeedDown, Label: "减速", Scope: ScopeVOD},
		{Action: ActionSpeedUp, Label: "加速", Scope: ScopeVOD},
		{Action: ActionSpeedReset, Label: "重置 1.0x", Scope: ScopeVOD},
		{Action: ActionPrevItem, Label: "上一集 / 上一项", Scope: ScopeAll},
		{Action: ActionNextItem, Label: "下一集 / 下一项", Scope: ScopeAll},
		{Action: ActionCycleSub, Label: "切换字幕", Scope: ScopeVOD},
		{Action: ActionCycleAudio, Label: "切换音轨", Scope: ScopeVOD},
		{Action: ActionScreenshot, Label: "截图", Scope: ScopeVOD},
		{Action: ActionChannelUp, Label: "上一频道", Scope: ScopeIPTV},
		{Action: ActionChannelDown, Label: "下一频道", Scope: ScopeIPTV},
	}
}

func DefaultShortcuts() map[string]string {
	return map[string]string{
		string(ActionPlayPause):     "Space",
		string(ActionSeekBack5):     "Left",
		string(ActionSeekFwd5):      "Right",
		string(ActionSeekBack10):    "J",
		string(ActionSeekFwd10):     "K",
		string(ActionSeekBack30):    "Shift+Left",
		string(ActionSeekFwd30):     "Shift+Right",
		string(ActionVolUp):         "Up",
		string(ActionVolDown):       "Down",
		string(ActionMute):          "M",
		string(ActionFullscreen):    "F",
		string(ActionSpeedDown):     "[",
		string(ActionSpeedUp):       "]",
		string(ActionSpeedReset):    `\`,
		string(ActionPrevItem):      "PageUp",
		string(ActionNextItem):      "PageDown",
		string(ActionCycleSub):      "V",
		string(ActionCycleAudio):    "A",
		string(ActionScreenshot):    "S",
		string(ActionAlwaysOnTop):   "T",
		string(ActionToggleList):    "L",
		string(ActionDanmakuToggle): "D",
		string(ActionToggleMini):    "P",
		string(ActionChannelUp):     "Up",
		string(ActionChannelDown):   "Down",
	}
}

func scopesOverlap(a, b KeymapScope) bool {
	return a == ScopeAll || b == ScopeAll || a == b
}

// FindShortcutConflict returns a conflicting action in an overlapping scope, if any.
func FindShortcutConflict(shortcuts map[string]string, action Action, spec string) (ShortcutMeta, bool) {
	norm := strings.ToLower(strings.TrimSpace(spec))
	if norm == "" {
		return ShortcutMeta{}, false
	}
	targetScope := ScopeAll
	for _, m := range ShortcutCatalog() {
		if m.Action == action {
			targetScope = m.Scope
			break
		}
	}
	defs := DefaultShortcuts()
	for _, m := range ShortcutCatalog() {
		if m.Action == action || !scopesOverlap(targetScope, m.Scope) {
			continue
		}
		cur := ""
		if shortcuts != nil {
			cur = shortcuts[string(m.Action)]
		}
		if cur == "" {
			cur = defs[string(m.Action)]
		}
		if strings.ToLower(strings.TrimSpace(cur)) == norm {
			return m, true
		}
	}
	return ShortcutMeta{}, false
}
