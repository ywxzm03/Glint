package translate

import (
	"context"
	"strings"

	"glint/internal/domain"
	"glint/internal/providers"
)

type NativeTranslateFunc func(
	ctx context.Context,
	text string,
	source string,
	target string,
) (string, error)

type AppleTranslateAdapter struct {
	translate NativeTranslateFunc
}

func NewAppleTranslateAdapter(translate NativeTranslateFunc) *AppleTranslateAdapter {
	return &AppleTranslateAdapter{translate: translate}
}

func (a *AppleTranslateAdapter) Translate(
	ctx context.Context,
	req domain.TranslateRequest,
	_ domain.ServiceInstance,
	_ map[string]string,
	_ EmitFunc,
) (domain.Translation, error) {
	text, err := a.translate(ctx, req.Text, req.Source, req.Target)
	if err != nil {
		return domain.Translation{}, err
	}
	if strings.TrimSpace(text) == "" {
		return domain.Translation{}, providers.NewError(
			"empty_response",
			"系统翻译没有返回译文",
			true,
		)
	}
	return domain.Translation{
		Text:   text,
		Source: req.Source,
		Target: req.Target,
		Format: "plain",
	}, nil
}

var _ Adapter = (*AppleTranslateAdapter)(nil)
