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

func TestMapsNativePermissionError(t *testing.T) {
	system := NewSystemFrom(&fakeNative{selectionErr: macos.ErrPermissionDenied})
	_, err := system.ReadSelection(context.Background(), 1)
	if err != domain.ErrPermissionDenied {
		t.Fatalf("error = %v", err)
	}
}

type fakeNative struct {
	region       macos.Region
	selectionErr error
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

func (f *fakeNative) DetectLanguage(context.Context, string) (string, error) {
	return "zh-Hans", nil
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
