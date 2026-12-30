package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"glint/internal/domain"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.SchemaVersion != 1 {
		t.Fatalf("schema version = %d, want 1", cfg.SchemaVersion)
	}
	if cfg.DefaultTarget != "zh-Hans" {
		t.Fatalf("default target = %q, want zh-Hans", cfg.DefaultTarget)
	}
	if cfg.Hotkeys.Input != "Alt+A" ||
		cfg.Hotkeys.Selection != "Alt+D" ||
		cfg.Hotkeys.Screenshot != "Alt+S" ||
		cfg.Hotkeys.OCR != "Alt+Shift+S" {
		t.Fatalf("unexpected default hotkeys: %+v", cfg.Hotkeys)
	}
	if !cfg.KeepTranslationParagraphs || !cfg.KeepOCRParagraphs || cfg.OCRAutoCopy || cfg.OCRAutoTranslate || cfg.OCRPinOnSelectionTranslate {
		t.Fatal("default output settings should keep paragraphs with OCR auto-copy, auto-translate, and pin-on-selection off")
	}
	if cfg.OCRServiceID != "" || len(cfg.Services) != 1 ||
		cfg.Services[0].ID != string(domain.ProviderYoudao) ||
		cfg.Services[0].ProviderID != domain.ProviderYoudao ||
		cfg.Services[0].Name != "有道翻译" ||
		!cfg.Services[0].Enabled {
		t.Fatalf("default OCR service = %q services=%+v", cfg.OCRServiceID, cfg.Services)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.Theme = "light"
	cfg.OCRAutoCopy = true
	cfg.OCRAutoTranslate = true
	cfg.OCRPinOnSelectionTranslate = true
	cfg.OCRTranslationServiceID = "ocr-deepl"
	cfg.Services = []domain.ServiceInstance{{
		ID: "ocr-deepl", Name: "OCR DeepL", ProviderID: domain.ProviderDeepL, Enabled: true,
	}}
	saved, err := store.Save(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 1 {
		t.Fatalf("revision = %d, want 1", saved.Revision)
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	service, ok := loaded.OCRTranslationService()
	if loaded.Theme != "light" || !loaded.OCRAutoCopy || !loaded.OCRAutoTranslate || !loaded.OCRPinOnSelectionTranslate || !ok || service.ID != "ocr-deepl" {
		t.Fatalf("loaded config = %+v", loaded)
	}
}

func TestStorePersistsDocumentedOCRAutoCopyField(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.OCRAutoCopy = false
	if _, err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		t.Fatal(err)
	}
	if _, ok := values["ocr_auto_copy"]; !ok {
		t.Fatal("config is missing the documented ocr_auto_copy field")
	}
	if _, ok := values["ocrauto_copy"]; ok {
		t.Fatal("config contains the obsolete ocrauto_copy field")
	}
	if _, ok := values["ocr_language"]; ok {
		t.Fatal("config contains an OCR language setting the provider cannot use")
	}
}

func TestStoreMigratesLegacyOCRAutoCopyField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	const legacy = `{
		"schema_version": 1,
		"revision": 4,
		"hotkeys": {"input": "Alt+A", "selection": "Alt+D", "screenshot": "Alt+S", "ocr": ""},
		"services": [],
		"default_target": "zh-Hans",
		"preferred_translation_service_id": "",
		"keep_translation_paragraphs": true,
		"theme": "dark",
		"ocr_service_id": "",
		"ocr_language": "auto",
		"keep_ocr_paragraphs": true,
		"ocrauto_copy": false
	}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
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
	if cfg.OCRAutoCopy {
		t.Fatal("legacy OCR auto-copy setting was not preserved")
	}
}

func TestStoreRejectsStaleRevision(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	if _, err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}

	cfg.Revision = 0
	_, err = store.Save(cfg)
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("error = %v, want ErrRevisionConflict", err)
	}
}

func TestStoreRejectsDuplicateHotkeys(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Hotkeys.Screenshot = cfg.Hotkeys.Selection

	_, err = store.Save(cfg)
	if !errors.Is(err, ErrDuplicateHotkey) {
		t.Fatalf("error = %v, want ErrDuplicateHotkey", err)
	}
}

func TestStoreRejectsTrailingJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	const config = `{"schema_version":1}{"schema_version":1}`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Load(); err == nil {
		t.Fatal("trailing JSON was accepted")
	}
}

func TestStorePreservesFutureConfig(t *testing.T) {
	dir := t.TempDir()
	const future = `{"schema_version":2,"future":"preserve"}`
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(future), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Load(); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("error = %v, want ErrUnsupportedSchema", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != future {
		t.Fatalf("config was changed to %q", data)
	}
}

func TestStoreRejectsDuplicateServiceIDs(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: "deepl",
		Name:       "DeepL",
		Enabled:    true,
	}}
	cfg.Services = append(cfg.Services, cfg.Services[0])

	_, err = store.Save(cfg)
	if !errors.Is(err, ErrDuplicateService) {
		t.Fatalf("error = %v, want ErrDuplicateService", err)
	}
}

func TestStoreRejectsMissingSelectedOCR(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.OCRServiceID = "missing"

	_, err = store.Save(cfg)
	if !errors.Is(err, ErrInvalidServiceReference) {
		t.Fatalf("error = %v, want ErrInvalidServiceReference", err)
	}
}

func TestStorePersistsLanguageAndDefaultsLegacyConfigsToSystem(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Language != "system" {
		t.Fatalf("legacy language = %q, want system", loaded.Language)
	}

	loaded.Language = "en"
	saved, err := store.Save(loaded)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Language != "en" || reloaded.Language != "en" {
		t.Fatalf("saved/reloaded language = %q / %q, want en", saved.Language, reloaded.Language)
	}
}

func TestStoreAllowsDeletingDefaultYoudaoWithoutRevivingIt(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Services) != 1 || cfg.Services[0].ProviderID != domain.ProviderYoudao {
		t.Fatalf("initial services = %+v", cfg.Services)
	}

	cfg.Services = []domain.ServiceInstance{}
	if _, err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Services) != 0 {
		t.Fatalf("deleted Youdao revived on reload: %+v", reloaded.Services)
	}
}

func TestStorePersistsTranslationWindowPositionAndDefaultsUnknownToCenter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":1,"translation_window_position":"unknown"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.TranslationWindowPosition != TranslationWindowPositionCenter {
		t.Fatalf("normalized position = %q, want center", loaded.TranslationWindowPosition)
	}

	loaded.TranslationWindowPosition = TranslationWindowPositionCursor
	saved, err := store.Save(loaded)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved.TranslationWindowPosition != TranslationWindowPositionCursor ||
		reloaded.TranslationWindowPosition != TranslationWindowPositionCursor {
		t.Fatalf("saved/reloaded position = %q / %q, want cursor", saved.TranslationWindowPosition, reloaded.TranslationWindowPosition)
	}
}
