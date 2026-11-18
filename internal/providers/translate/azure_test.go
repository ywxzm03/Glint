package translate

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"glint/internal/domain"
)

func TestAzureOpenAIAdapterUsesDeploymentAndAPIVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost ||
			r.URL.Path != "/openai/deployments/translation-deployment/chat/completions" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != "2024-06-01" {
			t.Errorf("api-version = %q", got)
		}
		if got := r.Header.Get("Api-Key"); got != "secret" {
			t.Errorf("api-key = %q", got)
		}
		var got struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if len(got.Messages) != 2 || got.Messages[0].Role != "system" || got.Messages[1].Role != "user" {
			t.Errorf("messages = %+v", got.Messages)
		}
		if !strings.Contains(got.Messages[0].Content, "en") ||
			!strings.Contains(got.Messages[0].Content, "zh-Hans") ||
			got.Messages[1].Content != "Hello" {
			t.Errorf("messages = %+v", got.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-test",
			"object":"chat.completion",
			"created":1735689600,
			"model":"gpt-4o",
			"choices":[{
				"index":0,
				"message":{"role":"assistant","content":"你好"},
				"finish_reason":"stop"
			}],
			"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}
		}`))
	}))
	defer server.Close()

	adapter := NewAzureOpenAIAdapter(server.Client())
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{
			"endpoint":    server.URL,
			"deployment":  "translation-deployment",
			"api_version": "2024-06-01",
		}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "你好" || result.Source != "en" || result.Target != "zh-Hans" {
		t.Fatalf("result = %+v", result)
	}
}

func TestAzureOpenAIAdapterFailures(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{
			name:    "http error",
			status:  http.StatusUnauthorized,
			body:    `{"error":{"code":"401","message":"invalid key"}}`,
			wantErr: "auth_failed",
		},
		{
			name:    "response error",
			status:  http.StatusOK,
			body:    `{"error":{"code":"invalid_request","message":"bad request"}}`,
			wantErr: "provider_error",
		},
		{
			name:    "length limited",
			status:  http.StatusOK,
			body:    `{"choices":[{"index":0,"message":{"role":"assistant","content":"你"},"finish_reason":"length"}]}`,
			wantErr: "length_limited",
		},
		{
			name:    "content filtered",
			status:  http.StatusOK,
			body:    `{"choices":[{"index":0,"message":{"role":"assistant","content":"你"},"finish_reason":"content_filter"}]}`,
			wantErr: "content_filtered",
		},
		{
			name:    "empty response",
			status:  http.StatusOK,
			body:    `{"choices":[{"index":0,"message":{"role":"assistant","content":""},"finish_reason":"stop"}]}`,
			wantErr: "empty_response",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			adapter := NewAzureOpenAIAdapter(server.Client())
			_, err := adapter.Translate(
				context.Background(),
				domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
				serviceWithOptions(t, map[string]any{
					"endpoint":    server.URL,
					"deployment":  "translation-deployment",
					"api_version": "2024-06-01",
				}),
				map[string]string{"api_key": "secret"},
				nil,
			)
			assertProviderFailureCode(t, err, test.wantErr)
		})
	}
}

func TestAzureOpenAIAdapterHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	adapter := NewAzureOpenAIAdapter(http.DefaultClient)
	_, err := adapter.Translate(
		ctx,
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{
			"endpoint":    "https://example.openai.azure.com",
			"deployment":  "translation-deployment",
			"api_version": "2024-06-01",
		}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}
