package preview

import (
	"runtime"
	"strings"
	"time"

	"glint/internal/settings"

	"github.com/egoist/mygo/ui"
)

const shortcutCaptureDelay = 80 * time.Millisecond

type shortcutTarget uint8

const (
	shortcutNone shortcutTarget = iota
	shortcutSelection
	shortcutScreenshot
	shortcutInput
	shortcutOCR
)

func (m *Model) beginShortcutCapture(target shortcutTarget) {
	if m.shortcutCapture != shortcutNone {
		m.endShortcutCapture()
	}
	m.shortcutCapture = target
	m.shortcutCandidate = ""
	m.shortcutReadyAt = time.Time{}
	m.shortcutError = ""
	if m.SettingsCommands.SetShortcutEvent != nil {
		m.SettingsCommands.SetShortcutEvent(true)
	}
}

func (m *Model) CaptureShortcut(event ui.InputEvent) bool {
	if m.shortcutCapture == shortcutNone {
		return false
	}
	if event.Kind != ui.InputKeyDown || event.Repeat {
		return true
	}
	if event.Key == ui.KeyEscape && event.Mods == 0 {
		m.cancelShortcutCapture()
		return true
	}
	chord, ok := shortcutAccelerator(event, runtime.GOOS)
	if !ok {
		return true
	}
	m.shortcutCandidate = chord
	m.shortcutError = ""
	m.shortcutReadyAt = event.Time.Add(shortcutCaptureDelay)
	if m.SettingsCommands.CommitShortcut != nil {
		m.SettingsCommands.CommitShortcut(m.shortcutReadyAt)
	}
	return true
}

func (m *Model) finishShortcutCaptureIfReady(now time.Time) {
	if m.shortcutCapture == shortcutNone || m.shortcutCandidate == "" || now.Before(m.shortcutReadyAt) {
		return
	}
	if m.shortcutConflict(m.shortcutCandidate) {
		m.shortcutCandidate = ""
		m.shortcutReadyAt = time.Time{}
		m.shortcutError = "快捷键已被占用"
		return
	}
	cfg := settings.CloneConfig(m.Config)
	switch m.shortcutCapture {
	case shortcutSelection:
		cfg.Hotkeys.Selection = m.shortcutCandidate
	case shortcutScreenshot:
		cfg.Hotkeys.Screenshot = m.shortcutCandidate
	case shortcutInput:
		cfg.Hotkeys.Input = m.shortcutCandidate
	case shortcutOCR:
		cfg.Hotkeys.OCR = m.shortcutCandidate
	}
	if m.SettingsCommands.SavePreferences == nil {
		m.shortcutCandidate = ""
		m.shortcutReadyAt = time.Time{}
		m.shortcutError = "无法保存快捷键"
		return
	}
	saved, err := m.SettingsCommands.SavePreferences(cfg)
	if err != nil {
		m.shortcutCandidate = ""
		m.shortcutReadyAt = time.Time{}
		m.shortcutError = "无法保存快捷键"
		return
	}
	m.SetConfig(saved)
	m.endShortcutCapture()
}

func (m *Model) FinishShortcutCaptureIfReady(now time.Time) {
	m.finishShortcutCaptureIfReady(now)
}

func (m *Model) cancelShortcutCapture() {
	if m.shortcutCapture == shortcutNone {
		return
	}
	m.endShortcutCapture()
}

func (m *Model) endShortcutCapture() {
	m.shortcutCapture = shortcutNone
	m.shortcutCandidate = ""
	m.shortcutReadyAt = time.Time{}
	m.shortcutError = ""
	if m.SettingsCommands.SetShortcutEvent != nil {
		m.SettingsCommands.SetShortcutEvent(false)
	}
}

func (m *Model) shortcutConflict(chord string) bool {
	hotkeys := m.Config.Hotkeys
	candidates := []struct {
		target shortcutTarget
		value  string
	}{
		{shortcutSelection, hotkeys.Selection},
		{shortcutScreenshot, hotkeys.Screenshot},
		{shortcutInput, hotkeys.Input},
		{shortcutOCR, hotkeys.OCR},
	}
	for _, candidate := range candidates {
		if candidate.target != m.shortcutCapture && candidate.value == chord {
			return true
		}
	}
	return false
}

func shortcutAccelerator(event ui.InputEvent, goos string) (string, bool) {
	if event.Kind != ui.InputKeyDown {
		return "", false
	}
	key := event.Key
	if key == ui.KeyUnknown {
		key = event.PhysicalKey
	}
	name := shortcutKeyName(key)
	if name == "" {
		return "", false
	}
	var parts []string
	switch goos {
	case "darwin":
		if event.Mods&ui.Super != 0 {
			parts = append(parts, "CmdOrCtrl")
		}
		if event.Mods&ui.Ctrl != 0 {
			parts = append(parts, "Ctrl")
		}
	default:
		if event.Mods&ui.Ctrl != 0 {
			parts = append(parts, "CmdOrCtrl")
		}
		if event.Mods&ui.Super != 0 {
			parts = append(parts, "Super")
		}
	}
	if event.Mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if event.Mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, name)
	return strings.Join(parts, "+"), true
}

func shortcutKeyName(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('A' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		return "F" + string(rune('1'+key-ui.KeyF1))
	}
	switch key {
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	default:
		return ""
	}
}

func shortcutDisplay(chord string) string {
	if chord == "" {
		return "未设置"
	}
	if runtime.GOOS != "darwin" {
		return chord
	}
	replacements := strings.NewReplacer(
		"CmdOrCtrl+", "⌘",
		"Ctrl+", "⌃",
		"Alt+", "⌥",
		"Shift+", "⇧",
		"Super+", "✦",
	)
	return replacements.Replace(chord)
}
