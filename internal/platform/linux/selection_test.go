//go:build linux

package linux

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"glint/internal/domain"
)

func TestSelectionPrefersWaylandClipboard(t *testing.T) {
	var called []string
	reader := selectionReader{
		wayland: true,
		lookPath: func(name string) (string, error) {
			return "/usr/bin/" + name, nil
		},
		run: func(_ context.Context, path string, args ...string) (string, error) {
			called = append(called, path)
			return "hello\n", nil
		},
	}
	text, err := Selection{reader: reader}.ReadSelection(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if text != "hello" {
		t.Fatalf("text = %q, want hello", text)
	}
	if len(called) != 1 || called[0] != "/usr/bin/wl-paste" {
		t.Fatalf("called = %v, want only wl-paste", called)
	}
}

func TestSelectionFallsBackToXclipOnWayland(t *testing.T) {
	var called []string
	reader := selectionReader{
		wayland: true,
		lookPath: func(name string) (string, error) {
			if name == "wl-paste" {
				return "", exec.ErrNotFound
			}
			return "/usr/bin/" + name, nil
		},
		run: func(_ context.Context, path string, args ...string) (string, error) {
			called = append(called, path)
			return "world", nil
		},
	}
	text, err := Selection{reader: reader}.ReadSelection(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if text != "world" {
		t.Fatalf("text = %q, want world", text)
	}
	if len(called) != 1 || called[0] != "/usr/bin/xclip" {
		t.Fatalf("called = %v, want only xclip", called)
	}
}

func TestSelectionReportsMissingTools(t *testing.T) {
	reader := selectionReader{
		wayland: false,
		lookPath: func(string) (string, error) {
			return "", exec.ErrNotFound
		},
	}
	_, err := Selection{reader: reader}.ReadSelection(context.Background(), "")
	var failure *domain.FailureError
	if !errors.As(err, &failure) || failure.Failure.Code != "selection_unavailable" {
		t.Fatalf("error = %v, want selection_unavailable", err)
	}
}

func TestSelectionReportsEmptySelection(t *testing.T) {
	reader := selectionReader{
		wayland: false,
		lookPath: func(name string) (string, error) {
			return "/usr/bin/" + name, nil
		},
		run: func(context.Context, string, ...string) (string, error) {
			return " \n", nil
		},
	}
	_, err := Selection{reader: reader}.ReadSelection(context.Background(), "")
	if !errors.Is(err, domain.ErrNoSelection) {
		t.Fatalf("error = %v, want ErrNoSelection", err)
	}
}

func TestSelectionStopsOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reader := selectionReader{
		lookPath: func(name string) (string, error) {
			return "/usr/bin/" + name, nil
		},
		run: func(ctx context.Context, _ string, _ ...string) (string, error) {
			return "", ctx.Err()
		},
	}
	_, err := Selection{reader: reader}.ReadSelection(ctx, "")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
