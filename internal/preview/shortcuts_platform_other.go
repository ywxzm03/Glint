//go:build !darwin

package preview

import "github.com/egoist/mygo/ui"

var shortcutPlatformLayout = shortcutLayout{
	primary:       ui.Ctrl,
	secondary:     ui.Super,
	secondaryName: "Super",
}

func displayPlatformShortcut(chord string) string {
	return chord
}
