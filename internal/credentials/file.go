package credentials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"glint/internal/domain"

	"github.com/egoist/mygo"
)

// FileStore keeps credentials in the profile directory for desktops without
// a Secret Service. The profile lock keeps one process writing the file.
type FileStore struct {
	path string
	mu   sync.Mutex
}

type fileStoreData struct {
	Credentials map[string]domain.CredentialValues `json:"credentials"`
}

func NewFileStore(profileDir string) (*FileStore, error) {
	if profileDir == "" {
		return nil, errors.New("credential profile directory is empty")
	}
	return &FileStore{path: filepath.Join(profileDir, "credentials.json")}, nil
}

func (s *FileStore) ReadCredential(
	ctx context.Context,
	ref string,
) (domain.CredentialValues, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ref == "" {
		return nil, errors.New("credential reference is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := s.load()
	if err != nil {
		return nil, err
	}
	values, ok := data.Credentials[ref]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	copied := make(domain.CredentialValues, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied, nil
}

func (s *FileStore) WriteCredential(
	ctx context.Context,
	ref string,
	values domain.CredentialValues,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if ref == "" {
		return errors.New("credential reference is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := s.load()
	if err != nil {
		return err
	}
	copied := make(domain.CredentialValues, len(values))
	for key, value := range values {
		copied[key] = value
	}
	data.Credentials[ref] = copied
	return s.save(data)
}

func (s *FileStore) DeleteCredential(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if ref == "" {
		return errors.New("credential reference is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := s.load()
	if err != nil {
		return err
	}
	if _, ok := data.Credentials[ref]; !ok {
		return nil
	}
	delete(data.Credentials, ref)
	return s.save(data)
}

func (s *FileStore) load() (fileStoreData, error) {
	data := fileStoreData{Credentials: map[string]domain.CredentialValues{}}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return data, nil
	}
	if err != nil {
		return fileStoreData{}, fmt.Errorf("read credentials: %w", err)
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return fileStoreData{}, fmt.Errorf("decode credentials: %w", err)
	}
	if data.Credentials == nil {
		data.Credentials = map[string]domain.CredentialValues{}
	}
	return data, nil
}

func (s *FileStore) save(data fileStoreData) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create credential directory: %w", err)
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode credentials: %w", err)
	}
	raw = append(raw, '\n')

	file, err := os.CreateTemp(dir, ".credentials-*.tmp")
	if err != nil {
		return fmt.Errorf("create credential temp file: %w", err)
	}
	temp := file.Name()
	defer os.Remove(temp)

	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return fmt.Errorf("protect credential file: %w", err)
	}
	if _, err := file.Write(raw); err != nil {
		file.Close()
		return fmt.Errorf("write credentials: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync credentials: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close credentials: %w", err)
	}
	if err := os.Rename(temp, s.path); err != nil {
		return fmt.Errorf("replace credentials: %w", err)
	}
	return nil
}
