package settings

import (
	"context"
	"maps"
	"sync"

	"glint/internal/domain"
)

// CachedCredentialStore caches credential reads in memory across OCR and
// translation requests so repeated lookups avoid Keychain IPC or file locking.
type CachedCredentialStore struct {
	inner CredentialStore

	mu    sync.RWMutex
	cache map[string]domain.CredentialValues
}

func NewCachedCredentialStore(inner CredentialStore) CredentialStore {
	if inner == nil {
		return nil
	}
	return &CachedCredentialStore{
		inner: inner,
		cache: make(map[string]domain.CredentialValues),
	}
}

func (s *CachedCredentialStore) ReadCredential(
	ctx context.Context,
	ref string,
) (domain.CredentialValues, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	if cached, ok := s.cache[ref]; ok {
		cloned := maps.Clone(cached)
		s.mu.RUnlock()
		return cloned, nil
	}
	s.mu.RUnlock()

	values, err := s.inner.ReadCredential(ctx, ref)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cache[ref] = maps.Clone(values)
	s.mu.Unlock()
	return values, nil
}

func (s *CachedCredentialStore) WriteCredential(
	ctx context.Context,
	ref string,
	values domain.CredentialValues,
) error {
	if err := s.inner.WriteCredential(ctx, ref, values); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.cache, ref)
	s.mu.Unlock()
	return nil
}

func (s *CachedCredentialStore) DeleteCredential(ctx context.Context, ref string) error {
	if err := s.inner.DeleteCredential(ctx, ref); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.cache, ref)
	s.mu.Unlock()
	return nil
}
