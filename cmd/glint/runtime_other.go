//go:build !darwin

package main

import (
	"errors"

	"github.com/egoist/mygo"
)

func anchorTranslationSurface(*mygo.Window) {}

func newRuntime(string) (*runtimeServices, error) {
	return nil, errors.New("Glint currently requires macOS")
}
