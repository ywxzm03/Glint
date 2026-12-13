package macos

import (
	"context"
	"time"
)

type selectionClipboard struct {
	changeCount func() int64
	readText    func() string
	restore     func()
}

func awaitSelectionCopy(
	ctx context.Context,
	initialChangeCount int64,
	clipboard selectionClipboard,
) (string, error) {
	deadline := time.NewTimer(600 * time.Millisecond)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	changed := false
	defer func() {
		if changed {
			clipboard.restore()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			return "", ErrNoSelection
		case <-ticker.C:
			if clipboard.changeCount() == initialChangeCount {
				continue
			}
			changed = true
			text := clipboard.readText()
			if text == "" {
				return "", ErrNoSelection
			}
			return text, nil
		}
	}
}
