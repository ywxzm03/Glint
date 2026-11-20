package domain

import "errors"

var (
	ErrPermissionDenied = errors.New("permission denied")
	ErrNoSelection      = errors.New("no selection")
	ErrCaptureFailed    = errors.New("capture failed")
	ErrOCRNoText        = errors.New("ocr no text")
)

type FailureError struct {
	Failure Failure
}

func (e *FailureError) Error() string {
	return e.Failure.Code
}

func NewFailureError(code, message string, retryable bool) *FailureError {
	return &FailureError{
		Failure: Failure{
			Code:      code,
			Message:   message,
			Retryable: retryable,
		},
	}
}
