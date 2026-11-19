package desktop

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestNormalizeDragSupportsReverseDirection(t *testing.T) {
	region := normalizeDrag(
		mygo.Point{X: 300, Y: 220},
		mygo.Point{X: 40, Y: 60},
		mygo.Rectangle{X: 0, Y: 0, Width: 400, Height: 300},
	)

	if region.X != 40 || region.Y != 60 || region.Width != 260 || region.Height != 160 {
		t.Fatalf("region = %+v", region)
	}
}

func TestNormalizeDragClampsToDisplay(t *testing.T) {
	region := normalizeDrag(
		mygo.Point{X: -20, Y: 280},
		mygo.Point{X: 460, Y: 340},
		mygo.Rectangle{X: 0, Y: 0, Width: 400, Height: 300},
	)

	if region.X != 0 || region.Y != 280 || region.Width != 400 || region.Height != 20 {
		t.Fatalf("region = %+v", region)
	}
}

func TestSelectionRegionMapsContentOffsetBackToDisplay(t *testing.T) {
	region := selectionRegion(
		mygo.Rectangle{X: 100, Y: 40, Width: 400, Height: 300},
		mygo.Rectangle{X: 100, Y: 68, Width: 400, Height: 272},
		mygo.Point{X: 40, Y: 60},
		mygo.Point{X: 140, Y: 100},
	)

	if region.X != 40 || region.Y != 88 || region.Width != 100 || region.Height != 40 {
		t.Fatalf("region = %+v", region)
	}
}
