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

func TestClaudeAdapterUsesMessagesAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Api-Key"); got != "secret" {
			t.Errorf("x-api-key = %q", got)
		}
		if got := r.Header.Get("Anthropic-Version"); got != "2023-06-01" {
			t.Errorf("anthropic-version = %q", got)
		}
		var got struct {
			Model     string `json:"model"`
			MaxTokens int    `json:"max_tokens"`
			System    string `json:"system"`
			Messages  []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if got.Model != "claude-test" || got.MaxTokens <= 0 {
			t.Errorf("request = %+v", got)
		}
		if !strings.Contains(got.System, "en") || !strings.Contains(got.System, "zh-Hans") {
			t.Errorf("system prompt = %q", got.System)
		}
		if len(got.Messages) != 1 || got.Messages[0].Role != "user" || got.Messages[0].Content != "Hello" {
			t.Errorf("messages = %+v", got.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"content":[{"type":"text","text":"你好"}],
			"model":"claude-test",
			"stop_reason":"end_turn",
			"stop_sequence":null,
			"usage":{"input_tokens":8,"output_tokens":2}
		}`))
	}))
	defer server.Close()

	adapter := NewClaudeAdapter(server.Client())
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{"endpoint": server.URL, "model": "claude-test"}),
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

func TestClaudeAdapterFailures(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{
			name:    "http error",
			status:  http.StatusTooManyRequests,
			body:    `{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`,
			wantErr: "rate_limited",
		},
		{
			name:    "response error",
			status:  http.StatusOK,
			body:    `{"type":"error","error":{"type":"invalid_request_error","message":"bad request"}}`,
			wantErr: "provider_error",
		},
		{
			name:    "length limited",
			status:  http.StatusOK,
			body:    `{"type":"message","role":"assistant","content":[{"type":"text","text":"你"}],"stop_reason":"max_tokens"}`,
			wantErr: "length_limited",
		},
		{
			name:    "empty response",
			status:  http.StatusOK,
			body:    `{"type":"message","role":"assistant","content":[{"type":"text","text":""}],"stop_reason":"end_turn"}`,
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

			adapter := NewClaudeAdapter(server.Client())
			_, err := adapter.Translate(
				context.Background(),
				domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
				serviceWithOptions(t, map[string]any{"endpoint": server.URL, "model": "claude-test"}),
				map[string]string{"api_key": "secret"},
				nil,
			)
			assertProviderFailureCode(t, err, test.wantErr)
		})
	}
}

func TestClaudeAdapterHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	adapter := NewClaudeAdapter(http.DefaultClient)
	_, err := adapter.Translate(
		ctx,
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{"endpoint": "https://api.anthropic.com", "model": "claude-test"}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

func TestClaudeMessagesEndpointNormalizesCommonInputs(t *testing.T) {
	tests := map[string]string{
		"https://api.anthropic.com":                 "https://api.anthropic.com/v1/messages",
		"https://api.anthropic.com/":                "https://api.anthropic.com/v1/messages",
		"https://api.anthropic.com/v1":              "https://api.anthropic.com/v1/messages",
		"https://proxy.example/v1/messages?trace=1": "https://proxy.example/v1/messages?trace=1",
	}
	for input, want := range tests {
		got, err := claudeMessagesEndpoint(input)
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		if got != want {
			t.Errorf("%s => %s, want %s", input, got, want)
		}
	}
}

func assertProviderFailureCode(t *testing.T, err error, want string) {
	t.Helper()
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.Failure.Code != want {
		t.Fatalf("error = %v, want code %q", err, want)
	}
}
