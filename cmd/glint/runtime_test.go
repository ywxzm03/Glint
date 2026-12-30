package main

import (
	"context"
	"testing"

	"glint/internal/domain"
	"glint/internal/providers/translate"
	"glint/internal/settings"
	"glint/internal/workflow"
)

type fakeLeaseSource struct {
	config   settings.Config
	releases int
}

func (s *fakeLeaseSource) LeaseCurrent() (settings.Config, func()) {
	return s.config, func() { s.releases++ }
}

func TestQueryOptionsLeaseSettingsForEachTask(t *testing.T) {
	source := &fakeLeaseSource{config: settings.Config{
		PreferredTranslationServiceID: "zhipu",
		DefaultTarget:                 "de",
		KeepTranslationParagraphs:     true,
		OCRServiceID:                  "ocr",
		KeepOCRParagraphs:             true,
		OCRAutoCopy:                   true,
		Services: []domain.ServiceInstance{
			{ID: "deepl", ProviderID: domain.ProviderDeepL, Enabled: true},
			{ID: "zhipu", ProviderID: domain.ProviderZhipu, Enabled: true},
			{ID: "disabled", ProviderID: domain.ProviderDeepL},
			{ID: "ocr", ProviderID: domain.ProviderVolcengineOCR, Enabled: true},
		},
	}}
	load := queryOptionsFromSettings(source)

	first := load()
	second := load()

	if len(first.Services) != 2 || first.Services[0].ID != "deepl" || first.Services[1].ID != "zhipu" {
		t.Fatalf("translation services = %+v", first.Services)
	}
	if first.OCRService == nil || first.OCRService.ID != "ocr" {
		t.Fatalf("OCR service = %+v", first.OCRService)
	}
	if first.PreferredServiceID != "zhipu" || first.DefaultTarget != "de" ||
		!first.KeepTranslationParagraphs || !first.KeepOCRParagraphs || !first.OCRAutoCopy {
		t.Fatalf("query options = %+v", first)
	}

	first.ReleaseCredentials()
	second.ReleaseCredentials()
	if source.releases != 2 {
		t.Fatalf("credential leases released = %d, want 2", source.releases)
	}
}

func TestRuntimeSelectionTargetUsesExplicitFrontmostCapability(t *testing.T) {
	runtime := &runtimeServices{
		Ports:           workflow.Ports{},
		selectionTarget: func() string { return "4242" },
	}

	if got := runtime.SelectionTarget(); got != "4242" {
		t.Fatalf("selection target = %q, want 4242", got)
	}
}

func TestQueryOptionsPinsYoudaoFirstRegardlessOfSettingsOrder(t *testing.T) {
	options := queryOptions(settings.Config{
		Services: []domain.ServiceInstance{
			{ID: "deepl", ProviderID: domain.ProviderDeepL, Enabled: true},
			{ID: "zhipu", ProviderID: domain.ProviderZhipu, Enabled: true},
			{ID: "youdao", ProviderID: domain.ProviderYoudao, Enabled: true},
		},
	})

	if len(options.Services) != 3 ||
		options.Services[0].ID != "youdao" ||
		options.Services[1].ID != "deepl" ||
		options.Services[2].ID != "zhipu" {
		t.Fatalf("ordered services = %+v, want [youdao deepl zhipu]", options.Services)
	}
}

type stubAdapter struct {
	called bool
}

func (s *stubAdapter) Translate(
	_ context.Context,
	_ domain.TranslateRequest,
	_ domain.ServiceInstance,
	_ domain.CredentialValues,
	_ translate.EmitFunc,
) (domain.Translation, error) {
	s.called = true
	return domain.Translation{Text: "你好"}, nil
}

func TestCredentialTranslatorSkipsCredentialStoreForYoudao(t *testing.T) {
	adapter := &stubAdapter{}
	translator := credentialTranslator{adapter: adapter}
	result, err := translator.Translate(
		context.Background(),
		domain.TranslateRequest{Text: "hello", Source: "en", Target: "zh-Hans"},
		domain.ServiceInstance{ID: "youdao", ProviderID: domain.ProviderYoudao, Enabled: true},
		nil,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !adapter.called || result.Text != "你好" {
		t.Fatalf("called=%v result=%+v", adapter.called, result)
	}
}
