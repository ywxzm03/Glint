//go:build linux

package linux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"os/exec"
	"strconv"
	"strings"

	"glint/internal/domain"

	"github.com/egoist/mygo"
)

// CaptureRegion captures region from the selected Linux display. X11 reads the
// root window directly; Wayland uses the desktop screenshot portal, then grim.
func CaptureRegion(
	ctx context.Context,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	if err := ctx.Err(); err != nil {
		return domain.Image{}, err
	}
	displays := screenDisplays()
	if len(displays) == 0 {
		return domain.Image{}, captureFailed("capture", errors.New("no display available"))
	}
	display, ok := findDisplay(displays, region.DisplayID)
	if !ok {
		display = displays[0]
	}

	if IsWaylandSession() {
		return captureWayland(ctx, displays, display, region, budget)
	}

	image, err := captureX11(ctx, display, region, budget)
	if err == nil {
		return image, nil
	}
	if ctx.Err() != nil {
		return domain.Image{}, ctx.Err()
	}
	waylandImage, waylandErr := captureWayland(ctx, displays, display, region, budget)
	if waylandErr == nil {
		return waylandImage, nil
	}
	if ctx.Err() != nil {
		return domain.Image{}, ctx.Err()
	}
	return domain.Image{}, errors.Join(
		captureFailed("x11 capture", err),
		waylandErr,
	)
}

func captureWayland(
	ctx context.Context,
	displays []displayGeometry,
	display displayGeometry,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	var failures []error

	data, err := capturePortalScreenshot(ctx)
	if err == nil {
		image, decodeErr := captureScreenshotPNG(ctx, data, displays, display, region, budget)
		if decodeErr == nil {
			return image, nil
		}
		failures = append(failures, decodeErr)
	} else {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return domain.Image{}, context.Canceled
		}
		if errors.Is(err, errPortalCancelled) {
			return domain.Image{}, domain.ErrPermissionDenied
		}
		failures = append(failures, captureFailed("portal screenshot", err))
	}

	data, err = captureGrimScreenshot(ctx)
	if err == nil {
		image, decodeErr := captureScreenshotPNG(ctx, data, displays, display, region, budget)
		if decodeErr == nil {
			return image, nil
		}
		failures = append(failures, decodeErr)
	} else {
		if ctx.Err() != nil {
			return domain.Image{}, ctx.Err()
		}
		failures = append(failures, captureFailed("grim screenshot", err))
	}

	return domain.Image{}, errors.Join(failures...)
}

func captureScreenshotPNG(
	ctx context.Context,
	data []byte,
	displays []displayGeometry,
	display displayGeometry,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return domain.Image{}, captureFailed("decode screenshot", err)
	}
	return cropScreenshot(ctx, img, screenBounds(displays), display, region, budget)
}

func captureGrimScreenshot(ctx context.Context) ([]byte, error) {
	command := exec.CommandContext(ctx, "grim", "-")
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return nil, fmt.Errorf("%w: %s", err, message)
		}
		return nil, err
	}
	if stdout.Len() == 0 {
		return nil, errors.New("grim returned no screenshot")
	}
	return stdout.Bytes(), nil
}

func screenDisplays() []displayGeometry {
	raw := mygo.Screen.Displays()
	displays := make([]displayGeometry, 0, len(raw))
	for _, display := range raw {
		scale := display.ScaleFactor
		if scale <= 0 {
			scale = 1
		}
		displays = append(displays, displayGeometry{
			ID: strconv.FormatInt(display.ID, 10),
			Bounds: logicalRect{
				X:      float64(display.Bounds.X),
				Y:      float64(display.Bounds.Y),
				Width:  float64(display.Bounds.Width),
				Height: float64(display.Bounds.Height),
			},
			Scale: scale,
		})
	}
	return displays
}

func findDisplay(displays []displayGeometry, id string) (displayGeometry, bool) {
	for _, display := range displays {
		if display.ID == id {
			return display, true
		}
	}
	return displayGeometry{}, false
}
