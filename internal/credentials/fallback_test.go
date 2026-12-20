package credentials

import (
	"context"
	"errors"
	"testing"

	"glint/internal/domain"

	"github.com/egoist/mygo"
)

type fakeCredentialStore struct {
	values map[string]domain.CredentialValues
	err    error
}

func (s *fakeCredentialStore) ReadCredential(
	_ context.Context,
	ref string,
) (domain.CredentialValues, error) {
	if s.err != nil {
		return nil, s.err
	}
	values, ok := s.values[ref]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return values, nil
}

func (s *fakeCredentialStore) WriteCredential(
	_ context.Context,
	ref string,
	values domain.CredentialValues,
) error {
	if s.err != nil {
		return s.err
	}
	if s.values == nil {
		s.values = map[string]domain.CredentialValues{}
	}
	s.values[ref] = values
	return nil
}

func (s *fakeCredentialStore) DeleteCredential(_ context.Context, ref string) error {
	if s.err != nil {
		return s.err
	}
	delete(s.values, ref)
	return nil
}

func TestFallbackStoreUsesFileWhenPrimaryUnsupported(t *testing.T) {
	primary := &fakeCredentialStore{err: errors.ErrUnsupported}
	fallback := &fakeCredentialStore{values: map[string]domain.CredentialValues{
		"service-1": {domain.FieldAPIKey: "secret"},
	}}
	store := newFallbackStoreWith(primary, fallback)
	values, err := store.ReadCredential(context.Background(), "service-1")
	if err != nil {
		t.Fatal(err)
	}
	if values[domain.FieldAPIKey] != "secret" {
		t.Fatalf("credential = %q", values[domain.FieldAPIKey])
	}
	if err := store.WriteCredential(context.Background(), "service-2", domain.CredentialValues{
		domain.FieldAPIKey: "other",
	}); err != nil {
		t.Fatal(err)
	}
	if fallback.values["service-2"][domain.FieldAPIKey] != "other" {
		t.Fatal("fallback write did not reach the file store")
	}
}

func TestFallbackStorePrefersPrimary(t *testing.T) {
	primary := &fakeCredentialStore{values: map[string]domain.CredentialValues{
		"service-1": {domain.FieldAPIKey: "primary"},
	}}
	fallback := &fakeCredentialStore{values: map[string]domain.CredentialValues{
		"service-1": {domain.FieldAPIKey: "file"},
	}}
	store := newFallbackStoreWith(primary, fallback)
	values, err := store.ReadCredential(context.Background(), "service-1")
	if err != nil {
		t.Fatal(err)
	}
	if values[domain.FieldAPIKey] != "primary" {
		t.Fatalf("credential = %q, want primary", values[domain.FieldAPIKey])
	}
}

func TestFallbackStoreReadsFileWhenPrimaryMissing(t *testing.T) {
	primary := &fakeCredentialStore{}
	fallback := &fakeCredentialStore{values: map[string]domain.CredentialValues{
		"service-1": {domain.FieldAPIKey: "file"},
	}}
	store := newFallbackStoreWith(primary, fallback)
	values, err := store.ReadCredential(context.Background(), "service-1")
	if err != nil {
		t.Fatal(err)
	}
	if values[domain.FieldAPIKey] != "file" {
		t.Fatalf("credential = %q, want file", values[domain.FieldAPIKey])
	}
}

func TestFallbackStoreWriteClearsFileAfterPrimarySucceeds(t *testing.T) {
	primary := &fakeCredentialStore{}
	fallback := &fakeCredentialStore{values: map[string]domain.CredentialValues{
		"service-1": {domain.FieldAPIKey: "file"},
	}}
	store := newFallbackStoreWith(primary, fallback)
	if err := store.WriteCredential(context.Background(), "service-1", domain.CredentialValues{
		domain.FieldAPIKey: "primary",
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := fallback.values["service-1"]; ok {
		t.Fatal("file credential was not cleared after primary write")
	}
}

func TestFallbackStoreDoesNotHideKeyringErrors(t *testing.T) {
	keyringErr := errors.New("keyring locked")
	primary := &fakeCredentialStore{err: keyringErr}
	fallback := &fakeCredentialStore{}
	store := newFallbackStoreWith(primary, fallback)
	if _, err := store.ReadCredential(context.Background(), "service-1"); !errors.Is(err, keyringErr) {
		t.Fatalf("read error = %v, want keyring locked", err)
	}
	if err := store.WriteCredential(
		context.Background(),
		"service-1",
		domain.CredentialValues{},
	); !errors.Is(err, keyringErr) {
		t.Fatalf("write error = %v, want keyring locked", err)
	}
}

func TestFallbackStoreDeleteRemovesBothStores(t *testing.T) {
	primary := &fakeCredentialStore{values: map[string]domain.CredentialValues{
		"service-1": {domain.FieldAPIKey: "primary"},
	}}
	fallback := &fakeCredentialStore{values: map[string]domain.CredentialValues{
		"service-1": {domain.FieldAPIKey: "file"},
	}}
	store := newFallbackStoreWith(primary, fallback)
	if err := store.DeleteCredential(context.Background(), "service-1"); err != nil {
		t.Fatal(err)
	}
	if len(primary.values) != 0 || len(fallback.values) != 0 {
		t.Fatalf("credentials remain: primary=%v fallback=%v", primary.values, fallback.values)
	}
}
