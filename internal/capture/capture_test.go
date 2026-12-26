package capture

import (
	"context"
	"errors"
	"testing"

	"glint/internal/domain"
)

func TestPipelineUsesOnlySelectedRecognizer(t *testing.T) {
	area := &fakeArea{image: domain.Image{PNG: []byte("png"), Width: 640, Height: 480, CaptureScale: 1}}
	selected := &fakeRecognizer{
		budget: domain.CaptureBudget{MaxEdge: 2048, WarnScaleBelow: 0.5},
		result: domain.OCRResult{Text: "Hello\n世界"},
	}
	pipeline := &Pipeline{
		Area: area,
		Recognizer: func(providerID domain.ProviderID) (Recognizer, error) {
			if providerID != domain.ProviderVolcengineOCR {
				t.Fatalf("provider = %q", providerID)
			}
			return selected, nil
		},
	}
	var recognizedImage domain.Image
	recognized := false

	result, err := pipeline.Run(
		context.Background(),
		domain.ServiceInstance{ID: "ocr-1", ProviderID: domain.ProviderVolcengineOCR, Enabled: true},
		func(img domain.Image) {
			recognized = true
			recognizedImage = img
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "Hello\n世界" || !recognized || recognizedImage.Width != 640 || string(recognizedImage.PNG) != "png" {
		t.Fatalf("result = %+v recognized=%v recognizedImage=%+v", result, recognized, recognizedImage)
	}
	if string(result.Image.PNG) != "png" || result.Image.Width != 640 || result.Image.Height != 480 {
		t.Fatalf("result image = %+v", result.Image)
	}
	if selected.request.Image.Width != 640 || string(selected.request.Image.PNG) != "png" {
		t.Fatalf("recognizer request = %+v", selected.request)
	}
	if area.captureCalls != 1 {
		t.Fatalf("capture calls = %d", area.captureCalls)
	}
	if area.budget != selected.budget {
		t.Fatalf("budget = %+v, want %+v", area.budget, selected.budget)
	}
	if result.Downscaled {
		t.Fatalf("result.Downscaled = true, want false")
	}
}

func TestPipelineMarksDownscaledWhenCaptureScaleBelowThreshold(t *testing.T) {
	area := &fakeArea{image: domain.Image{PNG: []byte("png"), Width: 2048, Height: 1152, CaptureScale: 0.4}}
	selected := &fakeRecognizer{
		budget: domain.CaptureBudget{MaxEdge: 2048, WarnScaleBelow: 0.5},
		result: domain.OCRResult{Text: "Hello"},
	}
	pipeline := &Pipeline{
		Area: area,
		Recognizer: func(domain.ProviderID) (Recognizer, error) {
			return selected, nil
		},
	}

	result, err := pipeline.Run(
		context.Background(),
		domain.ServiceInstance{ID: "ocr-1", ProviderID: domain.ProviderVolcengineOCR, Enabled: true},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Downscaled {
		t.Fatal("result.Downscaled = false, want true")
	}
}

func TestPipelineStopsBeforeCaptureWithoutRecognizer(t *testing.T) {
	area := &fakeArea{}
	pipeline := &Pipeline{
		Area: area,
		Recognizer: func(domain.ProviderID) (Recognizer, error) {
			return nil, ErrUnsupportedProvider
		},
	}

	_, err := pipeline.Run(
		context.Background(),
		domain.ServiceInstance{ProviderID: domain.ProviderID("missing"), Enabled: true},
		nil,
	)
	if !errors.Is(err, ErrUnsupportedProvider) {
		t.Fatalf("error = %v", err)
	}
	if area.selectCalls != 0 || area.captureCalls != 0 {
		t.Fatal("selection started before validating the recognizer")
	}
}

func TestPipelineRejectsBlankOCR(t *testing.T) {
	area := &fakeArea{image: domain.Image{PNG: []byte("png"), Width: 320, Height: 256}}
	pipeline := &Pipeline{
		Area: area,
		Recognizer: func(domain.ProviderID) (Recognizer, error) {
			return &fakeRecognizer{result: domain.OCRResult{Text: " \n\t "}}, nil
		},
	}

	_, err := pipeline.Run(
		context.Background(),
		domain.ServiceInstance{ProviderID: domain.ProviderVolcengineOCR, Enabled: true},
		nil,
	)
	var failureErr *domain.FailureError
	if !errors.As(err, &failureErr) || failureErr.Failure.Code != "ocr_no_text" {
		t.Fatalf("error = %v", err)
	}
}

func TestPipelineDoesNotStartSelectionWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	area := &fakeArea{}
	pipeline := &Pipeline{
		Area: area,
		Recognizer: func(domain.ProviderID) (Recognizer, error) {
			return &fakeRecognizer{}, nil
		},
	}

	_, err := pipeline.Run(
		ctx,
		domain.ServiceInstance{ProviderID: domain.ProviderVolcengineOCR, Enabled: true},
		nil,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if area.selectCalls != 0 || area.captureCalls != 0 {
		t.Fatal("selection started after the task was canceled")
	}
}

func TestPipelineDropsCapturedImageWhenCanceledBeforeOCR(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	recognizer := &fakeRecognizer{}
	area := &fakeArea{
		image: domain.Image{PNG: []byte("png"), Width: 320, Height: 256},
		afterCapture: func() {
			cancel()
		},
	}
	pipeline := &Pipeline{
		Area: area,
		Recognizer: func(domain.ProviderID) (Recognizer, error) {
			return recognizer, nil
		},
	}

	_, err := pipeline.Run(
		ctx,
		domain.ServiceInstance{ProviderID: domain.ProviderVolcengineOCR, Enabled: true},
		nil,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if recognizer.calls != 0 {
		t.Fatalf("recognizer calls = %d, want 0", recognizer.calls)
	}
}

type fakeArea struct {
	image        domain.Image
	err          error
	selectCalls  int
	captureCalls int
	budget       domain.CaptureBudget
	afterCapture func()
}

func (f *fakeArea) SelectRegion(context.Context) (domain.Region, error) {
	f.selectCalls++
	return domain.Region{DisplayID: "1", X: 10, Y: 20, Width: 300, Height: 200}, f.err
}

func (f *fakeArea) CaptureRegion(_ context.Context, _ domain.Region, budget domain.CaptureBudget) (domain.Image, error) {
	f.captureCalls++
	f.budget = budget
	if f.afterCapture != nil {
		f.afterCapture()
	}
	return f.image, f.err
}

type fakeRecognizer struct {
	budget  domain.CaptureBudget
	request domain.OCRRequest
	result  domain.OCRResult
	err     error
	calls   int
}

func (f *fakeRecognizer) CaptureBudget() domain.CaptureBudget {
	return f.budget
}

func (f *fakeRecognizer) Recognize(
	_ context.Context,
	req domain.OCRRequest,
	_ domain.ServiceInstance,
) (domain.OCRResult, error) {
	f.calls++
	f.request = req
	return f.result, f.err
}
