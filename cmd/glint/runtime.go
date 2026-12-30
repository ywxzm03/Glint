package main

import (
	"net/http"
	"time"

	"glint/internal/capture"
	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/providers/httpclient"
	"glint/internal/settings"
	"glint/internal/speech"
	"glint/internal/workflow"
)

type runtimeServices struct {
	Ports           workflow.Ports
	Credentials     settings.CredentialStore
	Validator       settings.ServiceValidator
	HTTPClient      *http.Client
	Speech          speech.Speaker
	selectionTarget func() string
	Lifecycle       runtimeLifecycle
}

func (r *runtimeServices) SelectionTarget() string {
	return r.selectionTarget()
}

type platformServices struct {
	Credentials settings.CredentialStore
	Selection   selectionSource
	Capture     capture.AreaSource
	Detector    workflow.LanguageDetector
	Speech      speech.Speaker
	Lifecycle   runtimeLifecycle
}

func newRuntime(profileDir string) (*runtimeServices, error) {
	platform, err := newPlatformServices(profileDir)
	if err != nil {
		return nil, err
	}
	return newRuntimeWithPlatform(
		platform,
		httpclient.NewClient(60*time.Second),
	), nil
}

type runtimeLifecycle interface {
	Start()
	Close() error
}

type settingsLeaseSource interface {
	LeaseCurrent() (settings.Config, func())
}

func queryOptionsFromSettings(source settingsLeaseSource) func() workflow.QueryOptions {
	return func() workflow.QueryOptions {
		cfg, release := source.LeaseCurrent()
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
	options.Services = catalog.OrderTranslationServices(options.Services)
	if cfg.OCRAutoTranslate {
		if service, ok := cfg.OCRTranslationService(); ok {
			selected := service
			options.OCRTranslationService = &selected
		}
	}
	return options
}
