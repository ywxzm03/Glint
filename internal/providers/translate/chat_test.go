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
	"glint/internal/providers/httpclient"
)

func newChatAdapter(client *http.Client) *ChatAdapter {
	return &ChatAdapter{client: httpclient.NoRedirect(client), endpoint: defaultChatEndpoint}
}

func TestChatEndpointUsesBuiltInDefaultWhenNotConfigured(t *testing.T) {
	adapter := newChatAdapter(nil)
	if adapter.endpoint != "https://open.bigmodel.cn/api/paas/v4/chat/completions" {
		t.Fatalf("endpoint = %q", adapter.endpoint)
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
	adapter.endpoint = server.URL
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		chatService("test-model"),
		chatCredentials(),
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
	if instructions.Role != "system" || !strings.Contains(instructions.Content, "from en to zh-Hans") {
		t.Fatalf("system message = %+v, want the selected translation direction", instructions)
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

			adapter := newChatAdapter(server.Client())
			adapter.endpoint = server.URL
			result, err := adapter.Translate(
				context.Background(),
				domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
				chatService("test-model"),
				chatCredentials(),
				nil,
			)
			var failureErr *domain.FailureError
			if !errors.As(err, &failureErr) || failureErr.Failure.Code != "provider_incomplete" {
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
	adapter.endpoint = server.URL
	adapter.defaultStream = true
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hi", Source: "en", Target: "zh-Hans"},
		chatService("test-model"),
		chatCredentials(),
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
	adapter.endpoint = server.URL
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		chatService("test-model"),
		chatCredentials(),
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
	adapter.endpoint = server.URL
	adapter.defaultStream = true
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hi", Target: "zh-Hans"},
		chatService("test-model"),
		chatCredentials(),
		nil,
	)
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "stream_truncated" {
		t.Fatalf("error = %v", err)
	}
}

func chatService(model string) domain.ServiceInstance {
	return domain.ServiceInstance{
		ID:         "service-1",
		ProviderID: domain.ProviderZhipu,
		Name:       "Test",
		Enabled:    true,
		Options:    domain.ServiceOptions{domain.FieldModel: model},
	}
}

func chatCredentials() domain.CredentialValues {
	return domain.CredentialValues{domain.FieldAPIKey: "secret"}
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
	adapter.endpoint = source.URL
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		chatService("test-model"),
		chatCredentials(),
		nil,
	)
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "provider_redirected" {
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
	adapter.endpoint = server.URL
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		chatService("model"),
		chatCredentials(),
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("error = %v", err)
	}
}

func TestReadChatStreamMultilineDataClonesScannerSlice(t *testing.T) {
	stream := strings.Join([]string{
		`data: {"choices":[{"index":0,`,
		`data: "delta":{"content":"hello"},`,
		`data: "finish_reason":"stop"}]}`,
		"",
		"data: [DONE]",
		"",
	}, "\n")
	text, err := readChatStream(strings.NewReader(stream), nil)
	if err != nil {
		t.Fatal(err)
	}
	if text != "hello" {
		t.Fatalf("text = %q, want %q", text, "hello")
	}
}

func TestReadChatStreamEnforcesOutputLimit(t *testing.T) {
	chunk := strings.Repeat("a", 64*1024)
	var b strings.Builder
	for range (maxStreamOutputBytes / len(chunk)) + 2 {
		b.WriteString(`data: {"choices":[{"index":0,"delta":{"content":"`)
		b.WriteString(chunk)
		b.WriteString(`"}}]}`)
		b.WriteString("\n\n")
	}
	_, err := readChatStream(strings.NewReader(b.String()), nil)
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "length_limited" {
		t.Fatalf("error = %v, want length_limited", err)
	}
}

func TestChatAdapterRejectsOversizedJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"index":0,"message":{"content":"` + strings.Repeat("a", maxJSONResponseBytes) + `"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	adapter := newChatAdapter(server.Client())
	adapter.endpoint = server.URL
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		chatService("model"),
		chatCredentials(),
		nil,
	)
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "invalid_response" {
		t.Fatalf("error = %v, want invalid_response", err)
	}
}
