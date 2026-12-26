package settings

import (
	"context"
	"errors"
	"maps"
	"testing"

	"glint/internal/domain"
)

type countingCredentialStore struct {
	values map[string]domain.CredentialValues
	reads  int
}

func (s *countingCredentialStore) ReadCredential(_ context.Context, ref string) (domain.CredentialValues, error) {
	s.reads++
	val, ok := s.values[ref]
	if !ok {
		return nil, errors.New("not found")
	}
	return maps.Clone(val), nil
}

func (s *countingCredentialStore) WriteCredential(_ context.Context, ref string, values domain.CredentialValues) error {
	s.values[ref] = maps.Clone(values)
	return nil
}

func (s *countingCredentialStore) DeleteCredential(_ context.Context, ref string) error {
	delete(s.values, ref)
	return nil
}

func TestCachedCredentialStoreCachesAndInvalidates(t *testing.T) {
	inner := &countingCredentialStore{
		values: map[string]domain.CredentialValues{
			"ref-1": {domain.FieldAPIKey: "secret-1"},
		},
	}
	store := NewCachedCredentialStore(inner)
	ctx := context.Background()

	got, err := store.ReadCredential(ctx, "ref-1")
	if err != nil || got[domain.FieldAPIKey] != "secret-1" {
		t.Fatalf("first read = %v, %v", got, err)
	}
	got[domain.FieldAPIKey] = "mutated"

	got2, err := store.ReadCredential(ctx, "ref-1")
	if err != nil || got2[domain.FieldAPIKey] != "secret-1" {
		t.Fatalf("cached read = %v, %v", got2, err)
	}
	if inner.reads != 1 {
		t.Fatalf("inner reads = %d, want 1", inner.reads)
	}

	if err := store.WriteCredential(ctx, "ref-1", domain.CredentialValues{domain.FieldAPIKey: "secret-2"}); err != nil {
		t.Fatal(err)
	}
	got3, err := store.ReadCredential(ctx, "ref-1")
	if err != nil || got3[domain.FieldAPIKey] != "secret-2" {
		t.Fatalf("read after write = %v, %v", got3, err)
	}
	if inner.reads != 2 {
		t.Fatalf("inner reads after write = %d, want 2 (verifies backing store)", inner.reads)
	}
	got4, err := store.ReadCredential(ctx, "ref-1")
	if err != nil || got4[domain.FieldAPIKey] != "secret-2" {
		t.Fatalf("cached read after write = %v, %v", got4, err)
	}
	if inner.reads != 2 {
		t.Fatalf("inner reads after cached read = %d, want 2", inner.reads)
	}

	if err := store.DeleteCredential(ctx, "ref-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadCredential(ctx, "ref-1"); err == nil {
		t.Fatal("expected error reading deleted credential")
	}
	if inner.reads != 3 {
		t.Fatalf("inner reads after delete = %d, want 3", inner.reads)
	}
}

func BenchmarkCachedCredentialStoreRead(b *testing.B) {
	inner := &countingCredentialStore{
		values: map[string]domain.CredentialValues{
			"services/volcengine-ocr/1": {domain.FieldAccessKey: "ak", domain.FieldSecretKey: "sk"},
		},
	}
	store := NewCachedCredentialStore(inner)
	ctx := context.Background()
	if _, err := store.ReadCredential(ctx, "services/volcengine-ocr/1"); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := store.ReadCredential(ctx, "services/volcengine-ocr/1"); err != nil {
			b.Fatal(err)
		}
	}
}
