package translate

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"glint/internal/domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestListOpenAIModelsSortsAndDeduplicatesModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %q, want /v1/models", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"z-model"},
			{"id":"a-model"},
			{"id":"z-model"},
			{"id":" m-model "}
		]}`))
	}))
	defer server.Close()

	models, err := ListOpenAIModels(
		context.Background(),
		server.Client(),
		server.URL+"/v1",
		"secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a-model", "m-model", "z-model"}
	if !slices.Equal(models, want) {
		t.Fatalf("models = %#v, want %#v", models, want)
	}
}

func TestListSiliconFlowModelsRequestsChatModelsFromOfficialEndpoint(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", req.Method)
		}
		if req.URL.Scheme != "https" || req.URL.Host != "api.siliconflow.cn" ||
			req.URL.Path != "/v1/models" || req.URL.Query().Get("sub_type") != "chat" {
			t.Errorf("request URL = %s", req.URL)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("authorization = %q", got)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"data":[
				{"id":"Qwen/Qwen3-8B"},
				{"id":"deepseek-ai/DeepSeek-V3"}
			]}`)),
			Request: req,
		}, nil
	})}

	models, err := ListSiliconFlowModels(context.Background(), client, "secret")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Qwen/Qwen3-8B", "deepseek-ai/DeepSeek-V3"}
	if !slices.Equal(models, want) {
		t.Fatalf("models = %#v, want %#v", models, want)
	}
}

func TestListOpenAIModelsRejectsInvalidConfigurationBeforeRequest(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		apiKey  string
	}{
		{name: "base URL", baseURL: "api.example.com/v1", apiKey: "secret"},
		{name: "API key", baseURL: "https://api.example.com/v1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ListOpenAIModels(context.Background(), nil, tt.baseURL, tt.apiKey)
			var failureErr *domain.FailureError
			if !errors.As(err, &failureErr) || failureErr.Failure.Code != "invalid_config" {
				t.Fatalf("error = %v, want invalid_config", err)
			}
		})
	}
}

func TestListOpenAIModelsRejectsEmptySuccessfulResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	_, err := ListOpenAIModels(context.Background(), server.Client(), server.URL+"/v1", "secret")
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "invalid_response" {
		t.Fatalf("error = %v, want invalid_response", err)
	}
}

func TestListOpenAIModelsReportsAuthenticationFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid key"}}`))
	}))
	defer server.Close()

	_, err := ListOpenAIModels(context.Background(), server.Client(), server.URL+"/v1", "bad")
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "auth_failed" {
		t.Fatalf("error = %v, want auth_failed", err)
	}
}

func TestListOpenAIModelsRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"` + strings.Repeat("a", maxJSONResponseBytes) + `"}]}`))
	}))
	defer server.Close()

	_, err := ListOpenAIModels(context.Background(), server.Client(), server.URL+"/v1", "secret")
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "invalid_response" {
		t.Fatalf("error = %v, want invalid_response", err)
	}
}
