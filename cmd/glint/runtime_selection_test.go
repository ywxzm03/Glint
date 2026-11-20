//go:build darwin

package main

import (
	"context"
	"errors"
	"testing"

	"glint/internal/domain"
)

type fakeSelectionSystem struct {
	selection string
	readErr   error
	copied    string
	copyErr   error
	readCalls int
	copyCalls int
	copyPID   int32
}

func (s *fakeSelectionSystem) AccessibilityGranted() bool {
	return true
}

func (s *fakeSelectionSystem) RequestAccessibility() bool {
	return true
}

func (s *fakeSelectionSystem) FrontmostPID() int32 {
	return 42
}

func (s *fakeSelectionSystem) ReadSelection(context.Context, int32) (string, error) {
	s.readCalls++
	return s.selection, s.readErr
}

func (s *fakeSelectionSystem) CopySelection(_ context.Context, pid int32) (string, error) {
	s.copyCalls++
	s.copyPID = pid
	return s.copied, s.copyErr
}

func TestPIDSelectionReaderFallsBackToCopyWhenAXHasNoSelection(t *testing.T) {
	system := &fakeSelectionSystem{
		readErr: domain.ErrNoSelection,
		copied:  "网页中的选中文本",
	}
	reader := pidSelectionReader{system: system}

	text, err := reader.ReadSelection(context.Background(), "42")
	if err != nil {
		t.Fatal(err)
	}
	if text != system.copied {
		t.Fatalf("selection = %q, want %q", text, system.copied)
	}
	if system.readCalls != 1 || system.copyCalls != 1 {
		t.Fatalf("read calls = %d, copy calls = %d", system.readCalls, system.copyCalls)
	}
	if system.copyPID != 42 {
		t.Fatalf("copy pid = %d, want 42", system.copyPID)
	}
}

func TestPIDSelectionReaderDoesNotCopyAfterSuccessfulAXRead(t *testing.T) {
	system := &fakeSelectionSystem{selection: "原生文本"}
	reader := pidSelectionReader{system: system}

	text, err := reader.ReadSelection(context.Background(), "42")
	if err != nil {
		t.Fatal(err)
	}
	if text != system.selection || system.copyCalls != 0 {
		t.Fatalf("selection = %q, copy calls = %d", text, system.copyCalls)
	}
}

func TestPIDSelectionReaderPreservesCopyFailure(t *testing.T) {
	system := &fakeSelectionSystem{
		readErr: domain.ErrNoSelection,
		copyErr: domain.ErrNoSelection,
	}
	reader := pidSelectionReader{system: system}

	_, err := reader.ReadSelection(context.Background(), "42")
	if !errors.Is(err, domain.ErrNoSelection) {
		t.Fatalf("error = %v, want no selection", err)
	}
}
