//go:build darwin

package darwin

import (
	"context"
	"testing"

	"glint/internal/domain"
	"glint/modules/macos"
)

func TestCaptureRegionMapsSharedTypes(t *testing.T) {
	native := &fakeNative{}
	system := NewSystemFrom(native)

	image, err := system.CaptureRegion(context.Background(), domain.Region{
		DisplayID: "42",
		X:         10,
		Y:         20,
		Width:     300,
		Height:    200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if native.region.DisplayID != 42 || native.region.Width != 300 {
		t.Fatalf("native region = %+v", native.region)
	}
	if image.Width != 600 || image.Height != 400 || string(image.PNG) != "png" {
		t.Fatalf("image = %+v", image)
	}
}

func TestRecognizeLocalMapsLines(t *testing.T) {
	native := &fakeNative{recognition: macos.OCRResult{
		Text: "第一行\n第二行",
		Lines: []macos.OCRLine{
			{Text: "第一行", X: 0.1, Y: 0.2, Width: 0.3, Height: 0.1, Confidence: 0.9},
			{Text: "第二行", X: 0.1, Y: 0.4, Width: 0.4, Height: 0.1, Confidence: 0.8},
		},
	}}
	system := NewSystemFrom(native)

	result, err := system.RecognizeLocal(context.Background(), domain.OCRRequest{
		Image:    domain.Image{PNG: []byte("png"), Width: 300, Height: 200},
		Language: "auto",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != native.recognition.Text || len(result.Blocks) != 2 {
		t.Fatalf("result = %+v", result)
	}
	if result.Blocks[0].Bounds == nil || result.Blocks[0].Confidence == nil {
		t.Fatalf("first block = %+v", result.Blocks[0])
	}
}

func TestMapsNativePermissionError(t *testing.T) {
	system := NewSystemFrom(&fakeNative{selectionErr: macos.ErrPermissionDenied})
	_, err := system.ReadSelection(context.Background(), 1)
	if err != domain.ErrPermissionDenied {
		t.Fatalf("error = %v", err)
	}
}

func TestTranslateTextMapsNativeResult(t *testing.T) {
	native := &fakeNative{translation: "你好"}
	system := NewSystemFrom(native)

	text, err := system.TranslateText(context.Background(), "Hello", "en", "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	if text != "你好" || native.translationRequest != "Hello/en/zh-Hans" {
		t.Fatalf("translation = %q, request = %q", text, native.translationRequest)
	}
}

type fakeNative struct {
	region       macos.Region
	recognition  macos.OCRResult
	selectionErr error
	translation  string

	translationRequest string
}

func (f *fakeNative) Permissions() macos.Permissions {
	return macos.Permissions{Accessibility: true, ScreenCapture: true}
}

func (f *fakeNative) RequestAccessibility() bool {
	return true
}

func (f *fakeNative) RequestScreenCapture() bool {
	return true
}

func (f *fakeNative) FrontmostPID() int32 {
	return 7
}

func (f *fakeNative) ReadSelection(context.Context, int32) (string, error) {
	return "", f.selectionErr
}

func (f *fakeNative) CaptureRegion(_ context.Context, region macos.Region) (macos.Image, error) {
	f.region = region
	return macos.Image{PNG: []byte("png"), Width: 600, Height: 400}, nil
}

func (f *fakeNative) Recognize(context.Context, []byte, int, int, string) (macos.OCRResult, error) {
	return f.recognition, nil
}

func (f *fakeNative) OCRLanguages(context.Context) ([]string, error) {
	return []string{"zh-Hans"}, nil
}

func (f *fakeNative) DetectLanguage(context.Context, string) (string, error) {
	return "zh-Hans", nil
}

func (f *fakeNative) TranslateText(
	_ context.Context,
	text string,
	source string,
	target string,
) (string, error) {
	f.translationRequest = text + "/" + source + "/" + target
	return f.translation, nil
}

func (f *fakeNative) ReadCredential(context.Context, string, string) ([]byte, error) {
	return []byte(`{"api_key":"secret"}`), nil
}

func (f *fakeNative) WriteCredential(context.Context, string, string, []byte) error {
	return nil
}

func (f *fakeNative) DeleteCredential(context.Context, string, string) error {
	return nil
}

func (f *fakeNative) Close() error {
	return nil
}
