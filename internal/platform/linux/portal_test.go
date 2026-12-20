//go:build linux

package linux

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestPortalScreenshotURIExtractsResult(t *testing.T) {
	uri, err := portalScreenshotURI([]any{
		uint32(0),
		map[string]dbus.Variant{"uri": dbus.MakeVariant("file:///tmp/shot.png")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if uri != "file:///tmp/shot.png" {
		t.Fatalf("uri = %q, want file:///tmp/shot.png", uri)
	}
}

func TestPortalScreenshotURIMapsCancelledResponse(t *testing.T) {
	_, err := portalScreenshotURI([]any{uint32(1), map[string]dbus.Variant{}})
	if !errors.Is(err, errPortalCancelled) {
		t.Fatalf("error = %v, want errPortalCancelled", err)
	}
}

func TestPortalScreenshotURIRejectsMissingResult(t *testing.T) {
	_, err := portalScreenshotURI([]any{uint32(0), map[string]dbus.Variant{}})
	if err == nil {
		t.Fatal("expected an error for a missing uri")
	}
}

func TestReadPortalScreenshotFileReadsLocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shot.png")
	want := []byte("png-data")
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readPortalScreenshotFile("file://" + filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("data = %q, want %q", got, want)
	}
}

func TestReadPortalScreenshotFileRejectsNonFileURI(t *testing.T) {
	if _, err := readPortalScreenshotFile("https://example.com/shot.png"); err == nil {
		t.Fatal("expected an error for a non-file uri")
	}
}
