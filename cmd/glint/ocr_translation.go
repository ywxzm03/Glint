package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"glint/internal/domain"
	"glint/internal/settings"
	"glint/internal/workflow"
)

func (a *appWindow) startOCRTranslation(req domain.TranslateRequest, finished func(string, error)) func() {
	parent, release, ok := a.beginOperation(time.Minute)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithCancel(parent)
	cfg, releaseCredentials := a.settingsManager.LeaseCurrent()
	translators := a.runtime.Ports.Translators
	go func() {
		defer release()
		defer cancel()
		defer releaseCredentials()
		text, err := translateOCRText(ctx, cfg, translators, req)
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		a.host.dispatchMain(func() {
			if w := a.host.ocrWindow; !a.host.stopping && w != nil && !w.IsDestroyed() {
				w.Update(func() { finished(text, err) })
			}
		})
	}()
	return cancel
}

func translateOCRText(
	ctx context.Context,
	cfg settings.Config,
	translators workflow.TranslatorFactory,
	req domain.TranslateRequest,
) (string, error) {
	service, ok := cfg.OCRTranslationService()
	if !ok {
		return "", errors.New("OCR translation service is unavailable")
	}
	translator, err := translators(service)
	if err != nil {
		return "", err
	}
	result, err := translator.Translate(ctx, req, service, nil)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(result.Text) == "" {
		return "", errors.New("OCR translation is empty")
	}
	return result.Text, nil
}
