// Package speech defines the system text-to-speech boundary.
package speech

import (
	"context"
	"strings"
)

// Speaker reports when playback starts and returns when it finishes or is canceled.
type Speaker interface {
	Speak(ctx context.Context, text, language string, started func()) error
}

// VoiceLanguage converts Glint's language codes into tags understood by
// macOS and Windows system voices.
func VoiceLanguage(language string) string {
	tag := strings.ReplaceAll(strings.TrimSpace(language), "_", "-")
	normalized := strings.ToLower(tag)
	switch {
	case normalized == "" || normalized == "auto":
		return "en-US"
	case normalized == "zh" || strings.HasPrefix(normalized, "zh-hans") || normalized == "zh-cn":
		return "zh-CN"
	case strings.HasPrefix(normalized, "zh-hant") || normalized == "zh-tw" || normalized == "zh-hk":
		return "zh-TW"
	case normalized == "en":
		return "en-US"
	case normalized == "ja":
		return "ja-JP"
	case normalized == "ko":
		return "ko-KR"
	case normalized == "fr":
		return "fr-FR"
	case normalized == "ru":
		return "ru-RU"
	case normalized == "de":
		return "de-DE"
	case normalized == "es":
		return "es-ES"
	case normalized == "it":
		return "it-IT"
	case normalized == "pt":
		return "pt-PT"
	case normalized == "pl":
		return "pl-PL"
	case normalized == "nl":
		return "nl-NL"
	case normalized == "ar":
		return "ar-SA"
	default:
		return tag
	}
}
