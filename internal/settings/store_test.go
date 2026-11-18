package settings

import (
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
		cfg.Hotkeys.Screenshot != "Alt+S" {
		t.Fatalf("unexpected default hotkeys: %+v", cfg.Hotkeys)
	}
	if !cfg.KeepTranslationParagraphs || !cfg.KeepOCRParagraphs || !cfg.OCRAutoCopy {
		t.Fatal("default output settings should keep paragraphs and copy OCR results")
	}
	if cfg.OCRServiceID != "" || len(cfg.Services) != 0 {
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
	cfg.OCRAutoCopy = false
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
	if loaded.Theme != "light" || loaded.OCRAutoCopy {
		t.Fatalf("loaded config = %+v", loaded)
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
