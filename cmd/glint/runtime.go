package main

import (
	"context"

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
	WriteCredential  func(context.Context, string, map[string]string) error
	DeleteCredential func(context.Context, string) error
	Start            func()
	Close            func()
}

type settingsProvider func() settings.Config
