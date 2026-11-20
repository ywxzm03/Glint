package main

import (
	"context"

	"glint/internal/domain"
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

type settingsProvider func() settings.Config
