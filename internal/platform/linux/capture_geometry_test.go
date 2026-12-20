package linux

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"glint/internal/domain"
)

func TestMapDisplayRegionUsesDisplayScaleAndOrigin(t *testing.T) {
	rect, err := mapDisplayRegion(
		domain.Region{X: 10, Y: 20, Width: 100, Height: 50},
		displayGeometry{
			ID:     "1",
			Bounds: logicalRect{X: 1920, Y: 0, Width: 1920, Height: 1080},
			Scale:  2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if rect.Left != 3860 || rect.Top != 40 || rect.Right != 4060 || rect.Bottom != 140 {
		t.Fatalf("rect = %+v, want (3860,40)-(4060,140)", rect)
	}
}

func TestMapDisplayRegionClampsToDisplay(t *testing.T) {
	rect, err := mapDisplayRegion(
		domain.Region{X: -10, Y: 80, Width: 200, Height: 40},
		displayGeometry{
			ID:     "0",
			Bounds: logicalRect{Width: 100, Height: 100},
			Scale:  1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if rect.Left != 0 || rect.Top != 80 || rect.Right != 100 || rect.Bottom != 100 {
		t.Fatalf("rect = %+v, want (0,80)-(100,100)", rect)
	}
}

func TestComputeCaptureTargetDownscalesLongestEdge(t *testing.T) {
	target, err := computeCaptureTarget(
		captureRect{Left: 0, Top: 0, Right: 4000, Bottom: 1000},
		2048,
	)
	if err != nil {
		t.Fatal(err)
	}
	if target.outputWidth != 2048 || target.outputHeight != 512 {
		t.Fatalf("output = %dx%d, want 2048x512", target.outputWidth, target.outputHeight)
	}
	if target.captureScale != 0.512 {
		t.Fatalf("capture scale = %v, want 0.512", target.captureScale)
	}
}

func TestCropScreenshotMapsUniformScale(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			if x < 2 {
				img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}

	captured, err := cropScreenshot(
		context.Background(),
		img,
		logicalRect{Width: 2, Height: 1},
		displayGeometry{
			ID:     "0",
			Bounds: logicalRect{Width: 2, Height: 1},
			Scale:  2,
		},
		domain.Region{X: 0.5, Width: 1, Height: 1},
		domain.CaptureBudget{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if captured.Width != 2 || captured.Height != 2 || captured.CaptureScale != 1 {
		t.Fatalf("captured = %dx%d scale=%v", captured.Width, captured.Height, captured.CaptureScale)
	}
	decoded, err := png.Decode(bytes.NewReader(captured.PNG))
	if err != nil {
		t.Fatal(err)
	}
	red := color.RGBAModel.Convert(decoded.At(0, 0)).(color.RGBA)
	blue := color.RGBAModel.Convert(decoded.At(1, 0)).(color.RGBA)
	if red.R != 255 || red.B != 0 || blue.B != 255 || blue.R != 0 {
		t.Fatalf("pixels = red:%+v blue:%+v", red, blue)
	}
}

func TestCropScreenshotRejectsRegionOutsideDisplay(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	_, err := cropScreenshot(
		context.Background(),
		img,
		logicalRect{Width: 10, Height: 10},
		displayGeometry{
			ID:     "0",
			Bounds: logicalRect{Width: 10, Height: 10},
			Scale:  1,
		},
		domain.Region{X: 20, Width: 5, Height: 5},
		domain.CaptureBudget{},
	)
	if !errors.Is(err, domain.ErrCaptureFailed) {
		t.Fatalf("error = %v, want ErrCaptureFailed", err)
	}
}
