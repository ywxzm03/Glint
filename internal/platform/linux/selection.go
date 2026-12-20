//go:build linux

package linux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"glint/internal/domain"
)

const selectionCommandTimeout = 2 * time.Second

type selectionCommand struct {
	name        string
	args        []string
	trimNewline bool
}

type selectionReader struct {
	wayland  bool
	lookPath func(string) (string, error)
	run      func(context.Context, string, ...string) (string, error)
}

// Selection reads the PRIMARY selection through the clipboard tool of the
// active session: wl-clipboard on Wayland and xclip or xsel on X11.
type Selection struct {
	reader selectionReader
}

func NewSelection() Selection {
	return Selection{reader: selectionReader{
		wayland:  IsWaylandSession(),
		lookPath: exec.LookPath,
		run:      runSelectionCommand,
	}}
}

func (Selection) Target() string {
	return ""
}

func (s Selection) ReadSelection(ctx context.Context, _ string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var failures []error
	for _, candidate := range s.reader.commands() {
		path, err := s.reader.lookPath(candidate.name)
		if err != nil {
			continue
		}
		commandCtx, cancel := context.WithTimeout(ctx, selectionCommandTimeout)
		text, err := s.reader.run(commandCtx, path, candidate.args...)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			failures = append(failures, fmt.Errorf("%s: %w", candidate.name, err))
			continue
		}
		if candidate.trimNewline {
			text = strings.TrimSuffix(text, "\n")
			text = strings.TrimSuffix(text, "\r")
		}
		if strings.TrimSpace(text) == "" {
			return "", domain.ErrNoSelection
		}
		return text, nil
	}
	if len(failures) == 0 {
		return "", domain.NewFailureError(
			"selection_unavailable",
			"请安装 wl-clipboard、xclip 或 xsel 以读取选区",
			false,
		)
	}
	return "", errors.Join(domain.ErrNoSelection, errors.Join(failures...))
}

func (r selectionReader) commands() []selectionCommand {
	wayland := []selectionCommand{
		{name: "wl-paste", args: []string{"--primary"}, trimNewline: true},
		{name: "xclip", args: []string{"-selection", "primary", "-o"}},
		{name: "xsel", args: []string{"--primary", "--output"}},
	}
	x11 := []selectionCommand{
		{name: "xclip", args: []string{"-selection", "primary", "-o"}},
		{name: "xsel", args: []string{"--primary", "--output"}},
		{name: "wl-paste", args: []string{"--primary"}, trimNewline: true},
	}
	if r.wayland {
		return wayland
	}
	return x11
}

func runSelectionCommand(
	ctx context.Context,
	path string,
	args ...string,
) (string, error) {
	command := exec.CommandContext(ctx, path, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return "", fmt.Errorf("%w: %s", err, message)
		}
		return "", err
	}
	return stdout.String(), nil
}
