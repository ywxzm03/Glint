package main

import (
	"context"
	"sync"
	"time"

	"glint/internal/domain"
)

type credentialLeases struct {
	mu       sync.Mutex
	active   map[string]int
	retired  map[string]struct{}
	deleting map[string]struct{}
	delete   func(context.Context, string) error
	report   func(error)
}

func newCredentialLeases(
	deleteCredential func(context.Context, string) error,
	report func(error),
) *credentialLeases {
	return &credentialLeases{
		active:   make(map[string]int),
		retired:  make(map[string]struct{}),
		deleting: make(map[string]struct{}),
		delete:   deleteCredential,
		report:   report,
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
			for ref := range refs {
				if l.active[ref] <= 1 {
					delete(l.active, ref)
					continue
				}
				l.active[ref]--
			}
			l.mu.Unlock()
			l.flush()
		})
	}
}

func (l *credentialLeases) markRetired(ref string) {
	if ref == "" {
		return
	}
	l.mu.Lock()
	l.retired[ref] = struct{}{}
	l.mu.Unlock()
}

func (l *credentialLeases) flush() {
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
		l.deleting[ref] = struct{}{}
		refs = append(refs, ref)
	}
	l.mu.Unlock()
	for _, ref := range refs {
		l.remove(ref)
	}
}

func (l *credentialLeases) remove(ref string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err := l.delete(ctx, ref)
	cancel()

	l.mu.Lock()
	delete(l.deleting, ref)
	if err == nil {
		delete(l.retired, ref)
	}
	l.mu.Unlock()
	if err != nil && l.report != nil {
		l.report(err)
	}
}
