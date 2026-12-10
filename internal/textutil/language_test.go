package textutil

import "testing"

func TestDetectScriptLanguage(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{text: "你好世界", want: "zh-Hans"},
		{text: "Go 语言跨平台开发", want: "zh-Hans"},
		{text: "こんにちは世界", want: "ja"},
		{text: "안녕하세요", want: "ko"},
		{text: "Привет мир", want: "ru"},
		{text: "Hello world", want: ""},
		{text: "This is an English sentence mentioning 北京 once", want: ""},
	}
	for _, tc := range tests {
		if got := DetectScriptLanguage(tc.text); got != tc.want {
			t.Fatalf("DetectScriptLanguage(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}
