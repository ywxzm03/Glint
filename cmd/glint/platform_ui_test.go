package main

import "testing"

func TestSettingsMenuUsesPortableAccelerator(t *testing.T) {
	if got := settingsMenuAccelerator(); got != "CmdOrCtrl+," {
		t.Fatalf("settings accelerator = %q", got)
	}
}
