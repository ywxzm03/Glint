//go:build windows

package main

import "github.com/egoist/mygo"

func configureApplicationChrome() {}

func usesApplicationMenu() bool { return false }

func reloadsShortcutsOnSessionRecovery() bool { return true }

func applySettingsWindowChrome(options *mygo.WindowOptions) {
	options.TitleBarStyle = mygo.TitleBarHidden
}

func presentSelectionOverlay(window *mygo.Window) {
	window.Show()
	window.Focus()
}
