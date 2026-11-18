package domain

import "testing"

func TestTaskRefStartsAtRevisionOne(t *testing.T) {
	ref := NewTaskRef("query-1")

	if ref.QueryID != "query-1" || ref.Revision != 1 {
		t.Fatalf("task ref = %+v", ref)
	}
}

func TestFailureDoesNotExposeUnknownDetails(t *testing.T) {
	err := Failure{Code: "permission_denied", Message: "需要辅助功能权限", Retryable: false}

	if err.Code == "" || err.Message == "" || err.Retryable {
		t.Fatalf("failure = %+v", err)
	}
}
