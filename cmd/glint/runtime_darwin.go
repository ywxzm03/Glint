//go:build darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"strconv"
	"sync"
	"time"

	"glint/internal/capture"
	"glint/internal/desktop"
	"glint/internal/domain"
	"glint/internal/platform/darwin"
	"glint/internal/providers"
	"glint/internal/providers/catalog"
	"glint/internal/providers/ocr"
	"glint/internal/providers/translate"
	"glint/internal/settings"
	"glint/internal/workflow"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func anchorTranslationSurface(window *mygo.Window) {
	mygo.RunOnMain(func() {
		darwin.AnchorMetalSurface(window.NativeHandle())
	})
}

func newRuntime(config settingsProvider, profileDir string) (*runtimeServices, error) {
	system, err := darwin.NewSystemWithProfile(profileDir)
	if err != nil {
		return nil, err
	}
	selector := desktop.NewSelectionOverlay()
	client := &http.Client{Timeout: 60 * time.Second}
	output := newMyGoOutput()
	capturePipeline := &capture.Pipeline{
		Area: &captureArea{selector: selector, system: system},
		Recognizer: func(providerID domain.ProviderID) (capture.Recognizer, error) {
			return newOCRRecognizer(providerID, system, client)
		},
	}

	return &runtimeServices{
		Options: func() workflow.QueryOptions {
			cfg := config()
			return queryOptions(cfg)
		},
		Selection: pidSelectionReader{system: system},
		Capture:   capturePipeline,
		Translators: func(service domain.ServiceInstance) (workflow.Translator, error) {
			adapter, err := translationAdapter(service.ProviderID, client)
			if err != nil {
				return nil, err
			}
			return credentialTranslator{system: system, adapter: adapter}, nil
		},
		Detector: languageDetector{system: system},
		Output:   output,
		ReadCredential: func(ctx context.Context, ref string) (domain.CredentialValues, error) {
			return system.ReadCredential(ctx, ref)
		},
		WriteCredential: func(ctx context.Context, ref string, values domain.CredentialValues) error {
			return system.WriteCredential(ctx, ref, values)
		},
		DeleteCredential: func(ctx context.Context, ref string) error {
			return system.DeleteCredential(ctx, ref)
		},
		ValidateService: func(
			ctx context.Context,
			service domain.ServiceInstance,
			credentials domain.CredentialValues,
		) error {
			return validateServiceConnection(ctx, service, credentials, client)
		},
		Start: selector.Create,
		Close: func() {
			output.close()
			_ = system.Close()
		},
	}, nil
}

func queryOptions(cfg settings.Config) workflow.QueryOptions {
	options := workflow.QueryOptions{
		PreferredServiceID:        cfg.PreferredTranslationServiceID,
		DefaultTarget:             cfg.DefaultTarget,
		KeepTranslationParagraphs: cfg.KeepTranslationParagraphs,
		KeepOCRParagraphs:         cfg.KeepOCRParagraphs,
		OCRAutoCopy:               cfg.OCRAutoCopy,
	}
	for _, service := range cfg.Services {
		definition, ok := catalog.Definition(service.ProviderID)
		if !ok || !service.Enabled {
			continue
		}
		switch definition.Category {
		case domain.ProviderTranslation:
			options.Services = append(options.Services, service)
		case domain.ProviderOCR:
			if options.OCRService == nil || service.ID == cfg.OCRServiceID {
				selected := service
				options.OCRService = &selected
			}
		}
	}
	return options
}

type captureArea struct {
	selector *desktop.SelectionOverlay
	system   *darwin.System
}

func (a *captureArea) SelectRegion(ctx context.Context) (domain.Region, error) {
	if !a.system.ScreenCaptureGranted() && !a.system.RequestScreenCapture() {
		return domain.Region{}, domain.ErrPermissionDenied
	}
	region, err := a.selector.SelectRegion(ctx)
	if errors.Is(err, desktop.ErrSelectionCancelled) {
		return domain.Region{}, workflow.ErrSelectionCanceled
	}
	return region, err
}

func (a *captureArea) CaptureRegion(
	ctx context.Context,
	region domain.Region,
) (domain.Image, error) {
	return a.system.CaptureRegion(ctx, region)
}

type pidSelectionReader struct {
	system *darwin.System
}

func (r pidSelectionReader) FrontmostPID() int32 {
	return r.system.FrontmostPID()
}

func (r pidSelectionReader) ReadSelection(ctx context.Context, target string) (string, error) {
	pid, err := strconv.ParseInt(target, 10, 32)
	if err != nil || pid <= 0 {
		return "", domain.ErrNoSelection
	}
	if !r.system.AccessibilityGranted() && !r.system.RequestAccessibility() {
		return "", domain.ErrPermissionDenied
	}
	return r.system.ReadSelection(ctx, int32(pid))
}

type secureOCRRecognizer struct {
	system  *darwin.System
	adapter ocr.Adapter
}

func newOCRRecognizer(
	providerID domain.ProviderID,
	system *darwin.System,
	client *http.Client,
) (capture.Recognizer, error) {
	if providerID != domain.ProviderVolcengineOCR {
		return nil, fmt.Errorf("%w: %s", capture.ErrUnsupportedProvider, providerID)
	}
	return secureOCRRecognizer{
		system:  system,
		adapter: ocr.NewVolcengineOCRAdapter(client),
	}, nil
}

func (r secureOCRRecognizer) Recognize(
	ctx context.Context,
	req domain.OCRRequest,
	service domain.ServiceInstance,
) (domain.OCRResult, error) {
	credentials, err := loadCredentials(ctx, r.system, service.SecretRef)
	if err != nil {
		return domain.OCRResult{}, err
	}
	return r.adapter.Recognize(ctx, req, service, credentials)
}

type credentialTranslator struct {
	system  *darwin.System
	adapter translate.Adapter
}

func (t credentialTranslator) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	emit func(string),
) (domain.Translation, error) {
	credentials, err := loadCredentials(ctx, t.system, service.SecretRef)
	if err != nil {
		return domain.Translation{}, err
	}
	return t.adapter.Translate(ctx, req, service, credentials, translate.EmitFunc(emit))
}

func translationAdapter(
	providerID domain.ProviderID,
	client *http.Client,
) (translate.Adapter, error) {
	switch providerID {
	case domain.ProviderDeepL:
		return translate.NewDeepLAdapter(client), nil
	case domain.ProviderZhipu:
		return translate.NewStreamingChatAdapter(client), nil
	default:
		return nil, fmt.Errorf("unsupported translation provider: %s", providerID)
	}
}

func loadCredentials(
	ctx context.Context,
	system *darwin.System,
	ref string,
) (domain.CredentialValues, error) {
	if ref == "" {
		return nil, providers.NewError("credential_unavailable", "服务密钥需要重新输入", false)
	}
	values, err := system.ReadCredential(ctx, ref)
	if err != nil {
		return nil, providers.NewError("credential_unavailable", "服务密钥需要重新输入", false)
	}
	return values, nil
}

func validateServiceConnection(
	ctx context.Context,
	service domain.ServiceInstance,
	credentials domain.CredentialValues,
	client *http.Client,
) error {
	definition, ok := catalog.Definition(service.ProviderID)
	if !ok {
		return fmt.Errorf("未知服务: %s", service.ProviderID)
	}
	switch definition.Category {
	case domain.ProviderTranslation:
		adapter, err := translationAdapter(service.ProviderID, client)
		if err != nil {
			return err
		}
		_, err = adapter.Translate(
			ctx,
			domain.TranslateRequest{Text: "hello", Source: "auto", Target: "zh"},
			service,
			credentials,
			nil,
		)
		return err
	case domain.ProviderOCR:
		if service.ProviderID != domain.ProviderVolcengineOCR {
			return fmt.Errorf("不支持验证 OCR 服务: %s", service.ProviderID)
		}
		sampleImage, err := validationOCRImage()
		if err != nil {
			return err
		}
		_, err = ocr.NewVolcengineOCRAdapter(client).Recognize(
			ctx,
			domain.OCRRequest{Image: sampleImage},
			service,
			credentials,
		)
		return err
	default:
		return fmt.Errorf("不支持验证服务类型: %s", definition.Category)
	}
}

func validationOCRImage() (domain.Image, error) {
	const size = 320
	source := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.Draw(source, source.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	drawer := &font.Drawer{
		Dst:  source,
		Src:  image.Black,
		Face: basicfont.Face7x13,
		Dot:  fixed.P(24, 164),
	}
	drawer.DrawString("GLINT VALIDATION")

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		return domain.Image{}, fmt.Errorf("encode validation image: %w", err)
	}
	return domain.Image{PNG: encoded.Bytes(), Width: size, Height: size}, nil
}

type languageDetector struct {
	system *darwin.System
}

func (d languageDetector) DetectLanguage(ctx context.Context, text string) (string, error) {
	return d.system.DetectLanguage(ctx, text)
}

type myGoOutput struct {
	mu      sync.Mutex
	pending map[string]string
	notes   map[string]*mygo.Notification
}

func newMyGoOutput() *myGoOutput {
	return &myGoOutput{
		pending: map[string]string{},
		notes:   map[string]*mygo.Notification{},
	}
}

func (o *myGoOutput) WriteClipboard(text string) error {
	return mygo.Clipboard.Write(transfer.TextData(text))
}

func (o *myGoOutput) NotifyResult(ctx context.Context, id string, text string) error {
	note := mygo.NewNotification(mygo.NotificationOptions{
		ID:    id,
		Title: "Glint",
		Body:  "截图 OCR 已完成，点按复制识别结果",
	})
	note.OnClick(func() {
		o.mu.Lock()
		text, ok := o.pending[id]
		if ok {
			delete(o.pending, id)
			delete(o.notes, id)
		}
		o.mu.Unlock()
		if ok {
			_ = o.WriteClipboard(text)
		}
	})
	o.mu.Lock()
	o.pending[id] = text
	o.notes[id] = note
	o.mu.Unlock()
	if err := note.ShowContext(ctx); err != nil {
		o.mu.Lock()
		delete(o.pending, id)
		delete(o.notes, id)
		o.mu.Unlock()
		return err
	}
	return nil
}

func (o *myGoOutput) RemoveNotification(id string) {
	o.mu.Lock()
	note := o.notes[id]
	delete(o.notes, id)
	delete(o.pending, id)
	o.mu.Unlock()
	if note != nil {
		note.Close()
	}
}

func (o *myGoOutput) close() {
	o.mu.Lock()
	notes := o.notes
	o.notes = map[string]*mygo.Notification{}
	o.pending = map[string]string{}
	o.mu.Unlock()
	for _, note := range notes {
		note.Close()
	}
}
