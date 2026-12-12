package speech

import "testing"

func TestVoiceLanguageUsesSystemVoiceTags(t *testing.T) {
	tests := []struct {
		language string
		want     string
	}{
		{language: "zh-Hans", want: "zh-CN"},
		{language: "zh-Hant", want: "zh-TW"},
		{language: "en", want: "en-US"},
		{language: "ja", want: "ja-JP"},
		{language: "de-DE", want: "de-DE"},
	}
	for _, test := range tests {
		if got := VoiceLanguage(test.language); got != test.want {
			t.Fatalf("VoiceLanguage(%q) = %q, want %q", test.language, got, test.want)
		}
	}
}
