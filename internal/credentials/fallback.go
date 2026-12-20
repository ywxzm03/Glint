package credentials

import (
	"context"
	"errors"

	"glint/internal/domain"

	"github.com/egoist/mygo"
)

type credentialStore interface {
	ReadCredential(context.Context, string) (domain.CredentialValues, error)
	WriteCredential(context.Context, string, domain.CredentialValues) error
	DeleteCredential(context.Context, string) error
}

// FallbackStore keeps credentials in the system keyring and falls back to a
// private profile file on desktops without a Secret Service.
type FallbackStore struct {
	primary  credentialStore
	fallback credentialStore
}

func NewFallbackStore(profileDir string) (*FallbackStore, error) {
	primary, err := NewStore(profileDir)
	if err != nil {
		return nil, err
	}
	fallback, err := NewFileStore(profileDir)
	if err != nil {
		return nil, err
	}
	return newFallbackStoreWith(primary, fallback), nil
}

func newFallbackStoreWith(primary, fallback credentialStore) *FallbackStore {
	return &FallbackStore{primary: primary, fallback: fallback}
}

func (s *FallbackStore) ReadCredential(
	ctx context.Context,
	ref string,
) (domain.CredentialValues, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	values, err := s.primary.ReadCredential(ctx, ref)
	if err == nil {
		return values, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, err
	}
	values, fallbackErr := s.fallback.ReadCredential(ctx, ref)
	if fallbackErr == nil {
		return values, nil
	}
	if errors.Is(fallbackErr, mygo.ErrSecretNotFound) {
		if errors.Is(err, mygo.ErrSecretNotFound) {
			return nil, err
		}
		return nil, fallbackErr
	}
	return nil, fallbackErr
}

func (s *FallbackStore) WriteCredential(
	ctx context.Context,
	ref string,
	values domain.CredentialValues,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.primary.WriteCredential(ctx, ref, values)
	if err == nil {
		_ = s.fallback.DeleteCredential(ctx, ref)
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	return s.fallback.WriteCredential(ctx, ref, values)
}

func (s *FallbackStore) DeleteCredential(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	primaryErr := s.primary.DeleteCredential(ctx, ref)
	if primaryErr != nil && !errors.Is(primaryErr, errors.ErrUnsupported) {
		return primaryErr
	}
	return s.fallback.DeleteCredential(ctx, ref)
}
