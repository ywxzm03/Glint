package main

import "testing"

func TestSettingsMenuUsesPortableAccelerator(t *testing.T) {
	if settingsMenuShortcut != "CmdOrCtrl+," {
		t.Fatalf("settings accelerator = %q", settingsMenuShortcut)
	}
}
