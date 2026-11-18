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

func TestGeminiAdapterUsesGenerateContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1beta/models/gemini-test:generateContent" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Goog-Api-Key"); got != "secret" {
			t.Errorf("x-goog-api-key = %q", got)
		}
		var got struct {
			SystemInstruction struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"systemInstruction"`
			Contents []struct {
				Role  string `json:"role"`
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"contents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if len(got.SystemInstruction.Parts) != 1 ||
			!strings.Contains(got.SystemInstruction.Parts[0].Text, "en") ||
			!strings.Contains(got.SystemInstruction.Parts[0].Text, "zh-Hans") {
			t.Errorf("systemInstruction = %+v", got.SystemInstruction)
		}
		if len(got.Contents) != 1 || got.Contents[0].Role != "user" ||
			len(got.Contents[0].Parts) != 1 || got.Contents[0].Parts[0].Text != "Hello" {
			t.Errorf("contents = %+v", got.Contents)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates":[{
				"content":{"role":"model","parts":[{"text":"你好"}]},
				"finishReason":"STOP",
				"index":0
			}],
			"promptFeedback":{},
			"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":2,"totalTokenCount":10}
		}`))
	}))
	defer server.Close()

	adapter := NewGeminiAdapter(server.Client())
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{"endpoint": server.URL, "model": "gemini-test"}),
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

func TestGeminiAdapterFailures(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{
			name:    "http error",
			status:  http.StatusInternalServerError,
			body:    `{"error":{"code":500,"message":"backend unavailable","status":"INTERNAL"}}`,
			wantErr: "service_unavailable",
		},
		{
			name:    "prompt blocked",
			status:  http.StatusOK,
			body:    `{"promptFeedback":{"blockReason":"SAFETY"},"candidates":[]}`,
			wantErr: "content_filtered",
		},
		{
			name:    "candidate filtered",
			status:  http.StatusOK,
			body:    `{"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"SAFETY","index":0}]}`,
			wantErr: "content_filtered",
		},
		{
			name:    "length limited",
			status:  http.StatusOK,
			body:    `{"candidates":[{"content":{"role":"model","parts":[{"text":"你"}]},"finishReason":"MAX_TOKENS","index":0}]}`,
			wantErr: "length_limited",
		},
		{
			name:    "empty response",
			status:  http.StatusOK,
			body:    `{"candidates":[{"content":{"role":"model","parts":[{"text":""}]},"finishReason":"STOP","index":0}]}`,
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

			adapter := NewGeminiAdapter(server.Client())
			_, err := adapter.Translate(
				context.Background(),
				domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
				serviceWithOptions(t, map[string]any{"endpoint": server.URL, "model": "gemini-test"}),
				map[string]string{"api_key": "secret"},
				nil,
			)
			assertProviderFailureCode(t, err, test.wantErr)
		})
	}
}

func TestGeminiAdapterHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	adapter := NewGeminiAdapter(http.DefaultClient)
	_, err := adapter.Translate(
		ctx,
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{"endpoint": "https://generativelanguage.googleapis.com", "model": "gemini-test"}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}
