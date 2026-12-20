//go:build linux

package linux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	speechapi "glint/internal/speech"
)

type speechCommand struct {
	name  string
	args  []string
	stdin bool
}

// Speaker plays translated text with the first system speech tool available:
// speech-dispatcher, espeak-ng, or espeak.
type Speaker struct{}

func (Speaker) Speak(ctx context.Context, text, language string, started func()) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("speech text is empty")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, candidate := range speechCommands(text, language) {
		path, err := exec.LookPath(candidate.name)
		if err != nil {
			continue
		}
		return runSpeech(ctx, path, candidate, text, started)
	}
	return errors.New("no speech synthesizer found: install speech-dispatcher, espeak-ng, or espeak")
}

func speechCommands(text, language string) []speechCommand {
	spdArgs := []string{"-w"}
	if lang := spdLanguage(language); lang != "" {
		spdArgs = append(spdArgs, "-l", lang)
	}
	spdArgs = append(spdArgs, "--", text)
	commands := []speechCommand{{name: "spd-say", args: spdArgs}}
	for _, name := range []string{"espeak-ng", "espeak"} {
		args := make([]string, 0, 3)
		if voice := espeakVoice(language); voice != "" {
			args = append(args, "-v", voice)
		}
		args = append(args, "--stdin")
		commands = append(commands, speechCommand{name: name, args: args, stdin: true})
	}
	return commands
}

func spdLanguage(language string) string {
	tag := speechapi.VoiceLanguage(language)
	base, _, _ := strings.Cut(tag, "-")
	return strings.ToLower(base)
}

func espeakVoice(language string) string {
	switch strings.ToLower(speechapi.VoiceLanguage(language)) {
	case "zh-cn", "zh-tw", "zh-hans", "zh-hant", "zh-hk":
		return "cmn"
	case "en-us":
		return "en-us"
	case "en-gb":
		return "en-gb"
	case "ja-jp":
		return "ja"
	case "ko-kr":
		return "ko"
	case "fr-fr":
		return "fr"
	case "de-de":
		return "de"
	case "es-es":
		return "es"
	case "ru-ru":
		return "ru"
	case "it-it":
		return "it"
	case "pt-pt":
		return "pt"
	case "pl-pl":
		return "pl"
	case "nl-nl":
		return "nl"
	case "ar-sa":
		return "ar"
	default:
		return ""
	}
}

func runSpeech(
	ctx context.Context,
	path string,
	candidate speechCommand,
	text string,
	started func(),
) error {
	command := exec.CommandContext(ctx, path, candidate.args...)
	if candidate.stdin {
		command.Stdin = strings.NewReader(text)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return fmt.Errorf("start %s: %w", candidate.name, err)
	}
	if started != nil {
		started()
	}
	if err := command.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return fmt.Errorf("%s: %w: %s", candidate.name, err, message)
		}
		return fmt.Errorf("%s: %w", candidate.name, err)
	}
	return nil
}
