//go:build darwin

package macos

import (
	"context"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

func (*nativeMacOS) ReadSelection(ctx context.Context, pid int32) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if pid <= 0 || !darwinAPI.axTrusted() {
		return "", ErrPermissionDenied
	}

	var text string
	var failure error
	withPool(func() {
		application := darwinAPI.axApplication(pid)
		if application == 0 {
			failure = ErrNoSelection
			return
		}
		defer darwinAPI.cfRelease(application)
		_ = darwinAPI.axSetTimeout(application, 0.5)

		attr := nsString("AXFocusedUIElement")
		var focused objc.ID
		if darwinAPI.axCopyAttribute(application, attr, &focused) != 0 || focused == 0 {
			failure = ErrNoSelection
			return
		}
		defer darwinAPI.cfRelease(focused)

		attr = nsString("AXSelectedText")
		var selected objc.ID
		if darwinAPI.axCopyAttribute(focused, attr, &selected) != 0 || selected == 0 {
			failure = ErrNoSelection
			return
		}
		defer darwinAPI.cfRelease(selected)

		if darwinAPI.cfGetTypeID(selected) != darwinAPI.cfStringTypeID() {
			failure = ErrNoSelection
			return
		}
		text = goString(selected)
		if text == "" {
			failure = ErrNoSelection
		}
	})
	if failure != nil {
		return "", failure
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return text, nil
}

func (*nativeMacOS) CopySelection(ctx context.Context, pid int32) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if pid <= 0 || !darwinAPI.axTrusted() {
		return "", ErrPermissionDenied
	}

	snapshot, snapshotErr := mygo.Clipboard.Read()
	changeCount := pasteboardChangeCount()
	if !postCopyShortcut(pid) {
		return "", ErrNoSelection
	}

	return awaitSelectionCopy(ctx, changeCount, selectionClipboard{
		changeCount: pasteboardChangeCount,
		readText:    mygo.Clipboard.ReadText,
		restore: func() {
			restoreClipboard(snapshot, snapshotErr)
		},
	})
}

func pasteboardChangeCount() int64 {
	var count int64
	withPool(func() {
		board := send(class("NSPasteboard"), "generalPasteboard")
		count = objc.Send[int64](board, sel("changeCount"))
	})
	return count
}

func postCopyShortcut(pid int32) bool {
	var ok bool
	withPool(func() {
		source := darwinAPI.cgEventSource(1)
		if source == 0 {
			return
		}
		defer darwinAPI.cfRelease(source)
		down := darwinAPI.cgKeyboardEvent(source, 0x08, true)
		up := darwinAPI.cgKeyboardEvent(source, 0x08, false)
		if down == 0 || up == 0 {
			return
		}
		defer darwinAPI.cfRelease(down)
		defer darwinAPI.cfRelease(up)

		const commandMask = uint64(1 << 20)
		darwinAPI.cgEventSetFlags(down, commandMask)
		darwinAPI.cgEventSetFlags(up, commandMask)
		darwinAPI.cgEventPostToPID(pid, down)
		time.Sleep(5 * time.Millisecond)
		darwinAPI.cgEventPostToPID(pid, up)
		ok = true
	})
	return ok
}

func restoreClipboard(snapshot transfer.Data, readErr error) {
	if readErr == nil {
		_ = mygo.Clipboard.Write(snapshot)
		return
	}
	mygo.Clipboard.Clear()
}
