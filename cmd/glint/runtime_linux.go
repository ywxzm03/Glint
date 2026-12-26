//go:build linux

package main

import (
	"context"

	"glint/internal/credentials"
	"glint/internal/desktop"
	"glint/internal/domain"
	"glint/internal/platform/linux"
	"glint/internal/settings"
	"glint/internal/textutil"
	"glint/internal/workflow"

	"github.com/egoist/mygo"
)

var (
	_ settings.CredentialStore  = (*credentials.FallbackStore)(nil)
	_ selectionSource           = linux.Selection{}
	_ workflow.LanguageDetector = textutil.ScriptLanguageDetector{}
)

func anchorTranslationSurface(*mygo.Window) {}

func newPlatformServices(profileDir string) (platformServices, error) {
	credentialStore, err := credentials.NewFallbackStore(profileDir)
	if err != nil {
		return platformServices{}, err
	}
	selector := desktop.NewSelectionOverlay(presentSelectionOverlay)
	return platformServices{
		Credentials: credentialStore,
		Selection:   linux.NewSelection(),
		Capture: &captureArea{
			selector: selector,
			capture:  linuxCaptureBackend{},
		},
		Detector: textutil.ScriptLanguageDetector{},
		Speech:   linux.Speaker{},
		Lifecycle: lifecycleFuncs{
			start: func() {},
			close: func() error {
				selector.Close()
				return nil
			},
		},
	}, nil
}

type linuxCaptureBackend struct{}

func (linuxCaptureBackend) PrepareCapture(context.Context) error {
	return nil
}

func (linuxCaptureBackend) CaptureRegion(
	ctx context.Context,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	return linux.CaptureRegion(ctx, region, budget)
}
