package providers

import "glint/internal/domain"

type Error struct {
	Failure domain.Failure
}

func (e *Error) Error() string {
	return e.Failure.Code
}

func NewError(code, message string, retryable bool) *Error {
	return &Error{Failure: domain.Failure{Code: code, Message: message, Retryable: retryable}}
}
