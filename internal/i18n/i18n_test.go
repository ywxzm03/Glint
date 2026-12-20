package i18n

import (
	"testing"
	"time"
)

func TestNormalizeAndResolveLanguage(t *testing.T) {
	if got := NormalizeSetting(""); got != SettingSystem {
		t.Fatalf("NormalizeSetting(\"\") = %q, want %q", got, SettingSystem)
	}
	if got := NormalizeSetting("zh_CN"); got != LangZH {
		t.Fatalf("NormalizeSetting(\"zh_CN\") = %q, want %q", got, LangZH)
	}
	if got := NormalizeSetting("en-US"); got != LangEN {
		t.Fatalf("NormalizeSetting(\"en-US\") = %q, want %q", got, LangEN)
	}
	if got := Resolve(SettingSystem, "zh-Hans-CN"); got != LangZH {
		t.Fatalf("Resolve(system, zh-Hans-CN) = %q, want %q", got, LangZH)
	}
	if got := Resolve(SettingSystem, "en-US"); got != LangEN {
		t.Fatalf("Resolve(system, en-US) = %q, want %q", got, LangEN)
	}
	if got := Resolve(SettingSystem, "ja"); got != LangEN {
		t.Fatalf("Resolve(system, ja) = %q, want %q", got, LangEN)
	}
	if got := Resolve(LangEN, "zh-Hans-CN"); got != LangEN {
		t.Fatalf("Resolve(en, zh-Hans-CN) = %q, want %q", got, LangEN)
	}
	if got := Resolve(LangZH, "en-US"); got != LangZH {
		t.Fatalf("Resolve(zh-Hans, en-US) = %q, want %q", got, LangZH)
	}
	if got := MyGoLocaleTag(SettingSystem); got != "" {
		t.Fatalf("MyGoLocaleTag(system) = %q, want empty", got)
	}
	if got := MyGoLocaleTag(LangEN); got != LangEN {
		t.Fatalf("MyGoLocaleTag(en) = %q, want %q", got, LangEN)
	}
}

func TestLocalizedFormatting(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	zh := For(LangZH)
	if got := zh.UpdateCheckSubtitle(now, now.Add(-3*time.Hour)); got != "每天检查一次是否有新版本；上次检查：3 小时前" {
		t.Fatalf("zh subtitle = %q", got)
	}
	if got := zh.CharacterCount(1); got != "1 字" {
		t.Fatalf("zh count = %q", got)
	}
	if got := zh.SpeakTranslationLabel("DeepL"); got != "朗读 DeepL 译文" {
		t.Fatalf("zh speak label = %q", got)
	}

	en := For(LangEN)
	if got := en.UpdateCheckSubtitle(now, now.Add(-3*time.Hour)); got != "Check for new versions once a day; last checked: 3 hr ago" {
		t.Fatalf("en subtitle = %q", got)
	}
	if got := en.CharacterCount(1); got != "1 char" {
		t.Fatalf("en singular count = %q", got)
	}
	if got := en.CharacterCount(4); got != "4 chars" {
		t.Fatalf("en plural count = %q", got)
	}
	if got := en.SpeakTranslationLabel("DeepL"); got != "Read DeepL translation aloud" {
		t.Fatalf("en speak label = %q", got)
	}
	if got := en.ProviderName("volcengine-ocr", "火山 OCR"); got != "Volcengine OCR" {
		t.Fatalf("en volcengine-ocr provider name = %q", got)
	}
	if got := en.FailureMessage("no_translation_service", "请先启用一个翻译服务"); got != "Enable a translation service first" {
		t.Fatalf("en failure message = %q", got)
	}
}
