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
	"log"
	"net/http"
	"sync"

	"glint/internal/capture"
	"glint/internal/desktop"
	"glint/internal/domain"
	"glint/internal/i18n"
	"glint/internal/providers/catalog"
	"glint/internal/providers/httpclient"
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

type captureArea struct {
	selector desktopRegionSelector
	capture  screenCaptureBackend
}

type desktopRegionSelector interface {
	SelectRegion(context.Context) (domain.Region, error)
}

type selectionSource interface {
	workflow.SelectionReader
	Target() string
}

type screenCaptureBackend interface {
	PrepareCapture(context.Context) error
	CaptureRegion(context.Context, domain.Region, domain.CaptureBudget) (domain.Image, error)
}

func newRuntimeWithPlatform(platform platformServices, client *http.Client) *runtimeServices {
	credentials := settings.NewCachedCredentialStore(platform.Credentials)
	warmer := httpclient.NewWarmer(client)
	output := newMyGoOutput()
	capturePipeline := &capture.Pipeline{
		Area: platform.Capture,
		Recognizer: func(providerID domain.ProviderID) (capture.Recognizer, error) {
			return newOCRRecognizer(providerID, credentials, client)
		},
	}
	return &runtimeServices{
		Ports: workflow.Ports{
			Selection: platform.Selection,
			Capture:   capturePipeline,
			Translators: func(service domain.ServiceInstance) (workflow.Translator, error) {
				adapter, err := translationAdapter(service.ProviderID, client)
				if err != nil {
					return nil, err
				}
				return credentialTranslator{
					credentials: credentials,
					adapter:     adapter,
				}, nil
			},
			Detector: platform.Detector,
			Output:   output,
			Warmup: func(ctx context.Context, options workflow.QueryOptions, action domain.Action) {
				warmupScreenshotServices(ctx, warmer, credentials, options, action)
			},
		},
		Credentials:     credentials,
		Speech:          platform.Speech,
		HTTPClient:      client,
		selectionTarget: platform.Selection.Target,
		Validator: func(
			ctx context.Context,
			service domain.ServiceInstance,
			credentials domain.CredentialValues,
		) error {
			return validateServiceConnection(ctx, service, credentials, client)
		},
		Lifecycle: lifecycleFuncs{
			start: platform.Lifecycle.Start,
			close: func() error {
				output.close()
				return platform.Lifecycle.Close()
			},
		},
	}
}

func warmupScreenshotServices(
	ctx context.Context,
	warmer *httpclient.Warmer,
	credentials settings.CredentialStore,
	options workflow.QueryOptions,
	action domain.Action,
) {
	urls := make([]string, 0, len(options.Services)+2)
	secretRefs := make([]string, 0, len(options.Services)+2)
	if options.OCRService != nil && options.OCRService.Enabled {
		if u := ocr.EndpointURL(*options.OCRService); u != "" {
			urls = append(urls, u)
		}
		if options.OCRService.SecretRef != "" {
			secretRefs = append(secretRefs, options.OCRService.SecretRef)
		}
	}
	switch action {
	case domain.ScreenshotTranslate:
		for _, service := range options.Services {
			if !service.Enabled {
				continue
			}
			if u := translate.EndpointURL(service); u != "" {
				urls = append(urls, u)
			}
			if service.SecretRef != "" {
				secretRefs = append(secretRefs, service.SecretRef)
			}
		}
	case domain.ScreenshotOCR:
		if options.OCRTranslationService != nil && options.OCRTranslationService.Enabled {
			if u := translate.EndpointURL(*options.OCRTranslationService); u != "" {
				urls = append(urls, u)
			}
			if options.OCRTranslationService.SecretRef != "" {
				secretRefs = append(secretRefs, options.OCRTranslationService.SecretRef)
			}
		}
	}
	warmer.Prewarm(ctx, urls...)
	if credentials != nil && len(secretRefs) > 0 {
		go func() {
			for _, ref := range secretRefs {
				if ctx.Err() != nil {
					return
				}
				_, _ = credentials.ReadCredential(ctx, ref)
			}
		}()
	}
}

func (a *captureArea) SelectRegion(ctx context.Context) (domain.Region, error) {
	if err := a.capture.PrepareCapture(ctx); err != nil {
		return domain.Region{}, err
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
	budget domain.CaptureBudget,
) (domain.Image, error) {
	return a.capture.CaptureRegion(ctx, region, budget)
}

type lifecycleFuncs struct {
	start func()
	close func() error
}

func (l lifecycleFuncs) Start() {
	l.start()
}

func (l lifecycleFuncs) Close() error {
	return l.close()
}

type secureOCRRecognizer struct {
	credentials settings.CredentialStore
	adapter     ocr.Adapter
}

func newOCRRecognizer(
	providerID domain.ProviderID,
	credentials settings.CredentialStore,
	client *http.Client,
) (capture.Recognizer, error) {
	if providerID != domain.ProviderVolcengineOCR {
		return nil, fmt.Errorf("%w: %s", capture.ErrUnsupportedProvider, providerID)
	}
	return secureOCRRecognizer{
		credentials: credentials,
		adapter:     ocr.NewVolcengineOCRAdapter(client),
	}, nil
}

func (r secureOCRRecognizer) CaptureBudget() domain.CaptureBudget {
	return r.adapter.CaptureBudget()
}

func (r secureOCRRecognizer) Recognize(
	ctx context.Context,
	req domain.OCRRequest,
	service domain.ServiceInstance,
) (domain.OCRResult, error) {
	credentials, err := loadCredentials(ctx, r.credentials, service.SecretRef)
	if err != nil {
		return domain.OCRResult{}, err
	}
	return r.adapter.Recognize(ctx, req, service, credentials)
}

type credentialTranslator struct {
	credentials settings.CredentialStore
	adapter     translate.Adapter
}

func (t credentialTranslator) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	service domain.ServiceInstance,
	emit func(string),
) (domain.Translation, error) {
	var credentials domain.CredentialValues
	if catalog.HasSecretFields(service.ProviderID) {
		var err error
		credentials, err = loadCredentials(ctx, t.credentials, service.SecretRef)
		if err != nil {
			return domain.Translation{}, err
		}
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
	case domain.ProviderOpenAI:
		return translate.NewOpenAIAdapter(client), nil
	case domain.ProviderSiliconFlow:
		return translate.NewSiliconFlowAdapter(client), nil
	case domain.ProviderYoudao:
		return translate.NewYoudaoAdapter(client), nil
	case domain.ProviderZhipu:
		return translate.NewStreamingChatAdapter(client), nil
	default:
		return nil, fmt.Errorf("unsupported translation provider: %s", providerID)
	}
}

func loadCredentials(
	ctx context.Context,
	store settings.CredentialStore,
	ref string,
) (domain.CredentialValues, error) {
	if ref == "" {
		return nil, domain.NewFailureError("credential_unavailable", "服务密钥需要重新输入", false)
	}
	values, err := store.ReadCredential(ctx, ref)
	if err != nil {
		return nil, domain.NewFailureError("credential_unavailable", "服务密钥需要重新输入", false)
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

type myGoOutput struct {
	mu             sync.Mutex
	pending        map[string]string
	notes          map[string]*mygo.Notification
	writeClipboard func(string) error
}

func newMyGoOutput() *myGoOutput {
	return &myGoOutput{
		pending: map[string]string{},
		notes:   map[string]*mygo.Notification{},
		writeClipboard: func(text string) error {
			return mygo.Clipboard.Write(transfer.TextData(text))
		},
	}
}

func (o *myGoOutput) WriteClipboard(text string) error {
	return o.writeClipboard(text)
}

func (o *myGoOutput) NotifyResult(ctx context.Context, id string, text string) error {
	note := mygo.NewNotification(mygo.NotificationOptions{
		ID:    id,
		Title: "Glint",
		Body:  i18n.Current().OCRNotificationBody,
	})
	note.OnClick(func() {
		if err := o.copyPending(id); err != nil {
			log.Printf("copy OCR notification result: %v", err)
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

func (o *myGoOutput) copyPending(id string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	text, ok := o.pending[id]
	if !ok {
		return nil
	}
	if err := o.writeClipboard(text); err != nil {
		return fmt.Errorf("copy pending result %s: %w", id, err)
	}
	delete(o.pending, id)
	delete(o.notes, id)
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
