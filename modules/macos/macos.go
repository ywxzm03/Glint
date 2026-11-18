// Package macos bridges the Apple frameworks Glint needs.
package macos

import (
	"context"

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
}

type Image struct {
	PNG    []byte
	Width  int
	Height int
}

type OCRLine struct {
	Text       string
	X          float64
	Y          float64
	Width      float64
	Height     float64
	Confidence float64
}

type OCRResult struct {
	Text  string
	Lines []OCRLine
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
	CaptureRegion(ctx context.Context, region Region) (Image, error)
	Recognize(ctx context.Context, png []byte, width int, height int, language string) (OCRResult, error)
	OCRLanguages(ctx context.Context) ([]string, error)
	DetectLanguage(ctx context.Context, text string) (string, error)
	TranslateText(ctx context.Context, text string, source string, target string) (string, error)
	ReadCredential(ctx context.Context, service string, account string) ([]byte, error)
	WriteCredential(ctx context.Context, service string, account string, data []byte) error
	DeleteCredential(ctx context.Context, service string, account string) error
	Close() error
}

var (
	ErrPermissionDenied       = native.NewError("permission_denied")
	ErrNoSelection            = native.NewError("no_selection")
	ErrCaptureCancelled       = native.NewError("capture_cancelled")
	ErrCaptureFailed          = native.NewError("capture_failed")
	ErrOCRNoText              = native.NewError("ocr_no_text")
	ErrTranslationUnavailable = native.NewError("translation_unavailable")
	ErrCredential             = native.NewError("credential")
)
