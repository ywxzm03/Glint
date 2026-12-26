//go:build darwin

package darwin

import (
	"context"
	"path/filepath"
	"testing"
)

func BenchmarkFileCredentialStoreRead(b *testing.B) {
	store := newFileCredentialStore(filepath.Join(b.TempDir(), "credentials.json"))
	if err := store.Write(context.Background(), "services/volcengine-ocr/1", []byte(`{"access_key":"ak","secret_key":"sk"}`)); err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := store.Read(ctx, "services/volcengine-ocr/1"); err != nil {
			b.Fatal(err)
		}
	}
}
