package credentials

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"glint/internal/domain"

	"github.com/egoist/mygo"
)

func TestFileStoreRoundTripsCredentials(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	values := domain.CredentialValues{
		domain.FieldAPIKey: "secret",
	}
	if err := store.WriteCredential(context.Background(), "service-1", values); err != nil {
		t.Fatal(err)
	}
	got, err := store.ReadCredential(context.Background(), "service-1")
	if err != nil {
		t.Fatal(err)
	}
	if got[domain.FieldAPIKey] != "secret" {
		t.Fatalf("credential = %q", got[domain.FieldAPIKey])
	}
	if err := store.DeleteCredential(context.Background(), "service-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadCredential(context.Background(), "service-1"); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("read after delete = %v, want ErrSecretNotFound", err)
	}
}

func TestFileStoreUsesPrivatePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not report POSIX file modes")
	}
	dir := filepath.Join(t.TempDir(), "profile")
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteCredential(context.Background(), "service-1", domain.CredentialValues{}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("credential file mode = %o, want 600", mode)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if mode := dirInfo.Mode().Perm(); mode != 0o700 {
		t.Fatalf("credential directory mode = %o, want 700", mode)
	}
}
