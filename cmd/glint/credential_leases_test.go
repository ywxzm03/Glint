package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"glint/internal/domain"
	"glint/internal/settings"
	"glint/internal/workflow"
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
	leases.markRetired("old")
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

func TestCredentialLeasesRetryRetiredDeleteAfterFailure(t *testing.T) {
	wantErr := errors.New("delete failed")
	reported := make(chan error, 1)
	deleted := make(chan struct{}, 1)
	attempts := 0
	leases := newCredentialLeases(
		func(context.Context, string) error {
			attempts++
			if attempts == 1 {
				return wantErr
			}
			deleted <- struct{}{}
			return nil
		},
		func(err error) { reported <- err },
	)
	release := leases.acquire([]domain.ServiceInstance{{SecretRef: "old"}}, nil)
	leases.markRetired("old")
	release()

	select {
	case err := <-reported:
		if !errors.Is(err, wantErr) {
			t.Fatalf("reported error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("first delete failure was not reported")
	}

	leases.flush()
	select {
	case <-deleted:
	case <-time.After(time.Second):
		t.Fatal("retired credential was not retried")
	}
}

func TestCredentialSnapshotCannotRetireBeforeInFlightOptionsAcquire(t *testing.T) {
	oldConfig := settings.DefaultConfig()
	oldConfig.Services = []domain.ServiceInstance{{
		ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL",
		Enabled: true, SecretRef: "services/deepl/old",
	}}
	newConfig := settings.CloneConfig(oldConfig)
	newConfig.Services[0].SecretRef = "services/deepl/new"

	deleted := make(chan string, 1)
	app := &appWindow{}
	app.credentials = newCredentialLeases(func(_ context.Context, ref string) error {
		deleted <- ref
		return nil
	}, nil)
	app.setConfig(oldConfig)

	optionsStarted := make(chan struct{})
	releaseOptions := make(chan struct{})
	options := app.leaseOptions(func() workflow.QueryOptions {
		query := workflow.QueryOptions{Services: app.currentConfig().Services}
		close(optionsStarted)
		<-releaseOptions
		return query
	})
	releaseCredentials := make(chan func(), 1)
	go func() {
		releaseCredentials <- options().ReleaseCredentials
	}()
	<-optionsStarted

	committed := make(chan struct{})
	go func() {
		app.replaceConfig(newConfig)
		close(committed)
	}()
	select {
	case <-committed:
		t.Fatal("config committed while an old credential snapshot was being acquired")
	case <-time.After(20 * time.Millisecond):
	}

	close(releaseOptions)
	release := <-releaseCredentials
	select {
	case <-committed:
	case <-time.After(time.Second):
		t.Fatal("config did not commit after credential acquisition")
	}
	select {
	case ref := <-deleted:
		t.Fatalf("credential %q deleted while acquired", ref)
	case <-time.After(20 * time.Millisecond):
	}

	release()
	select {
	case ref := <-deleted:
		if ref != "services/deepl/old" {
			t.Fatalf("deleted ref = %q", ref)
		}
	case <-time.After(time.Second):
		t.Fatal("retired credential was not deleted after release")
	}
}
