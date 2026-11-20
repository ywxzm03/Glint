//go:build darwin

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"glint/internal/domain"
	"glint/internal/providers"
	"glint/internal/providers/translate"
)

func TestTranslationAdapterSupportsInitialProviders(t *testing.T) {
	client := &http.Client{}
	tests := map[string]any{
		"deepl": (*translate.DeepLAdapter)(nil),
		"zhipu": (*translate.ChatAdapter)(nil),
	}
	for providerID, wantType := range tests {
		adapter, err := translationAdapter(providerID, client)
		if err != nil {
			t.Fatalf("%s: %v", providerID, err)
		}
		switch wantType.(type) {
		case *translate.DeepLAdapter:
			if _, ok := adapter.(*translate.DeepLAdapter); !ok {
				t.Errorf("%s adapter = %T", providerID, adapter)
			}
		case *translate.ChatAdapter:
			if _, ok := adapter.(*translate.ChatAdapter); !ok {
				t.Errorf("%s adapter = %T", providerID, adapter)
			}
		}
	}
	for _, providerID := range []string{"apple-translate", "openai", "claude", "gemini"} {
		if _, err := translationAdapter(providerID, client); err == nil {
			t.Errorf("%s should be outside the initial scope", providerID)
		}
	}
}

func TestLoadCredentialsRejectsMissingReferenceBeforeNetworkUse(t *testing.T) {
	_, err := loadCredentials(context.Background(), nil, "")
	var providerErr *providers.Error
	if !errors.As(err, &providerErr) || providerErr.Failure.Code != "credential_unavailable" {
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

	adapter, err := translationAdapter("zhipu", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, _ := json.Marshal(server.URL)
	model, _ := json.Marshal("glm-4-flash")
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: "zhipu",
		Name:       "智谱翻译",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": endpoint,
			"model":    model,
		},
	}
	if _, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Source: "en", Target: "zh-Hans"},
		service,
		map[string]string{"api_key": "secret"},
		nil,
	); err != nil {
		t.Fatal(err)
	}
	if !stream {
		t.Fatal("Zhipu request did not enable streaming")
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

	endpoint, _ := json.Marshal(server.URL)
	service := domain.ServiceInstance{
		ID:         "deepl",
		ProviderID: "deepl",
		Name:       "DeepL",
		Enabled:    true,
		Options:    map[string]json.RawMessage{"endpoint": endpoint},
	}
	if err := validateServiceConnection(
		context.Background(),
		service,
		map[string]string{"api_key": "secret"},
		server.Client(),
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

	endpoint, _ := json.Marshal(server.URL)
	service := domain.ServiceInstance{
		ID:         "volcengine-ocr",
		ProviderID: "volcengine-ocr",
		Name:       "火山 OCR",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": endpoint,
			"region":   json.RawMessage(`"cn-north-1"`),
		},
	}
	if err := validateServiceConnection(
		context.Background(),
		service,
		map[string]string{"access_key": "AK", "secret_key": "SK"},
		server.Client(),
	); err != nil {
		t.Fatal(err)
	}
}
