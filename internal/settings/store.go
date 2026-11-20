package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
)

var (
	ErrRevisionConflict        = errors.New("settings revision conflict")
	ErrDuplicateHotkey         = errors.New("duplicate hotkey")
	ErrDuplicateService        = errors.New("duplicate service")
	ErrInvalidServiceReference = errors.New("invalid service reference")
	ErrUnsupportedSchema       = errors.New("unsupported settings schema")
)

type Hotkeys struct {
	Input      string `json:"input"`
	Selection  string `json:"selection"`
	Screenshot string `json:"screenshot"`
	OCR        string `json:"ocr"`
}

type Config struct {
	SchemaVersion                 int                      `json:"schema_version"`
	Revision                      uint64                   `json:"revision"`
	Hotkeys                       Hotkeys                  `json:"hotkeys"`
	Services                      []domain.ServiceInstance `json:"services"`
	DefaultTarget                 string                   `json:"default_target"`
	PreferredTranslationServiceID string                   `json:"preferred_translation_service_id"`
	KeepTranslationParagraphs     bool                     `json:"keep_translation_paragraphs"`
	Theme                         string                   `json:"theme"`
	OCRServiceID                  string                   `json:"ocr_service_id"`
	KeepOCRParagraphs             bool                     `json:"keep_ocr_paragraphs"`
	OCRAutoCopy                   bool                     `json:"ocr_auto_copy"`
}

func DefaultConfig() Config {
	return Config{
		SchemaVersion:             1,
		Hotkeys:                   Hotkeys{Input: "Alt+A", Selection: "Alt+D", Screenshot: "Alt+S"},
		Services:                  []domain.ServiceInstance{},
		DefaultTarget:             "zh-Hans",
		KeepTranslationParagraphs: true,
		Theme:                     "dark",
		KeepOCRParagraphs:         true,
		OCRAutoCopy:               true,
	}
}

type Store struct {
	dir string
	mu  sync.Mutex
}

func OpenStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("settings directory is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create settings directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Load() (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.path()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read settings: %w", err)
	}

	cfg, err := decodeConfig(data)
	if err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (s *Store) Save(cfg Config) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.loadUnlocked()
	if err != nil {
		return Config{}, err
	}
	if cfg.SchemaVersion != current.SchemaVersion {
		return Config{}, ErrUnsupportedSchema
	}
	if cfg.Revision != current.Revision {
		return Config{}, ErrRevisionConflict
	}
	if err := validateHotkeys(cfg.Hotkeys); err != nil {
		return Config{}, err
	}
	if err := validateServices(cfg); err != nil {
		return Config{}, err
	}

	cfg.Revision++
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return Config{}, fmt.Errorf("encode settings: %w", err)
	}
	data = append(data, '\n')
	if err := atomicWrite(s.path(), data); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (s *Store) loadUnlocked() (Config, error) {
	data, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read settings: %w", err)
	}
	return decodeConfig(data)
}

func (s *Store) path() string {
	return filepath.Join(s.dir, "config.json")
}

func decodeConfig(data []byte) (Config, error) {
	var header struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Config{}, fmt.Errorf("decode settings header: %w", err)
	}
	if header.SchemaVersion > DefaultConfig().SchemaVersion {
		return Config{}, ErrUnsupportedSchema
	}
	data, err := migrateLegacyFields(data)
	if err != nil {
		return Config{}, err
	}

	cfg := DefaultConfig()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode settings: %w", err)
	}
	if err := requireEOF(decoder); err != nil {
		return Config{}, err
	}
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = DefaultConfig().SchemaVersion
	}
	if cfg.SchemaVersion != DefaultConfig().SchemaVersion {
		return Config{}, ErrUnsupportedSchema
	}
	if err := validateServices(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func migrateLegacyFields(data []byte) ([]byte, error) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("decode settings fields: %w", err)
	}
	changed := false
	legacy, ok := values["ocrauto_copy"]
	if ok {
		if _, exists := values["ocr_auto_copy"]; !exists {
			values["ocr_auto_copy"] = legacy
		}
		delete(values, "ocrauto_copy")
		changed = true
	}
	if _, exists := values["ocr_language"]; exists {
		delete(values, "ocr_language")
		changed = true
	}
	servicesChanged, err := migrateServiceOptions(values)
	if err != nil {
		return nil, err
	}
	changed = changed || servicesChanged
	if !changed {
		return data, nil
	}
	migrated, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("migrate settings fields: %w", err)
	}
	return migrated, nil
}

func migrateServiceOptions(values map[string]json.RawMessage) (bool, error) {
	rawServices, ok := values["services"]
	if !ok {
		return false, nil
	}
	var services []map[string]json.RawMessage
	if err := json.Unmarshal(rawServices, &services); err != nil {
		return false, fmt.Errorf("decode services for migration: %w", err)
	}
	changed := false
	for _, service := range services {
		rawOptions, ok := service["options"]
		if !ok {
			continue
		}
		serviceChanged := false
		var options map[string]json.RawMessage
		if err := json.Unmarshal(rawOptions, &options); err != nil {
			return false, fmt.Errorf("decode service options for migration: %w", err)
		}
		for _, key := range []string{"endpoint", "region", "prompt"} {
			if _, exists := options[key]; exists {
				delete(options, key)
				serviceChanged = true
			}
		}
		if serviceChanged {
			encoded, err := json.Marshal(options)
			if err != nil {
				return false, fmt.Errorf("encode service options migration: %w", err)
			}
			service["options"] = encoded
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	encoded, err := json.Marshal(services)
	if err != nil {
		return false, fmt.Errorf("encode services migration: %w", err)
	}
	values["services"] = encoded
	return true, nil
}

func requireEOF(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("settings contain trailing JSON")
	}
	return fmt.Errorf("decode settings trailing content: %w", err)
}

func validateHotkeys(h Hotkeys) error {
	seen := make(map[string]struct{}, 4)
	for _, chord := range []string{h.Input, h.Selection, h.Screenshot, h.OCR} {
		if chord == "" {
			continue
		}
		if _, exists := seen[chord]; exists {
			return fmt.Errorf("%w: %s", ErrDuplicateHotkey, chord)
		}
		seen[chord] = struct{}{}
	}
	return nil
}

func validateServices(cfg Config) error {
	ids := make(map[string]struct{}, len(cfg.Services))
	definitions := make(map[domain.ProviderID]domain.ProviderDefinition, len(cfg.Services))
	for _, service := range cfg.Services {
		if service.ID == "" || service.ProviderID == "" || service.Name == "" {
			return fmt.Errorf("%w: incomplete service", ErrInvalidServiceReference)
		}
		if _, exists := ids[service.ID]; exists {
			return fmt.Errorf("%w: %s", ErrDuplicateService, service.ID)
		}
		ids[service.ID] = struct{}{}
		definition, ok := catalog.Definition(service.ProviderID)
		if !ok {
			return fmt.Errorf("%w: unknown provider %s", ErrInvalidServiceReference, service.ProviderID)
		}
		if err := catalog.ValidateService(service); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrInvalidServiceReference, service.ID, err)
		}
		definitions[service.ProviderID] = definition
	}
	if cfg.OCRServiceID != "" {
		if _, exists := ids[cfg.OCRServiceID]; !exists {
			return fmt.Errorf("%w: OCR service %s", ErrInvalidServiceReference, cfg.OCRServiceID)
		}
		service := serviceByID(cfg.Services, cfg.OCRServiceID)
		if !service.Enabled || definitions[service.ProviderID].Category != domain.ProviderOCR {
			return fmt.Errorf("%w: OCR service %s", ErrInvalidServiceReference, cfg.OCRServiceID)
		}
	}
	if cfg.PreferredTranslationServiceID != "" {
		if _, exists := ids[cfg.PreferredTranslationServiceID]; !exists {
			return fmt.Errorf(
				"%w: translation service %s",
				ErrInvalidServiceReference,
				cfg.PreferredTranslationServiceID,
			)
		}
		service := serviceByID(cfg.Services, cfg.PreferredTranslationServiceID)
		if !service.Enabled || definitions[service.ProviderID].Category != domain.ProviderTranslation {
			return fmt.Errorf(
				"%w: translation service %s",
				ErrInvalidServiceReference,
				cfg.PreferredTranslationServiceID,
			)
		}
	}
	return nil
}

func serviceByID(services []domain.ServiceInstance, id string) domain.ServiceInstance {
	for _, service := range services {
		if service.ID == id {
			return service
		}
	}
	return domain.ServiceInstance{}
}

func atomicWrite(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create settings temp file: %w", err)
	}
	temp := file.Name()
	defer os.Remove(temp)

	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return fmt.Errorf("set settings permissions: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return fmt.Errorf("write settings: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync settings: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close settings: %w", err)
	}
	if err := os.Rename(temp, path); err != nil {
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}
