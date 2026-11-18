package translate

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
		if form.Get("text") != "Hello" || form.Get("target_lang") != "ZH-HANS" {
			t.Errorf("form = %#v", form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"translations":[{"detected_source_language":"EN","text":"你好"}]}`))
	}))
	defer server.Close()

	adapter := NewDeepLAdapter(server.Client())
	result, err := adapter.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "Hello", Target: "zh-Hans"},
		serviceWithOptions(t, map[string]any{"endpoint": server.URL}),
		map[string]string{"api_key": "secret"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "你好" || result.Source != "en" {
		t.Fatalf("result = %+v", result)
	}
}
