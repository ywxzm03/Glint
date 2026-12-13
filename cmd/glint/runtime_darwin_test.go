//go:build darwin

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"glint/internal/domain"
	"glint/internal/providers/translate"
)

func TestTranslationAdapterSupportsInitialProviders(t *testing.T) {
	client := &http.Client{}
	tests := []struct {
		provider domain.ProviderID
		match    func(translate.Adapter) bool
	}{
		{domain.ProviderDeepL, func(adapter translate.Adapter) bool {
			_, ok := adapter.(*translate.DeepLAdapter)
			return ok
		}},
		{domain.ProviderZhipu, func(adapter translate.Adapter) bool {
			_, ok := adapter.(*translate.ChatAdapter)
			return ok
		}},
		{domain.ProviderOpenAI, func(adapter translate.Adapter) bool {
			_, ok := adapter.(*translate.ChatAdapter)
			return ok
		}},
		{domain.ProviderSiliconFlow, func(adapter translate.Adapter) bool {
			_, ok := adapter.(*translate.ChatAdapter)
			return ok
		}},
	}
	for _, test := range tests {
		adapter, err := translationAdapter(test.provider, client)
		if err != nil {
			t.Fatalf("%s: %v", test.provider, err)
		}
		if !test.match(adapter) {
			t.Errorf("%s adapter = %T", test.provider, adapter)
		}
	}
	for _, providerID := range []domain.ProviderID{"apple-translate", "claude", "gemini"} {
		if _, err := translationAdapter(providerID, client); err == nil {
			t.Errorf("%s should be outside the initial scope", providerID)
		}
	}
}

func TestLoadCredentialsRejectsMissingReferenceBeforeNetworkUse(t *testing.T) {
	_, err := loadCredentials(context.Background(), nil, "")
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "credential_unavailable" {
		t.Fatalf("error = %v, want credential_unavailable", err)
	}
}

func TestZhipuRuntimeUsesStreamingChatRequests(t *testing.T) {
	var stream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Stream bool `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		stream = request.Stream
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"你好\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	adapter, err := translationAdapter(domain.ProviderZhipu, routeRequests(server.Client(), server.URL))
	if err != nil {
		t.Fatal(err)
	}
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: domain.ProviderZhipu,
		Name:       "智谱翻译",
		Enabled:    true,
		Options:    domain.ServiceOptions{domain.FieldModel: "glm-4-flash"},
	}
	if _, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		service,
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
		nil,
	); err != nil {
		t.Fatal(err)
	}
	if !stream {
		t.Fatal("Zhipu request did not enable streaming")
	}
}

func TestSiliconFlowRuntimeUsesOfficialChatCompletionsEndpoint(t *testing.T) {
	var requestURL string
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requestURL = req.URL.String()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body: io.NopCloser(strings.NewReader(
				"data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"你好\"}}]}\n\n" +
					"data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n" +
					"data: [DONE]\n\n",
			)),
			Request: req,
		}, nil
	})}

	adapter, err := translationAdapter(domain.ProviderSiliconFlow, client)
	if err != nil {
		t.Fatal(err)
	}
	service := domain.ServiceInstance{
		ID:         "siliconflow",
		ProviderID: domain.ProviderSiliconFlow,
		Name:       "硅基流动",
		Enabled:    true,
		Options:    domain.ServiceOptions{domain.FieldModel: "Qwen/Qwen3-8B"},
	}
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		service,
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "你好" {
		t.Fatalf("translation = %q", result.Text)
	}
	if requestURL != "https://api.siliconflow.cn/v1/chat/completions" {
		t.Fatalf("request URL = %q", requestURL)
	}
}

func TestOCRRecognizerFactorySupportsOnlyVolcengine(t *testing.T) {
	recognizer, err := newOCRRecognizer("volcengine-ocr", nil, &http.Client{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := recognizer.(secureOCRRecognizer); !ok {
		t.Fatalf("recognizer = %T", recognizer)
	}
	if _, err := newOCRRecognizer("vision", nil, &http.Client{}); err == nil {
		t.Fatal("vision should be outside the initial scope")
	}
}

func TestValidateServiceConnectionChecksTranslationProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "DeepL-Auth-Key secret" {
			t.Errorf("authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"translations":[{"detected_source_language":"EN","text":"你好"}]}`))
	}))
	defer server.Close()

	service := domain.ServiceInstance{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
	}
	if err := validateServiceConnection(
		context.Background(),
		service,
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
		routeRequests(server.Client(), server.URL),
	); err != nil {
		t.Fatal(err)
	}
}

func TestValidateServiceConnectionChecksOCRProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("Action"); got != "MultiLanguageOCR" {
			t.Errorf("action = %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) == 0 {
			t.Fatal("validation request has no image")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":10000,"data":{"ocr_infos":[]},"status":10000}`))
	}))
	defer server.Close()

	service := domain.ServiceInstance{
		ID:         "volcengine-ocr",
		ProviderID: domain.ProviderVolcengineOCR,
		Name:       "火山 OCR",
		Enabled:    true,
	}
	if err := validateServiceConnection(
		context.Background(),
		service,
		domain.CredentialValues{
			domain.FieldAccessKey: "AK",
			domain.FieldSecretKey: "SK",
		},
		routeRequests(server.Client(), server.URL),
	); err != nil {
		t.Fatal(err)
	}
}

func TestMyGoOutputRetainsNotificationWhenClipboardCopyFails(t *testing.T) {
	output := newMyGoOutput()
	clipboardErr := errors.New("clipboard unavailable")
	output.writeClipboard = func(string) error {
		return clipboardErr
	}
	output.pending["ocr"] = "recognized text"

	if err := output.copyPending("ocr"); !errors.Is(err, clipboardErr) {
		t.Fatalf("copy error = %v, want %v", err, clipboardErr)
	}
	if got, ok := output.pending["ocr"]; !ok || got != "recognized text" {
		t.Fatalf("pending text = %q, present = %t", got, ok)
	}

	var copied string
	output.writeClipboard = func(text string) error {
		copied = text
		return nil
	}
	if err := output.copyPending("ocr"); err != nil {
		t.Fatal(err)
	}
	if copied != "recognized text" {
		t.Fatalf("copied text = %q", copied)
	}
	if _, ok := output.pending["ocr"]; ok {
		t.Fatal("pending text was not removed after a successful copy")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func routeRequests(client *http.Client, targetURL string) *http.Client {
	target, err := url.Parse(targetURL)
	if err != nil {
		panic(err)
	}
	base := client.Transport
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		clone.URL.Scheme = target.Scheme
		clone.URL.Host = target.Host
		return base.RoundTrip(clone)
	})}
}
