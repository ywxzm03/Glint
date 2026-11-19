package preview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestGeneralAndOCRShortcutRowsCaptureFromKeyboard(t *testing.T) {
	model := NewModel()
	var recording []bool
	model.OnShortcutCapture = func(active bool) {
		recording = append(recording, active)
	}
	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)

	if err := tester.Click("设置划词翻译快捷键"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("请按快捷键") {
		t.Fatal("selection shortcut should enter recording mode")
	}
	tester.Key(ui.Alt|ui.Shift, ui.KeyJ)
	model.finishShortcutCaptureIfReady(time.Now().Add(shortcutCaptureDelay))
	tester.Frame()
	if model.Config.Hotkeys.Selection != "Alt+Shift+J" {
		t.Fatalf("selection shortcut = %q", model.Config.Hotkeys.Selection)
	}
	if tester.HasText("请按快捷键") {
		t.Fatal("shortcut should leave recording mode after a usable chord")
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
	if !tester.HasText("快捷键已被占用") || !tester.HasText("请按快捷键") {
		t.Fatal("duplicate shortcut should keep recording with an inline message")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if tester.HasText("请按快捷键") {
		t.Fatal("escape should cancel shortcut recording")
	}
}

func TestShortcutAcceleratorUsesPortableNames(t *testing.T) {
	tests := []struct {
		name string
		ev   ui.InputEvent
		goos string
		want string
	}{
		{
			name: "command on mac",
			ev:   ui.InputEvent{Kind: ui.InputKeyDown, Mods: ui.Super | ui.Shift, Key: ui.KeyK},
			goos: "darwin",
			want: "CmdOrCtrl+Shift+K",
		},
		{
			name: "control elsewhere",
			ev:   ui.InputEvent{Kind: ui.InputKeyDown, Mods: ui.Ctrl | ui.Alt, Key: ui.KeyEqual},
			goos: "windows",
			want: "CmdOrCtrl+Alt+=",
		},
		{
			name: "physical key fallback",
			ev:   ui.InputEvent{Kind: ui.InputKeyDown, Mods: ui.Alt, Key: ui.KeyUnknown, PhysicalKey: ui.KeyP},
			goos: "linux",
			want: "Alt+P",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := shortcutAccelerator(test.ev, test.goos)
			if !ok || got != test.want {
				t.Fatalf("shortcutAccelerator() = %q, %t; want %q", got, ok, test.want)
			}
		})
	}
}
