//go:build darwin

// Package darwin adapts Apple frameworks to Glint's platform-neutral ports.
package darwin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"glint/internal/domain"
	"glint/internal/speech"
	"glint/modules/macos"
)

const credentialService = "Glint.credentials.v2"

type System struct {
	native      macos.MacOS
	credentials credentialStore
}

func NewSystemWithProfile(profileDir string) (*System, error) {
	if profileDir == "" {
		return nil, errors.New("profile directory is empty")
	}
	native, err := macos.NewMacOS()
	if err != nil {
		return nil, err
	}
	credentials, err := newSystemCredentialStore(native, profileDir)
	if err != nil {
		_ = native.Close()
		return nil, err
	}
	return newSystemWithCredentials(native, credentials), nil
}

func newSystemWithCredentials(native macos.MacOS, credentials credentialStore) *System {
	return &System{native: native, credentials: credentials}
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

func (s *System) CopySelection(ctx context.Context, pid int32) (string, error) {
	text, err := s.native.CopySelection(ctx, pid)
	return text, mapError(err)
}

func (s *System) PrepareCapture(ctx context.Context) {
	s.native.PrepareCapture(ctx)
}

func (s *System) CaptureRegion(
	ctx context.Context,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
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
		MaxEdge:   budget.MaxEdge,
	})
	if err != nil {
		return domain.Image{}, mapError(err)
	}
	return domain.Image{
		PNG:          image.PNG,
		Width:        image.Width,
		Height:       image.Height,
		CaptureScale: image.CaptureScale,
	}, nil
}

func (s *System) DetectLanguage(ctx context.Context, text string) (string, error) {
	language, err := s.native.DetectLanguage(ctx, text)
	return language, mapError(err)
}

func (s *System) Speak(ctx context.Context, text, language string, started func()) error {
	for playing, err := range s.native.Speak(ctx, text, speech.VoiceLanguage(language)) {
		if err != nil {
			return err
		}
		if playing {
			started()
		}
	}
	return nil
}

func (s *System) ReadCredential(ctx context.Context, ref string) (domain.CredentialValues, error) {
	data, err := s.credentials.Read(ctx, ref)
	if err != nil {
		return nil, mapError(err)
	}
	var values domain.CredentialValues
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("decode credential: %w", err)
	}
	return values, nil
}

func (s *System) WriteCredential(ctx context.Context, ref string, values domain.CredentialValues) error {
	data, err := json.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode credential: %w", err)
	}
	return mapError(s.credentials.Write(ctx, ref, data))
}

func (s *System) DeleteCredential(ctx context.Context, ref string) error {
	return mapError(s.credentials.Delete(ctx, ref))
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
	default:
		return err
	}
}

func newSystemCredentialStore(native macos.MacOS, profileDir string) (credentialStore, error) {
	executable, err := os.Executable()
	if err != nil {
		return newDevelopmentCredentialStore(profileDir)
	}
	info, err := codeSignatureInfo(executable)
	if err == nil && !unstableCodeSignature(info) {
		return newKeychainCredentialStore(native), nil
	}
	log.Printf("credential storage: using profile-local development store")
	return newDevelopmentCredentialStore(profileDir)
}

func codeSignatureInfo(path string) (string, error) {
	output, err := exec.Command("/usr/bin/codesign", "-dv", "--verbose=4", path).CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("inspect code signature: %w", err)
	}
	return string(output), nil
}

func unstableCodeSignature(info string) bool {
	teamIdentifier := ""
	for _, line := range strings.Split(info, "\n") {
		if strings.Contains(line, "Signature=adhoc") {
			return true
		}
		if strings.HasPrefix(line, "TeamIdentifier=") {
			teamIdentifier = strings.TrimSpace(strings.TrimPrefix(line, "TeamIdentifier="))
		}
	}
	return teamIdentifier == "" || teamIdentifier == "not set"
}
