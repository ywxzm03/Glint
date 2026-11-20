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

func TestChatEndpointUsesBuiltInDefaultWhenNotConfigured(t *testing.T) {
	endpoint, err := resolveChatEndpoint(serviceWithOptions(t, map[string]any{"model": "glm-4-flash"}))
	if err != nil {
		t.Fatal(err)
	}
	if endpoint != "https://open.bigmodel.cn/api/paas/v4/chat/completions" {
		t.Fatalf("endpoint = %q", endpoint)
	}
}

func TestChatAdapterCompleteJSON(t *testing.T) {
	var got chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotAuth := r.Header.Get("Authorization"); gotAuth != "Bearer secret" {
			t.Errorf("authorization = %q", gotAuth)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"index":0,"message":{"role":"assistant","content":"你好"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	adapter := newChatAdapter(server.Client())
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{
			"endpoint": server.URL,
			"model":    "test-model",
			"prompt":   "Translate faithfully",
		}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "你好" || result.Target != "zh-Hans" {
		t.Fatalf("result = %+v", result)
	}
	if got.Model != "test-model" || got.Stream || len(got.Messages) != 2 {
		t.Fatalf("request = %+v", got)
	}
	instructions := got.Messages[0]
	if instructions.Role != "system" || !strings.Contains(instructions.Content, "Translate faithfully") ||
		!strings.Contains(instructions.Content, "from en to zh-Hans") {
		t.Fatalf("system message = %+v, want the custom prompt and selected translation direction", instructions)
	}
}

func TestChatAdapterJSONRequiresFinishReason(t *testing.T) {
	tests := []struct {
		name     string
		response string
	}{
		{
			name:     "missing",
			response: `{"choices":[{"index":0,"message":{"role":"assistant","content":"你好"}}]}`,
		},
		{
			name:     "null",
			response: `{"choices":[{"index":0,"message":{"role":"assistant","content":"你好"},"finish_reason":null}]}`,
		},
		{
			name:     "empty",
			response: `{"choices":[{"index":0,"message":{"role":"assistant","content":"你好"},"finish_reason":""}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.response))
			}))
			defer server.Close()

			result, err := newChatAdapter(server.Client()).Translate(
				context.Background(),
				domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
				serviceWithOptions(t, map[string]any{
					"endpoint": server.URL,
					"model":    "test-model",
				}),
				map[string]string{"api_key": "secret"},
				nil,
			)
			var providerErr *Error
			if !errors.As(err, &providerErr) || providerErr.Failure.Code != "provider_incomplete" {
				t.Fatalf("error = %v", err)
			}
			if result.Text != "" {
				t.Fatalf("result text = %q", result.Text)
			}
		})
	}
}

func TestChatAdapterStreamsUTF8AcrossChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"你\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	var deltas []string
	adapter := newChatAdapter(server.Client())
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hi", Source: "en", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{
			"endpoint": server.URL,
			"model":    "test-model",
			"prompt":   "Translate",
			"stream":   true,
		}),
		map[string]string{"api_key": "secret"},
		func(delta string) { deltas = append(deltas, delta) },
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "你" {
		t.Fatalf("text = %q", result.Text)
	}
	if len(deltas) != 1 || deltas[0] != "你" {
		t.Fatalf("deltas = %#v", deltas)
	}
}

func TestStreamingChatAdapterStreamsByDefault(t *testing.T) {
	var got chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"你好\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	adapter := NewStreamingChatAdapter(server.Client())
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{
			"endpoint": server.URL,
			"model":    "test-model",
		}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stream || result.Text != "你好" {
		t.Fatalf("request = %+v, result = %+v", got, result)
	}
}

func TestChatAdapterRejectsTruncatedStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"你\"}}]}\n\n"))
	}))
	defer server.Close()

	adapter := newChatAdapter(server.Client())
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hi", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{
			"endpoint": server.URL,
			"model":    "test-model",
			"stream":   true,
		}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.Failure.Code != "stream_truncated" {
		t.Fatalf("error = %v", err)
	}
}

func serviceWithOptions(t *testing.T, values map[string]any) domain.ServiceInstance {
	t.Helper()
	options := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		options[key] = data
	}
	return domain.ServiceInstance{
		ID:         "service-1",
		ProviderID: "test",
		Name:       "Test",
		Enabled:    true,
		Options:    options,
	}
}

func TestChatAdapterRejectsRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("redirect target received request")
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()

	adapter := newChatAdapter(source.Client())
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{
			"endpoint": source.URL,
			"model":    "test-model",
		}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.Failure.Code != "provider_redirected" {
		t.Fatalf("error = %v", err)
	}
}

func TestChatAdapterRejectsEmptySuccessfulResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"index":0,"message":{"content":""},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	adapter := newChatAdapter(server.Client())
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{"endpoint": server.URL, "model": "model"}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("error = %v", err)
	}
}
