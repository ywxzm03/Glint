//go:build darwin

package darwin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"glint/modules/macos"
)

type credentialStore interface {
	Read(context.Context, string) ([]byte, error)
	Write(context.Context, string, []byte) error
	Delete(context.Context, string) error
}

type keychainCredentialStore struct {
	native macos.MacOS
}

func newKeychainCredentialStore(native macos.MacOS) credentialStore {
	return keychainCredentialStore{native: native}
}

func (s keychainCredentialStore) Read(ctx context.Context, ref string) ([]byte, error) {
	return s.native.ReadCredential(ctx, credentialService, ref)
}

func (s keychainCredentialStore) Write(ctx context.Context, ref string, data []byte) error {
	return s.native.WriteCredential(ctx, credentialService, ref, data)
}

func (s keychainCredentialStore) Delete(ctx context.Context, ref string) error {
	return s.native.DeleteCredential(ctx, credentialService, ref)
}

type fileCredentialStore struct {
	path string
	lock chan struct{}
}

type fileCredentialData struct {
	Credentials map[string]map[string][]byte `json:"credentials"`
}

func newDevelopmentCredentialStore(profileDir string) (credentialStore, error) {
	if profileDir == "" {
		return nil, errors.New("credential profile directory is empty")
	}
	path := filepath.Join(profileDir, "credentials.json")
	return newFileCredentialStore(path), nil
}

func newFileCredentialStore(path string) credentialStore {
	lock := make(chan struct{}, 1)
	lock <- struct{}{}
	return &fileCredentialStore{path: path, lock: lock}
}

func (s *fileCredentialStore) Read(ctx context.Context, ref string) ([]byte, error) {
	var value []byte
	err := s.withFileLock(ctx, func() error {
		data, err := s.load()
		if err != nil {
			return err
		}
		stored, ok := data.Credentials[credentialService][ref]
		if !ok {
			return macos.ErrCredential
		}
		value = append([]byte(nil), stored...)
		return nil
	})
	return value, err
}

func (s *fileCredentialStore) Write(ctx context.Context, ref string, value []byte) error {
	return s.withFileLock(ctx, func() error {
		data, err := s.load()
		if err != nil {
			return err
		}
		if data.Credentials[credentialService] == nil {
			data.Credentials[credentialService] = map[string][]byte{}
		}
		data.Credentials[credentialService][ref] = append([]byte(nil), value...)
		return s.save(data)
	})
}

func (s *fileCredentialStore) Delete(ctx context.Context, ref string) error {
	return s.withFileLock(ctx, func() error {
		data, err := s.load()
		if err != nil {
			return err
		}
		credentials := data.Credentials[credentialService]
		if credentials == nil {
			return nil
		}
		if _, ok := credentials[ref]; !ok {
			return nil
		}
		delete(credentials, ref)
		return s.save(data)
	})
}

func (s *fileCredentialStore) withFileLock(
	ctx context.Context,
	action func() error,
) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.lock:
	}
	defer func() {
		s.lock <- struct{}{}
	}()

	if err := ensureCredentialDirectory(filepath.Dir(s.path)); err != nil {
		return err
	}
	lock, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open credential lock: %w", err)
	}
	defer func() {
		if closeErr := lock.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close credential lock: %w", closeErr)
		}
	}()
	if err := lock.Chmod(0o600); err != nil {
		return fmt.Errorf("protect credential lock: %w", err)
	}
	if err := flockExclusive(ctx, int(lock.Fd())); err != nil {
		return err
	}
	defer func() {
		if unlockErr := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err == nil && unlockErr != nil {
			err = fmt.Errorf("unlock credential store: %w", unlockErr)
		}
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	return action()
}

func flockExclusive(ctx context.Context, fd int) error {
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return fmt.Errorf("lock credential store: %w", err)
		}
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *fileCredentialStore) load() (fileCredentialData, error) {
	data := fileCredentialData{Credentials: map[string]map[string][]byte{}}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return data, nil
	}
	if err != nil {
		return fileCredentialData{}, fmt.Errorf("read credentials: %w", err)
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return fileCredentialData{}, fmt.Errorf("decode credentials: %w", err)
	}
	if data.Credentials == nil {
		data.Credentials = map[string]map[string][]byte{}
	}
	return data, nil
}

func (s *fileCredentialStore) save(data fileCredentialData) error {
	if err := ensureCredentialDirectory(filepath.Dir(s.path)); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode credentials: %w", err)
	}
	raw = append(raw, '\n')
	return atomicWriteCredentialFile(s.path, raw)
}

func ensureCredentialDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create credential directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("protect credential directory: %w", err)
	}
	return nil
}

func atomicWriteCredentialFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".credentials-*.tmp")
	if err != nil {
		return fmt.Errorf("create credential temp file: %w", err)
	}
	temp := file.Name()
	defer os.Remove(temp)

	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return fmt.Errorf("protect credential file: %w", err)
	}
	if _, err := file.Write(data); err != nil {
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
	if err := os.Rename(temp, path); err != nil {
		return fmt.Errorf("replace credentials: %w", err)
	}
	return nil
}

var _ credentialStore = keychainCredentialStore{}
var _ credentialStore = (*fileCredentialStore)(nil)
