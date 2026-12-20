//go:build linux

package linux

import (
	"os"
	"strings"
)

func IsWaylandSession() bool {
	return os.Getenv("WAYLAND_DISPLAY") != "" ||
		strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")
}
