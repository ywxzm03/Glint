package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"glint/internal/domain"
)

func TestStoreRejectsInvalidServiceReferences(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Config)
	}{
		{
			name: "OCR points to translation",
			edit: func(cfg *Config) {
				cfg.OCRServiceID = "deepl"
			},
		},
		{
			name: "preferred translation points to OCR",
			edit: func(cfg *Config) {
				cfg.PreferredTranslationServiceID = "ocr"
			},
		},
		{
			name: "OCR service is disabled",
			edit: func(cfg *Config) {
				cfg.Services[1].Enabled = false
			},
		},
		{
			name: "preferred translation is disabled",
			edit: func(cfg *Config) {
				cfg.Services[0].Enabled = false
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, err := OpenStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			cfg := serviceConfig()
			cfg.OCRServiceID = "ocr"
			cfg.PreferredTranslationServiceID = "deepl"
			test.edit(&cfg)

			if _, err := store.Save(cfg); !errors.Is(err, ErrInvalidServiceReference) {
				t.Fatalf("error = %v, want ErrInvalidServiceReference", err)
			}
		})
	}
}

func TestStoreRejectsUnsupportedAndSecretOptions(t *testing.T) {
	tests := []struct {
		name    string
		service domain.ServiceInstance
	}{
		{
			name: "unknown infrastructure option",
			service: domain.ServiceInstance{
				ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true,
				Options: domain.ServiceOptions{domain.ProviderFieldKey("endpoint"): "https://example.com"},
			},
		},
		{
			name: "secret stored as ordinary option",
			service: domain.ServiceInstance{
				ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "Zhipu", Enabled: true,
				Options: domain.ServiceOptions{
					domain.FieldModel:  "glm-4-flash",
					domain.FieldAPIKey: "secret",
				},
			},
		},
		{
			name: "missing required model",
			service: domain.ServiceInstance{
				ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "Zhipu", Enabled: true,
			},
		},
		{
			name: "invalid OCR mode",
			service: domain.ServiceInstance{
				ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Name: "OCR", Enabled: true,
				Options: domain.ServiceOptions{domain.FieldMode: "invalid"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, err := OpenStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			cfg := DefaultConfig()
			cfg.Services = []domain.ServiceInstance{test.service}

			if _, err := store.Save(cfg); err == nil {
				t.Fatal("invalid service options were accepted")
			}
		})
	}
}

func TestStoreMigratesRemovedInfrastructureOptions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	data := `{
		"schema_version": 1,
		"revision": 3,
		"hotkeys": {"input": "Alt+A", "selection": "Alt+D", "screenshot": "Alt+S", "ocr": ""},
		"services": [
			{"id": "deepl", "provider_id": "deepl", "name": "DeepL", "enabled": true, "options": {"endpoint": "https://api.example"}},
			{"id": "zhipu", "provider_id": "zhipu", "name": "Zhipu", "enabled": true, "options": {"endpoint": "https://chat.example", "model": "glm-4-flash", "prompt": "legacy"}},
			{"id": "ocr", "provider_id": "volcengine-ocr", "name": "OCR", "enabled": true, "options": {"endpoint": "https://ocr.example", "region": "cn-north-1", "mode": "text_block"}}
		],
		"default_target": "zh-Hans",
		"preferred_translation_service_id": "deepl",
		"keep_translation_paragraphs": true,
		"theme": "dark",
		"ocr_service_id": "ocr",
		"keep_ocr_paragraphs": true,
		"ocr_auto_copy": true
	}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, service := range cfg.Services {
		for _, removed := range []string{"endpoint", "region", "prompt"} {
			if _, ok := service.Options[domain.ProviderFieldKey(removed)]; ok {
				t.Fatalf("%s retained removed option %s", service.ID, removed)
			}
		}
	}
}

func serviceConfig() Config {
	cfg := DefaultConfig()
	cfg.Services = []domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
		{
			ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Name: "OCR", Enabled: true,
			Options: domain.ServiceOptions{domain.FieldMode: "text_block"},
		},
	}
	return cfg
}
