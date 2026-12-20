package settings

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
)

const (
	credentialRetryDelay    = 100 * time.Millisecond
	credentialRetryMaxDelay = 30 * time.Second
)

var ErrManagerClosed = errors.New("settings manager closed")

type CredentialStore interface {
	ReadCredential(context.Context, string) (domain.CredentialValues, error)
	WriteCredential(context.Context, string, domain.CredentialValues) error
	DeleteCredential(context.Context, string) error
}

type ServiceValidator func(
	context.Context,
	domain.ServiceInstance,
	domain.CredentialValues,
) error

type ManagerOptions struct {
	Store              *Store
	Initial            Config
	Credentials        CredentialStore
	Validate           ServiceValidator
	OnCredentialDelete func(error)
}

type Manager struct {
	store       *Store
	credentials CredentialStore
	validate    ServiceValidator

	mu          sync.RWMutex
	config      Config
	subscribers map[uint64]func(Config, Config)
	nextSub     uint64

	operationMu sync.Mutex
	closed      atomic.Bool
	closeOnce   sync.Once
	leaseMu     sync.Mutex
	leases      *credentialLeases
}

func NewManager(options ManagerOptions) *Manager {
	manager := &Manager{
		store:       options.Store,
		credentials: options.Credentials,
		validate:    options.Validate,
		config:      CloneConfig(options.Initial),
		subscribers: map[uint64]func(Config, Config){},
	}
	if options.Credentials != nil {
		manager.leases = newCredentialLeases(
			options.Credentials.DeleteCredential,
			options.OnCredentialDelete,
		)
	}
	return manager
}

func (m *Manager) Current() Config {
	m.mu.RLock()
	cfg := CloneConfig(m.config)
	m.mu.RUnlock()
	return cfg
}

func (m *Manager) Subscribe(listener func(Config, Config)) func() {
	m.mu.Lock()
	m.nextSub++
	id := m.nextSub
	m.subscribers[id] = listener
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.subscribers, id)
		m.mu.Unlock()
	}
}

func (m *Manager) SavePreferences(cfg Config) (Config, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	if m.closed.Load() {
		return Config{}, ErrManagerClosed
	}
	if m.store == nil {
		return Config{}, errors.New("设置存储不可用")
	}
	previous := m.Current()
	if !sameServices(previous.Services, cfg.Services) {
		return Config{}, errors.New("服务配置必须通过服务设置保存")
	}
	saved, err := m.store.Save(cfg)
	if err != nil {
		return Config{}, err
	}
	m.commit(previous, saved)
	return saved, nil
}

func (m *Manager) LoadServiceSecrets(
	ctx context.Context,
	service domain.ServiceInstance,
) (domain.CredentialValues, error) {
	if service.SecretRef == "" {
		return nil, nil
	}
	if m.credentials == nil {
		return nil, errors.New("系统凭据服务不可用")
	}
	return m.credentials.ReadCredential(ctx, service.SecretRef)
}

func (m *Manager) ValidateService(
	ctx context.Context,
	service domain.ServiceInstance,
	secrets domain.CredentialValues,
) error {
	definition, ok := catalog.Definition(service.ProviderID)
	if !ok {
		return errors.New("未知服务")
	}
	if err := validateServiceCredentials(definition, service, secrets); err != nil {
		return err
	}
	if m.validate == nil {
		return errors.New("服务验证不可用")
	}
	return m.validate(ctx, service, secrets)
}

func (m *Manager) SaveService(
	service domain.ServiceInstance,
	secrets domain.CredentialValues,
) (Config, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	if m.closed.Load() {
		return Config{}, ErrManagerClosed
	}
	if m.store == nil {
		return Config{}, errors.New("设置存储不可用")
	}
	definition, ok := catalog.Definition(service.ProviderID)
	if !ok {
		return Config{}, errors.New("未知服务")
	}
	values := nonEmptyCredentials(secrets)
	previous := m.Current()
	cfg := CloneConfig(previous)
	serviceIndex := -1
	for i := range cfg.Services {
		if cfg.Services[i].ID != service.ID {
			continue
		}
		serviceIndex = i
		break
	}
	if len(values) == 0 {
		switch {
		case serviceIndex < 0 && service.SecretRef != "":
			return Config{}, errors.New("未保存的服务不能引用已有密钥")
		case serviceIndex >= 0 && service.SecretRef != cfg.Services[serviceIndex].SecretRef:
			return Config{}, errors.New("服务密钥不可用，请重新输入")
		}
	}
	if err := validateServiceCredentials(definition, service, values); err != nil {
		return Config{}, err
	}
	newRef := ""
	if len(values) > 0 {
		if m.credentials == nil {
			return Config{}, errors.New("系统凭据服务不可用")
		}
		newRef = fmt.Sprintf("services/%s/%d", service.ID, time.Now().UnixNano())
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := m.writeAndVerifyCredential(ctx, definition, newRef, values)
		cancel()
		if err != nil {
			return Config{}, err
		}
		service.SecretRef = newRef
	}
	if serviceIndex >= 0 {
		cfg.Services[serviceIndex] = service
	} else {
		cfg.Services = append(cfg.Services, service)
	}
	if cfg.OCRTranslationServiceID == service.ID && !service.Enabled {
		cfg.OCRTranslationServiceID = ""
	}
	saved, err := m.store.Save(cfg)
	if err != nil {
		m.discardCredential(newRef)
		return Config{}, err
	}
	m.commit(previous, saved)
	return saved, nil
}

func (m *Manager) DeleteService(id string) (Config, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	if m.closed.Load() {
		return Config{}, ErrManagerClosed
	}
	if m.store == nil {
		return Config{}, errors.New("设置存储不可用")
	}
	previous := m.Current()
	cfg := CloneConfig(previous)
	services := make([]domain.ServiceInstance, 0, len(cfg.Services))
	for _, service := range cfg.Services {
		if service.ID != id {
			services = append(services, service)
		}
	}
	cfg.Services = services
	if cfg.OCRServiceID == id {
		cfg.OCRServiceID = ""
	}
	if cfg.OCRTranslationServiceID == id {
		cfg.OCRTranslationServiceID = ""
	}
	if cfg.PreferredTranslationServiceID == id {
		cfg.PreferredTranslationServiceID = ""
	}
	saved, err := m.store.Save(cfg)
	if err != nil {
		return Config{}, err
	}
	m.commit(previous, saved)
	return saved, nil
}

func (m *Manager) LeaseCurrent() (Config, func()) {
	if m.closed.Load() {
		return m.Current(), func() {}
	}
	m.leaseMu.Lock()
	defer m.leaseMu.Unlock()
	if m.closed.Load() {
		return m.Current(), func() {}
	}
	cfg := m.Current()
	if m.leases == nil {
		return cfg, func() {}
	}
	return cfg, m.leases.acquire(cfg.Services, nil)
}

func (m *Manager) Close() {
	m.operationMu.Lock()
	m.closed.Store(true)
	m.operationMu.Unlock()
	m.closeOnce.Do(func() {
		m.leaseMu.Lock()
		m.leaseMu.Unlock()
		if m.leases != nil {
			m.leases.close()
		}
	})
}

func (m *Manager) writeAndVerifyCredential(
	ctx context.Context,
	definition domain.ProviderDefinition,
	ref string,
	values domain.CredentialValues,
) error {
	if err := m.credentials.WriteCredential(ctx, ref, values); err != nil {
		m.discardCredential(ref)
		return fmt.Errorf("无法写入系统凭据: %w", err)
	}
	stored, err := m.credentials.ReadCredential(ctx, ref)
	if err != nil {
		m.discardCredential(ref)
		return fmt.Errorf("无法读取系统凭据: %w", err)
	}
	if !credentialValuesMatch(definition, values, stored) {
		m.discardCredential(ref)
		return errors.New("系统凭据校验失败")
	}
	return nil
}

func (m *Manager) commit(previous, saved Config) {
	m.leaseMu.Lock()
	m.mu.Lock()
	m.config = CloneConfig(saved)
	subscribers := make([]func(Config, Config), 0, len(m.subscribers))
	for _, subscriber := range m.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	m.mu.Unlock()
	if m.leases != nil {
		for _, ref := range removedSecretRefs(previous.Services, saved.Services) {
			m.leases.markRetired(ref)
		}
	}
	m.leaseMu.Unlock()
	for _, subscriber := range subscribers {
		subscriber(CloneConfig(previous), CloneConfig(saved))
	}
}

func (m *Manager) discardCredential(ref string) {
	if ref == "" || m.leases == nil {
		return
	}
	m.leases.markRetired(ref)
}

func nonEmptyCredentials(secrets domain.CredentialValues) domain.CredentialValues {
	values := make(domain.CredentialValues, len(secrets))
	for key, value := range secrets {
		if value != "" {
			values[key] = value
		}
	}
	return values
}

func credentialValuesMatch(
	definition domain.ProviderDefinition,
	expected domain.CredentialValues,
	actual domain.CredentialValues,
) bool {
	for _, field := range definition.Fields {
		if !field.Secret || expected[field.Key] == "" {
			continue
		}
		if actual[field.Key] != expected[field.Key] {
			return false
		}
	}
	return true
}

func removedSecretRefs(previous, saved []domain.ServiceInstance) []string {
	savedRefs := make(map[string]struct{}, len(saved))
	for _, service := range saved {
		if service.SecretRef != "" {
			savedRefs[service.SecretRef] = struct{}{}
		}
	}
	removed := make([]string, 0)
	seen := make(map[string]struct{}, len(previous))
	for _, service := range previous {
		ref := service.SecretRef
		if ref == "" {
			continue
		}
		if _, exists := savedRefs[ref]; exists {
			continue
		}
		if _, exists := seen[ref]; exists {
			continue
		}
		seen[ref] = struct{}{}
		removed = append(removed, ref)
	}
	return removed
}

func sameServices(left, right []domain.ServiceInstance) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !left[index].Equal(right[index]) {
			return false
		}
	}
	return true
}

func validateServiceCredentials(
	definition domain.ProviderDefinition,
	service domain.ServiceInstance,
	secrets domain.CredentialValues,
) error {
	if err := catalog.ValidateService(service); err != nil {
		return err
	}
	replaceSecrets := false
	for _, field := range definition.Fields {
		if field.Secret && secrets[field.Key] != "" {
			replaceSecrets = true
			break
		}
	}
	for _, field := range definition.Fields {
		if !field.Required || !field.Secret {
			continue
		}
		if replaceSecrets && secrets[field.Key] == "" {
			return fmt.Errorf("更换凭据时请填写%s", field.Label)
		}
		if !replaceSecrets && service.SecretRef == "" {
			return fmt.Errorf("请填写%s", field.Label)
		}
	}
	return nil
}

type credentialLeases struct {
	mu        sync.Mutex
	active    map[string]int
	retired   map[string]struct{}
	deleting  map[string]struct{}
	reported  map[string]struct{}
	next      map[string]time.Time
	backoff   map[string]time.Duration
	delete    func(context.Context, string) error
	report    func(error)
	ctx       context.Context
	cancel    context.CancelFunc
	wake      chan struct{}
	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func newCredentialLeases(
	deleteCredential func(context.Context, string) error,
	report func(error),
) *credentialLeases {
	ctx, cancel := context.WithCancel(context.Background())
	leases := &credentialLeases{
		active:   make(map[string]int),
		retired:  make(map[string]struct{}),
		deleting: make(map[string]struct{}),
		reported: make(map[string]struct{}),
		next:     make(map[string]time.Time),
		backoff:  make(map[string]time.Duration),
		delete:   deleteCredential,
		report:   report,
		ctx:      ctx,
		cancel:   cancel,
		wake:     make(chan struct{}, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go leases.run()
	return leases
}

func (l *credentialLeases) acquire(
	services []domain.ServiceInstance,
	ocr *domain.ServiceInstance,
) func() {
	refs := make(map[string]struct{}, len(services)+1)
	for _, service := range services {
		if service.SecretRef != "" {
			refs[service.SecretRef] = struct{}{}
		}
	}
	if ocr != nil && ocr.SecretRef != "" {
		refs[ocr.SecretRef] = struct{}{}
	}

	l.mu.Lock()
	for ref := range refs {
		l.active[ref]++
	}
	l.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			for ref := range refs {
				if l.active[ref] <= 1 {
					delete(l.active, ref)
					continue
				}
				l.active[ref]--
			}
			l.mu.Unlock()
			l.signal()
		})
	}
}

func (l *credentialLeases) markRetired(ref string) {
	if ref == "" {
		return
	}
	l.mu.Lock()
	if _, exists := l.retired[ref]; !exists {
		l.retired[ref] = struct{}{}
		l.backoff[ref] = credentialRetryDelay
	}
	retryNow := l.active[ref] == 0
	l.mu.Unlock()
	if retryNow {
		l.signal()
	}
}

func (l *credentialLeases) signal() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *credentialLeases) run() {
	defer close(l.done)
	var retry <-chan time.Time
	var timer *time.Timer
	scheduleRetry := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
			retry = nil
		}
		delay, ok := l.nextRetryDelay(time.Now())
		if !ok {
			return
		}
		timer = time.NewTimer(delay)
		retry = timer.C
	}
	for {
		select {
		case <-l.stop:
			if timer != nil {
				timer.Stop()
			}
			l.flush(l.ctx, time.Now(), true)
			l.cancel()
			return
		case <-l.wake:
			l.flush(l.ctx, time.Now(), false)
			scheduleRetry()
		case <-retry:
			timer = nil
			retry = nil
			l.flush(l.ctx, time.Now(), false)
			scheduleRetry()
		}
	}
}

func (l *credentialLeases) nextRetryDelay(now time.Time) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var earliest time.Time
	for ref := range l.retired {
		if l.active[ref] != 0 {
			continue
		}
		if _, deleting := l.deleting[ref]; deleting {
			continue
		}
		next := l.next[ref]
		if next.IsZero() {
			return 0, true
		}
		if earliest.IsZero() || next.Before(earliest) {
			earliest = next
		}
	}
	if earliest.IsZero() {
		return 0, false
	}
	return max(0, earliest.Sub(now)), true
}

func (l *credentialLeases) flush(ctx context.Context, now time.Time, force bool) {
	if l.delete == nil {
		return
	}
	l.mu.Lock()
	var refs []string
	for ref := range l.retired {
		if l.active[ref] != 0 {
			continue
		}
		if _, deleting := l.deleting[ref]; deleting {
			continue
		}
		if !force && l.next[ref].After(now) {
			continue
		}
		l.deleting[ref] = struct{}{}
		refs = append(refs, ref)
	}
	l.mu.Unlock()
	for _, ref := range refs {
		l.remove(ctx, ref)
	}
}

func (l *credentialLeases) remove(parent context.Context, ref string) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	err := l.delete(ctx, ref)
	cancel()

	l.mu.Lock()
	delete(l.deleting, ref)
	if err == nil {
		delete(l.retired, ref)
		delete(l.reported, ref)
		delete(l.next, ref)
		delete(l.backoff, ref)
	} else {
		delay := l.backoff[ref]
		if delay <= 0 {
			delay = credentialRetryDelay
		}
		l.next[ref] = time.Now().Add(delay)
		l.backoff[ref] = min(2*delay, credentialRetryMaxDelay)
	}
	_, alreadyReported := l.reported[ref]
	if err != nil && !alreadyReported {
		l.reported[ref] = struct{}{}
	}
	l.mu.Unlock()
	if err != nil && parent.Err() == nil && !alreadyReported && l.report != nil {
		l.report(err)
	}
}

func (l *credentialLeases) close() {
	l.closeOnce.Do(func() {
		close(l.stop)
		<-l.done
	})
}
