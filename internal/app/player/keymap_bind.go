package player

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xiangkunzhang/Velan/internal/core"
)

var keyNameTable = map[string]ui.Key{
	"space":     ui.KeySpace,
	"left":      ui.KeyLeft,
	"right":     ui.KeyRight,
	"up":        ui.KeyUp,
	"down":      ui.KeyDown,
	"pageup":    ui.KeyPageUp,
	"pagedown":  ui.KeyPageDown,
	"enter":     ui.KeyEnter,
	"escape":    ui.KeyEscape,
	"esc":       ui.KeyEscape,
	"backspace": ui.KeyBackspace,
	"tab":       ui.KeyTab,
	"[":         ui.KeyBracketLeft,
	"]":         ui.KeyBracketRight,
	`\`:         ui.KeyBackslash,
	"=":         ui.KeyEqual,
	"-":         ui.KeyMinus,
	",":         ui.KeyComma,
	".":         ui.KeyPeriod,
	"/":         ui.KeySlash,
	";":         ui.KeySemicolon,
	"a":         ui.KeyA,
	"b":         ui.KeyB,
	"c":         ui.KeyC,
	"d":         ui.KeyD,
	"e":         ui.KeyE,
	"f":         ui.KeyF,
	"g":         ui.KeyG,
	"h":         ui.KeyH,
	"i":         ui.KeyI,
	"j":         ui.KeyJ,
	"k":         ui.KeyK,
	"l":         ui.KeyL,
	"m":         ui.KeyM,
	"n":         ui.KeyN,
	"o":         ui.KeyO,
	"p":         ui.KeyP,
	"q":         ui.KeyQ,
	"r":         ui.KeyR,
	"s":         ui.KeyS,
	"t":         ui.KeyT,
	"u":         ui.KeyU,
	"v":         ui.KeyV,
	"w":         ui.KeyW,
	"x":         ui.KeyX,
	"y":         ui.KeyY,
	"z":         ui.KeyZ,
	"0":         ui.Key0,
	"1":         ui.Key1,
	"2":         ui.Key2,
	"3":         ui.Key3,
	"4":         ui.Key4,
	"5":         ui.Key5,
	"6":         ui.Key6,
	"7":         ui.Key7,
	"8":         ui.Key8,
	"9":         ui.Key9,
}

var reverseKeyNames = map[ui.Key]string{
	ui.KeySpace:        "Space",
	ui.KeyLeft:         "Left",
	ui.KeyRight:        "Right",
	ui.KeyUp:           "Up",
	ui.KeyDown:         "Down",
	ui.KeyPageUp:       "PageUp",
	ui.KeyPageDown:     "PageDown",
	ui.KeyEnter:        "Enter",
	ui.KeyEscape:       "Escape",
	ui.KeyBackspace:    "Backspace",
	ui.KeyTab:          "Tab",
	ui.KeyBracketLeft:  "[",
	ui.KeyBracketRight: "]",
	ui.KeyBackslash:    `\`,
	ui.KeyEqual:        "=",
	ui.KeyMinus:        "-",
	ui.KeyComma:        ",",
	ui.KeyPeriod:       ".",
	ui.KeySlash:        "/",
	ui.KeySemicolon:    ";",
}

func init() {
	for name, k := range keyNameTable {
		if len(name) == 1 && name[0] >= 'a' && name[0] <= 'z' {
			reverseKeyNames[k] = strings.ToUpper(name)
		} else if len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
			reverseKeyNames[k] = name
		}
	}
}

// ParseShortcut parses a normalized shortcut string such as "Shift+Left" or "Space".
func ParseShortcut(spec string) (ui.Modifiers, ui.Key, bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, 0, false
	}
	parts := strings.Split(spec, "+")
	var mods ui.Modifiers
	keyPart := strings.ToLower(strings.TrimSpace(parts[len(parts)-1]))
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "shift":
			mods |= ui.Shift
		case "ctrl", "control":
			mods |= ui.Ctrl
		case "alt", "option":
			mods |= ui.Alt
		case "cmd", "super", "meta":
			mods |= ui.Cmd
		}
	}
	k, ok := keyNameTable[keyPart]
	return mods, k, ok
}

// FormatShortcut formats modifiers and a key into a canonical shortcut string.
func FormatShortcut(mods ui.Modifiers, key ui.Key) (string, bool) {
	name, ok := reverseKeyNames[key]
	if !ok {
		return "", false
	}
	var parts []string
	if mods&ui.Cmd != 0 {
		parts = append(parts, "Cmd")
	}
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, name)
	return strings.Join(parts, "+"), true
}

// BindShortcutsFromKeymap registers shortcuts for all actions in handlers using
// user-configured overrides with DefaultShortcuts fallback. Single-key shortcuts
// are suppressed while a text input holds focus.
func BindShortcutsFromKeymap(c *ui.Context, shortcuts map[string]string, handlers map[core.Action]func()) {
	textFocused := c.FocusTakesText()
	defs := core.DefaultShortcuts()
	for action, fn := range handlers {
		if fn == nil {
			continue
		}
		spec := ""
		if shortcuts != nil {
			spec = shortcuts[string(action)]
		}
		if spec == "" {
			spec = defs[string(action)]
		}
		mods, key, ok := ParseShortcut(spec)
		if !ok {
			continue
		}
		if textFocused && mods == 0 {
			continue
		}
		cb := fn
		c.OnShortcut(mods, key, cb)
	}
}
