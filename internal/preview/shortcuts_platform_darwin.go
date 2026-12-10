//go:build darwin

package preview

import "github.com/egoist/mygo/ui"

var shortcutPlatformLayout = shortcutLayout{
	primary:       ui.Super,
	secondary:     ui.Ctrl,
	secondaryName: "Ctrl",
}
