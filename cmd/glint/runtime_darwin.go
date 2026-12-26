//go:build darwin

package main

import (
	"context"
	"errors"
	"strconv"

	"glint/internal/desktop"
	"glint/internal/domain"
	"glint/internal/platform/darwin"
	"glint/internal/settings"
	"glint/internal/workflow"

	"github.com/egoist/mygo"
)

var (
	_ settings.CredentialStore  = (*darwin.System)(nil)
	_ selectionSource           = pidSelectionReader{}
	_ workflow.LanguageDetector = languageDetector{}
)

func anchorTranslationSurface(window *mygo.Window) {
	mygo.RunOnMain(func() {
		darwin.AnchorMetalSurface(window.NativeHandle())
	})
}

func newPlatformServices(profileDir string) (platformServices, error) {
	system, err := darwin.NewSystemWithProfile(profileDir)
	if err != nil {
		return platformServices{}, err
	}
	selector := desktop.NewSelectionOverlay(presentSelectionOverlay)
	selection := pidSelectionReader{system: system}
	warmCtx, warmCancel := context.WithCancel(context.Background())
	return platformServices{
		Credentials: system,
		Selection:   selection,
		Capture: &captureArea{
			selector: selector,
			capture:  darwinCaptureBackend{system: system},
		},
		Detector: languageDetector{system: system},
		Speech:   system,
		Lifecycle: lifecycleFuncs{
			start: func() {
				go func() {
					// Pre-warm TCC screen-capture XPC and NaturalLanguage model off the main thread.
					_ = system.ScreenCaptureGranted()
					_, _ = system.DetectLanguage(warmCtx, "hello")
				}()
			},
			close: func() error {
				warmCancel()
				selector.Close()
				return system.Close()
			},
		},
	}, nil
}

type darwinCaptureBackend struct {
	system *darwin.System
}

func (b darwinCaptureBackend) PrepareCapture(ctx context.Context) error {
	if !b.system.ScreenCaptureGranted() && !b.system.RequestScreenCapture() {
		return domain.ErrPermissionDenied
	}
	b.system.PrepareCapture(ctx)
	return nil
}

func (b darwinCaptureBackend) CaptureRegion(
	ctx context.Context,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	return b.system.CaptureRegion(ctx, region, budget)
}

type pidSelectionReader struct {
	system selectionSystem
}

type selectionSystem interface {
	AccessibilityGranted() bool
	RequestAccessibility() bool
	FrontmostPID() int32
	ReadSelection(ctx context.Context, pid int32) (string, error)
	CopySelection(ctx context.Context, pid int32) (string, error)
}

func (r pidSelectionReader) Target() string {
	return strconv.FormatInt(int64(r.system.FrontmostPID()), 10)
}

func (r pidSelectionReader) ReadSelection(ctx context.Context, target string) (string, error) {
	pid, err := strconv.ParseInt(target, 10, 32)
	if err != nil || pid <= 0 {
		return "", domain.ErrNoSelection
	}
	if !r.system.AccessibilityGranted() && !r.system.RequestAccessibility() {
		return "", domain.ErrPermissionDenied
	}
	text, err := r.system.ReadSelection(ctx, int32(pid))
	if !errors.Is(err, domain.ErrNoSelection) {
		return text, err
	}
	return r.system.CopySelection(ctx, int32(pid))
}

type languageDetector struct {
	system *darwin.System
}

func (d languageDetector) DetectLanguage(ctx context.Context, text string) (string, error) {
	return d.system.DetectLanguage(ctx, text)
}
