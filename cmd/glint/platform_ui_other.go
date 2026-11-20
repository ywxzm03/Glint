//go:build !darwin && !windows

package main

import "github.com/egoist/mygo"

func configureApplicationChrome() {}

func applySettingsWindowChrome(*mygo.WindowOptions) {}

func presentSelectionOverlay(window *mygo.Window) {
	window.ShowInactive()
}

func settingsMenuAccelerator() string {
	return "CmdOrCtrl+,"
}
