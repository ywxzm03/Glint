package main

import (
	"context"
	"sync"
	"time"

	"glint/internal/domain"
)

type credentialLeases struct {
	mu      sync.Mutex
	active  map[string]int
	retired map[string]struct{}
	delete  func(context.Context, string) error
	report  func(error)
}

func newCredentialLeases(
	deleteCredential func(context.Context, string) error,
	report func(error),
) *credentialLeases {
	return &credentialLeases{
		active:  make(map[string]int),
		retired: make(map[string]struct{}),
		delete:  deleteCredential,
		report:  report,
	}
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
			var remove []string
			for ref := range refs {
				l.active[ref]--
				if l.active[ref] == 0 {
					delete(l.active, ref)
					if _, retired := l.retired[ref]; retired {
						delete(l.retired, ref)
						remove = append(remove, ref)
					}
				}
			}
			l.mu.Unlock()
			l.remove(remove)
		})
	}
}

func (l *credentialLeases) retire(ref string) {
	if ref == "" {
		return
	}
	l.mu.Lock()
	if l.active[ref] > 0 {
		l.retired[ref] = struct{}{}
		l.mu.Unlock()
		return
	}
	l.mu.Unlock()
	l.remove([]string{ref})
}

func (l *credentialLeases) remove(refs []string) {
	if l.delete == nil {
		return
	}
	for _, ref := range refs {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := l.delete(ctx, ref)
		cancel()
		if err != nil && l.report != nil {
			l.report(err)
		}
	}
}
