package main

import (
	"context"
	"testing"

	"glint/internal/domain"
	"glint/internal/settings"
	"glint/internal/workflow"
)

func TestOCRTranslationUsesItsOwnProvider(t *testing.T) {
	cfg := settings.DefaultConfig()
	cfg.Services = []domain.ServiceInstance{
		{ID: "regular", ProviderID: domain.ProviderDeepL, Enabled: true},
		{ID: "ocr", ProviderID: domain.ProviderDeepL, Enabled: true},
	}
	cfg.PreferredTranslationServiceID = "regular"
	cfg.OCRTranslationServiceID = "ocr"
	requests := make(chan domain.TranslateRequest, 1)
	translator := func(service domain.ServiceInstance) (workflow.Translator, error) {
		if service.ID != "ocr" {
			t.Fatalf("OCR used service %q, want ocr", service.ID)
		}
		return recordingTranslator{requests: requests}, nil
	}
	req := domain.TranslateRequest{Text: "OCR text", Source: "auto", Target: "de"}
	translated, err := translateOCRText(context.Background(), cfg, translator, req)
	if err != nil || translated != "Übersetzt" || len(requests) != 1 || <-requests != req {
		t.Fatalf("OCR translation = %q, %v", translated, err)
	}
}
