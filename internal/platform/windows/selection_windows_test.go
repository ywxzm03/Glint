//go:build windows

package windows

import (
	"context"
	"errors"
	"testing"

	"glint/internal/domain"

	"github.com/egoist/mygo/transfer"
)

type fakeClipboard struct {
	snapshot    transfer.Data
	text        string
	sequence    uint32
	restored    int
	cleared     int
	snapshotErr error
	restoreErr  error
}

func (c *fakeClipboard) Snapshot() (transfer.Data, error) {
	return c.snapshot, c.snapshotErr
}

func (c *fakeClipboard) Text() string {
	return c.text
}

func (c *fakeClipboard) Restore(transfer.Data) error {
	c.restored++
	return c.restoreErr
}

func (c *fakeClipboard) Clear() {
	c.cleared++
}

type fakeSelectionNative struct {
	requested  []uintptr
	sent       int
	onCopy     func()
	requestErr error
	sendErr    error
}

func (n *fakeSelectionNative) FocusedWindow(target uintptr) uintptr {
	return target
}

func (n *fakeSelectionNative) RequestCopy(target uintptr) error {
	n.requested = append(n.requested, target)
	return n.requestErr
}

func (n *fakeSelectionNative) SendCopy() error {
	n.sent++
	if n.onCopy != nil {
		n.onCopy()
	}
	return n.sendErr
}

func TestSelectionCopiesAndRestoresClipboard(t *testing.T) {
	clipboard := &fakeClipboard{
		snapshot: transfer.TextData("before"),
		text:     "selected text",
	}
	native := &fakeSelectionNative{onCopy: func() {
		clipboard.sequence++
	}}
	reader := selectionReader{
		clipboard: clipboard,
		native:    native,
		sequence:  func() uint32 { return clipboard.sequence },
		exists:    func(uint64) bool { return true },
	}

	text, err := reader.ReadSelection(context.Background(), "42")
	if err != nil {
		t.Fatal(err)
	}
	if text != "selected text" {
		t.Fatalf("selection = %q", text)
	}
	if clipboard.restored != 1 {
		t.Fatalf("clipboard restores = %d", clipboard.restored)
	}
	if len(native.requested) != 1 || native.requested[0] != 42 {
		t.Fatalf("copy targets = %v", native.requested)
	}
}

func TestSelectionFallsBackToKeyboardCopy(t *testing.T) {
	clipboard := &fakeClipboard{text: "fallback"}
	native := &fakeSelectionNative{onCopy: func() {
		clipboard.sequence++
	}}
	reader := selectionReader{
		clipboard: clipboard,
		native:    native,
		sequence:  func() uint32 { return clipboard.sequence },
		exists:    func(uint64) bool { return true },
	}

	text, err := reader.ReadSelection(context.Background(), "42")
	if err != nil {
		t.Fatal(err)
	}
	if text != "fallback" || native.sent != 1 {
		t.Fatalf("selection = %q, keyboard copies = %d", text, native.sent)
	}
}

func TestSelectionRestoresClipboardWhenCopyReturnsNoText(t *testing.T) {
	clipboard := &fakeClipboard{snapshot: transfer.TextData("before")}
	native := &fakeSelectionNative{onCopy: func() {
		clipboard.sequence++
	}}
	reader := selectionReader{
		clipboard: clipboard,
		native:    native,
		sequence:  func() uint32 { return clipboard.sequence },
		exists:    func(uint64) bool { return true },
	}

	_, err := reader.ReadSelection(context.Background(), "42")
	if !errors.Is(err, domain.ErrNoSelection) {
		t.Fatalf("error = %v", err)
	}
	if clipboard.restored != 1 {
		t.Fatalf("clipboard restores = %d", clipboard.restored)
	}
}

func TestSelectionReportsClipboardRestoreFailure(t *testing.T) {
	restoreErr := errors.New("clipboard busy")
	clipboard := &fakeClipboard{
		snapshot:   transfer.TextData("before"),
		text:       "selected",
		restoreErr: restoreErr,
	}
	native := &fakeSelectionNative{onCopy: func() {
		clipboard.sequence++
	}}
	reader := selectionReader{
		clipboard: clipboard,
		native:    native,
		sequence:  func() uint32 { return clipboard.sequence },
		exists:    func(uint64) bool { return true },
	}

	_, err := reader.ReadSelection(context.Background(), "42")
	if !errors.Is(err, restoreErr) {
		t.Fatalf("error = %v", err)
	}
}

func TestSelectionRejectsInvalidTarget(t *testing.T) {
	reader := selectionReader{}
	if _, err := reader.ReadSelection(context.Background(), "not-a-window"); !errors.Is(err, domain.ErrNoSelection) {
		t.Fatalf("error = %v", err)
	}
}

func TestSelectionRestoresClipboardWhenWaitingFailsAfterCopy(t *testing.T) {
	waitErr := errors.New("wait failed")
	clipboard := &fakeClipboard{
		snapshot: transfer.TextData("before"),
		text:     "selected",
	}
	native := &fakeSelectionNative{onCopy: func() {
		clipboard.sequence++
	}}
	reader := selectionReader{
		clipboard: clipboard,
		native:    native,
		sequence:  func() uint32 { return clipboard.sequence },
		exists:    func(uint64) bool { return true },
		wait: func(context.Context, func() uint32, uint32) (bool, error) {
			return false, waitErr
		},
	}

	_, err := reader.ReadSelection(context.Background(), "42")
	if !errors.Is(err, waitErr) {
		t.Fatalf("error = %v", err)
	}
	if clipboard.restored != 1 {
		t.Fatalf("clipboard restores = %d", clipboard.restored)
	}
}

func TestSelectionReportsBothCopyPathsWhenClipboardDoesNotChange(t *testing.T) {
	requestErr := errors.New("message copy failed")
	sendErr := errors.New("keyboard copy failed")
	clipboard := &fakeClipboard{snapshot: transfer.TextData("before")}
	native := &fakeSelectionNative{
		requestErr: requestErr,
		sendErr:    sendErr,
	}
	reader := selectionReader{
		clipboard: clipboard,
		native:    native,
		sequence:  func() uint32 { return clipboard.sequence },
		exists:    func(uint64) bool { return true },
		wait: func(context.Context, func() uint32, uint32) (bool, error) {
			return false, nil
		},
	}

	_, err := reader.ReadSelection(context.Background(), "42")
	if !errors.Is(err, requestErr) || !errors.Is(err, sendErr) {
		t.Fatalf("error = %v", err)
	}
}
