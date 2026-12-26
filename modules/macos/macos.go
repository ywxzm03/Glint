// Package macos bridges the Apple frameworks Glint needs.
package macos

import (
	"context"
	"errors"
	"iter"
)

type Permissions struct {
	Accessibility bool
	ScreenCapture bool
}

type Region struct {
	DisplayID uint32
	X         float64
	Y         float64
	Width     float64
	Height    float64
	MaxEdge   int
}

type Image struct {
	PNG          []byte
	Width        int
	Height       int
	CaptureScale float64
}

// MacOS exposes the macOS services used by Glint.
type MacOS interface {
	Permissions() Permissions
	RequestAccessibility() bool
	RequestScreenCapture() bool
	FrontmostPID() int32
	ReadSelection(ctx context.Context, pid int32) (string, error)
	CopySelection(ctx context.Context, pid int32) (string, error)
	PrepareCapture(ctx context.Context)
	CaptureRegion(ctx context.Context, region Region) (Image, error)
	DetectLanguage(ctx context.Context, text string) (string, error)
	Speak(ctx context.Context, text string, language string) iter.Seq2[bool, error]
	ReadCredential(ctx context.Context, service string, account string) ([]byte, error)
	WriteCredential(ctx context.Context, service string, account string, data []byte) error
	DeleteCredential(ctx context.Context, service string, account string) error
	Close() error
}

var (
	ErrPermissionDenied = errors.New("permission_denied")
	ErrNoSelection      = errors.New("no_selection")
	ErrCaptureCancelled = errors.New("capture_cancelled")
	ErrCaptureFailed    = errors.New("capture_failed")
	ErrOCRNoText        = errors.New("ocr_no_text")
	ErrCredential       = errors.New("credential")
	ErrSpeechPlayback   = errors.New("speech_playback")
)
