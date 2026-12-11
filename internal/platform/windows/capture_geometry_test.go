package windows

import (
	"context"
	"errors"
	"math"
	"testing"

	"glint/internal/domain"
)

func TestConvertBGRAReordersChannelsAndSetsAlpha(t *testing.T) {
	pixels := []byte{1, 2, 3, 0, 10, 20, 30, 40}
	if err := convertBGRA(context.Background(), pixels); err != nil {
		t.Fatal(err)
	}
	want := []byte{3, 2, 1, 255, 30, 20, 10, 255}
	if string(pixels) != string(want) {
		t.Fatalf("pixels = %v, want %v", pixels, want)
	}
}

func TestMapRegionUsesPhysicalDotsAndRoundsOutward(t *testing.T) {
	got, err := mapRegion(
		domain.Region{X: -10.25, Y: 30.25, Width: 400.5, Height: 200.4},
		captureRect{Left: -1200, Top: 0, Right: 1000, Bottom: 1440},
		144,
		144,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := captureRect{Left: -1200, Top: 45, Right: -614, Bottom: 346}
	if got != want {
		t.Fatalf("mapped rect = %+v, want %+v", got, want)
	}
}

func TestMapRegionFloorsTopLeftAndCeilsBottomRight(t *testing.T) {
	got, err := mapRegion(
		domain.Region{X: 10.25, Y: 20.5, Width: 20.5, Height: 10.5},
		captureRect{Left: 100, Top: 200, Right: 500, Bottom: 600},
		144,
		144,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := captureRect{Left: 115, Top: 230, Right: 147, Bottom: 247}
	if got != want {
		t.Fatalf("mapped rect = %+v, want %+v", got, want)
	}
}

func TestMapRegionSupportsIndependentDPIAxes(t *testing.T) {
	got, err := mapRegion(
		domain.Region{X: 10, Y: 10, Width: 20, Height: 20},
		captureRect{Left: 100, Top: 200, Right: 500, Bottom: 600},
		120,
		192,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := captureRect{Left: 112, Top: 220, Right: 138, Bottom: 260}
	if got != want {
		t.Fatalf("mapped rect = %+v, want %+v", got, want)
	}
}

func TestMapRegionClampsToMonitorBounds(t *testing.T) {
	got, err := mapRegion(
		domain.Region{X: -100, Y: -50, Width: 300, Height: 200},
		captureRect{Left: 0, Top: 0, Right: 400, Bottom: 300},
		144,
		144,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := captureRect{Left: 0, Top: 0, Right: 300, Bottom: 225}
	if got != want {
		t.Fatalf("mapped rect = %+v, want %+v", got, want)
	}
}

func TestMapRegionRejectsInvalidRegions(t *testing.T) {
	monitor := captureRect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	tests := []struct {
		name   string
		region domain.Region
		dpiX   uint32
		dpiY   uint32
	}{
		{name: "zero width", region: domain.Region{Width: 0, Height: 10}, dpiX: 96, dpiY: 96},
		{name: "negative height", region: domain.Region{Width: 10, Height: -1}, dpiX: 96, dpiY: 96},
		{name: "not a number", region: domain.Region{X: math.NaN(), Width: 10, Height: 10}, dpiX: 96, dpiY: 96},
		{name: "infinite width", region: domain.Region{Width: math.Inf(1), Height: 10}, dpiX: 96, dpiY: 96},
		{name: "outside", region: domain.Region{X: 2000, Width: 100, Height: 100}, dpiX: 96, dpiY: 96},
		{name: "zero dpi", region: domain.Region{Width: 100, Height: 100}, dpiX: 0, dpiY: 96},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := mapRegion(tt.region, monitor, tt.dpiX, tt.dpiY)
			if !errors.Is(err, domain.ErrCaptureFailed) {
				t.Fatalf("error = %v, want ErrCaptureFailed", err)
			}
		})
	}
}

func TestValidateCaptureSize(t *testing.T) {
	tests := []struct {
		name   string
		width  int
		height int
		ok     bool
	}{
		{name: "one pixel", width: 1, height: 1, ok: true},
		{name: "full pixel budget", width: maxCaptureDimension, height: maxCapturePixels / maxCaptureDimension, ok: true},
		{name: "zero width", width: 0, height: 1},
		{name: "negative height", width: 1, height: -1},
		{name: "dimension too large", width: maxCaptureDimension + 1, height: 1},
		{name: "too many pixels", width: 10_000, height: 10_000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateCaptureSize(tt.width, tt.height)
			if tt.ok && err != nil {
				t.Fatal(err)
			}
			if !tt.ok && !errors.Is(err, domain.ErrCaptureFailed) {
				t.Fatalf("error = %v, want ErrCaptureFailed", err)
			}
		})
	}
}

func TestComputeCaptureTargetScalesOversizedRegion(t *testing.T) {
	tests := []struct {
		name      string
		rect      captureRect
		maxEdge   int
		wantW     int
		wantH     int
		wantScale float64
	}{
		{
			name:      "5K scaled to 2048",
			rect:      captureRect{Left: 0, Top: 0, Right: 5120, Bottom: 2880},
			maxEdge:   2048,
			wantW:     2048,
			wantH:     1152,
			wantScale: 0.4,
		},
		{
			name:      "4K scaled to 2048",
			rect:      captureRect{Left: 0, Top: 0, Right: 3840, Bottom: 2160},
			maxEdge:   2048,
			wantW:     2048,
			wantH:     1152,
			wantScale: 2048.0 / 3840.0,
		},
		{
			name:      "wide strip preserves minimum 1px height",
			rect:      captureRect{Left: 0, Top: 0, Right: 4096, Bottom: 2},
			maxEdge:   2048,
			wantW:     2048,
			wantH:     1,
			wantScale: 0.5,
		},
		{
			name:      "within budget unchanged",
			rect:      captureRect{Left: 10, Top: 20, Right: 810, Bottom: 620},
			maxEdge:   2048,
			wantW:     800,
			wantH:     600,
			wantScale: 1,
		},
		{
			name:      "zero budget unchanged",
			rect:      captureRect{Left: 0, Top: 0, Right: 3840, Bottom: 2160},
			maxEdge:   0,
			wantW:     3840,
			wantH:     2160,
			wantScale: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := computeCaptureTarget(tt.rect, tt.maxEdge)
			if err != nil {
				t.Fatal(err)
			}
			if got.outputWidth != tt.wantW || got.outputHeight != tt.wantH {
				t.Fatalf("output = %dx%d, want %dx%d", got.outputWidth, got.outputHeight, tt.wantW, tt.wantH)
			}
			if math.Abs(got.captureScale-tt.wantScale) > 1e-6 {
				t.Fatalf("scale = %f, want %f", got.captureScale, tt.wantScale)
			}
		})
	}
}
