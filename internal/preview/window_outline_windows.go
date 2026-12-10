//go:build windows

package preview

// On Windows, DWM clips frameless panel windows to its native corner radius
// (8px on Windows 11, square on Windows 10) and renders its own frame border.
// Drawing a 14px rounded outline inside the client area would clash at the corners.
func panelWindowOutline(design) {}
