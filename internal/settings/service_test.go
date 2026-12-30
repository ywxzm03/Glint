package settings

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"glint/internal/domain"
)

type memoryCredentialStore struct {
	mu       sync.Mutex
	values   map[string]domain.CredentialValues
	write    func(string, domain.CredentialValues) error
	read     func(string) (domain.CredentialValues, error)
	deleteFn func(string) error
	deletes  []string
	deleted  chan string
}

func newMemoryCredentialStore() *memoryCredentialStore {
	return &memoryCredentialStore{
		values:  map[string]domain.CredentialValues{},
		deleted: make(chan string, 32),
	}
}

func (s *memoryCredentialStore) ReadCredential(
	_ context.Context,
	ref string,
) (domain.CredentialValues, error) {
	s.mu.Lock()
	read := s.read
	s.mu.Unlock()
	if read != nil {
		return read(ref)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	values, ok := s.values[ref]
	if !ok {
		return nil, errors.New("credential missing")
	}
	return values, nil
}

func (s *memoryCredentialStore) WriteCredential(
	_ context.Context,
	ref string,
	values domain.CredentialValues,
) error {
	s.mu.Lock()
	write := s.write
	s.mu.Unlock()
	if write != nil {
		return write(ref, values)
	}
	s.mu.Lock()
	s.values[ref] = values
	s.mu.Unlock()
	return nil
}

func (s *memoryCredentialStore) DeleteCredential(_ context.Context, ref string) error {
	s.mu.Lock()
	deleteFn := s.deleteFn
	s.mu.Unlock()
	var err error
	if deleteFn != nil {
		err = deleteFn(ref)
	}
	s.mu.Lock()
	s.deletes = append(s.deletes, ref)
	if err == nil {
		delete(s.values, ref)
	}
	deleted := s.deleted
	s.mu.Unlock()
	if deleted != nil {
		select {
		case deleted <- ref:
		default:
		}
	}
	return err
}

func (s *memoryCredentialStore) setCredential(ref string, values domain.CredentialValues) {
	s.mu.Lock()
	s.values[ref] = values
	s.mu.Unlock()
}

func (s *memoryCredentialStore) credential(ref string, key domain.ProviderFieldKey) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values[ref][key]
}

func (s *memoryCredentialStore) deleteRefs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.deletes...)
}

func (s *memoryCredentialStore) credentialCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.values)
}

func TestManagerSaveServicePersistsRotatedCredentialAndNotifies(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	credentials := newMemoryCredentialStore()
	manager := newTestManager(t, store, initial, credentials)
	var notified Config
	unsubscribe := manager.Subscribe(func(_, current Config) {
		notified = current
	})
	defer unsubscribe()

	saved, err := manager.SaveService(
		domain.ServiceInstance{
			ID:         "deepl",
			ProviderID: domain.ProviderDeepL,
			Name:       "DeepL",
			Enabled:    true,
		},
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	)
	if err != nil {
		t.Fatal(err)
	}
	savedService := serviceByID(saved.Services, "deepl")
	if savedService.ID != "deepl" || savedService.SecretRef == "" {
		t.Fatalf("saved services = %+v", saved.Services)
	}
	if notified.Revision != saved.Revision {
		t.Fatalf("notified revision = %d, want %d", notified.Revision, saved.Revision)
	}
	ref := savedService.SecretRef
	if got := credentials.credential(ref, domain.FieldAPIKey); got != "secret" {
		t.Fatalf("stored credential = %q", got)
	}
	persisted, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if persistedRef := serviceByID(persisted.Services, "deepl").SecretRef; persistedRef != ref {
		t.Fatalf("persisted credential ref = %q, want %q", persistedRef, ref)
	}
}

func TestManagerSavePreferencesRejectsServiceMutation(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	manager := newTestManager(t, store, initial, newMemoryCredentialStore())
	cfg := manager.Current()
	cfg.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
	}}

	if _, err := manager.SavePreferences(cfg); err == nil {
		t.Fatal("preferences unexpectedly modified services")
	}
	if services := manager.Current().Services; !sameServices(services, initial.Services) {
		t.Fatalf("preference failure changed services: %+v", services)
	}
}

func TestManagerSaveServiceDeletesNewCredentialWhenConfigCommitConflicts(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	credentials := newMemoryCredentialStore()
	manager := newTestManager(t, store, initial, credentials)

	concurrent := initial
	concurrent.Theme = "light"
	if _, err := store.Save(concurrent); err != nil {
		t.Fatal(err)
	}
	_, err := manager.SaveService(
		domain.ServiceInstance{
			ID:         "deepl",
			ProviderID: domain.ProviderDeepL,
			Name:       "DeepL",
			Enabled:    true,
		},
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	)
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("error = %v, want ErrRevisionConflict", err)
	}
	waitForCredentialDelete(t, credentials, 1)
	if credentials.credentialCount() != 0 {
		t.Fatalf("credential count = %d", credentials.credentialCount())
	}
	if current := manager.Current(); current.Revision != initial.Revision {
		t.Fatalf("current revision = %d, want %d", current.Revision, initial.Revision)
	}
}

func TestManagerSaveServiceCleansPartiallyWrittenCredential(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	credentials := newMemoryCredentialStore()
	credentials.write = func(ref string, values domain.CredentialValues) error {
		credentials.setCredential(ref, values)
		return errors.New("write failed")
	}
	manager := newTestManager(t, store, initial, credentials)

	_, err := manager.SaveService(
		domain.ServiceInstance{
			ID:         "deepl",
			ProviderID: domain.ProviderDeepL,
			Name:       "DeepL",
			Enabled:    true,
		},
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	)
	if err == nil {
		t.Fatal("credential write failure was ignored")
	}
	waitForCredentialDelete(t, credentials, 1)
	if credentials.credentialCount() != 0 {
		t.Fatalf("credential count = %d", credentials.credentialCount())
	}
}

func TestManagerSaveServicePreservesExistingCredentialWithoutReplacement(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	initial := DefaultConfig()
	initial.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/existing",
	}}
	initial, err = store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}
	credentials := newMemoryCredentialStore()
	credentials.write = func(string, domain.CredentialValues) error {
		t.Fatal("saving non-secret fields must not rotate credentials")
		return nil
	}
	manager := newTestManager(t, store, initial, credentials)
	service := initial.Services[0]
	saved, err := manager.SaveService(service, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Services[0].SecretRef; got != "services/deepl/existing" {
		t.Fatalf("secret ref = %q", got)
	}
	reopened, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Services[0].SecretRef; got != "services/deepl/existing" {
		t.Fatalf("persisted secret ref = %q", got)
	}
}

func TestManagerSaveServiceRejectsClearedCredentialReference(t *testing.T) {
	store := openTestStore(t)
	initial := DefaultConfig()
	initial.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/existing",
	}}
	initial, err := store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t, store, initial, newMemoryCredentialStore())
	service := initial.Services[0]
	service.SecretRef = ""

	if _, err := manager.SaveService(service, nil); err == nil {
		t.Fatal("cleared credential reference should be rejected without replacement")
	}
	if got := manager.Current().Services[0].SecretRef; got != "services/deepl/existing" {
		t.Fatalf("credential reference changed to %q", got)
	}
}

func TestManagerSaveServiceRejectsUnknownSecretReference(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	manager := newTestManager(t, store, initial, newMemoryCredentialStore())

	_, err := manager.SaveService(
		domain.ServiceInstance{
			ID:         "deepl",
			ProviderID: domain.ProviderDeepL,
			Name:       "DeepL",
			Enabled:    true,
			SecretRef:  "services/deepl/stale",
		},
		nil,
	)
	if err == nil {
		t.Fatal("unreferenced credential ref should be rejected without secret values")
	}
	if services := manager.Current().Services; !sameServices(services, initial.Services) {
		t.Fatalf("services saved with stale secret ref: %+v", services)
	}
}

func TestManagerCredentialSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	initial := saveDefaultConfig(t, store)
	credentials := newMemoryCredentialStore()
	manager := newTestManager(t, store, initial, credentials)
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: domain.ProviderZhipu,
		Name:       "智谱翻译",
		Enabled:    true,
		Options: domain.ServiceOptions{
			domain.FieldModel: "glm-4-flash",
		},
	}
	if _, err := manager.SaveService(
		service,
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}
	reloaded := newTestManager(t, reopened, loaded, credentials)
	values, err := reloaded.LoadServiceSecrets(context.Background(), serviceByID(loaded.Services, "zhipu"))
	if err != nil {
		t.Fatal(err)
	}
	if values[domain.FieldAPIKey] != "secret" {
		t.Fatalf("reloaded credential = %#v", values)
	}
}

func TestManagerRetiresRemovedCredentialAfterLeaseRelease(t *testing.T) {
	store := openTestStore(t)
	initial := DefaultConfig()
	initial.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/old",
	}}
	initial.PreferredTranslationServiceID = "deepl"
	initial.OCRTranslationServiceID = "deepl"
	initial, err := store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}
	credentials := newMemoryCredentialStore()
	credentials.setCredential(
		"services/deepl/old",
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	)
	manager := newTestManager(t, store, initial, credentials)
	_, release := manager.LeaseCurrent()

	saved, err := manager.DeleteService("deepl")
	if err != nil {
		t.Fatal(err)
	}
	if saved.OCRTranslationServiceID != "" {
		t.Fatalf("deleted service remains selected for OCR: %q", saved.OCRTranslationServiceID)
	}
	if deletes := credentials.deleteRefs(); len(deletes) != 0 {
		t.Fatalf("credential deleted while leased: %v", deletes)
	}
	release()
	waitForCredentialDelete(t, credentials, 1)
}

func TestManagerKeepsOldCredentialUntilInflightLeaseReleases(t *testing.T) {
	store := openTestStore(t)
	initial := DefaultConfig()
	initial.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/old",
	}}
	initial, err := store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}
	credentials := newMemoryCredentialStore()
	credentials.setCredential(
		"services/deepl/old",
		domain.CredentialValues{domain.FieldAPIKey: "old-secret"},
	)
	credentials.read = func(string) (domain.CredentialValues, error) {
		return domain.CredentialValues{domain.FieldAPIKey: "new-secret"}, nil
	}
	manager := newTestManager(t, store, initial, credentials)
	_, release := manager.LeaseCurrent()

	service := initial.Services[0]
	service.SecretRef = ""
	if _, err := manager.SaveService(
		service,
		domain.CredentialValues{domain.FieldAPIKey: "new-secret"},
	); err != nil {
		t.Fatal(err)
	}
	if deletes := credentials.deleteRefs(); len(deletes) != 0 {
		t.Fatalf("old credential deleted while leased: %v", deletes)
	}
	release()
	waitForCredentialDelete(t, credentials, 1)
}

func TestManagerLeaseCurrentCannotMissCredentialBeforeCommit(t *testing.T) {
	store := openTestStore(t)
	initial := DefaultConfig()
	initial.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/old",
	}}
	initial, err := store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}
	readStarted := make(chan struct{})
	releaseRead := make(chan struct{})
	var readOnce sync.Once
	credentials := newMemoryCredentialStore()
	credentials.setCredential(
		"services/deepl/old",
		domain.CredentialValues{domain.FieldAPIKey: "old-secret"},
	)
	credentials.read = func(ref string) (domain.CredentialValues, error) {
		if ref == "services/deepl/old" {
			return domain.CredentialValues{domain.FieldAPIKey: "old-secret"}, nil
		}
		readOnce.Do(func() { close(readStarted) })
		<-releaseRead
		return domain.CredentialValues{domain.FieldAPIKey: "new-secret"}, nil
	}
	manager := newTestManager(t, store, initial, credentials)

	saved := make(chan error, 1)
	go func() {
		service := initial.Services[0]
		service.SecretRef = ""
		_, err := manager.SaveService(
			service,
			domain.CredentialValues{domain.FieldAPIKey: "new-secret"},
		)
		saved <- err
	}()
	<-readStarted

	leasedConfig, release := manager.LeaseCurrent()
	if leasedConfig.Services[0].SecretRef != "services/deepl/old" {
		t.Fatalf("leased credential ref = %q", leasedConfig.Services[0].SecretRef)
	}
	close(releaseRead)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if deletes := credentials.deleteRefs(); len(deletes) != 0 {
		t.Fatalf("old credential deleted while leased: %v", deletes)
	}
	release()
	waitForCredentialDelete(t, credentials, 1)
}

func TestManagerCommitDoesNotWaitForCredentialDeletion(t *testing.T) {
	store := openTestStore(t)
	initial := DefaultConfig()
	initial.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/old",
	}}
	initial, err := store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}
	deleteStarted := make(chan struct{})
	releaseDelete := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(releaseDelete) })
	credentials := newMemoryCredentialStore()
	credentials.deleteFn = func(string) error {
		close(deleteStarted)
		<-releaseDelete
		return nil
	}
	manager := newTestManager(t, store, initial, credentials)

	deletedService := make(chan error, 1)
	go func() {
		_, err := manager.DeleteService("deepl")
		deletedService <- err
	}()
	select {
	case err := <-deletedService:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(250 * time.Millisecond):
		t.Fatal("config commit waited for credential deletion")
	}
	select {
	case <-deleteStarted:
	case <-time.After(time.Second):
		t.Fatal("credential deletion did not start in the background")
	}
	releaseOnce.Do(func() { close(releaseDelete) })
	waitForCredentialDelete(t, credentials, 1)
}

func TestManagerCloseWaitsForCredentialDeletion(t *testing.T) {
	store := openTestStore(t)
	initial := DefaultConfig()
	initial.Services = []domain.ServiceInstance{{
		ID:         "deepl",
		ProviderID: domain.ProviderDeepL,
		Name:       "DeepL",
		Enabled:    true,
		SecretRef:  "services/deepl/old",
	}}
	initial, err := store.Save(initial)
	if err != nil {
		t.Fatal(err)
	}
	deleteStarted := make(chan struct{})
	releaseDelete := make(chan struct{})
	credentials := newMemoryCredentialStore()
	credentials.deleteFn = func(string) error {
		close(deleteStarted)
		<-releaseDelete
		return nil
	}
	manager := newTestManager(t, store, initial, credentials)
	if _, err := manager.DeleteService("deepl"); err != nil {
		t.Fatal(err)
	}
	<-deleteStarted

	closed := make(chan struct{})
	go func() {
		manager.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("manager closed before credential deletion finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(releaseDelete)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("manager did not finish after credential deletion")
	}
}

func TestManagerCloseSerializesWithInFlightSave(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	writeStarted := make(chan struct{})
	releaseWrite := make(chan struct{})
	credentials := newMemoryCredentialStore()
	credentials.write = func(ref string, values domain.CredentialValues) error {
		credentials.setCredential(ref, values)
		close(writeStarted)
		<-releaseWrite
		return nil
	}
	manager := newTestManager(t, store, initial, credentials)

	saved := make(chan error, 1)
	go func() {
		_, err := manager.SaveService(
			domain.ServiceInstance{
				ID:         "deepl",
				ProviderID: domain.ProviderDeepL,
				Name:       "DeepL",
				Enabled:    true,
			},
			domain.CredentialValues{domain.FieldAPIKey: "secret"},
		)
		saved <- err
	}()
	<-writeStarted
	closed := make(chan struct{})
	go func() {
		manager.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("manager closed while a save was still in flight")
	case <-time.After(50 * time.Millisecond):
	}
	close(releaseWrite)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("manager did not close after the in-flight save")
	}
}

func TestManagerRejectsSaveAfterClose(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	credentials := newMemoryCredentialStore()
	manager := newTestManager(t, store, initial, credentials)
	manager.Close()

	_, err := manager.SaveService(
		domain.ServiceInstance{
			ID:         "deepl",
			ProviderID: domain.ProviderDeepL,
			Name:       "DeepL",
			Enabled:    true,
		},
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	)
	if !errors.Is(err, ErrManagerClosed) {
		t.Fatalf("error = %v, want ErrManagerClosed", err)
	}
	if credentials.credentialCount() != 0 {
		t.Fatal("closed manager wrote credentials")
	}
}

func TestCredentialLeasesReportAndRetryDeleteFailure(t *testing.T) {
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
	defer leases.close()
	release := leases.acquire([]domain.ServiceInstance{{SecretRef: "old"}}, nil)
	leases.markRetired("old")
	release()

	select {
	case err := <-reported:
		if !errors.Is(err, wantErr) {
			t.Fatalf("reported error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("delete failure was not reported")
	}
	select {
	case <-deleted:
	case <-time.After(time.Second):
		t.Fatal("retired credential was not retried")
	}
}

func TestCredentialLeaseRetryBacksOffAndReportsOnce(t *testing.T) {
	attempts := make(chan struct{}, 8)
	reported := make(chan error, 2)
	leases := newCredentialLeases(
		func(context.Context, string) error {
			attempts <- struct{}{}
			return errors.New("delete failed")
		},
		func(err error) { reported <- err },
	)
	defer leases.close()
	release := leases.acquire([]domain.ServiceInstance{{SecretRef: "old"}}, nil)
	leases.markRetired("old")
	release()

	select {
	case <-attempts:
	case <-time.After(time.Second):
		t.Fatal("initial credential deletion did not run")
	}
	leases.signal()
	select {
	case <-attempts:
		t.Fatal("unrelated wake bypassed credential deletion backoff")
	case <-time.After(50 * time.Millisecond):
	}
	select {
	case <-attempts:
	case <-time.After(time.Second):
		t.Fatal("credential deletion did not retry")
	}
	select {
	case <-attempts:
		t.Fatal("credential deletion retried without backoff")
	case <-time.After(150 * time.Millisecond):
	}
	select {
	case <-reported:
	default:
		t.Fatal("first credential deletion failure was not reported")
	}
	select {
	case <-reported:
		t.Fatal("credential deletion failure was reported more than once")
	default:
	}
}

func TestManagerValidateServiceRequiresCompleteCredentialReplacement(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	credentialStore := newMemoryCredentialStore()
	manager := NewManager(ManagerOptions{
		Store:       store,
		Initial:     initial,
		Credentials: credentialStore,
		Validate: func(context.Context, domain.ServiceInstance, domain.CredentialValues) error {
			return nil
		},
	})
	t.Cleanup(manager.Close)
	service := domain.ServiceInstance{
		ID:         "volcengine-ocr",
		ProviderID: domain.ProviderVolcengineOCR,
		Name:       "火山 OCR",
		Enabled:    true,
		SecretRef:  "services/volcengine-ocr/old",
		Options: domain.ServiceOptions{
			domain.FieldMode: "text_block",
		},
	}
	err := manager.ValidateService(
		context.Background(),
		service,
		domain.CredentialValues{domain.FieldAccessKey: "new-access"},
	)
	if err == nil {
		t.Fatal("partial credential replacement should be rejected")
	}
}

func TestManagerValidateServiceCredentialModes(t *testing.T) {
	store := openTestStore(t)
	initial := saveDefaultConfig(t, store)
	manager := NewManager(ManagerOptions{
		Store:       store,
		Initial:     initial,
		Credentials: newMemoryCredentialStore(),
		Validate: func(context.Context, domain.ServiceInstance, domain.CredentialValues) error {
			return nil
		},
	})
	t.Cleanup(manager.Close)
	service := domain.ServiceInstance{
		ID:         "zhipu",
		ProviderID: domain.ProviderZhipu,
		Name:       "智谱翻译",
		Enabled:    true,
		Options: domain.ServiceOptions{
			domain.FieldModel: "glm-4-flash",
		},
	}
	if err := manager.ValidateService(context.Background(), service, nil); err == nil {
		t.Fatal("new service without credentials should fail")
	}
	if err := manager.ValidateService(
		context.Background(),
		service,
		domain.CredentialValues{domain.FieldAPIKey: "secret"},
	); err != nil {
		t.Fatalf("complete credentials rejected: %v", err)
	}
	service.SecretRef = "services/zhipu/existing"
	if err := manager.ValidateService(context.Background(), service, nil); err != nil {
		t.Fatalf("existing credentials rejected: %v", err)
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func saveDefaultConfig(t *testing.T, store *Store) Config {
	t.Helper()
	cfg, err := store.Save(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func waitForCredentialDelete(
	t *testing.T,
	credentials *memoryCredentialStore,
	want int,
) {
	t.Helper()
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	for {
		if len(credentials.deleteRefs()) >= want {
			return
		}
		select {
		case <-credentials.deleted:
		case <-deadline.C:
			t.Fatalf("credential deletions = %v", credentials.deleteRefs())
		}
	}
}

func newTestManager(
	t *testing.T,
	store *Store,
	initial Config,
	credentials CredentialStore,
) *Manager {
	t.Helper()
	manager := NewManager(ManagerOptions{
		Store:       store,
		Initial:     initial,
		Credentials: credentials,
	})
	t.Cleanup(manager.Close)
	return manager
}
