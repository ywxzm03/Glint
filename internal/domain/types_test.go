package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestTaskRefIdentifiesQuery(t *testing.T) {
	ref := NewTaskRef("query-1")

	if ref != (TaskRef{QueryID: "query-1"}) {
		t.Fatalf("task ref = %+v", ref)
	}
}

func TestTaskProtocolCarriesNoSyntheticRetryMetadata(t *testing.T) {
	data, err := json.Marshal(TaskSnapshot{
		Ref: NewTaskRef("query-1"),
		Results: []ServiceResult{{
			ServiceID: "zhipu",
			State:     "streaming",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"revision"`, `"attempt"`} {
		if strings.Contains(string(data), field) {
			t.Fatalf("snapshot contains synthetic retry metadata %s: %s", field, data)
		}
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
