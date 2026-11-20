//go:build darwin

package preview

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

var shortcutPlatformLayout = shortcutLayout{
	primary:       ui.Super,
	secondary:     ui.Ctrl,
	secondaryName: "Ctrl",
}

func displayPlatformShortcut(chord string) string {
	return strings.NewReplacer(
		"CmdOrCtrl+", "⌘",
		"Ctrl+", "⌃",
		"Alt+", "⌥",
		"Shift+", "⇧",
		"Super+", "✦",
	).Replace(chord)
}
