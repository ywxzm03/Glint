//go:build darwin

package main

import "github.com/egoist/mygo"

func configureApplicationChrome() {
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
}

func usesApplicationMenu() bool { return true }

func reloadsShortcutsOnSessionRecovery() bool { return true }

func applySettingsWindowChrome(options *mygo.WindowOptions) {
	options.TitleBarStyle = mygo.TitleBarHiddenInset
	options.TrafficLightPosition = &mygo.Point{X: 14, Y: 16}
}

func presentSelectionOverlay(window *mygo.Window) {
	window.Show()
}
