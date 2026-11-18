package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/settings"
)

func TestValidateServiceRequiresSecretForNewInstance(t *testing.T) {
	definition, ok := catalog.Definition("zhipu")
	if !ok {
		t.Fatal("missing Zhipu definition")
	}
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: "zhipu",
		Name:       "智谱翻译",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://open.bigmodel.cn/api/paas/v4/chat/completions"`),
			"model":    json.RawMessage(`"gpt-test"`),
		},
	}

	if err := validateService(definition, service, nil); err == nil {
		t.Fatal("missing API key should reject the service")
	}
	if err := validateService(definition, service, map[string]string{"api_key": "secret"}); err != nil {
		t.Fatalf("valid service rejected: %v", err)
	}
}

func TestValidateServiceRequiresAllSecretsWhenReplacingCredentials(t *testing.T) {
	definition, ok := catalog.Definition("volcengine-ocr")
	if !ok {
		t.Fatal("missing Volcengine OCR definition")
	}
	service := domain.ServiceInstance{
		ID:         "volcengine-ocr",
		ProviderID: "volcengine-ocr",
		Name:       "火山 OCR",
		SecretRef:  "services/volcengine-ocr/old",
		Options: map[string]json.RawMessage{
			"region":   json.RawMessage(`"cn-north-1"`),
			"endpoint": json.RawMessage(`"https://visual.volcengineapi.com"`),
		},
	}

	if err := validateService(definition, service, nil); err != nil {
		t.Fatalf("unchanged credentials should be accepted: %v", err)
	}
	if err := validateService(
		definition,
		service,
		map[string]string{"access_key": "new-access"},
	); err == nil {
		t.Fatal("partial credential replacement should be rejected")
	}
	if err := validateService(
		definition,
		service,
		map[string]string{"access_key": "new-access", "secret_key": "new-secret"},
	); err != nil {
		t.Fatalf("complete credential replacement rejected: %v", err)
	}
}

func TestSaveServiceRemovesNewSecretWhenConfigCommitFails(t *testing.T) {
	store, err := settings.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initial, err := store.Save(settings.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	app := &appWindow{store: store}
	app.setConfig(initial)
	concurrent := initial
	concurrent.Theme = "light"
	if _, err := store.Save(concurrent); err != nil {
		t.Fatal(err)
	}

	var writtenRef string
	var deletedRef string
	app.runtime = &runtimeServices{
		WriteCredential: func(_ context.Context, ref string, _ map[string]string) error {
			writtenRef = ref
			return nil
		},
		DeleteCredential: func(_ context.Context, ref string) error {
			deletedRef = ref
			return nil
		},
	}
	service := domain.ServiceInstance{
		ID:         "deepl",
		ProviderID: "deepl",
		Name:       "DeepL",
		Enabled:    true,
		Options: map[string]json.RawMessage{
			"endpoint": json.RawMessage(`"https://api.deepl.com/v2/translate"`),
			"model":    json.RawMessage(`"default"`),
		},
	}

	_, err = app.saveService(service, map[string]string{"api_key": "secret"})
	if !errors.Is(err, settings.ErrRevisionConflict) {
		t.Fatalf("error = %v, want ErrRevisionConflict", err)
	}
	if writtenRef == "" || deletedRef != writtenRef {
		t.Fatalf("credential cleanup = written %q, deleted %q", writtenRef, deletedRef)
	}
	if got := app.currentConfig(); got.Revision != initial.Revision ||
		got.Theme != initial.Theme {
		t.Fatalf("config changed after failed commit: %+v", got)
	}
}
