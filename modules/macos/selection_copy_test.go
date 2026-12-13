package macos

import (
	"context"
	"errors"
	"testing"
)

func TestAwaitSelectionCopyRestoresClipboard(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    string
		wantErr error
	}{
		{
			name: "copied text",
			text: "selected text",
			want: "selected text",
		},
		{
			name:    "empty copy",
			text:    "",
			wantErr: ErrNoSelection,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			restored := 0
			clipboard := selectionClipboard{
				changeCount: func() int64 { return 2 },
				readText:    func() string { return test.text },
				restore:     func() { restored++ },
			}

			got, err := awaitSelectionCopy(context.Background(), 1, clipboard)
			if got != test.want {
				t.Fatalf("text = %q, want %q", got, test.want)
			}
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
			if restored != 1 {
				t.Fatalf("clipboard restored %d times, want 1", restored)
			}
		})
	}
}
