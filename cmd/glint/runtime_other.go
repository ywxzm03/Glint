//go:build !darwin && !windows && !linux

package main

import (
	"errors"

	"github.com/egoist/mygo"
)

func anchorTranslationSurface(*mygo.Window) {}

func newPlatformServices(string) (platformServices, error) {
	return platformServices{}, errors.New("Glint is not available on this platform")
}
