package main

import (
	"glint/internal/settings"
	"glint/internal/workflow"
)

type runtimeServices struct {
	Options     func() workflow.QueryOptions
	Selection   workflow.SelectionReader
	Capture     workflow.CapturePipeline
	Translators workflow.TranslatorFactory
	Detector    workflow.LanguageDetector
	Output      workflow.OCROutput
	Start       func()
	Close       func()
}

type settingsProvider func() settings.Config
