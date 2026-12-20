//go:build linux

package desktop

import (
	"glint/internal/platform/linux"

	"github.com/egoist/mygo"
)

// DisplayAtCursor returns the display under the pointer. Wayland gives no
// pointer position outside app windows, so mygo reports (0,0); fall back to
// the primary display there.
func DisplayAtCursor() mygo.Display {
	point := mygo.Screen.CursorScreenPoint()
	if linux.IsWaylandSession() && point.X == 0 && point.Y == 0 {
		return mygo.Screen.PrimaryDisplay()
	}
	return mygo.Screen.DisplayNearestPoint(point)
}
