package textutil

import (
	"context"
	"unicode"
)

// ScriptLanguageDetector infers coarse source language from Unicode script
// distribution on platforms without an OS-level language recognizer.
type ScriptLanguageDetector struct{}

func (ScriptLanguageDetector) DetectLanguage(_ context.Context, text string) (string, error) {
	return DetectScriptLanguage(text), nil
}

func DetectScriptLanguage(text string) string {
	var han, kana, hangul, cyrillic, latin int
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
			kana++
		case unicode.Is(unicode.Hangul, r):
			hangul++
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.Is(unicode.Cyrillic, r):
			cyrillic++
		case unicode.Is(unicode.Latin, r):
			latin++
		}
	}
	switch {
	case kana > 0:
		return "ja"
	case hangul > 0 && hangul >= han:
		return "ko"
	case han > 0 && han*3 >= latin:
		return "zh-Hans"
	case cyrillic > 0 && cyrillic >= latin:
		return "ru"
	default:
		return ""
	}
}
