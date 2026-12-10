//go:build !windows

package preview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func panelWindowOutline(d design) {
	ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Radius(14),
		s.BorderWidth(1), s.BorderColor(d.windowBorder), s.ZIndex(50)).IgnoreInput(true)
}
