package credentials

import (
	"context"
	"errors"
	"testing"

	"glint/internal/domain"
)

type memoryBackend struct {
	values map[string][]byte
}

func (b *memoryBackend) Set(key string, value []byte) error {
	b.values[key] = append([]byte(nil), value...)
	return nil
}

func (b *memoryBackend) Get(key string) ([]byte, error) {
	value, ok := b.values[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return append([]byte(nil), value...), nil
}

func (b *memoryBackend) Delete(key string) error {
	delete(b.values, key)
	return nil
}

type fakeSecretService struct {
	values map[string][]byte
}

func (s *fakeSecretService) Set(key string, value []byte) error {
	s.values[key] = append([]byte(nil), value...)
	return nil
}

func (s *fakeSecretService) Get(key string) ([]byte, error) {
	value, ok := s.values[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return append([]byte(nil), value...), nil
}

func (s *fakeSecretService) Delete(key string) error {
	delete(s.values, key)
	return nil
}

func TestNewStoreRejectsEmptyProfile(t *testing.T) {
	if _, err := NewStore(""); err == nil {
		t.Fatal("NewStore accepted an empty profile")
	}
}

func TestMyGoBackendDelegatesToSecretService(t *testing.T) {
	secrets := &fakeSecretService{values: map[string][]byte{}}
	store := NewStoreWithBackend(myGoBackend{secrets: secrets})

	if err := store.WriteCredential(
		context.Background(),
		"service-1",
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.ReadCredential(context.Background(), "service-1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded[domain.FieldAPIKey] != "secret" {
		t.Fatalf("credentials = %#v", loaded)
	}
	if err := store.DeleteCredential(context.Background(), "service-1"); err != nil {
		t.Fatal(err)
	}
}

func TestStoreRoundTripsCredentialValues(t *testing.T) {
	store := NewStoreWithBackend(&memoryBackend{values: map[string][]byte{}})
	values := domain.CredentialValues{
		domain.FieldAccessKey: "access",
		domain.FieldSecretKey: "secret",
	}

	if err := store.WriteCredential(context.Background(), "service-1", values); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.ReadCredential(context.Background(), "service-1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded[domain.FieldAccessKey] != "access" || loaded[domain.FieldSecretKey] != "secret" {
		t.Fatalf("credentials = %#v", loaded)
	}
}

func TestStoreDeletesCredential(t *testing.T) {
	backend := &memoryBackend{values: map[string][]byte{
		"service-1": []byte(`{"api_key":"secret"}`),
	}}
	store := NewStoreWithBackend(backend)

	if err := store.DeleteCredential(context.Background(), "service-1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := backend.values["service-1"]; ok {
		t.Fatal("credential was not deleted")
	}
}

func TestServiceForProfileSeparatesProfiles(t *testing.T) {
	first := serviceForProfile("/tmp/glint/one")
	second := serviceForProfile("/tmp/glint/two")
	if first == second {
		t.Fatalf("profile services are equal: %q", first)
	}
	if len(first) > 256 {
		t.Fatalf("profile service is too long: %d", len(first))
	}
}
