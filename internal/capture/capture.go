package capture

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"glint/internal/domain"
)

var ErrUnsupportedProvider = errors.New("unsupported OCR provider")

type Error struct {
	Code    string
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return e.Code
	}
	return e.Code + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error {
	return e.Err
}

type AreaSource interface {
	SelectRegion(ctx context.Context) (domain.Region, error)
	CaptureRegion(ctx context.Context, region domain.Region) (domain.Image, error)
}

type Recognizer interface {
	Recognize(ctx context.Context, req domain.OCRRequest, service domain.ServiceInstance) (domain.OCRResult, error)
}

type RecognizerFactory func(providerID string) (Recognizer, error)

type Pipeline struct {
	Area       AreaSource
	Recognizer RecognizerFactory
}

func (p *Pipeline) Run(
	ctx context.Context,
	service domain.ServiceInstance,
	language string,
	onRecognize func(),
) (domain.OCRResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	if !service.Enabled {
		return domain.OCRResult{}, &Error{Code: "ocr_unavailable", Message: "选中的 OCR 服务未启用"}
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
		return domain.OCRResult{}, &Error{Code: "invalid_region", Message: "没有选中有效区域"}
	}
	image, err := p.Area.CaptureRegion(ctx, region)
	if err != nil {
		return domain.OCRResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	if image.Width <= 0 || image.Height <= 0 || len(image.PNG) == 0 {
		return domain.OCRResult{}, &Error{Code: "capture_failed", Message: "没有取得完整截图"}
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	if onRecognize != nil {
		onRecognize()
	}
	if err := ctx.Err(); err != nil {
		return domain.OCRResult{}, err
	}
	result, err := recognizer.Recognize(
		ctx,
		domain.OCRRequest{Image: image, Language: language},
		service,
	)
	if err != nil {
		return domain.OCRResult{}, err
	}
	if strings.TrimSpace(result.Text) == "" {
		return domain.OCRResult{}, &Error{Code: "ocr_no_text", Message: "截图中没有识别到文字"}
	}
	return result, nil
}

func FormatText(text string, keepParagraphs bool) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if keepParagraphs {
		return text
	}
	lines := strings.Split(text, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func MapProviderError(err error) error {
	if err == nil {
		return nil
	}
	var wrapped *Error
	if errors.As(err, &wrapped) {
		return err
	}
	return &Error{Code: "ocr_failed", Message: fmt.Sprintf("识别失败: %v", err), Err: err}
}
