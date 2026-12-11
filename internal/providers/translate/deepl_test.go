package translate

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"glint/internal/domain"
)

func TestDeepLAdapter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "DeepL-Auth-Key secret" {
			t.Errorf("authorization = %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Fatal(err)
		}
		if form.Get("text") != "Hello" || form.Get("target_lang") != "ZH-HANS" || form.Has("source_lang") {
			t.Errorf("form = %#v", form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"translations":[{"detected_source_language":"EN","text":"你好"}]}`))
	}))
	defer server.Close()

	adapter := NewDeepLAdapter(server.Client())
	adapter.endpoint = server.URL
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: domain.ProviderDeepL},
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "你好" || result.Source != "en" {
		t.Fatalf("result = %+v", result)
	}
}

func TestDeepLAdapterUsesSupportedCodesForSelectedLanguages(t *testing.T) {
	for _, pair := range []struct{ source, target, wantSource, wantTarget string }{
		{"zh-Hant", "en", "ZH", "EN-US"},
		{"zh-Hans", "pt", "ZH", "PT-PT"},
		{"ar", "zh-Hant", "AR", "ZH-HANT"},
	} {
		t.Run(pair.source+"-to-"+pair.target, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := r.ParseForm(); err != nil {
					t.Error(err)
					return
				}
				if r.Form.Get("source_lang") != pair.wantSource || r.Form.Get("target_lang") != pair.wantTarget {
					t.Errorf("language parameters = %v, want %s to %s", r.Form, pair.wantSource, pair.wantTarget)
				}
				_, _ = w.Write([]byte(`{"translations":[{"text":"Result"}]}`))
			}))
			defer server.Close()
			adapter := NewDeepLAdapter(server.Client())
			adapter.endpoint = server.URL
			_, err := adapter.Translate(context.Background(),
				domain.TranslateRequest{Text: "Example", Source: pair.source, Target: pair.target},
				domain.ServiceInstance{ProviderID: domain.ProviderDeepL},
				domain.CredentialValues{domain.FieldAPIKey: "secret"},
				nil,
			)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeepLAdapterRejectsOversizedJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"translations":[{"text":"` + strings.Repeat("a", maxJSONResponseBytes) + `"}]}`))
	}))
	defer server.Close()

	adapter := NewDeepLAdapter(server.Client())
	adapter.endpoint = server.URL
	_, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		domain.ServiceInstance{ProviderID: domain.ProviderDeepL},
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
		nil,
	)
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "invalid_response" {
		t.Fatalf("error = %v, want invalid_response", err)
	}
}
