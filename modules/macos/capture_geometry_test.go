package macos

import (
	"math"
	"testing"
)

func TestCaptureGeometryConvertsScreenPointsToPixels(t *testing.T) {
	got := captureGeometry(
		rect{x: 10, y: 20, width: 100, height: 50},
		rect{width: 1440, height: 900},
		2,
		0,
	)

	if got.sourceRect != (rect{x: 10, y: 20, width: 100, height: 50}) {
		t.Fatalf("source rect = %+v", got.sourceRect)
	}
	if got.pixelWidth != 200 || got.pixelHeight != 100 {
		t.Fatalf("pixel size = %dx%d", got.pixelWidth, got.pixelHeight)
	}
}

func TestCaptureGeometryAlignsFractionalPointsToPixels(t *testing.T) {
	got := captureGeometry(
		rect{x: 10.25, y: 20.5, width: 100.5, height: 50.25},
		rect{width: 1512, height: 982},
		2,
		0,
	)

	if got.sourceRect.x != 10 || got.sourceRect.maxX() != 111 {
		t.Fatalf("source rect = %+v", got.sourceRect)
	}
	if got.pixelWidth != 202 || got.captureScale != 1 {
		t.Fatalf("pixels = %dx%d, scale = %v", got.pixelWidth, got.pixelHeight, got.captureScale)
	}
}

func TestCaptureGeometryScalesOnlyWhenMaxEdgeRequiresIt(t *testing.T) {
	got := captureGeometry(
		rect{width: 2560, height: 1440},
		rect{width: 2560, height: 1440},
		2,
		2048,
	)

	if got.pixelWidth != 2048 || got.pixelHeight != 1152 {
		t.Fatalf("pixels = %dx%d", got.pixelWidth, got.pixelHeight)
	}
	if math.Abs(got.captureScale-0.4) > 1e-6 {
		t.Fatalf("capture scale = %v", got.captureScale)
	}
}

func TestCaptureGeometryUsesScreenOriginOnSecondaryDisplays(t *testing.T) {
	got := captureGeometry(
		rect{x: 20, y: 30, width: 120, height: 80},
		rect{x: -1512, y: 0, width: 1512, height: 982},
		2,
		0,
	)

	if got.sourceRect.x != 20 || got.sourceRect.y != 30 {
		t.Fatalf("source rect = %+v", got.sourceRect)
	}
	if got.pixelWidth != 240 || got.pixelHeight != 160 {
		t.Fatalf("pixels = %dx%d", got.pixelWidth, got.pixelHeight)
	}
}
