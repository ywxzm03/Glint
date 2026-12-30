package preview

import (
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestGeneralAndOCRShortcutRowsCaptureFromKeyboard(t *testing.T) {
	model := NewModel()
	installPreferenceCommand(model)
	var recording []bool
	model.SettingsCommands.SetShortcutEvent = func(active bool) {
		recording = append(recording, active)
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("设置划词翻译快捷键"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(180 * time.Millisecond)
	recordingButton, ok := tester.AccessByRole(ui.RoleButton, "设置划词翻译快捷键")
	if !ok {
		t.Fatal("selection shortcut control is missing")
	}
	if !tester.HasText("按下快捷键…") {
		t.Fatal("recording should show recording prompt")
	}
	if recordingButton.Bounds.W < settingsSelectWidth {
		t.Fatalf("recording shortcut width = %.1f, want at least %d", recordingButton.Bounds.W, settingsSelectWidth)
	}
	tester.Key(ui.Alt|ui.Shift, ui.KeyJ)
	model.finishShortcutCaptureIfReady(time.Now().Add(shortcutCaptureDelay))
	tester.Frame()
	if model.Config.Hotkeys.Selection != "Alt+Shift+J" {
		t.Fatalf("selection shortcut = %q", model.Config.Hotkeys.Selection)
	}
	if !tester.HasText(model.shortcutDisplay(model.Config.Hotkeys.Selection)) {
		t.Fatal("saved shortcut should remain visible after recording")
	}

	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	if tester.HasText("全局快捷键") {
		t.Fatal("OCR shortcut row should use the shared shortcut label")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "设置快捷键快捷键"); !ok {
		t.Fatal("OCR shortcut control is missing")
	}
	if err := tester.Click("设置快捷键快捷键"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Alt|ui.Shift, ui.KeyK)
	model.finishShortcutCaptureIfReady(time.Now().Add(shortcutCaptureDelay))
	tester.Frame()
	if model.Config.Hotkeys.OCR != "Alt+Shift+K" {
		t.Fatalf("OCR shortcut = %q", model.Config.Hotkeys.OCR)
	}

	want := []bool{true, false, true, false}
	if len(recording) != len(want) {
		t.Fatalf("shortcut recording changes = %v", recording)
	}
	for i := range want {
		if recording[i] != want[i] {
			t.Fatalf("shortcut recording changes = %v", recording)
		}
	}
}

func TestShortcutCaptureRejectsDuplicateCombination(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("设置截图翻译快捷键"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Alt, ui.KeyD)
	model.finishShortcutCaptureIfReady(time.Now().Add(shortcutCaptureDelay))
	tester.Frame()
	if model.Config.Hotkeys.Screenshot != "Alt+S" {
		t.Fatalf("duplicate shortcut replaced screenshot binding: %q", model.Config.Hotkeys.Screenshot)
	}
	if !tester.HasText("快捷键已被占用") || tester.HasText("按下快捷键…") {
		t.Fatal("duplicate shortcut should show conflict message inside the recording pill")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if model.shortcutCapture != shortcutNone {
		t.Fatal("escape should cancel shortcut recording")
	}
	if !tester.HasText(model.shortcutDisplay(model.Config.Hotkeys.Screenshot)) {
		t.Fatal("canceling shortcut recording should restore the existing shortcut")
	}
}

func TestShortcutCaptureStopsWhenLeavingSettingsPage(t *testing.T) {
	model := NewModel()
	var recording []bool
	model.SettingsCommands.SetShortcutEvent = func(active bool) {
		recording = append(recording, active)
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("设置划词翻译快捷键"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("OCR"); err != nil {
		t.Fatal(err)
	}
	if model.shortcutCapture != shortcutNone {
		t.Fatal("switching settings pages should cancel shortcut recording")
	}
	want := []bool{true, false}
	if len(recording) != len(want) || recording[0] != want[0] || recording[1] != want[1] {
		t.Fatalf("shortcut recording changes = %v", recording)
	}
}

func TestShortcutControlAlignsWidthAndTogglesRecordingOnReclick(t *testing.T) {
	model := NewModel()
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	idle, ok := tester.AccessByRole(ui.RoleButton, "设置划词翻译快捷键")
	if !ok {
		t.Fatal("selection shortcut control is missing")
	}
	if idle.Bounds.W != settingsSelectWidth {
		t.Fatalf("idle shortcut control width = %.1f, want %d", idle.Bounds.W, settingsSelectWidth)
	}

	if err := tester.Click("设置划词翻译快捷键"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(180 * time.Millisecond)
	if model.shortcutCapture != shortcutSelection || !tester.HasText("按下快捷键…") {
		t.Fatal("clicking shortcut pill should enter recording state")
	}
	if err := tester.Click("设置划词翻译快捷键"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(180 * time.Millisecond)
	if model.shortcutCapture != shortcutNone || tester.HasText("按下快捷键…") {
		t.Fatal("clicking recording shortcut pill again should cancel recording")
	}
}

func TestShortcutAcceleratorUsesPortableNames(t *testing.T) {
	darwin := shortcutLayout{primary: ui.Super, secondary: ui.Ctrl, secondaryName: "Ctrl"}
	standard := shortcutLayout{primary: ui.Ctrl, secondary: ui.Super, secondaryName: "Super"}
	tests := []struct {
		name   string
		ev     ui.KeyEvent
		layout shortcutLayout
		want   string
	}{
		{
			name:   "command on mac",
			ev:     ui.KeyEvent{Mods: ui.Super | ui.Shift, Key: ui.KeyK},
			layout: darwin,
			want:   "CmdOrCtrl+Shift+K",
		},
		{
			name:   "control on mac",
			ev:     ui.KeyEvent{Mods: ui.Ctrl | ui.Super, Key: ui.KeyA},
			layout: darwin,
			want:   "CmdOrCtrl+Ctrl+A",
		},
		{
			name:   "control elsewhere",
			ev:     ui.KeyEvent{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyEqual},
			layout: standard,
			want:   "CmdOrCtrl+Alt+=",
		},
		{
			name:   "super elsewhere",
			ev:     ui.KeyEvent{Mods: ui.Super | ui.Shift, Key: ui.KeyK},
			layout: standard,
			want:   "Super+Shift+K",
		},
		{
			name:   "physical key fallback",
			ev:     ui.KeyEvent{Mods: ui.Alt, Key: ui.KeyUnknown, Physical: ui.KeyP},
			layout: standard,
			want:   "Alt+P",
		},
		{
			name:   "function key F10-F12",
			ev:     ui.KeyEvent{Mods: ui.Ctrl, Key: ui.KeyF12},
			layout: standard,
			want:   "CmdOrCtrl+F12",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := shortcutAccelerator(test.ev, test.layout)
			if !ok || got != test.want {
				t.Fatalf("shortcutAccelerator() = %q, %t; want %q", got, ok, test.want)
			}
		})
	}
}

func TestShortcutDisplayUsesCurrentPlatformFormatter(t *testing.T) {
	tests := []struct {
		goos  string
		chord string
		want  string
	}{
		{goos: "darwin", chord: "CmdOrCtrl+Shift+K", want: "⌘⇧K"},
		{goos: "windows", chord: "CmdOrCtrl+Shift+K", want: "Ctrl+Shift+K"},
		{goos: "windows", chord: "Super+Shift+K", want: "Win+Shift+K"},
		{goos: "linux", chord: "CmdOrCtrl+Shift+K", want: "Ctrl+Shift+K"},
		{goos: "linux", chord: "Super+Shift+K", want: "Super+Shift+K"},
	}
	for _, tc := range tests {
		if got := formatShortcutForOS(tc.chord, tc.goos); got != tc.want {
			t.Fatalf("formatShortcutForOS(%q, %q) = %q, want %q", tc.chord, tc.goos, got, tc.want)
		}
	}
	model := NewModel()
	want := formatShortcutForOS("CmdOrCtrl+Shift+K", runtime.GOOS)
	if got := model.shortcutDisplay("CmdOrCtrl+Shift+K"); got != want {
		t.Fatalf("shortcutDisplay() = %q, want %q", got, want)
	}
}
