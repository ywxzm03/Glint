package main

import (
	"strconv"

	"glint/internal/domain"
	"glint/internal/providers/catalog"
	"glint/internal/settings"
	"glint/internal/workflow"
)

type runtimeServices struct {
	Ports       workflow.Ports
	Credentials settings.CredentialStore
	Validator   settings.ServiceValidator
	Frontmost   frontmostTarget
	Lifecycle   runtimeLifecycle
}

type frontmostTarget interface {
	FrontmostPID() int32
}

func (r *runtimeServices) SelectionTarget() string {
	return strconv.FormatInt(int64(r.Frontmost.FrontmostPID()), 10)
}

type runtimeLifecycle interface {
	Start()
	Close() error
}

type platformLifecycle struct {
	start func()
	close func() error
}

var _ runtimeLifecycle = platformLifecycle{}

func (l platformLifecycle) Start() {
	l.start()
}

func (l platformLifecycle) Close() error {
	return l.close()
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
	return options
}
