//go:build !darwin

package main

import "errors"

func newRuntime(settingsProvider) (*runtimeServices, error) {
	return nil, errors.New("Glint currently requires macOS")
}
