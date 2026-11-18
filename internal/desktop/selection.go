package desktop

import "github.com/egoist/mygo"

// normalizeDrag converts a drag into a display-local positive rectangle.
func normalizeDrag(start, end mygo.Point, bounds mygo.Rectangle) mygo.Rectangle {
	left := min(start.X, end.X)
	top := min(start.Y, end.Y)
	right := max(start.X, end.X)
	bottom := max(start.Y, end.Y)

	left = clamp(left, bounds.X, bounds.X+bounds.Width)
	top = clamp(top, bounds.Y, bounds.Y+bounds.Height)
	right = clamp(right, bounds.X, bounds.X+bounds.Width)
	bottom = clamp(bottom, bounds.Y, bounds.Y+bounds.Height)

	return mygo.Rectangle{
		X:      left,
		Y:      top,
		Width:  right - left,
		Height: bottom - top,
	}
}

func clamp(value, lower, upper int) int {
	return max(lower, min(value, upper))
}
