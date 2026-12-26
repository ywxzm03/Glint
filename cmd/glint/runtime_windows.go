//go:build windows

package main

import (
	"context"

	"glint/internal/credentials"
	"glint/internal/desktop"
	"glint/internal/domain"
	winplatform "glint/internal/platform/windows"
	"glint/internal/settings"
	"glint/internal/textutil"
	"glint/internal/workflow"

	"github.com/egoist/mygo"
)

var (
	_ settings.CredentialStore  = (*credentials.Store)(nil)
	_ selectionSource           = winplatform.Selection{}
	_ workflow.LanguageDetector = textutil.ScriptLanguageDetector{}
)

func anchorTranslationSurface(*mygo.Window) {}

func newPlatformServices(profileDir string) (platformServices, error) {
	credentialStore, err := credentials.NewStore(profileDir)
	if err != nil {
		return platformServices{}, err
	}
	selector := desktop.NewSelectionOverlay(presentSelectionOverlay)
	selection := winplatform.NewSelection()
	return platformServices{
		Credentials: credentialStore,
		Selection:   selection,
		Capture: &captureArea{
			selector: selector,
			capture:  windowsCaptureBackend{},
		},
		Detector: textutil.ScriptLanguageDetector{},
		Speech:   winplatform.Speaker{},
		Lifecycle: lifecycleFuncs{
			start: func() {},
			close: func() error {
				selector.Close()
				return nil
			},
		},
	}, nil
}

type windowsCaptureBackend struct{}

func (windowsCaptureBackend) PrepareCapture(context.Context) error {
	return nil
}

func (windowsCaptureBackend) CaptureRegion(
	ctx context.Context,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	return winplatform.CaptureRegion(ctx, region, budget)
}
