//go:build !linux

package desktop

import "github.com/egoist/mygo"

func DisplayAtCursor() mygo.Display {
	return mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
}

// CursorContext 返回当前光标位置与所在屏幕工作区
func CursorContext() (mygo.Point, mygo.Rectangle, bool) {
	point := mygo.Screen.CursorScreenPoint()
	return point, mygo.Screen.DisplayNearestPoint(point).WorkArea, true
}
