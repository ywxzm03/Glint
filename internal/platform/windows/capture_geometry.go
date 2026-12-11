package windows

import (
	"context"
	"errors"
	"fmt"
	"math"

	"glint/internal/domain"
)

const (
	maxCaptureDimension = 32_767
	maxCapturePixels    = 16 * 1024 * 1024
)

type captureRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type captureTarget struct {
	source       captureRect
	outputWidth  int
	outputHeight int
	captureScale float64
}

func mapRegion(region domain.Region, monitor captureRect, dpiX, dpiY uint32) (captureRect, error) {
	if dpiX == 0 || dpiY == 0 {
		return captureRect{}, captureFailed("map region", errors.New("display DPI is zero"))
	}
	if region.Width <= 0 || region.Height <= 0 {
		return captureRect{}, captureFailed("map region", errors.New("region size must be positive"))
	}
	values := []float64{region.X, region.Y, region.Width, region.Height, region.X + region.Width, region.Y + region.Height}
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return captureRect{}, captureFailed("map region", errors.New("region coordinates must be finite"))
		}
	}

	scaleX := float64(dpiX) / 96
	scaleY := float64(dpiY) / 96
	left := float64(monitor.Left) + math.Floor(region.X*scaleX)
	top := float64(monitor.Top) + math.Floor(region.Y*scaleY)
	right := float64(monitor.Left) + math.Ceil((region.X+region.Width)*scaleX)
	bottom := float64(monitor.Top) + math.Ceil((region.Y+region.Height)*scaleY)

	left = max(left, float64(monitor.Left))
	top = max(top, float64(monitor.Top))
	right = min(right, float64(monitor.Right))
	bottom = min(bottom, float64(monitor.Bottom))
	if right <= left || bottom <= top {
		return captureRect{}, captureFailed("map region", errors.New("region does not intersect the display"))
	}

	rect := captureRect{
		Left:   int32(left),
		Top:    int32(top),
		Right:  int32(right),
		Bottom: int32(bottom),
	}
	if err := validateSourceBounds(int(int64(rect.Right)-int64(rect.Left)), int(int64(rect.Bottom)-int64(rect.Top))); err != nil {
		return captureRect{}, err
	}
	return rect, nil
}

func validateSourceBounds(width, height int) error {
	if width <= 0 || height <= 0 {
		return captureFailed("validate capture size", errors.New("capture dimensions must be positive"))
	}
	if width > maxCaptureDimension || height > maxCaptureDimension {
		return captureFailed("validate capture size", fmt.Errorf("capture dimensions %dx%d exceed the limit", width, height))
	}
	return nil
}

func computeCaptureTarget(source captureRect, maxEdge int) (captureTarget, error) {
	rawW := int(int64(source.Right) - int64(source.Left))
	rawH := int(int64(source.Bottom) - int64(source.Top))
	if err := validateSourceBounds(rawW, rawH); err != nil {
		return captureTarget{}, err
	}
	outW, outH := rawW, rawH
	scale := 1.0
	if maxEdge > 0 && (rawW > maxEdge || rawH > maxEdge) {
		scale = min(float64(maxEdge)/float64(rawW), float64(maxEdge)/float64(rawH))
		outW = max(1, min(maxEdge, int(math.Round(float64(rawW)*scale))))
		outH = max(1, min(maxEdge, int(math.Round(float64(rawH)*scale))))
	}
	if err := validateCaptureSize(outW, outH); err != nil {
		return captureTarget{}, err
	}
	return captureTarget{
		source:       source,
		outputWidth:  outW,
		outputHeight: outH,
		captureScale: scale,
	}, nil
}

func validateCaptureSize(width, height int) error {
	if width <= 0 || height <= 0 {
		return captureFailed("validate capture size", errors.New("capture dimensions must be positive"))
	}
	if width > maxCaptureDimension || height > maxCaptureDimension {
		return captureFailed("validate capture size", fmt.Errorf("capture dimensions %dx%d exceed the limit", width, height))
	}
	if int64(width)*int64(height) > maxCapturePixels {
		return captureFailed("validate capture size", fmt.Errorf("capture area %dx%d exceeds the pixel limit", width, height))
	}
	return nil
}

func captureFailed(operation string, err error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrCaptureFailed, operation, err)
}

func convertBGRA(ctx context.Context, pixels []byte) error {
	for i := 0; i < len(pixels); i += 4 {
		if i%1_048_576 == 0 {
			if err := captureContextError(ctx); err != nil {
				return err
			}
		}
		pixels[i], pixels[i+2] = pixels[i+2], pixels[i]
		pixels[i+3] = 255
	}
	return nil
}

func captureContextError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return captureFailed("context", err)
	}
	return nil
}
