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

// CursorContext 返回当前光标位置与所在屏幕工作区，Wayland 下无全局光标坐标时返回 hasCursor=false
func CursorContext() (mygo.Point, mygo.Rectangle, bool) {
	point := mygo.Screen.CursorScreenPoint()
	if linux.IsWaylandSession() && point.X == 0 && point.Y == 0 {
		return mygo.Point{}, mygo.Screen.PrimaryDisplay().WorkArea, false
	}
	return point, mygo.Screen.DisplayNearestPoint(point).WorkArea, true
}
