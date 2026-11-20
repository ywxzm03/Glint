package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/settings"
)

func TestSaveServiceKeepsOldCredentialUntilInflightTaskReleasesIt(t *testing.T) {
	store, err := settings.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := settings.DefaultConfig()
	cfg.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/old",
		Options:    domain.ServiceOptions{},
	}}
	initial, err := store.Save(cfg)
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var deleted []string
	runtime := &runtimeServices{
		WriteCredential: func(context.Context, string, domain.CredentialValues) error {
			return nil
		},
		ReadCredential: func(context.Context, string) (domain.CredentialValues, error) {
			return domain.CredentialValues{domain.FieldAPIKey: "new-secret"}, nil
		},
		DeleteCredential: func(_ context.Context, ref string) error {
			mu.Lock()
			deleted = append(deleted, ref)
			mu.Unlock()
			return nil
		},
	}
	app := &appWindow{
		store:       store,
		runtime:     runtime,
		credentials: newCredentialLeases(runtime.DeleteCredential, nil),
	}
	app.setConfig(initial)
	release := app.credentials.acquire(initial.Services, nil)

	service := initial.Services[0]
	service.SecretRef = ""
	if _, err := app.saveService(
		service,
		domain.CredentialValues{domain.FieldAPIKey: "new-secret"},
	); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(deleted) != 0 {
		t.Fatalf("old credential deleted during in-flight task: %q", deleted)
	}
	mu.Unlock()

	release()
	deadline := time.Now().Add(time.Second)
	for {
		mu.Lock()
		count := len(deleted)
		var first string
		if count > 0 {
			first = deleted[0]
		}
		mu.Unlock()
		if count == 1 && first == "services/deepl/old" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("retired credential deletions = %q", deleted)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCredentialLeasesReportDeferredDeleteFailure(t *testing.T) {
	wantErr := errors.New("delete failed")
	reported := make(chan error, 1)
	leases := newCredentialLeases(
		func(context.Context, string) error { return wantErr },
		func(err error) { reported <- err },
	)
	release := leases.acquire([]domain.ServiceInstance{{SecretRef: "old"}}, nil)
	leases.retire("old")
	release()

	select {
	case err := <-reported:
		if !errors.Is(err, wantErr) {
			t.Fatalf("reported error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("deferred delete failure was not reported")
	}
}
