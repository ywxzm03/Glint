//go:build darwin

package globalhotkey

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-macos/hotkey"
)

func parseAccelerator(accelerator string) (hotkey.Combo, error) {
	parts := splitAccelerator(accelerator)
	if len(parts) < 2 {
		return hotkey.Combo{}, fmt.Errorf("global shortcut %q has no modifiers", accelerator)
	}

	var combo hotkey.Combo
	for _, part := range parts[:len(parts)-1] {
		modifier, ok := acceleratorModifier(part)
		if !ok {
			return hotkey.Combo{}, fmt.Errorf("global shortcut %q has unknown modifier %q", accelerator, part)
		}
		combo.Mods |= modifier
	}

	key, shifted, ok := acceleratorKey(parts[len(parts)-1])
	if !ok {
		return hotkey.Combo{}, fmt.Errorf("global shortcut %q has unknown key %q", accelerator, parts[len(parts)-1])
	}
	if shifted {
		combo.Mods |= hotkey.Shift
	}
	combo.Key = key
	return combo, nil
}

func splitAccelerator(accelerator string) []string {
	accelerator = strings.TrimSpace(accelerator)
	parts := strings.Split(accelerator, "+")
	if strings.HasSuffix(accelerator, "++") {
		parts = append(parts[:len(parts)-2], "+")
	}
	return parts
}

func acceleratorModifier(value string) (hotkey.Modifier, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "command", "cmd", "super", "meta", "cmdorctrl":
		return hotkey.Command, true
	case "control", "ctrl":
		return hotkey.Control, true
	case "alt", "option", "altgr":
		return hotkey.Option, true
	case "shift":
		return hotkey.Shift, true
	default:
		return 0, false
	}
}

func acceleratorKey(value string) (hotkey.Key, bool, bool) {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	if lower == "plus" || value == "+" {
		return hotkey.KeyEqual, true, true
	}
	if key, ok := namedAcceleratorKeys[lower]; ok {
		return key, false, true
	}
	if len(lower) > 1 && lower[0] == 'f' {
		number, err := strconv.Atoi(lower[1:])
		if err == nil && number >= 1 && number <= 20 {
			key, ok := functionKeys[number]
			return key, false, ok
		}
	}
	if utf8.RuneCountInString(value) != 1 {
		return 0, false, false
	}
	key, ok := characterKeys[strings.ToLower(value)]
	return key, false, ok
}

var characterKeys = map[string]hotkey.Key{
	"a":  hotkey.KeyA,
	"s":  hotkey.KeyS,
	"d":  hotkey.KeyD,
	"f":  hotkey.KeyF,
	"h":  hotkey.KeyH,
	"g":  hotkey.KeyG,
	"z":  hotkey.KeyZ,
	"x":  hotkey.KeyX,
	"c":  hotkey.KeyC,
	"v":  hotkey.KeyV,
	"b":  hotkey.KeyB,
	"q":  hotkey.KeyQ,
	"w":  hotkey.KeyW,
	"e":  hotkey.KeyE,
	"r":  hotkey.KeyR,
	"y":  hotkey.KeyY,
	"t":  hotkey.KeyT,
	"1":  hotkey.KeyN1,
	"2":  hotkey.KeyN2,
	"3":  hotkey.KeyN3,
	"4":  hotkey.KeyN4,
	"6":  hotkey.KeyN6,
	"5":  hotkey.KeyN5,
	"9":  hotkey.KeyN9,
	"7":  hotkey.KeyN7,
	"8":  hotkey.KeyN8,
	"0":  hotkey.KeyN0,
	"o":  hotkey.KeyO,
	"u":  hotkey.KeyU,
	"i":  hotkey.KeyI,
	"p":  hotkey.KeyP,
	"l":  hotkey.KeyL,
	"j":  hotkey.KeyJ,
	"k":  hotkey.KeyK,
	"n":  hotkey.KeyN,
	"m":  hotkey.KeyM,
	"=":  hotkey.KeyEqual,
	"-":  hotkey.KeyMinus,
	"]":  hotkey.KeyRightBracket,
	"[":  hotkey.KeyLeftBracket,
	"'":  0x27,
	";":  0x29,
	"\\": 0x2A,
	",":  0x2B,
	"/":  hotkey.KeySlash,
	".":  0x2F,
	"`":  0x32,
}

var namedAcceleratorKeys = map[string]hotkey.Key{
	"enter":     hotkey.KeyReturn,
	"return":    hotkey.KeyReturn,
	"tab":       hotkey.KeyTab,
	"space":     hotkey.KeySpace,
	"backspace": 0x33,
	"delete":    0x75,
	"del":       0x75,
	"insert":    0x72,
	"ins":       0x72,
	"escape":    hotkey.KeyEscape,
	"esc":       hotkey.KeyEscape,
	"home":      0x73,
	"end":       0x77,
	"pageup":    0x74,
	"pagedown":  0x79,
	"left":      hotkey.KeyLeftArrow,
	"right":     hotkey.KeyRightArrow,
	"down":      hotkey.KeyDownArrow,
	"up":        hotkey.KeyUpArrow,
	"num0":      0x52,
	"num1":      0x53,
	"num2":      0x54,
	"num3":      0x55,
	"num4":      0x56,
	"num5":      0x57,
	"num6":      0x58,
	"num7":      0x59,
	"num8":      0x5B,
	"num9":      0x5C,
	"numdec":    0x41,
	"nummult":   0x43,
	"numadd":    0x45,
	"numdiv":    0x4B,
	"numsub":    0x4E,
}

var functionKeys = map[int]hotkey.Key{
	1:  0x7A,
	2:  0x78,
	3:  0x63,
	4:  0x76,
	5:  0x60,
	6:  0x61,
	7:  0x62,
	8:  0x64,
	9:  0x65,
	10: 0x6D,
	11: 0x67,
	12: 0x6F,
	13: 0x69,
	14: 0x6B,
	15: 0x71,
	16: 0x6A,
	17: 0x40,
	18: 0x4F,
	19: 0x50,
	20: 0x5A,
}
