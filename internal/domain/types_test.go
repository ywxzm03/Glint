package domain

import (
	"errors"
	"testing"
)

func TestTaskRefStartsAtRevisionOne(t *testing.T) {
	ref := NewTaskRef("query-1")

	if ref.QueryID != "query-1" || ref.Revision != 1 {
		t.Fatalf("task ref = %+v", ref)
	}
}

func TestFailureErrorPreservesFailure(t *testing.T) {
	err := NewFailureError("permission_denied", "需要辅助功能权限", false)
	var failureErr *FailureError
	if !errors.As(err, &failureErr) {
		t.Fatalf("error type = %T", err)
	}
	if failureErr.Failure.Code != "permission_denied" ||
		failureErr.Failure.Message != "需要辅助功能权限" ||
		failureErr.Failure.Retryable {
		t.Fatalf("failure = %+v", failureErr.Failure)
	}
}
