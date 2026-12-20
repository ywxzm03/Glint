//go:build linux

package linux

import (
	"context"
	"strings"
	"testing"
)

func TestSpeechCommandsPreferSpeechDispatcher(t *testing.T) {
	commands := speechCommands("你好", "zh-CN")
	if len(commands) != 3 {
		t.Fatalf("commands = %d, want 3", len(commands))
	}
	first := commands[0]
	if first.name != "spd-say" {
		t.Fatalf("first command = %s, want spd-say", first.name)
	}
	got := strings.Join(first.args, " ")
	if got != "-w -l zh -- 你好" {
		t.Fatalf("spd-say args = %q", got)
	}
	if commands[1].name != "espeak-ng" || commands[2].name != "espeak" {
		t.Fatalf("fallbacks = %s, %s", commands[1].name, commands[2].name)
	}
	if !commands[1].stdin {
		t.Fatal("espeak-ng should read text from stdin")
	}
}

func TestEspeakVoiceMapsCommonLanguages(t *testing.T) {
	cases := map[string]string{
		"zh-CN": "cmn",
		"zh-TW": "cmn",
		"en-US": "en-us",
		"en-GB": "en-gb",
		"ja-JP": "ja",
		"ko-KR": "ko",
		"fr-FR": "fr",
		"":      "en-us",
	}
	for language, want := range cases {
		if got := espeakVoice(language); got != want {
			t.Errorf("espeakVoice(%q) = %q, want %q", language, got, want)
		}
	}
}

func TestSpeakerRejectsEmptyText(t *testing.T) {
	err := Speaker{}.Speak(context.Background(), "  ", "en", nil)
	if err == nil {
		t.Fatal("expected an error for empty speech text")
	}
}
