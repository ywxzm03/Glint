package capture

import (
	"context"
	"strings"

	"glint/internal/domain"
)

var ErrUnsupportedProvider = domain.NewFailureError(
	"provider_unavailable",
	"不支持该 OCR 服务",
	false,
)

type AreaSource interface {
	SelectRegion(ctx context.Context) (domain.Region, error)
	CaptureRegion(ctx context.Context, region domain.Region, budget domain.CaptureBudget) (domain.Image, error)
}

type Recognizer interface {
	CaptureBudget() domain.CaptureBudget
	Recognize(ctx context.Context, req domain.OCRRequest, service domain.ServiceInstance) (domain.OCRResult, error)
}

type RecognizerFactory func(providerID domain.ProviderID) (Recognizer, error)

type Pipeline struct {
	Area       AreaSource
	Recognizer RecognizerFactory
}

func (p *Pipeline) Run(
	ctx context.Context,
	service domain.ServiceInstance,
	onRecognize func(domain.Image),
) (domain.OCRResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	if !service.Enabled {
		return domain.OCRResult{}, domain.NewFailureError(
			"ocr_unavailable",
			"选中的 OCR 服务未启用",
			false,
		)
	}
	recognizer, err := p.Recognizer(service.ProviderID)
	if err != nil {
		return domain.OCRResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	region, err := p.Area.SelectRegion(ctx)
	if err != nil {
		return domain.OCRResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	if region.Width <= 0 || region.Height <= 0 {
		return domain.OCRResult{}, domain.NewFailureError(
			"invalid_region",
			"没有选中有效区域",
			false,
		)
	}
	budget := recognizer.CaptureBudget()
	image, err := p.Area.CaptureRegion(ctx, region, budget)
	if err != nil {
		return domain.OCRResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	if image.Width <= 0 || image.Height <= 0 || len(image.PNG) == 0 {
		return domain.OCRResult{}, domain.NewFailureError(
			"capture_failed",
			"没有取得完整截图",
			true,
		)
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	if onRecognize != nil {
		onRecognize(image)
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	result, err := recognizer.Recognize(
		ctx,
		domain.OCRRequest{Image: image},
		service,
	)
	if err != nil {
		return domain.OCRResult{}, err
	}
	if strings.TrimSpace(result.Text) == "" {
		return domain.OCRResult{}, domain.NewFailureError(
			"ocr_no_text",
			"截图中没有识别到文字",
			false,
		)
	}
	result.Image = image
	result.Downscaled = budget.WarnScaleBelow > 0 && image.CaptureScale > 0 && image.CaptureScale < budget.WarnScaleBelow
	return result, nil
}
