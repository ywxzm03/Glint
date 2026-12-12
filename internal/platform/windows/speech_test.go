package windows

import (
	"strings"
	"testing"
)

func TestSpeechScriptUsesSystemSpeechAndStandardInput(t *testing.T) {
	for _, want := range []string{
		"Add-Type -AssemblyName System.Speech",
		"System.IO.StreamReader",
		"[System.Text.Encoding]::UTF8",
		"$synth.SpeakAsync($text)",
		"SpeakStarted",
		"SpeakCompleted",
	} {
		if !strings.Contains(speechScript, want) {
			t.Fatalf("speech script does not contain %q", want)
		}
	}
}
