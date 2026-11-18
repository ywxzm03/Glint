package domain

import "errors"

var (
	ErrPermissionDenied = errors.New("permission denied")
	ErrNoSelection      = errors.New("no selection")
	ErrCaptureFailed    = errors.New("capture failed")
	ErrOCRNoText        = errors.New("ocr no text")
)
