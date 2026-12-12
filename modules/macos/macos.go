// Package macos bridges the Apple frameworks Glint needs.
package macos

import (
	"context"
	"iter"

	"github.com/egoist/mygo/native"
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

// MacOS exposes the native services used by Glint.
//
//mygo:native
type MacOS interface {
	//mygo:mainthread
	Permissions() Permissions
	//mygo:mainthread
	RequestAccessibility() bool
	//mygo:mainthread
	RequestScreenCapture() bool
	//mygo:mainthread
	FrontmostPID() int32
	ReadSelection(ctx context.Context, pid int32) (string, error)
	CopySelection(ctx context.Context, pid int32) (string, error)
	CaptureRegion(ctx context.Context, region Region) (Image, error)
	DetectLanguage(ctx context.Context, text string) (string, error)
	Speak(ctx context.Context, text string, language string) iter.Seq2[bool, error]
	ReadCredential(ctx context.Context, service string, account string) ([]byte, error)
	WriteCredential(ctx context.Context, service string, account string, data []byte) error
	DeleteCredential(ctx context.Context, service string, account string) error
	Close() error
}

var (
	ErrPermissionDenied = native.NewError("permission_denied")
	ErrNoSelection      = native.NewError("no_selection")
	ErrCaptureCancelled = native.NewError("capture_cancelled")
	ErrCaptureFailed    = native.NewError("capture_failed")
	ErrOCRNoText        = native.NewError("ocr_no_text")
	ErrCredential       = native.NewError("credential")
	ErrSpeechPlayback   = native.NewError("speech_playback")
)
