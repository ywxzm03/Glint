//go:build !darwin && !windows && !linux

package main

import "github.com/egoist/mygo"

func configureApplicationChrome() {}

func usesApplicationMenu() bool { return false }

func reloadsShortcutsOnSessionRecovery() bool { return false }

func applySettingsWindowChrome(*mygo.WindowOptions) {}

func presentSelectionOverlay(window *mygo.Window) {
	window.Show()
}
