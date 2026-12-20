package linux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"

	"glint/internal/domain"

	xdraw "golang.org/x/image/draw"
)

const (
	maxCaptureDimension = 32_767
	maxCapturePixels    = 16 * 1024 * 1024
)

type logicalRect struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

type displayGeometry struct {
	ID     string
	Bounds logicalRect
	Scale  float64
}

type captureRect struct {
	Left   int
	Top    int
	Right  int
	Bottom int
}

func (r captureRect) width() int  { return r.Right - r.Left }
func (r captureRect) height() int { return r.Bottom - r.Top }

type captureTarget struct {
	outputWidth  int
	outputHeight int
	captureScale float64
}

func mapDisplayRegion(region domain.Region, display displayGeometry) (captureRect, error) {
	if err := validateRegion(region); err != nil {
		return captureRect{}, err
	}
	if display.Scale <= 0 || math.IsNaN(display.Scale) || math.IsInf(display.Scale, 0) {
		return captureRect{}, captureFailed("map region", errors.New("display scale must be positive"))
	}
	if display.Bounds.Width <= 0 || display.Bounds.Height <= 0 {
		return captureRect{}, captureFailed("map region", errors.New("display bounds are empty"))
	}

	scale := display.Scale
	displayLeft := display.Bounds.X * scale
	displayTop := display.Bounds.Y * scale
	displayRight := (display.Bounds.X + display.Bounds.Width) * scale
	displayBottom := (display.Bounds.Y + display.Bounds.Height) * scale

	left := math.Floor(max((display.Bounds.X+region.X)*scale, displayLeft))
	top := math.Floor(max((display.Bounds.Y+region.Y)*scale, displayTop))
	right := math.Ceil(min((display.Bounds.X+region.X+region.Width)*scale, displayRight))
	bottom := math.Ceil(min((display.Bounds.Y+region.Y+region.Height)*scale, displayBottom))
	if right <= left || bottom <= top {
		return captureRect{}, captureFailed("map region", errors.New("region does not intersect the display"))
	}

	rect := captureRect{
		Left:   int(left),
		Top:    int(top),
		Right:  int(right),
		Bottom: int(bottom),
	}
	if err := validateSourceBounds(rect.width(), rect.height()); err != nil {
		return captureRect{}, err
	}
	return rect, nil
}

func screenBounds(displays []displayGeometry) logicalRect {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, display := range displays {
		if display.Bounds.Width <= 0 || display.Bounds.Height <= 0 {
			continue
		}
		minX = min(minX, display.Bounds.X)
		minY = min(minY, display.Bounds.Y)
		maxX = max(maxX, display.Bounds.X+display.Bounds.Width)
		maxY = max(maxY, display.Bounds.Y+display.Bounds.Height)
	}
	if math.IsInf(minX, 1) {
		return logicalRect{}
	}
	return logicalRect{X: minX, Y: minY, Width: maxX - minX, Height: maxY - minY}
}

func cropScreenshot(
	ctx context.Context,
	img image.Image,
	bounds logicalRect,
	display displayGeometry,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	if err := validateRegion(region); err != nil {
		return domain.Image{}, err
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return domain.Image{}, captureFailed("crop screenshot", errors.New("screen bounds are empty"))
	}
	if display.Bounds.Width <= 0 || display.Bounds.Height <= 0 {
		return domain.Image{}, captureFailed("crop screenshot", errors.New("display bounds are empty"))
	}
	imgBounds := img.Bounds()
	if imgBounds.Dx() <= 0 || imgBounds.Dy() <= 0 {
		return domain.Image{}, captureFailed("crop screenshot", errors.New("screenshot is empty"))
	}

	scaleX := float64(imgBounds.Dx()) / bounds.Width
	scaleY := float64(imgBounds.Dy()) / bounds.Height
	left := (display.Bounds.X - bounds.X + region.X) * scaleX
	top := (display.Bounds.Y - bounds.Y + region.Y) * scaleY
	right := (display.Bounds.X - bounds.X + region.X + region.Width) * scaleX
	bottom := (display.Bounds.Y - bounds.Y + region.Y + region.Height) * scaleY

	left = math.Floor(max(left, 0))
	top = math.Floor(max(top, 0))
	right = math.Ceil(min(right, float64(imgBounds.Dx())))
	bottom = math.Ceil(min(bottom, float64(imgBounds.Dy())))
	if right <= left || bottom <= top {
		return domain.Image{}, captureFailed("crop screenshot", errors.New("region does not intersect the screenshot"))
	}

	source := captureRect{
		Left:   imgBounds.Min.X + int(left),
		Top:    imgBounds.Min.Y + int(top),
		Right:  imgBounds.Min.X + int(right),
		Bottom: imgBounds.Min.Y + int(bottom),
	}
	if err := validateSourceBounds(source.width(), source.height()); err != nil {
		return domain.Image{}, err
	}
	return encodeCapture(ctx, img, source, budget)
}

func encodeCapture(
	ctx context.Context,
	img image.Image,
	source captureRect,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	if err := ctx.Err(); err != nil {
		return domain.Image{}, err
	}
	target, err := computeCaptureTarget(source, budget.MaxEdge)
	if err != nil {
		return domain.Image{}, err
	}

	srcRect := image.Rect(source.Left, source.Top, source.Right, source.Bottom)
	dst := image.NewRGBA(image.Rect(0, 0, target.outputWidth, target.outputHeight))
	if target.outputWidth == source.width() && target.outputHeight == source.height() {
		draw.Draw(dst, dst.Bounds(), img, srcRect.Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, srcRect, xdraw.Src, nil)
	}
	if err := ctx.Err(); err != nil {
		return domain.Image{}, err
	}

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, dst); err != nil {
		return domain.Image{}, captureFailed("encode PNG", err)
	}
	return domain.Image{
		PNG:          encoded.Bytes(),
		Width:        target.outputWidth,
		Height:       target.outputHeight,
		CaptureScale: target.captureScale,
	}, nil
}

func computeCaptureTarget(source captureRect, maxEdge int) (captureTarget, error) {
	rawWidth := source.width()
	rawHeight := source.height()
	if err := validateSourceBounds(rawWidth, rawHeight); err != nil {
		return captureTarget{}, err
	}

	outputWidth, outputHeight := rawWidth, rawHeight
	scale := 1.0
	if maxEdge > 0 && (rawWidth > maxEdge || rawHeight > maxEdge) {
		scale = min(float64(maxEdge)/float64(rawWidth), float64(maxEdge)/float64(rawHeight))
		outputWidth = max(1, min(maxEdge, int(math.Round(float64(rawWidth)*scale))))
		outputHeight = max(1, min(maxEdge, int(math.Round(float64(rawHeight)*scale))))
	}
	if err := validateCaptureSize(outputWidth, outputHeight); err != nil {
		return captureTarget{}, err
	}
	return captureTarget{
		outputWidth:  outputWidth,
		outputHeight: outputHeight,
		captureScale: scale,
	}, nil
}

func validateRegion(region domain.Region) error {
	if region.Width <= 0 || region.Height <= 0 {
		return captureFailed("map region", errors.New("region size must be positive"))
	}
	for _, value := range []float64{
		region.X,
		region.Y,
		region.Width,
		region.Height,
		region.X + region.Width,
		region.Y + region.Height,
	} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return captureFailed("map region", errors.New("region coordinates must be finite"))
		}
	}
	return nil
}

func validateSourceBounds(width, height int) error {
	if width <= 0 || height <= 0 {
		return captureFailed("validate capture size", errors.New("capture dimensions must be positive"))
	}
	if width > maxCaptureDimension || height > maxCaptureDimension {
		return captureFailed(
			"validate capture size",
			fmt.Errorf("capture dimensions %dx%d exceed the limit", width, height),
		)
	}
	return nil
}

func validateCaptureSize(width, height int) error {
	if err := validateSourceBounds(width, height); err != nil {
		return err
	}
	if int64(width)*int64(height) > maxCapturePixels {
		return captureFailed(
			"validate capture size",
			fmt.Errorf("capture area %dx%d exceeds the pixel limit", width, height),
		)
	}
	return nil
}

func captureFailed(operation string, err error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrCaptureFailed, operation, err)
}
