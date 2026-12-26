//go:build darwin

package darwin

import (
	"context"
	"errors"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/modules/macos"
)

func newSystemFrom(native macos.MacOS) *System {
	return newSystemWithCredentials(native, newKeychainCredentialStore(native))
}

func TestCaptureRegionMapsSharedTypes(t *testing.T) {
	native := &fakeNative{}
	system := newSystemFrom(native)

	image, err := system.CaptureRegion(context.Background(), domain.Region{
		DisplayID: "42",
		X:         10,
		Y:         20,
		Width:     300,
		Height:    200,
	}, domain.CaptureBudget{MaxEdge: 2048, WarnScaleBelow: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if native.region.DisplayID != 42 || native.region.Width != 300 || native.region.MaxEdge != 2048 {
		t.Fatalf("native region = %+v", native.region)
	}
	if image.Width != 600 || image.Height != 400 || string(image.PNG) != "png" || image.CaptureScale != 0.5 {
		t.Fatalf("image = %+v", image)
	}
}

func TestMapsNativePermissionError(t *testing.T) {
	system := newSystemFrom(&fakeNative{selectionErr: macos.ErrPermissionDenied})
	_, err := system.ReadSelection(context.Background(), 1)
	if err != domain.ErrPermissionDenied {
		t.Fatalf("error = %v", err)
	}
}

func TestCopySelectionMapsNativeNoSelection(t *testing.T) {
	system := newSystemFrom(&fakeNative{copyErr: macos.ErrNoSelection})
	_, err := system.CopySelection(context.Background(), 42)
	if err != domain.ErrNoSelection {
		t.Fatalf("error = %v", err)
	}
}

func TestSpeakUsesNormalizedSystemVoiceLanguage(t *testing.T) {
	native := &fakeNative{}
	system := newSystemFrom(native)

	started := false
	if err := system.Speak(context.Background(), "你好", "zh-Hans", func() { started = true }); err != nil {
		t.Fatal(err)
	}
	if native.spokenText != "你好" || native.spokenLanguage != "zh-CN" {
		t.Fatalf("spoken text/language = %q/%q", native.spokenText, native.spokenLanguage)
	}
	if !started {
		t.Fatal("native playback start did not reach the caller")
	}
}

type fakeNative struct {
	region             macos.Region
	selectionErr       error
	copyErr            error
	credentialServices []string
	spokenText         string
	spokenLanguage     string
}

func (f *fakeNative) Permissions() macos.Permissions {
	return macos.Permissions{Accessibility: true, ScreenCapture: true}
}

func (f *fakeNative) RequestAccessibility() bool {
	return true
}

func (f *fakeNative) RequestScreenCapture() bool {
	return true
}

func (f *fakeNative) FrontmostPID() int32 {
	return 7
}

func (f *fakeNative) ReadSelection(context.Context, int32) (string, error) {
	return "", f.selectionErr
}

func (f *fakeNative) CopySelection(context.Context, int32) (string, error) {
	return "", f.copyErr
}

func (f *fakeNative) PrepareCapture(context.Context) {}

func (f *fakeNative) CaptureRegion(_ context.Context, region macos.Region) (macos.Image, error) {
	f.region = region
	return macos.Image{PNG: []byte("png"), Width: 600, Height: 400, CaptureScale: 0.5}, nil
}

func (f *fakeNative) DetectLanguage(context.Context, string) (string, error) {
	return "zh-Hans", nil
}

func (f *fakeNative) Speak(_ context.Context, text, language string) iter.Seq2[bool, error] {
	f.spokenText = text
	f.spokenLanguage = language
	return func(yield func(bool, error) bool) { yield(true, nil) }
}

func (f *fakeNative) ReadCredential(_ context.Context, service, _ string) ([]byte, error) {
	f.credentialServices = append(f.credentialServices, service)
	return []byte(`{"api_key":"secret"}`), nil
}

func (f *fakeNative) WriteCredential(_ context.Context, service, _ string, _ []byte) error {
	f.credentialServices = append(f.credentialServices, service)
	return nil
}

func (f *fakeNative) DeleteCredential(_ context.Context, service, _ string) error {
	f.credentialServices = append(f.credentialServices, service)
	return nil
}

func (f *fakeNative) Close() error {
	return nil
}

func TestCredentialOperationsUseVersionedService(t *testing.T) {
	native := &fakeNative{}
	system := newSystemFrom(native)

	if _, err := system.ReadCredential(context.Background(), "services/zhipu/live"); err != nil {
		t.Fatal(err)
	}
	if err := system.WriteCredential(context.Background(), "services/zhipu/live", domain.CredentialValues{
		domain.FieldAPIKey: "secret",
	}); err != nil {
		t.Fatal(err)
	}
	if err := system.DeleteCredential(context.Background(), "services/zhipu/live"); err != nil {
		t.Fatal(err)
	}

	want := []string{"Glint.credentials.v2", "Glint.credentials.v2", "Glint.credentials.v2"}
	if len(native.credentialServices) != len(want) {
		t.Fatalf("credential services = %#v, want %#v", native.credentialServices, want)
	}
	for i := range want {
		if native.credentialServices[i] != want[i] {
			t.Fatalf("credential services = %#v, want %#v", native.credentialServices, want)
		}
	}
}

func TestUnstableSignatureUsesLocalCredentialStore(t *testing.T) {
	tests := []struct {
		name string
		info string
		want bool
	}{
		{
			name: "ad hoc",
			info: "CodeDirectory flags=0x2(adhoc)\nSignature=adhoc\nTeamIdentifier=not set",
			want: true,
		},
		{
			name: "unsigned",
			info: "code object is not signed at all",
			want: true,
		},
		{
			name: "developer signed",
			info: "CodeDirectory flags=0x0(none)\nSignature=Developer ID Application\nTeamIdentifier=ABCDE12345",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := unstableCodeSignature(tt.info); got != tt.want {
				t.Fatalf("unstableCodeSignature() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLocalCredentialStoreAvoidsKeychain(t *testing.T) {
	native := &fakeNative{}
	path := filepath.Join(t.TempDir(), "credentials.json")
	system := newSystemWithCredentials(native, newFileCredentialStore(path))

	if err := system.WriteCredential(context.Background(), "services/zhipu/dev", domain.CredentialValues{
		domain.FieldAPIKey: "secret",
	}); err != nil {
		t.Fatal(err)
	}
	values, err := system.ReadCredential(context.Background(), "services/zhipu/dev")
	if err != nil {
		t.Fatal(err)
	}
	if values[domain.FieldAPIKey] != "secret" {
		t.Fatalf("credential = %#v", values)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("credential file mode = %o, want 600", got)
	}
	if err := system.DeleteCredential(context.Background(), "services/zhipu/dev"); err != nil {
		t.Fatal(err)
	}
	if _, err := system.ReadCredential(context.Background(), "services/zhipu/dev"); err == nil {
		t.Fatal("deleted credential was readable")
	}
	if joined := strings.Join(native.credentialServices, ","); joined != "" {
		t.Fatalf("development credentials unexpectedly used Keychain: %s", joined)
	}
}

func TestLocalCredentialStoresDoNotLoseConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	first := newFileCredentialStore(path)
	second := newFileCredentialStore(path)

	start := make(chan struct{})
	errs := make(chan error, 2)
	var count sync.WaitGroup
	count.Add(2)
	for _, write := range []struct {
		store credentialStore
		ref   string
		key   string
	}{
		{first, "services/zhipu/live", "api_key"},
		{second, "services/volcengine-ocr/live", "access_key"},
	} {
		write := write
		go func() {
			defer count.Done()
			<-start
			errs <- write.store.Write(context.Background(), write.ref, []byte(`{"`+write.key+`":"secret"}`))
		}()
	}
	close(start)
	count.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, ref := range []string{"services/zhipu/live", "services/volcengine-ocr/live"} {
		if _, err := first.Read(context.Background(), ref); err != nil {
			t.Fatalf("credential %q was lost: %v", ref, err)
		}
	}
}

func TestFileCredentialStoreHonorsContextWhileLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	store := newFileCredentialStore(path)
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	errs := make(chan error, 1)
	go func() {
		errs <- store.Write(ctx, "services/zhipu/dev", []byte(`{"api_key":"secret"}`))
	}()

	select {
	case err := <-errs:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want context deadline", err)
		}
		if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
			t.Fatalf("write ignored the deadline for %s", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("credential write ignored context while waiting for the file lock")
	}
}

func TestDevelopmentCredentialStoreUsesProvidedProfileDirectory(t *testing.T) {
	profileDir := t.TempDir()
	store, err := newDevelopmentCredentialStore(profileDir)
	if err != nil {
		t.Fatal(err)
	}
	system := newSystemWithCredentials(&fakeNative{}, store)
	if err := system.WriteCredential(
		context.Background(),
		"services/zhipu/dev",
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(profileDir, "credentials.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("credential file was not written to the profile: %v", err)
	}
	values, err := system.ReadCredential(context.Background(), "services/zhipu/dev")
	if err != nil {
		t.Fatal(err)
	}
	if values["api_key"] != "secret" {
		t.Fatalf("credential = %#v", values)
	}
}
