//go:build windows

package windows

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"glint/internal/domain"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"golang.org/x/sys/windows"
)

const selectionCopyTimeout = 600 * time.Millisecond

type clipboardAccess interface {
	Snapshot() (transfer.Data, error)
	Text() string
	Restore(transfer.Data) error
	Clear()
}

type selectionNative interface {
	FocusedWindow(uintptr) uintptr
	RequestCopy(uintptr) error
	SendCopy() error
}

type selectionReader struct {
	clipboard clipboardAccess
	native    selectionNative
	sequence  func() uint32
	exists    func(uint64) bool
	wait      func(context.Context, func() uint32, uint32) (bool, error)
}

func (r selectionReader) ReadSelection(ctx context.Context, target string) (string, error) {
	handle, err := strconv.ParseUint(target, 10, 64)
	if err != nil || handle == 0 {
		return "", domain.ErrNoSelection
	}
	if r.clipboard == nil || r.native == nil || r.sequence == nil {
		return "", errors.New("selection services are unavailable")
	}
	exists := r.exists
	if exists == nil {
		exists = windowExists
	}
	if !exists(handle) {
		return "", domain.ErrNoSelection
	}
	snapshot, err := r.clipboard.Snapshot()
	if err != nil {
		return "", fmt.Errorf("snapshot clipboard before selection copy: %w", err)
	}
	before := r.sequence()
	requestErr := r.native.RequestCopy(r.native.FocusedWindow(uintptr(handle)))
	if r.sequence() == before {
		if err := r.native.SendCopy(); err != nil {
			return "", errors.Join(
				fmt.Errorf("request selection copy: %w", requestErr),
				fmt.Errorf("send selection copy: %w", err),
			)
		}
	}
	wait := r.wait
	if wait == nil {
		wait = waitForClipboardChange
	}
	changed, err := wait(ctx, r.sequence, before)
	if err != nil {
		if r.sequence() != before {
			if restoreErr := r.restore(snapshot); restoreErr != nil {
				return "", errors.Join(err, fmt.Errorf("restore clipboard after selection copy: %w", restoreErr))
			}
		}
		return "", err
	}
	if !changed {
		if r.sequence() != before {
			if err := r.restore(snapshot); err != nil {
				return "", fmt.Errorf("restore clipboard after selection copy: %w", err)
			}
		}
		return "", domain.ErrNoSelection
	}
	text := r.clipboard.Text()
	if err := r.restore(snapshot); err != nil {
		return "", fmt.Errorf("restore clipboard after selection copy: %w", err)
	}
	if strings.TrimSpace(text) == "" {
		return "", domain.ErrNoSelection
	}
	return text, nil
}

func (r selectionReader) restore(snapshot transfer.Data) error {
	if len(snapshot.Items()) == 0 {
		r.clipboard.Clear()
		return nil
	}
	return r.clipboard.Restore(snapshot)
}

func waitForClipboardChange(
	ctx context.Context,
	sequence func() uint32,
	before uint32,
) (bool, error) {
	timer := time.NewTimer(selectionCopyTimeout)
	defer timer.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if sequence() != before {
			return true, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-timer.C:
			return false, nil
		case <-ticker.C:
		}
	}
}

type myGoClipboard struct{}

func (myGoClipboard) Snapshot() (transfer.Data, error) {
	return mygo.Clipboard.Read()
}

func (myGoClipboard) Text() string {
	return mygo.Clipboard.ReadText()
}

func (myGoClipboard) Restore(data transfer.Data) error {
	return mygo.Clipboard.Write(data)
}

func (myGoClipboard) Clear() {
	mygo.Clipboard.Clear()
}

type win32Selection struct{}

func (win32Selection) FocusedWindow(target uintptr) uintptr {
	var pid uint32
	threadID, _ := windows.GetWindowThreadProcessId(windows.HWND(target), &pid)
	if threadID == 0 {
		return target
	}
	var info guiThreadInfo
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := selectionProcGetGUIThreadInfo.Call(uintptr(threadID), uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.Focus == 0 {
		return target
	}
	root, _, _ := selectionProcGetAncestor.Call(info.Focus, gaRoot)
	if root == target {
		return info.Focus
	}
	return target
}

func (win32Selection) RequestCopy(target uintptr) error {
	var result uintptr
	ok, _, callErr := selectionProcSendMessageTimeoutW.Call(
		target,
		wmCopy,
		0,
		0,
		sendMessageAbortIfHung|sendMessageBlock,
		250,
		uintptr(unsafe.Pointer(&result)),
	)
	if ok == 0 {
		if callErr != syscall.Errno(0) {
			return callErr
		}
		return errors.New("window did not process copy")
	}
	return nil
}

func (win32Selection) SendCopy() error {
	inputs := copyInputs()
	sent, _, callErr := selectionProcSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		uintptr(unsafe.Sizeof(inputs[0])),
	)
	if int(sent) != len(inputs) {
		if callErr != syscall.Errno(0) {
			return callErr
		}
		return fmt.Errorf("SendInput copied %d of %d events", sent, len(inputs))
	}
	return nil
}

type Selection struct {
	reader selectionReader
}

func NewSelection() Selection {
	return Selection{reader: selectionReader{
		clipboard: myGoClipboard{},
		native:    win32Selection{},
		sequence:  clipboardSequence,
		exists:    windowExists,
	}}
}

func (s Selection) Target() string {
	handle := foregroundWindow()
	if handle == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(handle), 10)
}

func (s Selection) ReadSelection(ctx context.Context, target string) (string, error) {
	return s.reader.ReadSelection(ctx, target)
}

func copyInputs() [4]selectionInput {
	return [4]selectionInput{
		keyboardInput(vkControl, 0),
		keyboardInput('C', 0),
		keyboardInput('C', keyEventUp),
		keyboardInput(vkControl, keyEventUp),
	}
}

func keyboardInput(key uint16, flags uint32) selectionInput {
	var input selectionInput
	input.Kind = inputKeyboard
	input.Union[0] = byte(key)
	input.Union[1] = byte(key >> 8)
	input.Union[4] = byte(flags)
	input.Union[5] = byte(flags >> 8)
	input.Union[6] = byte(flags >> 16)
	input.Union[7] = byte(flags >> 24)
	return input
}

type selectionInput struct {
	Kind  uint32
	_     uint32
	Union [32]byte
}

type guiThreadInfo struct {
	Size          uint32
	Flags         uint32
	Active        uintptr
	Focus         uintptr
	Capture       uintptr
	MenuOwner     uintptr
	MoveSize      uintptr
	Caret         uintptr
	CaretPosition point
}

type point struct {
	X int32
	Y int32
}

const (
	wmCopy                 = 0x0301
	gaRoot                 = 2
	sendMessageAbortIfHung = 0x0002
	sendMessageBlock       = 0x0001
	inputKeyboard          = 1
	keyEventUp             = 0x0002
	vkControl              = 0x11
)

var (
	selectionUser32                   = windows.NewLazySystemDLL("user32.dll")
	selectionProcGetGUIThreadInfo     = selectionUser32.NewProc("GetGUIThreadInfo")
	selectionProcGetAncestor          = selectionUser32.NewProc("GetAncestor")
	selectionProcSendMessageTimeoutW  = selectionUser32.NewProc("SendMessageTimeoutW")
	selectionProcSendInput            = selectionUser32.NewProc("SendInput")
	selectionProcIsWindow             = selectionUser32.NewProc("IsWindow")
	selectionProcGetClipboardSequence = selectionUser32.NewProc("GetClipboardSequenceNumber")
	selectionProcGetForegroundWindow  = selectionUser32.NewProc("GetForegroundWindow")
)

func windowExists(handle uint64) bool {
	ok, _, _ := selectionProcIsWindow.Call(uintptr(handle))
	return ok != 0
}

func clipboardSequence() uint32 {
	value, _, _ := selectionProcGetClipboardSequence.Call()
	return uint32(value)
}

func foregroundWindow() uintptr {
	value, _, _ := selectionProcGetForegroundWindow.Call()
	return value
}
