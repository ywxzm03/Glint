package credentials

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"glint/internal/domain"

	"github.com/egoist/mygo"
)

type backend interface {
	Set(string, []byte) error
	Get(string) ([]byte, error)
	Delete(string) error
}

type secretService interface {
	Set(string, []byte) error
	Get(string) ([]byte, error)
	Delete(string) error
}

type Store struct {
	backend backend
}

func NewStore(profileDir string) (*Store, error) {
	if profileDir == "" {
		return nil, errors.New("credential profile directory is empty")
	}
	return NewStoreWithBackend(myGoBackend{
		secrets: mygo.Secrets.Service(serviceForProfile(profileDir)),
	}), nil
}

func NewStoreWithBackend(backend backend) *Store {
	return &Store{backend: backend}
}

func (s *Store) ReadCredential(
	ctx context.Context,
	ref string,
) (domain.CredentialValues, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ref == "" {
		return nil, errors.New("credential reference is empty")
	}
	data, err := s.backend.Get(ref)
	if err != nil {
		return nil, fmt.Errorf("read credential: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var values domain.CredentialValues
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("decode credential: %w", err)
	}
	return values, nil
}

func (s *Store) WriteCredential(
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
	data, err := json.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode credential: %w", err)
	}
	if err := s.backend.Set(ref, data); err != nil {
		return fmt.Errorf("write credential: %w", err)
	}
	return ctx.Err()
}

func (s *Store) DeleteCredential(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if ref == "" {
		return errors.New("credential reference is empty")
	}
	if err := s.backend.Delete(ref); err != nil {
		return fmt.Errorf("delete credential: %w", err)
	}
	return ctx.Err()
}

type myGoBackend struct {
	secrets secretService
}

func (b myGoBackend) Set(key string, value []byte) error {
	return b.secrets.Set(key, value)
}

func (b myGoBackend) Get(key string) ([]byte, error) {
	return b.secrets.Get(key)
}

func (b myGoBackend) Delete(key string) error {
	return b.secrets.Delete(key)
}

func serviceForProfile(profileDir string) string {
	sum := sha256.Sum256([]byte(profileDir))
	return "local.glint.credentials.v1:" + hex.EncodeToString(sum[:16])
}
