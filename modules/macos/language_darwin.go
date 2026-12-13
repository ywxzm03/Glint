//go:build darwin

package macos

import (
	"context"
)

func (*nativeMacOS) DetectLanguage(ctx context.Context, text string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var language string
	withPool(func() {
		recognizer := class("NLLanguageRecognizer")
		value := send(
			recognizer,
			"dominantLanguageForString:",
			nsString(text),
		)
		if value != 0 {
			language = goString(value)
		}
	})
	if language == "" {
		return "", ErrOCRNoText
	}
	return language, ctx.Err()
}
