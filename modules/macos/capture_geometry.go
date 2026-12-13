package macos

import "math"

type rect struct {
	x, y, width, height float64
}

func (r rect) maxX() float64 { return r.x + r.width }
func (r rect) maxY() float64 { return r.y + r.height }

type CaptureGeometry struct {
	sourceRect   rect
	pixelWidth   int
	pixelHeight  int
	captureScale float64
}

func captureGeometry(local, screenFrame rect, scale float64, maxEdge int) CaptureGeometry {
	appKitRect := rect{
		x:      screenFrame.x + local.x,
		y:      screenFrame.maxY() - local.maxY(),
		width:  local.width,
		height: local.height,
	}
	backingRect := rect{
		x:      math.Floor(appKitRect.x * scale),
		y:      math.Floor(appKitRect.y * scale),
		width:  local.width * scale,
		height: local.height * scale,
	}
	backingRect.width = math.Ceil(appKitRect.maxX()*scale) - backingRect.x
	backingRect.height = math.Ceil(appKitRect.maxY()*scale) - backingRect.y

	rawWidth := max(1, int(backingRect.width))
	rawHeight := max(1, int(backingRect.height))
	outWidth := rawWidth
	outHeight := rawHeight
	captureScale := 1.0
	if maxEdge > 0 && (rawWidth > maxEdge || rawHeight > maxEdge) {
		captureScale = math.Min(
			float64(maxEdge)/float64(rawWidth),
			float64(maxEdge)/float64(rawHeight),
		)
		outWidth = max(1, min(maxEdge, int(math.Round(float64(rawWidth)*captureScale))))
		outHeight = max(1, min(maxEdge, int(math.Round(float64(rawHeight)*captureScale))))
	}

	return CaptureGeometry{
		sourceRect: rect{
			x:      backingRect.x/scale - screenFrame.x,
			y:      screenFrame.maxY() - backingRect.maxY()/scale,
			width:  backingRect.width / scale,
			height: backingRect.height / scale,
		},
		pixelWidth:   outWidth,
		pixelHeight:  outHeight,
		captureScale: captureScale,
	}
}
