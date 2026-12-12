//go:build windows

package windows

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	speechapi "glint/internal/speech"

	winapi "golang.org/x/sys/windows"
)

// Speaker plays translated text with the Windows system speech voice.
type Speaker struct{}

func (Speaker) Speak(ctx context.Context, text, language string, started func()) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("speech text is empty")
	}

	command := exec.CommandContext(
		ctx,
		"powershell.exe",
		"-NoLogo",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle",
		"Hidden",
		"-Command",
		speechScript,
	)
	command.Stdin = strings.NewReader(text)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	command.Env = append(os.Environ(), "GLINT_SPEECH_LANGUAGE="+speechapi.VoiceLanguage(language))
	command.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winapi.CREATE_NO_WINDOW,
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start Windows speech: %w", err)
	}
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		if lines.Text() == "started" {
			started()
		}
	}
	err = command.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("Windows speech: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if lines.Err() != nil {
		return fmt.Errorf("read Windows speech status: %w", lines.Err())
	}
	return nil
}
