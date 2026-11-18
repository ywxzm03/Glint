//go:build darwin

// Package darwin adapts Apple frameworks to Glint's platform-neutral ports.
package darwin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"glint/internal/domain"
	"glint/modules/macos"
)

type System struct {
	native macos.MacOS
}

func NewSystem() (*System, error) {
	native, err := macos.NewMacOS()
	if err != nil {
		return nil, err
	}
	return &System{native: native}, nil
}

func NewSystemFrom(native macos.MacOS) *System {
	return &System{native: native}
}

func (s *System) AccessibilityGranted() bool {
	return s.native.Permissions().Accessibility
}

func (s *System) RequestAccessibility() bool {
	return s.native.RequestAccessibility()
}

func (s *System) ScreenCaptureGranted() bool {
	return s.native.Permissions().ScreenCapture
}

func (s *System) RequestScreenCapture() bool {
	return s.native.RequestScreenCapture()
}

func (s *System) FrontmostPID() int32 {
	return s.native.FrontmostPID()
}

func (s *System) ReadSelection(ctx context.Context, pid int32) (string, error) {
	text, err := s.native.ReadSelection(ctx, pid)
	return text, mapError(err)
}

func (s *System) CaptureRegion(ctx context.Context, region domain.Region) (domain.Image, error) {
	displayID, err := strconv.ParseUint(region.DisplayID, 10, 32)
	if err != nil {
		return domain.Image{}, fmt.Errorf("invalid display id: %w", err)
	}
	image, err := s.native.CaptureRegion(ctx, macos.Region{
		DisplayID: uint32(displayID),
		X:         region.X,
		Y:         region.Y,
		Width:     region.Width,
		Height:    region.Height,
	})
	if err != nil {
		return domain.Image{}, mapError(err)
	}
	return domain.Image{PNG: image.PNG, Width: image.Width, Height: image.Height}, nil
}

func (s *System) RecognizeLocal(
	ctx context.Context,
	req domain.OCRRequest,
) (domain.OCRResult, error) {
	result, err := s.native.Recognize(
		ctx,
		req.Image.PNG,
		req.Image.Width,
		req.Image.Height,
		req.Language,
	)
	if err != nil {
		return domain.OCRResult{}, mapError(err)
	}
	converted := domain.OCRResult{
		Text:   result.Text,
		Blocks: make([]domain.OCRBlock, 0, len(result.Lines)),
	}
	for _, line := range result.Lines {
		confidence := line.Confidence
		converted.Blocks = append(converted.Blocks, domain.OCRBlock{
			Text: line.Text,
			Bounds: &domain.UnitRect{
				X:      line.X,
				Y:      line.Y,
				Width:  line.Width,
				Height: line.Height,
			},
			Confidence: &confidence,
		})
	}
	return converted, nil
}

func (s *System) DetectLanguage(ctx context.Context, text string) (string, error) {
	language, err := s.native.DetectLanguage(ctx, text)
	return language, mapError(err)
}

func (s *System) TranslateText(
	ctx context.Context,
	text string,
	source string,
	target string,
) (string, error) {
	translation, err := s.native.TranslateText(ctx, text, source, target)
	return translation, mapError(err)
}

func (s *System) ReadCredential(ctx context.Context, ref string) (map[string]string, error) {
	data, err := s.native.ReadCredential(ctx, "Glint", ref)
	if err != nil {
		return nil, mapError(err)
	}
	var values map[string]string
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("decode credential: %w", err)
	}
	return values, nil
}

func (s *System) WriteCredential(ctx context.Context, ref string, values map[string]string) error {
	data, err := json.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode credential: %w", err)
	}
	return mapError(s.native.WriteCredential(ctx, "Glint", ref, data))
}

func (s *System) DeleteCredential(ctx context.Context, ref string) error {
	return mapError(s.native.DeleteCredential(ctx, "Glint", ref))
}

func (s *System) Close() error {
	return s.native.Close()
}

func mapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, macos.ErrPermissionDenied):
		return domain.ErrPermissionDenied
	case errors.Is(err, macos.ErrNoSelection):
		return domain.ErrNoSelection
	case errors.Is(err, macos.ErrCaptureCancelled):
		return context.Canceled
	case errors.Is(err, macos.ErrCaptureFailed):
		return domain.ErrCaptureFailed
	case errors.Is(err, macos.ErrOCRNoText):
		return domain.ErrOCRNoText
	case errors.Is(err, macos.ErrTranslationUnavailable):
		return errors.New("system translation is unavailable")
	default:
		return err
	}
}
