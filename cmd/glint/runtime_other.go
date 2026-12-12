//go:build !darwin && !windows

package main

import "errors"

func newPlatformServices(string) (platformServices, error) {
	return platformServices{}, errors.New("Glint is not available on this platform")
}
