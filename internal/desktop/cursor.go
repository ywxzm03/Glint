//go:build !linux

package desktop

import "github.com/egoist/mygo"

func DisplayAtCursor() mygo.Display {
	return mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
}
