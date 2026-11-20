package main

import (
	"context"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/settings"
	"glint/internal/workflow"
)

type runtimeServices struct {
	Options          func() workflow.QueryOptions
	Selection        workflow.SelectionReader
	Capture          workflow.CapturePipeline
	Translators      workflow.TranslatorFactory
	Detector         workflow.LanguageDetector
	Output           workflow.OCROutput
	ReadCredential   func(context.Context, string) (domain.CredentialValues, error)
	WriteCredential  func(context.Context, string, domain.CredentialValues) error
	DeleteCredential func(context.Context, string) error
	ValidateService  func(context.Context, domain.ServiceInstance, domain.CredentialValues) error
	Start            func()
	Close            func()
}

type runtimeCredentialStore struct {
	runtime *runtimeServices
}

func (s runtimeCredentialStore) ReadCredential(
	ctx context.Context,
	ref string,
) (domain.CredentialValues, error) {
	return s.runtime.ReadCredential(ctx, ref)
}

func (s runtimeCredentialStore) WriteCredential(
	ctx context.Context,
	ref string,
	values domain.CredentialValues,
) error {
	return s.runtime.WriteCredential(ctx, ref, values)
}

func (s runtimeCredentialStore) DeleteCredential(ctx context.Context, ref string) error {
	return s.runtime.DeleteCredential(ctx, ref)
}

func (r *runtimeServices) bindSettings(manager *settings.Manager) {
	r.Options = func() workflow.QueryOptions {
		cfg, release := manager.LeaseCurrent()
		options := queryOptions(cfg)
		options.ReleaseCredentials = release
		return options
	}
}

func queryOptions(cfg settings.Config) workflow.QueryOptions {
	options := workflow.QueryOptions{
		PreferredServiceID:        cfg.PreferredTranslationServiceID,
		DefaultTarget:             cfg.DefaultTarget,
		KeepTranslationParagraphs: cfg.KeepTranslationParagraphs,
		KeepOCRParagraphs:         cfg.KeepOCRParagraphs,
		OCRAutoCopy:               cfg.OCRAutoCopy,
	}
	for _, service := range cfg.Services {
		definition, ok := catalog.Definition(service.ProviderID)
		if !ok || !service.Enabled {
			continue
		}
		switch definition.Category {
		case domain.ProviderTranslation:
			options.Services = append(options.Services, service)
		case domain.ProviderOCR:
			if options.OCRService == nil || service.ID == cfg.OCRServiceID {
				selected := service
				options.OCRService = &selected
			}
		}
	}
	return options
}
