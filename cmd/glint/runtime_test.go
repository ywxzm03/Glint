package main

import (
	"testing"

	"glint/internal/domain"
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

type fakeFrontmostTarget struct {
	pid int32
}

func (f fakeFrontmostTarget) FrontmostPID() int32 {
	return f.pid
}

func TestRuntimeSelectionTargetUsesExplicitFrontmostCapability(t *testing.T) {
	runtime := &runtimeServices{
		Ports:     workflow.Ports{},
		Frontmost: fakeFrontmostTarget{pid: 4242},
	}

	if got := runtime.SelectionTarget(); got != "4242" {
		t.Fatalf("selection target = %q, want 4242", got)
	}
}
