//go:build !darwin

package macos

import "errors"

func NewMacOS() (MacOS, error) {
	return nil, errors.ErrUnsupported
}
